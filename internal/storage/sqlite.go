package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/sharkmi/ai-for-developers-project-387/internal/domain"
)

// Storage — хранилище броней на SQLite.
type Storage struct {
	db *sql.DB
}

// Момент начала брони хранится в UTC (ADR 0001). Правило занятости:
// интервалы броней [старт, старт + длительность) не пересекаются между
// любыми типами встреч — проверка пересечения и вставка выполняются
// в транзакции (см. Create). Бронь связывается с Типом встречи
// и может содержать комментарий Гостя.
const schema = `
CREATE TABLE IF NOT EXISTS bookings (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	meeting_type_id TEXT NOT NULL REFERENCES meeting_types(id),
	user_name       TEXT NOT NULL,
	user_email      TEXT NOT NULL,
	comment         TEXT NOT NULL DEFAULT '',
	start_at        TEXT NOT NULL,
	created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS meeting_types (
	id               TEXT PRIMARY KEY,
	title            TEXT NOT NULL,
	description      TEXT NOT NULL,
	duration_minutes INTEGER NOT NULL
);
`

// Open открывает базу SQLite по пути path и создаёт таблицы броней и типов встреч.
// Путь ":memory:" использует базу в памяти.
func Open(path string) (*Storage, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть базу: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite не любит параллельные записи
	// SQLite по умолчанию не включает проверку внешних ключей: без этого
	// PRAGMA ссылка брони на тип встречи остаётся декларативной. С
	// MaxOpenConns(1) у пула одно соединение, поэтому PRAGMA действует
	// для всех последующих операций.
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("не удалось включить внешние ключи: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("не удалось создать схему: %w", err)
	}
	return &Storage{db: db}, nil
}

// Close закрывает соединение с базой.
func (s *Storage) Close() error {
	return s.db.Close()
}

// TakenIntervals возвращает полуоткрытые интервалы существующих броней для
// дня date в поясе Владельца loc: день Владельца — полуоткрытый интервал
// рабочих часов [09:00, 18:00), выведенный в UTC. Бронь целиком помещается
// в рабочие часы своего дня, поэтому окно дня выбирает ровно те брони,
// которые могут пересекаться со слотами этого дня. Длительность каждой
// брони берётся из её типа встречи (JOIN).
func (s *Storage) TakenIntervals(date string, loc *time.Location) ([]domain.BookingInterval, error) {
	winStart, winEnd, err := domain.WindowForDay(date, loc)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(
		`SELECT b.start_at, mt.duration_minutes
		 FROM bookings b
		 JOIN meeting_types mt ON mt.id = b.meeting_type_id
		 WHERE b.start_at >= ? AND b.start_at < ?
		 ORDER BY b.start_at`,
		winStart.Format(time.RFC3339), winEnd.Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("не удалось получить занятые интервалы: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var intervals []domain.BookingInterval
	for rows.Next() {
		var startAt string
		var durationMinutes int
		if err := rows.Scan(&startAt, &durationMinutes); err != nil {
			return nil, fmt.Errorf("не удалось прочитать бронь: %w", err)
		}
		start, err := time.Parse(time.RFC3339, startAt)
		if err != nil {
			return nil, fmt.Errorf("не удалось разобрать момент начала брони: %w", err)
		}
		end := start.Add(time.Duration(durationMinutes) * time.Minute)
		intervals = append(intervals, domain.BookingInterval{
			Start: start.UTC().Format(time.RFC3339),
			End:   end.UTC().Format(time.RFC3339),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка выборки интервалов: %w", err)
	}
	return intervals, nil
}

// Create сохраняет бронь: момент начала хранится в UTC (ADR 0001),
// бронь ссылается на тип встречи. Правило занятости: интервал брони
// [старт, старт + длительность) не пересекается с интервалами существующих
// броней между любыми типами встреч. Проверка пересечения и вставка
// выполняются в транзакции BEGIN IMMEDIATE: одно соединение
// (MaxOpenConns(1)) сериализует запись, поэтому одновременные запросы
// не могут создать пересекающиеся брони.
func (s *Storage) Create(req domain.BookingRequest, start time.Time, durationMinutes int, now time.Time) (domain.Booking, error) {
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return domain.Booking{}, fmt.Errorf("не удалось получить соединение с базой: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return domain.Booking{}, fmt.Errorf("не удалось начать транзакцию: %w", err)
	}

	booking, err := s.createInTransaction(ctx, conn, req, start, durationMinutes, now)
	if err != nil {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		return domain.Booking{}, err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		return domain.Booking{}, fmt.Errorf("не удалось завершить транзакцию: %w", err)
	}
	return booking, nil
}

// createInTransaction проверяет пересечение времени и вставляет бронь
// внутри уже открытой транзакции.
func (s *Storage) createInTransaction(ctx context.Context, conn *sql.Conn, req domain.BookingRequest, start time.Time, durationMinutes int, now time.Time) (domain.Booking, error) {
	if err := checkOverlap(ctx, conn, start, durationMinutes); err != nil {
		return domain.Booking{}, err
	}

	startAt := start.UTC().Format(time.RFC3339)
	createdAt := now.UTC().Format(time.RFC3339)
	res, err := conn.ExecContext(ctx,
		`INSERT INTO bookings (meeting_type_id, user_name, user_email, comment, start_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		req.MeetingTypeID, req.Name, req.Email, req.Comment, startAt, createdAt,
	)
	if err != nil {
		return domain.Booking{}, fmt.Errorf("не удалось сохранить бронь: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domain.Booking{}, fmt.Errorf("не удалось определить id брони: %w", err)
	}
	return domain.Booking{
		ID:            id,
		MeetingTypeID: req.MeetingTypeID,
		GuestName:     req.Name,
		GuestEmail:    req.Email,
		Comment:       req.Comment,
		Start:         startAt,
		CreatedAt:     createdAt,
	}, nil
}

// checkOverlap проверяет правило занятости: интервал новой брони
// [start, start + durationMinutes) не должен пересекаться с интервалами
// существующих броней — между любыми типами встреч. Длительности
// существующих броней берутся из типов через JOIN. Интервалы полуоткрытые:
// касание границ — не конфликт.
func checkOverlap(ctx context.Context, conn *sql.Conn, start time.Time, durationMinutes int) error {
	end := start.Add(time.Duration(durationMinutes) * time.Minute)
	var found int
	err := conn.QueryRowContext(ctx,
		`SELECT 1 FROM bookings b
		 JOIN meeting_types mt ON mt.id = b.meeting_type_id
		 WHERE datetime(b.start_at, '+' || mt.duration_minutes || ' minutes') > ?
		   AND datetime(b.start_at) < ?`,
		sqliteTime(start), sqliteTime(end),
	).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("не удалось проверить пересечение времени: %w", err)
	}
	return domain.ErrSlotTaken
}

// sqliteTime приводит момент к формату SQLite datetime() ("YYYY-MM-DD HH:MM:SS"):
// в запросе пересечения моменты хранятся в RFC3339 в UTC и сравниваются
// с границами интервала в этом формате.
func sqliteTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05")
}

// ListUpcoming возвращает все брони с типами встреч для списка Владельца:
// все типы в одном списке, отсортированном по моменту начала. Статус брони
// вычисляется вызывающей стороной при чтении (в хранилище он не хранится —
// ADR 0005).
func (s *Storage) ListUpcoming() ([]domain.OwnerBooking, error) {
	rows, err := s.db.Query(
		`SELECT b.id, b.meeting_type_id, b.user_name, b.user_email, b.comment, b.start_at, b.created_at,
		        mt.id, mt.title, mt.description, mt.duration_minutes
		 FROM bookings b
		 JOIN meeting_types mt ON mt.id = b.meeting_type_id
		 ORDER BY b.start_at`,
	)
	if err != nil {
		return nil, fmt.Errorf("не удалось получить список броней: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var bookings []domain.OwnerBooking
	for rows.Next() {
		var b domain.OwnerBooking
		if err := rows.Scan(
			&b.ID, &b.MeetingTypeID, &b.GuestName, &b.GuestEmail, &b.Comment, &b.Start, &b.CreatedAt,
			&b.MeetingType.ID, &b.MeetingType.Title, &b.MeetingType.Description, &b.MeetingType.DurationMinutes,
		); err != nil {
			return nil, fmt.Errorf("не удалось прочитать бронь: %w", err)
		}
		bookings = append(bookings, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка выборки броней: %w", err)
	}
	return bookings, nil
}

// isUniqueViolation проверяет ошибку SQLite на нарушение UNIQUE-индекса.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// CreateMeetingType сохраняет тип встречи. Занятый id отклоняется
// первичным ключом, поэтому гонка при одновременных запросах невозможна.
func (s *Storage) CreateMeetingType(req domain.MeetingTypeRequest) (domain.MeetingType, error) {
	_, err := s.db.Exec(
		`INSERT INTO meeting_types (id, title, description, duration_minutes)
		 VALUES (?, ?, ?, ?)`,
		req.ID, req.Title, req.Description, req.DurationMinutes,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.MeetingType{}, domain.ErrMeetingTypeIDTaken
		}
		return domain.MeetingType{}, fmt.Errorf("не удалось сохранить тип встречи: %w", err)
	}
	return domain.MeetingType(req), nil
}

// GetMeetingType возвращает тип встречи по id.
func (s *Storage) GetMeetingType(id string) (domain.MeetingType, error) {
	var mt domain.MeetingType
	err := s.db.QueryRow(
		`SELECT id, title, description, duration_minutes FROM meeting_types WHERE id = ?`, id,
	).Scan(&mt.ID, &mt.Title, &mt.Description, &mt.DurationMinutes)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.MeetingType{}, domain.ErrMeetingTypeNotFound
		}
		return domain.MeetingType{}, fmt.Errorf("не удалось получить тип встречи: %w", err)
	}
	return mt, nil
}

// ListMeetingTypes возвращает все типы встреч, отсортированные по id.
func (s *Storage) ListMeetingTypes() ([]domain.MeetingType, error) {
	rows, err := s.db.Query(
		`SELECT id, title, description, duration_minutes
		 FROM meeting_types
		 ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("не удалось получить список типов встреч: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var types []domain.MeetingType
	for rows.Next() {
		var mt domain.MeetingType
		if err := rows.Scan(&mt.ID, &mt.Title, &mt.Description, &mt.DurationMinutes); err != nil {
			return nil, fmt.Errorf("не удалось прочитать тип встречи: %w", err)
		}
		types = append(types, mt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка выборки типов встреч: %w", err)
	}
	return types, nil
}
