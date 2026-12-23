package domain

import (
	"errors"
	"testing"
)

func TestMeetingTypeRequestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		req     MeetingTypeRequest
		wantErr error
	}{
		{
			name: "валидный тип",
			req: MeetingTypeRequest{
				ID:              "intro",
				Title:           "Знакомство",
				Description:     "Первый звонок",
				DurationMinutes: 30,
			},
			wantErr: nil,
		},
		{
			name:    "пустой id",
			req:     MeetingTypeRequest{ID: "", Title: "Знакомство", DurationMinutes: 30},
			wantErr: ErrMeetingTypeIDEmpty,
		},
		{
			name:    "id из одних пробелов",
			req:     MeetingTypeRequest{ID: "   ", Title: "Знакомство", DurationMinutes: 30},
			wantErr: ErrMeetingTypeIDEmpty,
		},
		{
			name:    "нулевая длительность",
			req:     MeetingTypeRequest{ID: "intro", Title: "Знакомство", DurationMinutes: 0},
			wantErr: ErrInvalidDuration,
		},
		{
			name:    "отрицательная длительность",
			req:     MeetingTypeRequest{ID: "intro", Title: "Знакомство", DurationMinutes: -30},
			wantErr: ErrInvalidDuration,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.req.Validate()
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("валидный запрос отклонён: %v", err)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ожидалась ошибка %v, получено: %v", tt.wantErr, err)
			}
		})
	}
}

func TestMeetingTypeRequestNormalize(t *testing.T) {
	t.Parallel()

	r := MeetingTypeRequest{
		ID:              "  intro  ",
		Title:           "  Знакомство  ",
		Description:     "  Первый звонок  ",
		DurationMinutes: 30,
	}
	r = r.Normalize()
	if r.ID != "intro" || r.Title != "Знакомство" || r.Description != "Первый звонок" {
		t.Errorf("пробелы не обрезаны: %q %q %q", r.ID, r.Title, r.Description)
	}
}
