package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sharkmi/ai-for-developers-project-387/internal/domain"
	"github.com/sharkmi/ai-for-developers-project-387/internal/storage"
)

// Server — HTTP-обработчики API бронирования.
type Server struct {
	storage  *storage.Storage
	now      func() time.Time
	ownerLoc *time.Location // часовой пояс Владельца; в тестах подменяется
}

// NewServer создаёт сервер с хранилищем броней.
func NewServer(s *storage.Storage) (*Server, error) {
	loc, err := domain.OwnerLocation()
	if err != nil {
		return nil, fmt.Errorf("не удалось создать сервер: %w", err)
	}
	return &Server{storage: s, now: time.Now, ownerLoc: loc}, nil
}

// RegisterRoutes регистрирует маршруты API в mux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/slots", s.HandleSlots)
	mux.HandleFunc("POST /api/bookings", s.HandleCreateBooking)
	mux.HandleFunc("GET /api/bookings/upcoming", s.HandleUpcoming)
	mux.HandleFunc("GET /api/meeting-types", s.HandleListMeetingTypes)
	mux.HandleFunc("POST /api/meeting-types", s.HandleCreateMeetingType)
	mux.HandleFunc("GET /health", s.HandleHealth)
}

// HandleHealth отдаёт простую liveness-проверку для healthcheck контейнера:
// 200 {"status":"ok"}. Операционный эндпоинт, не доменное API — вне TypeSpec-контракта.
func (s *Server) HandleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// HandleSlots отдаёт сетку слотов на день с актуальными статусами.
// Дата — день Владельца из окна записи [сегодня, сегодня + 13] (решение D1);
// id — тип встречи, длительность которого задаёт размер слота (шаг стартов —
// 30 минут, решение D3). Слоты — моменты RFC3339 в UTC, ответ подписывает
// часовой пояс Владельца (конвертацию в пояс Гостя делает фронтенд).
// GET /api/slots?date=2026-03-28&id=intro
func (s *Server) HandleSlots(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if err := domain.ValidateDate(date); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := domain.ValidateDateInWindow(date, s.now(), s.ownerLoc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	meetingTypeID := r.URL.Query().Get("id")
	if meetingTypeID == "" {
		writeError(w, http.StatusBadRequest, "необходимо указать id типа встречи")
		return
	}
	meetingType, err := s.storage.GetMeetingType(meetingTypeID)
	if err != nil {
		if errors.Is(err, domain.ErrMeetingTypeNotFound) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}

	taken, err := s.storage.TakenIntervals(date, s.ownerLoc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}

	slots, err := domain.GenerateSlots(date, meetingType.DurationMinutes, s.ownerLoc)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	domain.MarkTaken(slots, taken)

	writeJSON(w, http.StatusOK, map[string]any{
		"slots":    slots,
		"timeZone": domain.OwnerTimeZone,
	})
}

type bookingError struct {
	Error string `json:"error"`
}

// HandleCreateBooking создаёт бронь на слот выбранного типа встречи.
// POST /api/bookings
// {"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro",
//
//	"name":"Иван","email":"ivan@example.com","comment":"..."}
//
// Дата — день Владельца из окна записи (решение D1), start — момент начала
// слота в RFC3339. Имя и email обязательны (механизм демо-пользователя
// отменён), комментарий необязателен.
func (s *Server) HandleCreateBooking(w http.ResponseWriter, r *http.Request) {
	var req domain.BookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON в теле запроса")
		return
	}
	req = req.Normalize()
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := domain.ValidateDateInWindow(req.Date, s.now(), s.ownerLoc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	meetingType, err := s.storage.GetMeetingType(req.MeetingTypeID)
	if err != nil {
		if errors.Is(err, domain.ErrMeetingTypeNotFound) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}

	start, err := domain.BookingStart(req.Date, req.Start, meetingType.DurationMinutes, s.ownerLoc)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := s.now()
	if domain.IsPast(start, now) {
		writeError(w, http.StatusBadRequest, domain.ErrPastSlot.Error())
		return
	}

	booking, err := s.storage.Create(req, start, meetingType.DurationMinutes, now)
	if err != nil {
		if errors.Is(err, domain.ErrSlotTaken) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"booking": booking})
}

// HandleUpcoming отдаёт список предстоящих броней: все типы в одном списке,
// отсортированном по моменту начала. Статус вычисляется при чтении:
// прошедшая бронь — «завершена», будущая — «предстоящая»; статус не хранится
// и не переходит вручную (ADR 0005: отмены нет, истории нет).
// GET /api/bookings/upcoming
func (s *Server) HandleUpcoming(w http.ResponseWriter, r *http.Request) {
	bookings, err := s.storage.ListUpcoming()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}
	now := s.now()
	for i := range bookings {
		start, err := time.Parse(time.RFC3339, bookings[i].Start)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
			return
		}
		bookings[i].Status = domain.BookingStatusFor(start, now)
	}
	if bookings == nil {
		bookings = []domain.OwnerBooking{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookings": bookings})
}

// HandleListMeetingTypes отдаёт публичный список типов встреч.
// GET /api/meeting-types
func (s *Server) HandleListMeetingTypes(w http.ResponseWriter, r *http.Request) {
	types, err := s.storage.ListMeetingTypes()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}
	if types == nil {
		types = []domain.MeetingType{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"meetingTypes": types})
}

// HandleCreateMeetingType создаёт тип встречи (разделы Владельца, без входа).
// POST /api/meeting-types {"id":"intro","title":"...","description":"...","durationMinutes":30}
func (s *Server) HandleCreateMeetingType(w http.ResponseWriter, r *http.Request) {
	var req domain.MeetingTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON в теле запроса")
		return
	}
	req = req.Normalize()
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	meetingType, err := s.storage.CreateMeetingType(req)
	if err != nil {
		if errors.Is(err, domain.ErrMeetingTypeIDTaken) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"meetingType": meetingType})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, bookingError{Error: message})
}
