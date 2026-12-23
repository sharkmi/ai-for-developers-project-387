package domain

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// Ошибки домена бронирования.
var (
	ErrSlotTaken         = errors.New("выбранное время пересекается с существующей бронью")
	ErrPastSlot          = errors.New("нельзя забронировать прошедший слот")
	ErrUnknownSlot       = errors.New("время не входит в сетку слотов")
	ErrInvalidBooking    = errors.New("неверные данные брони")
	ErrDateOutsideWindow = errors.New("дата вне окна записи")
)

// BookingWindowDays — окно записи: 14 календарных дней, начиная с сегодняшнего
// (решение D1). Границы включительно: [сегодня, сегодня + BookingWindowDays - 1].
const BookingWindowDays = 14

// Booking — запись Гостя на звонок: ссылка на Тип встречи, момент начала
// (RFC3339 в UTC), данные Гостя, необязательный комментарий и момент создания.
type Booking struct {
	ID            int64  `json:"id"`
	MeetingTypeID string `json:"meetingTypeId"`
	GuestName     string `json:"guestName"`
	GuestEmail    string `json:"guestEmail"`
	Comment       string `json:"comment"`
	Start         string `json:"start"`
	CreatedAt     string `json:"createdAt"`
}

// OwnerBooking — бронь с Типом встречи и статусом для списка Владельца:
// тип и статус добавляются при чтении; статус не хранится и не переходит
// вручную (ADR 0005: отмены нет, истории нет).
type OwnerBooking struct {
	Booking
	MeetingType MeetingType   `json:"meetingType"`
	Status      BookingStatus `json:"status"`
}

// BookingRequest — данные брони из запроса: день Владельца, момент начала
// слота в RFC3339, тип встречи, обязательные имя и email Гостя и
// необязательный комментарий.
type BookingRequest struct {
	Date          string `json:"date"`
	Start         string `json:"start"`
	MeetingTypeID string `json:"meetingTypeId"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Comment       string `json:"comment"`
}

// Validate проверяет запрос на бронирование: дату, тип встречи и обязательные
// имя и email Гостя (механизм демо-пользователя отменён).
func (r BookingRequest) Validate() error {
	if err := ValidateDate(r.Date); err != nil {
		return err
	}
	if strings.TrimSpace(r.MeetingTypeID) == "" {
		return fmt.Errorf("%w: тип встречи не указан", ErrInvalidBooking)
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("%w: имя обязательно", ErrInvalidBooking)
	}
	if strings.TrimSpace(r.Email) == "" {
		return fmt.Errorf("%w: email обязателен", ErrInvalidBooking)
	}
	if addr, err := mail.ParseAddress(r.Email); err != nil || addr.Address != r.Email {
		return fmt.Errorf("%w: некорректный email %q", ErrInvalidBooking, r.Email)
	}
	return nil
}

// ValidateDateInWindow проверяет, что день Владельца входит в окно записи:
// [сегодня, сегодня + BookingWindowDays - 1] в поясе Владельца loc.
// «Сегодня» вычисляется из момента now в поясе Владельца; календарная
// арифметика — только через AddDate, не через Add(24h) (исследование #3).
// Интервал полуоткрытый: [начало сегодняшнего дня, начало дня за окном).
func ValidateDateInWindow(date string, now time.Time, loc *time.Location) error {
	if err := ValidateDate(date); err != nil {
		return err
	}
	day, err := time.Parse(DateFormat, date)
	if err != nil {
		return err
	}
	y, m, d := day.Date()
	target := time.Date(y, m, d, 0, 0, 0, 0, loc)

	today := now.In(loc)
	ty, tm, td := today.Date()
	windowStart := time.Date(ty, tm, td, 0, 0, 0, 0, loc)
	windowEnd := windowStart.AddDate(0, 0, BookingWindowDays)
	if target.Before(windowStart) || !target.Before(windowEnd) {
		lastDay := windowStart.AddDate(0, 0, BookingWindowDays-1)
		return fmt.Errorf("%w: доступны дни с %s по %s", ErrDateOutsideWindow,
			windowStart.Format(DateFormat), lastDay.Format(DateFormat))
	}
	return nil
}

// BookingStart разбирает момент начала брони (RFC3339) и проверяет, что он
// входит в сетку слотов дня Владельца: рабочие часы 09:00–18:00 в поясе
// Владельца, шаг стартов 30 минут, слот длительностью durationMinutes
// (длительность Типа встречи) целиком помещается в рабочие часы.
// Момент возвращается в UTC; один и тот же момент в разных зонах даёт
// одно значение (исследование #3).
func BookingStart(date, start string, durationMinutes int, loc *time.Location) (time.Time, error) {
	moment, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: момент начала %q должен быть в формате RFC3339", ErrInvalidBooking, start)
	}
	if durationMinutes <= 0 {
		return time.Time{}, ErrInvalidDuration
	}
	winStart, winEnd, err := WindowForDay(date, loc)
	if err != nil {
		return time.Time{}, err
	}
	slotDuration := time.Duration(durationMinutes) * time.Minute
	step := time.Duration(SlotStepMinutes) * time.Minute
	// Момент — внутри полуоткрытого интервала рабочих часов, кратен шагу
	// стартов от начала окна, и слот целиком помещается в рабочие часы.
	if moment.Before(winStart) || !moment.Before(winEnd) ||
		moment.Sub(winStart)%step != 0 ||
		moment.Add(slotDuration).After(winEnd) {
		return time.Time{}, fmt.Errorf("%w: %s", ErrUnknownSlot, start)
	}
	return moment.UTC(), nil
}

// Normalize обрезает пробелы в полях запроса на бронирование.
func (r BookingRequest) Normalize() BookingRequest {
	r.MeetingTypeID = strings.TrimSpace(r.MeetingTypeID)
	r.Name = strings.TrimSpace(r.Name)
	r.Email = strings.TrimSpace(r.Email)
	r.Comment = strings.TrimSpace(r.Comment)
	return r
}

// IsPast проверяет, что момент начала брони уже прошёл: сравнение инстантов,
// момент, равный «сейчас», не прошедший.
func IsPast(start, now time.Time) bool {
	return start.Before(now)
}

// BookingStatus — статус брони (глоссарий «Статус брони»): вычисляется при
// чтении, не хранится и не переходит вручную (ADR 0005: отмены нет, истории нет).
type BookingStatus string

const (
	// BookingStatusUpcoming — будущая бронь.
	BookingStatusUpcoming BookingStatus = "upcoming"
	// BookingStatusCompleted — прошедшая бронь: присваивается автоматически.
	BookingStatusCompleted BookingStatus = "completed"
)

// BookingStatusFor вычисляет статус брони по моменту начала и «сейчас»:
// прошедшая бронь — «завершена», иначе — «предстоящая». Момент, равный
// «сейчас», не считается прошедшим (IsPast).
func BookingStatusFor(start, now time.Time) BookingStatus {
	if IsPast(start, now) {
		return BookingStatusCompleted
	}
	return BookingStatusUpcoming
}
