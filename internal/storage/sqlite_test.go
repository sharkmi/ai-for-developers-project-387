package storage

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/sharkmi/ai-for-developers-project-387/internal/domain"
)

func openTestStorage(t *testing.T) *Storage {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("не удалось открыть тестовую базу: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// testLocation загружает часовой пояс Владельца для тестов.
func testLocation(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(domain.OwnerTimeZone)
	if err != nil {
		t.Fatalf("не удалось загрузить часовой пояс Владельца: %v", err)
	}
	return loc
}

// seedMeetingType создаёт тип встречи: бронь ссылается на тип, и схема
// должна допускать бронь только на существующий тип.
func seedMeetingType(t *testing.T, s *Storage, id string) {
	t.Helper()
	if _, err := s.CreateMeetingType(domain.MeetingTypeRequest{
		ID:              id,
		Title:           "Тип " + id,
		DurationMinutes: 30,
	}); err != nil {
		t.Fatalf("не удалось создать тип встречи %q: %v", id, err)
	}
}

func TestCreateAndList(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	msk := testLocation(t)
	seedMeetingType(t, s, "intro")

	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)
	// 09:00 MSK — 06:00Z; момент хранится в UTC (ADR 0001).
	booking, err := s.Create(domain.BookingRequest{
		MeetingTypeID: "intro",
		Name:          "Иван",
		Email:         "ivan@example.com",
		Comment:       "Позвоните за 10 минут",
	}, time.Date(2026, 3, 28, 9, 0, 0, 0, msk), 30, now)
	if err != nil {
		t.Fatalf("ошибка создания брони: %v", err)
	}
	if booking.ID == 0 {
		t.Error("ожидался ненулевой id брони")
	}
	if booking.Start != "2026-03-28T06:00:00Z" {
		t.Errorf("ожидался момент начала 06:00Z, получено %s", booking.Start)
	}
	if booking.CreatedAt != now.UTC().Format(time.RFC3339) {
		t.Errorf("неверное время создания: %s", booking.CreatedAt)
	}
	// Бронь содержит ссылку на тип встречи и комментарий.
	if booking.MeetingTypeID != "intro" {
		t.Errorf("ожидался тип встречи intro, получен %s", booking.MeetingTypeID)
	}
	if booking.Comment != "Позвоните за 10 минут" {
		t.Errorf("ожидался комментарий, получен %q", booking.Comment)
	}

	_, err = s.Create(domain.BookingRequest{
		MeetingTypeID: "intro",
		Name:          "Анна",
		Email:         "anna@example.com",
	}, time.Date(2026, 3, 28, 10, 0, 0, 0, msk), 30, now)
	if err != nil {
		t.Fatalf("ошибка создания второй брони: %v", err)
	}

	bookings, err := s.ListUpcoming()
	if err != nil {
		t.Fatalf("ошибка списка броней: %v", err)
	}
	if len(bookings) != 2 {
		t.Fatalf("ожидалось 2 брони, получено %d", len(bookings))
	}
	if bookings[0].Start != "2026-03-28T06:00:00Z" || bookings[1].Start != "2026-03-28T07:00:00Z" {
		t.Errorf("брони отсортированы неверно: %v", bookings)
	}
	if bookings[0].MeetingTypeID != "intro" || bookings[0].Comment != "Позвоните за 10 минут" {
		t.Errorf("список броней потерял тип или комментарий: %v", bookings[0])
	}
	if bookings[1].Comment != "" {
		t.Errorf("ожидался пустой комментарий, получен %q", bookings[1].Comment)
	}
}

func TestCreateDuplicateSlot(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	msk := testLocation(t)
	seedMeetingType(t, s, "intro")

	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 3, 28, 9, 0, 0, 0, msk) // 09:00 MSK
	if _, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, start, 30, now); err != nil {
		t.Fatalf("ошибка первой брони: %v", err)
	}

	// Тот же момент начала — конфликт: интервалы совпадают
	// (частный случай пересечения интервалов).
	_, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, start, 30, now.Add(time.Minute))
	if !errors.Is(err, domain.ErrSlotTaken) {
		t.Errorf("ожидался ErrSlotTaken, получено: %v", err)
	}
}

// TestCreateDuplicateMomentDifferentZone проверяет вывод исследования #3:
// один и тот же момент из разных зон коллидирует — моменты хранятся
// нормализованными в UTC, и пересечение интервалов их ловит.
func TestCreateDuplicateMomentDifferentZone(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	msk := testLocation(t)
	seedMeetingType(t, s, "intro")

	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)
	// 06:00Z и 09:00 MSK — один и тот же момент в разных зонах.
	if _, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, time.Date(2026, 3, 28, 6, 0, 0, 0, time.UTC), 30, now); err != nil {
		t.Fatalf("ошибка первой брони: %v", err)
	}
	_, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, time.Date(2026, 3, 28, 9, 0, 0, 0, msk), 30, now)
	if !errors.Is(err, domain.ErrSlotTaken) {
		t.Errorf("ожидался ErrSlotTaken для того же момента из другой зоны, получено: %v", err)
	}
}

// TestCreateUnknownMeetingType проверяет, что внешние ключи включены:
// бронь, ссылающаяся на несуществующий тип встречи, отклоняется схемой
// (иначе декларация REFERENCES в схеме была бы декоративной).
func TestCreateUnknownMeetingType(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	msk := testLocation(t)

	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)
	_, err := s.Create(domain.BookingRequest{
		MeetingTypeID: "nope",
		Name:          "Иван",
		Email:         "ivan@example.com",
	}, time.Date(2026, 3, 28, 9, 0, 0, 0, msk), 30, now)
	if err == nil {
		t.Error("ожидалась ошибка брони на несуществующий тип встречи")
	}
}

func TestTakenIntervals(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	msk := testLocation(t)
	seedMeetingType(t, s, "intro")

	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)
	for _, start := range []time.Time{
		time.Date(2026, 3, 28, 9, 0, 0, 0, msk),   // 09:00 MSK
		time.Date(2026, 3, 28, 11, 30, 0, 0, msk), // 11:30 MSK
	} {
		if _, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, start, 30, now); err != nil {
			t.Fatalf("ошибка создания брони на %s: %v", start, err)
		}
	}
	// Другой день не должен влиять на выборку.
	if _, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, time.Date(2026, 3, 29, 9, 0, 0, 0, msk), 30, now); err != nil {
		t.Fatalf("ошибка создания брони на другой день: %v", err)
	}

	intervals, err := s.TakenIntervals("2026-03-28", msk)
	if err != nil {
		t.Fatalf("ошибка выборки занятых интервалов: %v", err)
	}
	// Интервал брони — [старт, старт + длительность): тип длительностью 30 минут.
	want := []domain.BookingInterval{
		{Start: "2026-03-28T06:00:00Z", End: "2026-03-28T06:30:00Z"}, // 09:00–09:30 MSK
		{Start: "2026-03-28T08:30:00Z", End: "2026-03-28T09:00:00Z"}, // 11:30–12:00 MSK
	}
	if len(intervals) != len(want) {
		t.Fatalf("ожидалось %d интервалов, получено %v", len(want), intervals)
	}
	for i := range want {
		if intervals[i] != want[i] {
			t.Errorf("интервал #%d: ожидался %+v, получен %+v", i, want[i], intervals[i])
		}
	}

	// Другой день — только своя бронь.
	other, err := s.TakenIntervals("2026-03-29", msk)
	if err != nil {
		t.Fatalf("ошибка выборки интервалов другого дня: %v", err)
	}
	if len(other) != 1 || other[0] != (domain.BookingInterval{Start: "2026-03-29T06:00:00Z", End: "2026-03-29T06:30:00Z"}) {
		t.Errorf("неверный набор интервалов другого дня: %v", other)
	}
}

func TestOpenInvalidPath(t *testing.T) {
	t.Parallel()

	// Каталог отсутствует — создать файл базы не получится.
	path := filepath.Join(t.TempDir(), "no-such-dir", "bookings.db")
	if _, err := Open(path); err == nil {
		t.Error("ожидалась ошибка открытия базы в несуществующем каталоге")
	}
}

func TestGetMeetingType(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	seedMeetingType(t, s, "intro")

	mt, err := s.GetMeetingType("intro")
	if err != nil {
		t.Fatalf("ошибка получения типа встречи: %v", err)
	}
	if mt.ID != "intro" || mt.Title != "Тип intro" || mt.DurationMinutes != 30 {
		t.Errorf("неверные поля типа: %+v", mt)
	}

	_, err = s.GetMeetingType("nope")
	if !errors.Is(err, domain.ErrMeetingTypeNotFound) {
		t.Errorf("ожидался ErrMeetingTypeNotFound, получено: %v", err)
	}
}

func TestOperationsAfterClose(t *testing.T) {
	t.Parallel()
	s := openTestStorage(t)
	msk := testLocation(t)
	seedMeetingType(t, s, "intro")

	now := time.Date(2026, 3, 27, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 3, 28, 9, 0, 0, 0, msk)
	if _, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, start, 30, now); err != nil {
		t.Fatalf("ошибка создания брони: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("ошибка закрытия базы: %v", err)
	}

	// Все операции после закрытия базы должны возвращать ошибку.
	if _, err := s.TakenIntervals("2026-03-28", msk); err == nil {
		t.Error("ожидалась ошибка выборки интервалов после закрытия базы")
	}
	if _, err := s.GetMeetingType("intro"); err == nil {
		t.Error("ожидалась ошибка чтения типа после закрытия базы")
	}
	if _, err := s.Create(domain.BookingRequest{MeetingTypeID: "intro"}, start.Add(time.Hour), 30, now); err == nil {
		t.Error("ожидалась ошибка сохранения после закрытия базы")
	}
	if _, err := s.ListUpcoming(); err == nil {
		t.Error("ожидалась ошибка списка броней после закрытия базы")
	}
}
