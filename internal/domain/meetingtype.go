package domain

import (
	"errors"
	"strings"
)

// Ошибки домена типов встреч.
var (
	ErrMeetingTypeIDEmpty  = errors.New("id типа встречи не может быть пустым")
	ErrInvalidDuration     = errors.New("длительность должна быть целым положительным числом минут")
	ErrMeetingTypeIDTaken  = errors.New("тип встречи с таким id уже существует")
	ErrMeetingTypeNotFound = errors.New("тип встречи не найден")
)

// MeetingType — тип встречи: публичное описание звонка, созданное Владельцем.
// Носитель длительности для слотов записи.
type MeetingType struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Description     string `json:"description"`
	DurationMinutes int    `json:"durationMinutes"`
}

// MeetingTypeRequest — данные типа встречи из запроса Владельца.
type MeetingTypeRequest struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Description     string `json:"description"`
	DurationMinutes int    `json:"durationMinutes"`
}

// Validate проверяет запрос создания типа встречи:
// id непустой, длительность — целое положительное число минут.
func (r MeetingTypeRequest) Validate() error {
	if strings.TrimSpace(r.ID) == "" {
		return ErrMeetingTypeIDEmpty
	}
	if r.DurationMinutes <= 0 {
		return ErrInvalidDuration
	}
	return nil
}

// Normalize обрезает пробелы в полях типа встречи.
func (r MeetingTypeRequest) Normalize() MeetingTypeRequest {
	r.ID = strings.TrimSpace(r.ID)
	r.Title = strings.TrimSpace(r.Title)
	r.Description = strings.TrimSpace(r.Description)
	return r
}
