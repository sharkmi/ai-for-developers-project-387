package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sharkmi/ai-for-developers-project-387/internal/domain"
	"github.com/sharkmi/ai-for-developers-project-387/internal/storage"
)

func newTestServer(t *testing.T) (*Server, *http.ServeMux) {
	t.Helper()
	s, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("не удалось открыть тестовую базу: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	server, err := NewServer(s)
	if err != nil {
		t.Fatalf("не удалось создать сервер: %v", err)
	}
	// Фиксированное «сейчас» тестов: 2026-03-27T12:00:00Z.
	server.now = func() time.Time { return time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC) }

	mux := http.NewServeMux()
	server.RegisterRoutes(mux)
	return server, mux
}

func decode(t *testing.T, resp *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		t.Fatalf("не удалось разобрать ответ: %v", err)
	}
}

// assertInternalError проверяет, что ответ — 500 с стандартным сообщением.
func assertInternalError(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("ожидался 500, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload bookingError
	decode(t, rec, &payload)
	if payload.Error != "внутренняя ошибка сервера" {
		t.Errorf("ожидалось сообщение об внутренней ошибке, получено: %q", payload.Error)
	}
}

func TestHandleHealth(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Status string `json:"status"`
	}
	decode(t, rec, &payload)
	if payload.Status != "ok" {
		t.Errorf("ожидался status=ok, получен %q", payload.Status)
	}
}

func getSlots(t *testing.T, mux *http.ServeMux, date, meetingTypeID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/slots?date="+date+"&id="+meetingTypeID, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// createMeetingType создаёт тип встречи через API: подготовка данных для
// тестов сетки слотов и бронирования.
func createMeetingType(t *testing.T, mux *http.ServeMux, id string, durationMinutes int) {
	t.Helper()
	body := `{"id":"` + id + `","title":"Тип ` + id + `","durationMinutes":` + strconv.Itoa(durationMinutes) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("не удалось создать тип %q: %d: %s", id, rec.Code, rec.Body.String())
	}
}

func postBooking(t *testing.T, mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func getUpcoming(t *testing.T, mux *http.ServeMux) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/bookings/upcoming", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func slotsPayload(t *testing.T, rec *httptest.ResponseRecorder) struct {
	Slots    []domain.Slot `json:"slots"`
	TimeZone string        `json:"timeZone"`
} {
	t.Helper()
	var payload struct {
		Slots    []domain.Slot `json:"slots"`
		TimeZone string        `json:"timeZone"`
	}
	decode(t, rec, &payload)
	return payload
}

func TestHandleSlots(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	rec := getSlots(t, mux, "2026-03-28", "intro")

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d: %s", rec.Code, rec.Body.String())
	}

	payload := slotsPayload(t, rec)
	if len(payload.Slots) != 18 {
		t.Fatalf("ожидалось 18 слотов, получено %d", len(payload.Slots))
	}
	// Слоты — моменты RFC3339 в UTC: 09:00–18:00 MSK (UTC+3).
	if payload.Slots[0].Start != "2026-03-28T06:00:00Z" {
		t.Errorf("первый слот: ожидался 06:00Z, получен %s", payload.Slots[0].Start)
	}
	last := payload.Slots[len(payload.Slots)-1]
	if last.Start != "2026-03-28T14:30:00Z" || last.End != "2026-03-28T15:00:00Z" {
		t.Errorf("последний слот: ожидался 14:30Z–15:00Z, получен %s–%s", last.Start, last.End)
	}
	if payload.Slots[0].Status != domain.SlotAvailable {
		t.Errorf("первый слот должен быть свободен: %+v", payload.Slots[0])
	}
	// Ответ подписывает часовой пояс Владельца.
	if payload.TimeZone != domain.OwnerTimeZone {
		t.Errorf("ожидался часовой пояс Владельца %q, получен %q", domain.OwnerTimeZone, payload.TimeZone)
	}
}

func TestHandleSlotsBadDate(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	rec := getSlots(t, mux, "abc", "intro")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d", rec.Code)
	}
}

func TestHandleSlotsMissingDate(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/slots", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d", rec.Code)
	}
}

// TestHandleSlotsOutsideWindow проверяет решение D1 через HTTP-шов: день вне
// окна записи [сегодня, сегодня + 13] отклоняется с 400. Опорное «сейчас» —
// 2026-03-27T12:00:00Z: сегодня в Москве 2026-03-27, окно — по 2026-04-09.
func TestHandleSlotsOutsideWindow(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	for _, date := range []string{"2026-03-26", "2026-04-10"} {
		rec := getSlots(t, mux, date, "intro")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("дата %s: ожидался 400, получен %d: %s", date, rec.Code, rec.Body.String())
		}
		var payload bookingError
		decode(t, rec, &payload)
		if !strings.Contains(payload.Error, "окна записи") {
			t.Errorf("дата %s: в сообщении нет указания на окно записи: %q", date, payload.Error)
		}
	}

	// Границы окна доступны.
	for _, date := range []string{"2026-03-27", "2026-04-09"} {
		rec := getSlots(t, mux, date, "intro")
		if rec.Code != http.StatusOK {
			t.Fatalf("дата %s: ожидался 200, получен %d: %s", date, rec.Code, rec.Body.String())
		}
	}
}

// TestHandleSlotsByMeetingTypeDuration проверяет, что сетка слотов строится
// для длительности выбранного типа: шаг стартов 30 минут (решение D3),
// слот целиком в рабочих часах 09:00–18:00.
func TestHandleSlotsByMeetingTypeDuration(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)
	createMeetingType(t, mux, "deep", 60)

	// Тип длительностью 60 минут: старты 09:00–17:00 MSK с шагом 30 минут —
	// 17 слотов; последний заканчивается ровно в 18:00 MSK.
	payload := slotsPayload(t, getSlots(t, mux, "2026-03-28", "deep"))
	if len(payload.Slots) != 17 {
		t.Fatalf("ожидалось 17 слотов, получено %d", len(payload.Slots))
	}
	if payload.Slots[0].Start != "2026-03-28T06:00:00Z" || payload.Slots[0].End != "2026-03-28T07:00:00Z" {
		t.Errorf("первый слот: ожидался 06:00Z–07:00Z, получен %s–%s",
			payload.Slots[0].Start, payload.Slots[0].End)
	}
	last := payload.Slots[len(payload.Slots)-1]
	if last.Start != "2026-03-28T14:00:00Z" || last.End != "2026-03-28T15:00:00Z" {
		t.Errorf("последний слот: ожидался 14:00Z–15:00Z, получен %s–%s", last.Start, last.End)
	}

	// Тип длительностью 30 минут — прежняя сетка из 18 слотов.
	payload = slotsPayload(t, getSlots(t, mux, "2026-03-28", "intro"))
	if len(payload.Slots) != 18 {
		t.Fatalf("ожидалось 18 слотов, получено %d", len(payload.Slots))
	}
}

// TestHandleSlotsUnknownMeetingType проверяет, что сетка слотов требует
// существующий тип встречи: неизвестный id и отсутствие id отклоняются.
func TestHandleSlotsUnknownMeetingType(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	rec := getSlots(t, mux, "2026-03-28", "nope")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("неизвестный id: ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}

	rec = getSlots(t, mux, "2026-03-28", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("без id: ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandleCreateBookingOutsideWindow проверяет решение D1: бронь на день
// вне окна записи отклоняется с 400.
func TestHandleCreateBookingOutsideWindow(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	rec := postBooking(t, mux, `{"date":"2026-04-10","start":"2026-04-10T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload bookingError
	decode(t, rec, &payload)
	if !strings.Contains(payload.Error, "окна записи") {
		t.Errorf("в сообщении нет указания на окно записи: %q", payload.Error)
	}
}

// TestHandleSlotsTaken проверяет, что бронь помечает соответствующий слот
// занятым: момент брони и начало слота сравниваются в UTC.
func TestHandleSlotsTaken(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	// Бронь на 09:00 MSK — 06:00Z.
	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}

	payload := slotsPayload(t, getSlots(t, mux, "2026-03-28", "intro"))
	if payload.Slots[0].Status != domain.SlotTaken {
		t.Errorf("слот 09:00 MSK должен быть занят: %+v", payload.Slots[0])
	}
	if payload.Slots[1].Status != domain.SlotAvailable {
		t.Errorf("слот 09:30 MSK должен быть свободен: %+v", payload.Slots[1])
	}
}

// TestHandleSlotsTakenByOverlap проверяет статусы сетки слотов с учётом
// пересечений: слот занят, если интервал какой-либо существующей брони
// пересекается с полуоткрытым интервалом [старт слота, старт слота +
// длительность типа); касание границ — не конфликт. Статусы сетки должны
// совпадать с правилом записи: слот, бронь на который даёт 409, показан
// занятым, слот, бронь на который проходит, — свободным.
func TestHandleSlotsTakenByOverlap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// Брони, созданные до запроса сетки: день Владельца, тип встречи
		// и момент начала (RFC3339 в UTC).
		bookings []domain.BookingRequest
		gridType string // тип, сетка которого запрашивается
		date     string // день Владельца, сетка которого запрашивается
		// Ожидаемо занятые слоты по моменту начала; остальные — свободны.
		wantTaken map[string]bool
	}{
		{
			name: "бронь 60 минут на 09:00 MSK, сетка 30 минут",
			bookings: []domain.BookingRequest{
				{Date: "2026-03-28", MeetingTypeID: "deep", Start: "2026-03-28T06:00:00Z"},
			},
			gridType: "intro",
			date:     "2026-03-28",
			wantTaken: map[string]bool{
				"2026-03-28T06:00:00Z": true, // 09:00–09:30 MSK
				"2026-03-28T06:30:00Z": true, // 09:30–10:00 MSK
				// 10:00 MSK — касание границы: свободен.
			},
		},
		{
			name: "пример из задания: бронь 60 минут на 10:00 MSK, сетка 30 минут",
			bookings: []domain.BookingRequest{
				{Date: "2026-03-28", MeetingTypeID: "deep", Start: "2026-03-28T07:00:00Z"},
			},
			gridType: "intro",
			date:     "2026-03-28",
			wantTaken: map[string]bool{
				"2026-03-28T07:00:00Z": true, // 10:00–10:30 MSK
				"2026-03-28T07:30:00Z": true, // 10:30–11:00 MSK
				// 11:00 MSK — касание границы: свободен.
			},
		},
		{
			name: "пример из задания: бронь 60 минут на 10:00 MSK, сетка 60 минут",
			bookings: []domain.BookingRequest{
				{Date: "2026-03-28", MeetingTypeID: "deep", Start: "2026-03-28T07:00:00Z"},
			},
			gridType: "deep",
			date:     "2026-03-28",
			wantTaken: map[string]bool{
				"2026-03-28T06:30:00Z": true, // 09:30–10:30 MSK пересекается с 10:00–11:00
				"2026-03-28T07:00:00Z": true, // 10:00–11:00 MSK
				"2026-03-28T07:30:00Z": true, // 10:30–11:30 MSK пересекается с 10:00–11:00
				// 09:00 и 11:00 MSK — касание границы: свободны.
			},
		},
		{
			name: "пересечение между разными типами: бронь 30 минут на 09:30 MSK, сетка 60 минут",
			bookings: []domain.BookingRequest{
				{Date: "2026-03-28", MeetingTypeID: "intro", Start: "2026-03-28T06:30:00Z"},
			},
			gridType: "deep",
			date:     "2026-03-28",
			wantTaken: map[string]bool{
				"2026-03-28T06:00:00Z": true, // 09:00–10:00 MSK пересекается с 09:30–10:00
				"2026-03-28T06:30:00Z": true, // 09:30–10:30 MSK
				// 10:00 MSK — касание границы: свободен.
			},
		},
		{
			name: "брони другого дня не влияют на сетку",
			bookings: []domain.BookingRequest{
				{Date: "2026-03-29", MeetingTypeID: "deep", Start: "2026-03-29T06:00:00Z"},
			},
			gridType:  "intro",
			date:      "2026-03-28",
			wantTaken: map[string]bool{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, mux := newTestServer(t)
			createMeetingType(t, mux, "intro", 30)
			createMeetingType(t, mux, "deep", 60)
			for _, b := range tt.bookings {
				body := `{"date":"` + b.Date + `","start":"` + b.Start +
					`","meetingTypeId":"` + b.MeetingTypeID + `","name":"Иван","email":"ivan@example.com"}`
				if rec := postBooking(t, mux, body); rec.Code != http.StatusCreated {
					t.Fatalf("не удалось создать бронь: %d: %s", rec.Code, rec.Body.String())
				}
			}

			payload := slotsPayload(t, getSlots(t, mux, tt.date, tt.gridType))
			for _, slot := range payload.Slots {
				wantTaken := tt.wantTaken[slot.Start]
				if (slot.Status == domain.SlotTaken) != wantTaken {
					t.Errorf("слот %s: ожидался занятость %v, получен статус %q",
						slot.Start, wantTaken, slot.Status)
				}
			}
		})
	}
}

// TestHandleSlotsDST проверяет вывод исследования #3 через HTTP-шов:
// в дни переходов DST рабочая сетка 09:00–18:00 не сдвигается,
// меняется только UTC-отображение. Часовой пояс Владельца подменяется,
// как и фиксированное «сейчас»: у каждого случая своё «сейчас», чтобы
// день перехода попадал в окно записи (решение D1).
func TestHandleSlotsDST(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		now        time.Time
		date       string
		firstStart string // 09:00 местного времени в UTC
		lastStart  string // 17:30 местного времени в UTC
		lastEnd    string // 18:00 местного времени в UTC
	}{
		{
			name:       "день весеннего перехода (23 часа)",
			now:        time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC),
			date:       "2026-03-08",
			firstStart: "2026-03-08T13:00:00Z",
			lastStart:  "2026-03-08T21:30:00Z",
			lastEnd:    "2026-03-08T22:00:00Z",
		},
		{
			name:       "день осеннего перехода (25 часов)",
			now:        time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC),
			date:       "2026-11-01",
			firstStart: "2026-11-01T14:00:00Z",
			lastStart:  "2026-11-01T22:30:00Z",
			lastEnd:    "2026-11-01T23:00:00Z",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, mux := newTestServer(t)
			ny, err := time.LoadLocation("America/New_York")
			if err != nil {
				t.Fatalf("не удалось загрузить часовой пояс America/New_York: %v", err)
			}
			server.ownerLoc = ny
			server.now = func() time.Time { return tt.now }
			createMeetingType(t, mux, "intro", 30)

			payload := slotsPayload(t, getSlots(t, mux, tt.date, "intro"))
			if len(payload.Slots) != 18 {
				t.Fatalf("ожидалось 18 слотов, получено %d", len(payload.Slots))
			}
			if payload.Slots[0].Start != tt.firstStart {
				t.Errorf("первый слот: ожидался %s, получен %s", tt.firstStart, payload.Slots[0].Start)
			}
			last := payload.Slots[len(payload.Slots)-1]
			if last.Start != tt.lastStart || last.End != tt.lastEnd {
				t.Errorf("последний слот: ожидался %s–%s, получен %s–%s",
					tt.lastStart, tt.lastEnd, last.Start, last.End)
			}

			// Локальная сетка не сдвинулась: первый слот стартует в 09:00 местного времени.
			first, err := time.Parse(time.RFC3339, payload.Slots[0].Start)
			if err != nil {
				t.Fatalf("не удалось разобрать время слота: %v", err)
			}
			if first.In(ny).Hour() != domain.DayStartHour {
				t.Errorf("первый слот начинается не в %d:00 местного времени: %s",
					domain.DayStartHour, first.In(ny))
			}
		})
	}
}

// TestHandleCreateBooking проверяет создание брони: имя и email обязательны
// (механизм демо-пользователя отменён), бронь связывается с типом встречи,
// комментарий необязателен.
func TestHandleCreateBooking(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Booking domain.Booking `json:"booking"`
	}
	decode(t, rec, &payload)
	if payload.Booking.GuestName != "Иван" || payload.Booking.GuestEmail != "ivan@example.com" {
		t.Errorf("данные брони возвращены неверно: %+v", payload.Booking)
	}
	// Бронь связывается с типом встречи.
	if payload.Booking.MeetingTypeID != "intro" {
		t.Errorf("ожидался тип встречи intro, получен %s", payload.Booking.MeetingTypeID)
	}
	// Момент брони — RFC3339 в UTC.
	if payload.Booking.Start != "2026-03-28T06:00:00Z" {
		t.Errorf("ожидался момент начала 06:00Z, получен %s", payload.Booking.Start)
	}
	// Комментарий необязателен: пустой возвращается пустым.
	if payload.Booking.Comment != "" {
		t.Errorf("ожидался пустой комментарий, получен %q", payload.Booking.Comment)
	}

	// Бронь с комментарием — комментарий возвращается как передан.
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T07:00:00Z","meetingTypeId":"intro","name":"Анна","email":"anna@example.com","comment":"Позвоните за 10 минут"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
	decode(t, rec, &payload)
	if payload.Booking.Comment != "Позвоните за 10 минут" {
		t.Errorf("комментарий не возвращён: %q", payload.Booking.Comment)
	}
	if payload.Booking.Start != "2026-03-28T07:00:00Z" {
		t.Errorf("ожидался момент начала 07:00Z, получен %s", payload.Booking.Start)
	}
}

// TestHandleCreateBookingRequiresGuest проверяет, что механизм
// демо-пользователя отменён: бронь без имени или email отклоняется.
func TestHandleCreateBookingRequiresGuest(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	tests := []struct {
		name string
		body string
	}{
		{"имя отсутствует", `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","email":"ivan@example.com"}`},
		{"email отсутствует", `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван"}`},
		{"имя и email отсутствуют", `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := postBooking(t, mux, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
			}
			var payload bookingError
			decode(t, rec, &payload)
			if payload.Error == "" {
				t.Error("ожидалось сообщение об ошибке в ответе")
			}
		})
	}
}

// TestHandleCreateBookingUnknownMeetingType проверяет, что бронь на
// несуществующий тип встречи отклоняется.
func TestHandleCreateBookingUnknownMeetingType(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"nope","name":"Иван","email":"ivan@example.com"}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload bookingError
	decode(t, rec, &payload)
	if !strings.Contains(payload.Error, "не найден") {
		t.Errorf("в сообщении нет указания на тип встречи: %q", payload.Error)
	}
}

// TestHandleCreateBookingDurationFit проверяет, что слот брони целиком
// помещается в рабочие часы для длительности типа: для типа 60 минут старт
// 17:30 MSK не проходит (закончился бы в 18:30), а 17:00 MSK — проходит.
func TestHandleCreateBookingDurationFit(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "deep", 60)

	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T14:30:00Z","meetingTypeId":"deep","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("старт 17:30 MSK при типе 60 минут: ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}

	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T14:00:00Z","meetingTypeId":"deep","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("старт 17:00 MSK при типе 60 минут: ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleCreateBookingConflict(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	body := `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`
	for i, wantStatus := range []int{http.StatusCreated, http.StatusConflict} {
		rec := postBooking(t, mux, body)
		if rec.Code != wantStatus {
			t.Fatalf("бронь #%d: ожидался %d, получен %d: %s", i+1, wantStatus, rec.Code, rec.Body.String())
		}
	}
}

// TestHandleCreateBookingOverlapExample покрывает пример из задания:
// после брони 10:00–11:00 запись с 10:30 отклоняется, с 11:00 допустима.
// Интервал брони полуоткрытый [старт, старт + длительность): касание
// границ — не конфликт.
func TestHandleCreateBookingOverlapExample(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "deep", 60)

	// Бронь 10:00–11:00 MSK (07:00Z–08:00Z), тип deep (60 минут).
	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T07:00:00Z","meetingTypeId":"deep","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("бронь 10:00 MSK: ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}

	// Запись с 10:30 MSK: интервал [10:30, 11:30) пересекается с [10:00, 11:00).
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T07:30:00Z","meetingTypeId":"deep","name":"Анна","email":"anna@example.com"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("бронь 10:30 MSK: ожидался 409, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload bookingError
	decode(t, rec, &payload)
	if payload.Error == "" {
		t.Error("ожидалось понятное сообщение о конфликте в ответе")
	}

	// Запись с 11:00 MSK: касается границы предыдущего интервала — допустима.
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T08:00:00Z","meetingTypeId":"deep","name":"Пётр","email":"petr@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("бронь 11:00 MSK: ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandleCreateBookingOverlapAcrossMeetingTypes проверяет правило
// занятости между разными типами встреч: длительности различаются,
// интервалы всё равно не пересекаются. Касание границ — не конфликт.
func TestHandleCreateBookingOverlapAcrossMeetingTypes(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)
	createMeetingType(t, mux, "deep", 60)

	// Бронь deep 09:00–10:00 MSK (06:00Z–07:00Z).
	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"deep","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}

	// Тип intro (30 минут), старт 09:30 MSK: интервал [09:30, 10:00)
	// пересекается с [09:00, 10:00) — отклоняется.
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:30:00Z","meetingTypeId":"intro","name":"Анна","email":"anna@example.com"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("старт 09:30 MSK типом intro: ожидался 409, получен %d: %s", rec.Code, rec.Body.String())
	}

	// Старт 10:00 MSK типом intro: касается границы — допустим.
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T07:00:00Z","meetingTypeId":"intro","name":"Пётр","email":"petr@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("старт 10:00 MSK типом intro: ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandleCreateBookingOverlapNewLonger проверяет симметричность правила:
// новая бронь длиннее существующей и накрывает её — конфликт.
func TestHandleCreateBookingOverlapNewLonger(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)
	createMeetingType(t, mux, "deep", 60)

	// Бронь intro 09:30–10:00 MSK (06:30Z–07:00Z).
	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:30:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}

	// Бронь deep 09:00–10:00 MSK накрывает существующую — конфликт.
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"deep","name":"Анна","email":"anna@example.com"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("ожидался 409, получен %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandleCreateBookingConcurrent проверяет одновременные запросы на один
// слот: проходит ровно одна бронь, остальные получают 409. Транзакция
// BEGIN IMMEDIATE и одно соединение (MaxOpenConns(1)) сериализуют запись.
func TestHandleCreateBookingConcurrent(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	const guests = 8
	codes := make([]int, guests)
	var wg sync.WaitGroup
	for i := 0; i < guests; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Гость ` + strconv.Itoa(i) + `","email":"guest` + strconv.Itoa(i) + `@example.com"}`
			req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewBufferString(body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			codes[i] = rec.Code
		}(i)
	}
	wg.Wait()

	created := 0
	for i, code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Errorf("гость #%d: неожиданный код ответа %d", i, code)
		}
	}
	if created != 1 {
		t.Errorf("ожидалась ровно одна бронь, создано %d из %d", created, guests)
	}
}

// TestHandleCreateBookingSameMomentDifferentZone проверяет вывод исследования #3:
// один момент, переданный в разных зонах, коллидирует — момент нормализуется в UTC.
func TestHandleCreateBookingSameMomentDifferentZone(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	// 09:00 MSK в записи со смещением.
	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T09:00:00+03:00","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Booking domain.Booking `json:"booking"`
	}
	decode(t, rec, &payload)
	if payload.Booking.Start != "2026-03-28T06:00:00Z" {
		t.Errorf("момент не нормализован в UTC: %s", payload.Booking.Start)
	}

	// Тот же момент в виде «Z» — конфликт.
	rec = postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Анна","email":"anna@example.com"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("ожидался 409, получен %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleCreateBookingPastSlot(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	// Тестовое «сейчас» — 2026-03-27T12:00:00Z; слот 09:00 MSK (06:00Z) уже прошёл.
	rec := postBooking(t, mux, `{"date":"2026-03-27","start":"2026-03-27T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}

	// Слот того же дня позже «сейчас» — 15:30 MSK (12:30Z) — доступен.
	rec = postBooking(t, mux, `{"date":"2026-03-27","start":"2026-03-27T12:30:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleCreateBookingInvalidJSON(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	rec := postBooking(t, mux, `{`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d", rec.Code)
	}
}

// TestHandleCreateBookingValidation проверяет формат запроса на бронирование.
func TestHandleCreateBookingValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{"битая дата", `{"date":"28.03.2026","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`},
		{"дата отсутствует", `{"start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`},
		{"битый момент", `{"date":"2026-03-28","start":"nine","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`},
		{"момент без зоны", `{"date":"2026-03-28","start":"2026-03-28T06:00:00","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`},
		{"плохой email", `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"not-an-email"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, mux := newTestServer(t)
			createMeetingType(t, mux, "intro", 30)

			rec := postBooking(t, mux, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
			}
			var payload bookingError
			decode(t, rec, &payload)
			if payload.Error == "" {
				t.Error("ожидалось сообщение об ошибке в ответе")
			}
		})
	}
}

// TestHandleCreateBookingDayBoundaries проверяет «границы дня» из исследования #3:
// слот целиком помещается в рабочие часы 09:00–18:00 дня Владельца,
// момент другого дня Владельца отклоняется.
func TestHandleCreateBookingDayBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		date       string
		start      string
		wantStatus int
	}{
		{
			name:       "последний слот 17:30 MSK заканчивается в 18:00",
			date:       "2026-03-28",
			start:      "2026-03-28T14:30:00Z",
			wantStatus: http.StatusCreated,
		},
		{
			name:       "18:00 MSK — за рабочими часами",
			date:       "2026-03-28",
			start:      "2026-03-28T15:00:00Z",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "08:30 MSK — до рабочих часов",
			date:       "2026-03-28",
			start:      "2026-03-28T05:30:00Z",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "09:15 MSK — не по сетке 30 минут",
			date:       "2026-03-28",
			start:      "2026-03-28T06:15:00Z",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "момент другого дня Владельца",
			date:       "2026-03-28",
			start:      "2026-03-29T06:00:00Z",
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, mux := newTestServer(t)
			createMeetingType(t, mux, "intro", 30)

			body := `{"date":"` + tt.date + `","start":"` + tt.start + `","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`
			rec := postBooking(t, mux, body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("ожидался %d, получен %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

// TestHandleCreateBookingDayBoundaryDST проверяет границу дня Владельца
// в день осеннего перехода (25 часов): момент 03:00Z — это ещё 31 октября
// по местному времени Нью-Йорка, то есть другой день Владельца. «Сейчас»
// сдвинуто так, чтобы день перехода попадал в окно записи (решение D1).
func TestHandleCreateBookingDayBoundaryDST(t *testing.T) {
	t.Parallel()

	server, mux := newTestServer(t)
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("не удалось загрузить часовой пояс America/New_York: %v", err)
	}
	server.ownerLoc = ny
	server.now = func() time.Time { return time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC) }
	createMeetingType(t, mux, "intro", 30)

	// 03:00Z 1 ноября — 31 октября 23:00 EDT: день Владельца не тот.
	rec := postBooking(t, mux, `{"date":"2026-11-01","start":"2026-11-01T03:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
	}

	// 14:00Z 1 ноября — 09:00 EST: первый слот дня Владельца.
	rec = postBooking(t, mux, `{"date":"2026-11-01","start":"2026-11-01T14:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleUpcoming(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)

	for _, start := range []string{"2026-03-28T06:00:00Z", "2026-03-28T07:00:00Z"} {
		body := `{"date":"2026-03-28","start":"` + start + `","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com","comment":"Комментарий"}`
		rec := postBooking(t, mux, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("ожидался 201, получен %d", rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/bookings/upcoming", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}

	var payload struct {
		Bookings []domain.Booking `json:"bookings"`
	}
	decode(t, rec, &payload)
	if len(payload.Bookings) != 2 {
		t.Fatalf("ожидалось 2 брони, получено %d", len(payload.Bookings))
	}
	if payload.Bookings[0].Start != "2026-03-28T06:00:00Z" {
		t.Errorf("брони отсортированы неверно: %v", payload.Bookings)
	}
	// Бронь содержит ссылку на тип встречи и комментарий.
	for _, b := range payload.Bookings {
		if b.MeetingTypeID != "intro" {
			t.Errorf("ожидался тип встречи intro, получен %s", b.MeetingTypeID)
		}
		if b.Comment != "Комментарий" {
			t.Errorf("ожидался комментарий, получен %q", b.Comment)
		}
	}
}

func TestHandleUpcomingEmpty(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/bookings/upcoming", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}
	// Пустой список — это массив, а не null.
	if !strings.Contains(rec.Body.String(), `"bookings":[]`) {
		t.Errorf("ожидался пустой массив, получен: %s", rec.Body.String())
	}
}

// TestHandleUpcomingStatus проверяет вычисление статуса при чтении: будущая
// бронь — «предстоящая» (upcoming), прошедшая — «завершена» (completed);
// статус не хранится и не переходит вручную (ADR 0005: отмены нет, истории
// нет). Момент, равный «сейчас», не считается прошедшим (IsPast).
func TestHandleUpcomingStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		now  time.Time
		want domain.BookingStatus
	}{
		{
			name: "начало в будущем",
			now:  time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC),
			want: domain.BookingStatusUpcoming,
		},
		{
			name: "начало равно сейчас",
			now:  time.Date(2026, 3, 28, 6, 0, 0, 0, time.UTC),
			want: domain.BookingStatusUpcoming,
		},
		{
			name: "начало в прошлом",
			now:  time.Date(2026, 3, 28, 6, 0, 1, 0, time.UTC),
			want: domain.BookingStatusCompleted,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, mux := newTestServer(t)
			createMeetingType(t, mux, "intro", 30)
			// Бронь на 09:00 MSK (06:00Z) 28 марта — будущая при тестовом «сейчас».
			rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)
			if rec.Code != http.StatusCreated {
				t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
			}
			// Часы сдвигаются после создания брони: статус вычисляется при чтении.
			server.now = func() time.Time { return tt.now }

			rec = getUpcoming(t, mux)

			if rec.Code != http.StatusOK {
				t.Fatalf("ожидался 200, получен %d: %s", rec.Code, rec.Body.String())
			}
			var payload struct {
				Bookings []domain.OwnerBooking `json:"bookings"`
			}
			decode(t, rec, &payload)
			if len(payload.Bookings) != 1 {
				t.Fatalf("ожидалась 1 бронь, получено %d", len(payload.Bookings))
			}
			if payload.Bookings[0].Status != tt.want {
				t.Errorf("ожидался статус %q, получен %q", tt.want, payload.Bookings[0].Status)
			}
		})
	}
}

// TestHandleUpcomingAllTypes проверяет состав списка: брони всех типов
// показаны в одном списке, отсортированном по моменту начала; каждая бронь
// содержит тип встречи и данные Гостя.
func TestHandleUpcomingAllTypes(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)
	createMeetingType(t, mux, "deep", 60)

	// Брони создаются в порядке, отличном от хронологического: сначала слот
	// 10:00 MSK (тип deep), затем 09:00 MSK (тип intro).
	bodies := []string{
		`{"date":"2026-03-28","start":"2026-03-28T07:00:00Z","meetingTypeId":"deep","name":"Анна","email":"anna@example.com","comment":"Техническое собеседование"}`,
		`{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`,
	}
	for _, body := range bodies {
		rec := postBooking(t, mux, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
		}
	}

	rec := getUpcoming(t, mux)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d: %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Bookings []domain.OwnerBooking `json:"bookings"`
	}
	decode(t, rec, &payload)
	if len(payload.Bookings) != 2 {
		t.Fatalf("ожидалось 2 брони, получено %d", len(payload.Bookings))
	}
	// Сортировка по моменту начала: intro 09:00 MSK раньше deep 10:00 MSK.
	first, second := payload.Bookings[0], payload.Bookings[1]
	if first.Start != "2026-03-28T06:00:00Z" || first.MeetingTypeID != "intro" {
		t.Errorf("первая бронь неверна: %+v", first)
	}
	if second.Start != "2026-03-28T07:00:00Z" || second.MeetingTypeID != "deep" {
		t.Errorf("вторая бронь неверна: %+v", second)
	}
	// У каждой брони есть тип встречи и данные Гостя.
	if first.MeetingType.Title != "Тип intro" || first.MeetingType.DurationMinutes != 30 {
		t.Errorf("тип intro неверен: %+v", first.MeetingType)
	}
	if first.GuestName != "Иван" || first.GuestEmail != "ivan@example.com" {
		t.Errorf("данные Гостя неверны: %+v", first)
	}
	if second.MeetingType.Title != "Тип deep" || second.MeetingType.DurationMinutes != 60 {
		t.Errorf("тип deep неверен: %+v", second.MeetingType)
	}
	if second.Comment != "Техническое собеседование" {
		t.Errorf("комментарий неверен: %q", second.Comment)
	}
}

// Ветки 500 достижимы: закрываем хранилище и дёргаем обработчики.

func TestHandleSlotsStorageError(t *testing.T) {
	t.Parallel()
	server, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)
	if err := server.storage.Close(); err != nil {
		t.Fatalf("ошибка закрытия хранилища: %v", err)
	}

	rec := getSlots(t, mux, "2026-03-28", "intro")

	assertInternalError(t, rec)
}

func TestHandleCreateBookingStorageError(t *testing.T) {
	t.Parallel()
	server, mux := newTestServer(t)
	createMeetingType(t, mux, "intro", 30)
	if err := server.storage.Close(); err != nil {
		t.Fatalf("ошибка закрытия хранилища: %v", err)
	}

	// Тело валидно и слот будущий — запрос дойдёт до хранилища и упадёт.
	rec := postBooking(t, mux, `{"date":"2026-03-28","start":"2026-03-28T06:00:00Z","meetingTypeId":"intro","name":"Иван","email":"ivan@example.com"}`)

	assertInternalError(t, rec)
}

func TestHandleUpcomingStorageError(t *testing.T) {
	t.Parallel()
	server, mux := newTestServer(t)
	if err := server.storage.Close(); err != nil {
		t.Fatalf("ошибка закрытия хранилища: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/bookings/upcoming", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assertInternalError(t, rec)
}

func TestHandleCreateMeetingType(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	body := `{"id":"intro","title":"Знакомство","description":"Первый звонок","durationMinutes":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		MeetingType domain.MeetingType `json:"meetingType"`
	}
	decode(t, rec, &payload)
	if payload.MeetingType.ID != "intro" {
		t.Errorf("неверный id типа: %s", payload.MeetingType.ID)
	}
	if payload.MeetingType.Title != "Знакомство" ||
		payload.MeetingType.Description != "Первый звонок" ||
		payload.MeetingType.DurationMinutes != 30 {
		t.Errorf("неверные поля типа: %+v", payload.MeetingType)
	}
}

func TestHandleCreateMeetingTypeTrimsID(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	// Пробелы вокруг id обрезаются: публичная ссылка вида /<id> не должна содержать пробелы.
	body := `{"id":"  intro  ","title":"Знакомство","durationMinutes":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		MeetingType domain.MeetingType `json:"meetingType"`
	}
	decode(t, rec, &payload)
	if payload.MeetingType.ID != "intro" {
		t.Errorf("ожидался id без пробелов, получен: %q", payload.MeetingType.ID)
	}
}

func TestHandleCreateMeetingTypeValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{"пустой id", `{"id":"","title":"Знакомство","durationMinutes":30}`},
		{"id из пробелов", `{"id":"   ","title":"Знакомство","durationMinutes":30}`},
		{"нулевая длительность", `{"id":"intro","title":"Знакомство","durationMinutes":0}`},
		{"отрицательная длительность", `{"id":"intro","title":"Знакомство","durationMinutes":-30}`},
		{"без длительности", `{"id":"intro","title":"Знакомство"}`},
		{"дробная длительность", `{"id":"intro","title":"Знакомство","durationMinutes":30.5}`},
		{"битый JSON", `{`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, mux := newTestServer(t)

			req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(tt.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("ожидался 400, получен %d: %s", rec.Code, rec.Body.String())
			}
			var payload bookingError
			decode(t, rec, &payload)
			if payload.Error == "" {
				t.Error("ожидалось сообщение об ошибке в ответе")
			}
		})
	}
}

func TestHandleCreateMeetingTypeDuplicateID(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	body := `{"id":"intro","title":"Знакомство","durationMinutes":30}`
	var rec *httptest.ResponseRecorder
	for i, wantStatus := range []int{http.StatusCreated, http.StatusConflict} {
		req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(body))
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("создание #%d: ожидался %d, получен %d: %s", i+1, wantStatus, rec.Code, rec.Body.String())
		}
	}

	var payload bookingError
	decode(t, rec, &payload)
	if payload.Error != "тип встречи с таким id уже существует" {
		t.Errorf("неверное сообщение о конфликте: %q", payload.Error)
	}
}

func TestHandleListMeetingTypes(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	for _, body := range []string{
		`{"id":"intro","title":"Знакомство","description":"Первый звонок","durationMinutes":30}`,
		`{"id":"deep","title":"Глубокое интервью","description":"Техническое собеседование","durationMinutes":60}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/meeting-types", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d: %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		MeetingTypes []domain.MeetingType `json:"meetingTypes"`
	}
	decode(t, rec, &payload)
	if len(payload.MeetingTypes) != 2 {
		t.Fatalf("ожидалось 2 типа, получено %d", len(payload.MeetingTypes))
	}
	// Публичный список отсортирован по id.
	if payload.MeetingTypes[0].ID != "deep" || payload.MeetingTypes[1].ID != "intro" {
		t.Errorf("типы отсортированы неверно: %v", payload.MeetingTypes)
	}
	intro := payload.MeetingTypes[1]
	if intro.Title != "Знакомство" || intro.Description != "Первый звонок" || intro.DurationMinutes != 30 {
		t.Errorf("неверные поля типа: %+v", intro)
	}
}

func TestHandleListMeetingTypesEmpty(t *testing.T) {
	t.Parallel()
	_, mux := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/meeting-types", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}
	// Пустой список — это массив, а не null.
	if !strings.Contains(rec.Body.String(), `"meetingTypes":[]`) {
		t.Errorf("ожидался пустой массив, получен: %s", rec.Body.String())
	}
}

func TestHandleCreateMeetingTypeStorageError(t *testing.T) {
	t.Parallel()
	server, mux := newTestServer(t)
	if err := server.storage.Close(); err != nil {
		t.Fatalf("ошибка закрытия хранилища: %v", err)
	}

	body := `{"id":"intro","title":"Знакомство","durationMinutes":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/meeting-types", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assertInternalError(t, rec)
}

func TestHandleListMeetingTypesStorageError(t *testing.T) {
	t.Parallel()
	server, mux := newTestServer(t)
	if err := server.storage.Close(); err != nil {
		t.Fatalf("ошибка закрытия хранилища: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/meeting-types", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assertInternalError(t, rec)
}
