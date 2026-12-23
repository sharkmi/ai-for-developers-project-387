package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogRequests(t *testing.T) {
	t.Parallel()

	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ок"))
	})

	req := httptest.NewRequest(http.MethodGet, "/api/slots?date=2026-03-28", nil)
	rec := httptest.NewRecorder()
	logRequests(logger, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != "ок" {
		t.Errorf("ответ обработчика пробрасывается неверно: %d %q", rec.Code, rec.Body.String())
	}

	line := logs.String()
	for _, want := range []string{"msg=запрос", "method=GET", "path=/api/slots", "duration_ms="} {
		if !strings.Contains(line, want) {
			t.Errorf("в логе нет %q: %s", want, line)
		}
	}
}
