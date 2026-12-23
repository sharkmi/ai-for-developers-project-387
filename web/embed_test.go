package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDistContainsIndex(t *testing.T) {
	t.Parallel()

	data, err := fs.ReadFile(Dist(), "index.html")
	if err != nil {
		t.Fatalf("не удалось прочитать index.html из встроенного дистрибутива: %v", err)
	}
	if len(data) == 0 {
		t.Error("index.html пуст")
	}
}

func TestStaticHandlerServesIndex(t *testing.T) {
	t.Parallel()
	handler := NewStaticHandler(Dist())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("ожидался text/html, получен %q", ct)
	}
	index, err := fs.ReadFile(Dist(), "index.html")
	if err != nil {
		t.Fatalf("не удалось прочитать index.html: %v", err)
	}
	if rec.Body.String() != string(index) {
		t.Error("тело ответа отличается от index.html")
	}
}

func TestStaticHandlerSpaFallback(t *testing.T) {
	t.Parallel()
	handler := NewStaticHandler(Dist())

	// Неизвестный клиентский путь должен получать index.html.
	req := httptest.NewRequest(http.MethodGet, "/some/client/route", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("ожидался text/html, получен %q", ct)
	}
	index, err := fs.ReadFile(Dist(), "index.html")
	if err != nil {
		t.Fatalf("не удалось прочитать index.html: %v", err)
	}
	if rec.Body.String() != string(index) {
		t.Error("SPA-фолбэк должен отдавать index.html")
	}
}

func TestStaticHandlerServesFile(t *testing.T) {
	t.Parallel()
	handler := NewStaticHandler(Dist())

	req := httptest.NewRequest(http.MethodGet, "/favicon.svg", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "image/svg+xml") {
		t.Errorf("ожидался image/svg+xml, получен %q", ct)
	}
	want, err := fs.ReadFile(Dist(), "favicon.svg")
	if err != nil {
		t.Fatalf("не удалось прочитать favicon.svg: %v", err)
	}
	if rec.Body.String() != string(want) {
		t.Error("тело ответа отличается от содержимого файла")
	}
}

func TestStaticHandlerPanicsWithoutIndex(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(1)")},
	}

	defer func() {
		r := recover()
		if r == nil {
			t.Error("ожидалась паника без index.html")
			return
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "фронтенд не собран") {
			t.Errorf("неожиданная паника: %v", r)
		}
	}()
	NewStaticHandler(fsys)
}
