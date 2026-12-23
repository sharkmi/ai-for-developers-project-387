package domain

import (
	"errors"
	"testing"
	"time"
)

func TestBookingRequestValidate(t *testing.T) {
	t.Parallel()

	valid := BookingRequest{
		Date:          "2026-03-28",
		Start:         "2026-03-28T06:00:00Z",
		MeetingTypeID: "intro",
		Name:          "Иван",
		Email:         "ivan@example.com",
	}
	if err := valid.Validate(); err != nil {
		t.Errorf("валидный запрос отклонён: %v", err)
	}

	// Комментарий необязателен.
	withComment := valid
	withComment.Comment = "Позвоните за 10 минут"
	if err := withComment.Validate(); err != nil {
		t.Errorf("запрос с комментарием отклонён: %v", err)
	}

	tests := []struct {
		name string
		req  BookingRequest
	}{
		{"битая дата", BookingRequest{Date: "28.03.2026", Start: "2026-03-28T06:00:00Z", MeetingTypeID: "intro", Name: "Иван", Email: "ivan@example.com"}},
		{"плохой email", BookingRequest{Date: "2026-03-28", Start: "2026-03-28T06:00:00Z", MeetingTypeID: "intro", Name: "Иван", Email: "not-an-email"}},
		{"имя отсутствует", BookingRequest{Date: "2026-03-28", Start: "2026-03-28T06:00:00Z", MeetingTypeID: "intro", Email: "ivan@example.com"}},
		{"имя из пробелов", BookingRequest{Date: "2026-03-28", Start: "2026-03-28T06:00:00Z", MeetingTypeID: "intro", Name: "   ", Email: "ivan@example.com"}},
		{"email отсутствует", BookingRequest{Date: "2026-03-28", Start: "2026-03-28T06:00:00Z", MeetingTypeID: "intro", Name: "Иван"}},
		{"тип встречи не указан", BookingRequest{Date: "2026-03-28", Start: "2026-03-28T06:00:00Z", Name: "Иван", Email: "ivan@example.com"}},
	}
	for _, tt := range tests {
		if err := tt.req.Validate(); err == nil {
			t.Errorf("%s: ожидалась ошибка", tt.name)
		}
	}
}

// TestBookingStart проверяет, что момент начала брони входит в сетку слотов
// дня Владельца: рабочие часы 09:00–18:00, шаг стартов 30 минут, слот
// длительности типа целиком в окне.
func TestBookingStart(t *testing.T) {
	t.Parallel()
	msk := testLocation(t, OwnerTimeZone)

	// 09:00 MSK — первый слот дня.
	start, err := BookingStart("2026-03-28", "2026-03-28T06:00:00Z", 30, msk)
	if err != nil {
		t.Fatalf("валидный момент отклонён: %v", err)
	}
	if got := start.UTC().Format(time.RFC3339); got != "2026-03-28T06:00:00Z" {
		t.Errorf("ожидался момент 06:00Z, получено %s", got)
	}

	// Тот же момент в другом смещении зоны — то же значение.
	other, err := BookingStart("2026-03-28", "2026-03-28T09:00:00+03:00", 30, msk)
	if err != nil {
		t.Fatalf("момент со смещением отклонён: %v", err)
	}
	if !other.Equal(start) {
		t.Errorf("смещение не учтено: %s и %s — разные моменты", other, start)
	}

	// 17:30 MSK — последний слот дня: заканчивается ровно в 18:00.
	if _, err := BookingStart("2026-03-28", "2026-03-28T14:30:00Z", 30, msk); err != nil {
		t.Errorf("последний слот отклонён: %v", err)
	}

	tests := []struct {
		name     string
		date     string
		start    string
		duration int
		want     error
	}{
		{"до начала рабочего дня", "2026-03-28", "2026-03-28T05:30:00Z", 30, ErrUnknownSlot}, // 08:30 MSK
		{"конец рабочего дня", "2026-03-28", "2026-03-28T15:00:00Z", 30, ErrUnknownSlot},     // 18:00 MSK
		{"не по сетке 30 минут", "2026-03-28", "2026-03-28T06:15:00Z", 30, ErrUnknownSlot},   // 09:15 MSK
		{"момент другого дня Владельца", "2026-03-28", "2026-03-27T06:00:00Z", 30, ErrUnknownSlot},
		{"битый момент", "2026-03-28", "nine", 30, ErrInvalidBooking},
		{"момент без зоны", "2026-03-28", "2026-03-28T06:00:00", 30, ErrInvalidBooking},
		// Слот длительности типа должен целиком помещаться в рабочие часы.
		{"тип 60 минут: 17:30 MSK не помещается", "2026-03-28", "2026-03-28T14:30:00Z", 60, ErrUnknownSlot},
		{"тип 60 минут: 17:00 MSK заканчивается в 18:00", "2026-03-28", "2026-03-28T14:00:00Z", 60, nil},
		{"тип 45 минут: 17:30 MSK не помещается", "2026-03-28", "2026-03-28T14:30:00Z", 45, ErrUnknownSlot},
	}
	for _, tt := range tests {
		_, err := BookingStart(tt.date, tt.start, tt.duration, msk)
		if tt.want == nil {
			if err != nil {
				t.Errorf("%s: валидный момент отклонён: %v", tt.name, err)
			}
			continue
		}
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: ожидалась ошибка %v, получено %v", tt.name, tt.want, err)
		}
	}

	// Некорректная длительность отклоняется.
	if _, err := BookingStart("2026-03-28", "2026-03-28T06:00:00Z", 0, msk); err == nil {
		t.Error("ожидалась ошибка для нулевой длительности")
	}
}

// TestNormalize проверяет, что Normalize обрезает пробелы в полях запроса
// на бронирование. Демо-пользователь отменён: имя и email обязательны,
// подстановки нет.
func TestNormalize(t *testing.T) {
	t.Parallel()

	r := BookingRequest{
		Date:          "2026-03-28",
		Start:         "2026-03-28T06:00:00Z",
		MeetingTypeID: "  intro  ",
		Name:          "  Иван ",
		Email:         " ivan@example.com ",
		Comment:       "  Позвоните за 10 минут  ",
	}
	r = r.Normalize()
	if r.MeetingTypeID != "intro" {
		t.Errorf("пробелы вокруг id типа не обрезаны: %q", r.MeetingTypeID)
	}
	if r.Name != "Иван" || r.Email != "ivan@example.com" {
		t.Errorf("пробелы не обрезаны: %q %q", r.Name, r.Email)
	}
	if r.Comment != "Позвоните за 10 минут" {
		t.Errorf("пробелы вокруг комментария не обрезаны: %q", r.Comment)
	}

	// Пустые поля остаются пустыми: подстановки демо-пользователя нет.
	r = BookingRequest{}.Normalize()
	if r.Name != "" || r.Email != "" || r.MeetingTypeID != "" {
		t.Errorf("пустые поля не должны дополняться: %+v", r)
	}
}

// TestValidateDateInWindow проверяет окно записи (решение D1): 14 календарных
// дней, начиная с сегодняшнего в поясе Владельца, границы включительно.
func TestValidateDateInWindow(t *testing.T) {
	t.Parallel()
	msk := testLocation(t, OwnerTimeZone)

	// Опорное «сейчас» тестов: 2026-03-27T12:00:00Z — сегодня в Москве 2026-03-27,
	// окно — [2026-03-27, 2026-04-09].
	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		date string
		want error
	}{
		{"сегодняшний день", "2026-03-27", nil},
		{"последний день окна (сегодня + 13)", "2026-04-09", nil},
		{"день после окна (сегодня + 14)", "2026-04-10", ErrDateOutsideWindow},
		{"день до окна", "2026-03-26", ErrDateOutsideWindow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateDateInWindow(tt.date, now, msk)
			if tt.want == nil {
				if err != nil {
					t.Errorf("дата %q внутри окна, но получена ошибка: %v", tt.date, err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Errorf("дата %q: ожидалась ошибка %v, получено %v", tt.date, tt.want, err)
			}
		})
	}

	// Некорректная дата отклоняется проверкой формата.
	if err := ValidateDateInWindow("28.03.2026", now, msk); err == nil {
		t.Error("ожидалась ошибка для некорректной даты")
	}
}

// TestValidateDateInWindowOwnerTimeZone проверяет, что «сегодня» окна записи
// считается в поясе Владельца: 2026-03-27T23:00:00Z — это уже 2026-03-28 по Москве.
func TestValidateDateInWindowOwnerTimeZone(t *testing.T) {
	t.Parallel()
	msk := testLocation(t, OwnerTimeZone)

	now := time.Date(2026, 3, 27, 23, 0, 0, 0, time.UTC)
	if err := ValidateDateInWindow("2026-03-28", now, msk); err != nil {
		t.Errorf("сегодняшний день Владельца отклонён: %v", err)
	}
	if err := ValidateDateInWindow("2026-03-27", now, msk); !errors.Is(err, ErrDateOutsideWindow) {
		t.Errorf("вчерашний день Владельца не отклонён: %v", err)
	}
}

// TestIsPast проверяет сравнение моментов в UTC: слот прошёл, если его
// начало строго раньше «сейчас».
func TestIsPast(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)

	if !IsPast(time.Date(2026, 3, 28, 9, 0, 0, 0, time.UTC), now) {
		t.Error("прошедший момент не определён как прошедший")
	}
	if IsPast(now, now) {
		t.Error("момент, равный «сейчас», определён как прошедший")
	}
	if IsPast(time.Date(2026, 3, 28, 15, 0, 0, 0, time.UTC), now) {
		t.Error("будущий момент определён как прошедший")
	}
	if !IsPast(time.Date(2026, 3, 27, 17, 30, 0, 0, time.UTC), now) {
		t.Error("вчерашний момент не определён как прошедший")
	}
}
