package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func logLines(t *testing.T, b *syncBuffer) []map[string]any {
	t.Helper()

	var lines []map[string]any
	for _, raw := range strings.Split(b.String(), "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

func waitForLine(t *testing.T, b *syncBuffer, msg string) []map[string]any {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		lines := logLines(t, b)
		for _, line := range lines {
			if line["msg"] == msg {
				return lines
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no log line %q appeared; log was:\n%s", msg, b.String())
	return nil
}

func findLine(t *testing.T, lines []map[string]any, msg string) map[string]any {
	t.Helper()

	for _, line := range lines {
		if line["msg"] == msg {
			return line
		}
	}
	t.Fatalf("no log line %q in %v", msg, lines)
	return nil
}

func newRequestLogRouter(buf *syncBuffer, register func(r chi.Router)) *httptest.Server {
	s := &Server{logger: slog.New(slog.NewJSONHandler(buf, nil))}
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(s.logRequests)
	register(r)
	return httptest.NewServer(r)
}

func getWithRequestID(t *testing.T, url, id string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("could not build request: %v", err)
	}
	if id != "" {
		req.Header.Set("X-Request-Id", id)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp.Body.Close()
}

func TestStatusLevel(t *testing.T) {
	tests := []struct {
		status int
		want   slog.Level
	}{
		{200, slog.LevelInfo},
		{201, slog.LevelInfo},
		{302, slog.LevelInfo},
		{400, slog.LevelWarn},
		{401, slog.LevelWarn},
		{404, slog.LevelWarn},
		{499, slog.LevelWarn},
		{500, slog.LevelError},
		{503, slog.LevelError},
	}
	for _, tt := range tests {
		if got := statusLevel(tt.status); got != tt.want {
			t.Errorf("statusLevel(%d) = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestLoggerFromWithoutMiddlewareFallsBackToDefault(t *testing.T) {
	if loggerFrom(context.Background()) != slog.Default() {
		t.Fatal("expected the default logger when the context carries none")
	}
}

func TestLogRequestsWritesACompletionLine(t *testing.T) {
	buf := &syncBuffer{}
	srv := newRequestLogRouter(buf, func(r chi.Router) {
		r.Get("/teapot", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		})
	})
	defer srv.Close()

	getWithRequestID(t, srv.URL+"/teapot?secret=query-value", "req-teapot")

	line := findLine(t, waitForLine(t, buf, "Request completed"), "Request completed")
	if line["level"] != "WARN" {
		t.Errorf("level = %v, want WARN", line["level"])
	}
	if line["method"] != "GET" {
		t.Errorf("method = %v, want GET", line["method"])
	}
	if line["path"] != "/teapot" {
		t.Errorf("path = %v, want /teapot", line["path"])
	}
	if line["status"] != float64(http.StatusTeapot) {
		t.Errorf("status = %v, want 418", line["status"])
	}
	if line["request_id"] != "req-teapot" {
		t.Errorf("request_id = %v, want req-teapot", line["request_id"])
	}
	if _, ok := line["duration"]; !ok {
		t.Error("duration is missing")
	}
	if strings.Contains(buf.String(), "query-value") {
		t.Error("the query string leaked into the log")
	}
}

func TestLogRequestsDefaultsAnUnwrittenStatusToOK(t *testing.T) {
	buf := &syncBuffer{}
	srv := newRequestLogRouter(buf, func(r chi.Router) {
		r.Get("/quiet", func(w http.ResponseWriter, r *http.Request) {})
	})
	defer srv.Close()

	getWithRequestID(t, srv.URL+"/quiet", "")

	line := findLine(t, waitForLine(t, buf, "Request completed"), "Request completed")
	if line["status"] != float64(http.StatusOK) {
		t.Errorf("status = %v, want 200", line["status"])
	}
	if line["level"] != "INFO" {
		t.Errorf("level = %v, want INFO", line["level"])
	}
}

func TestLogRequestsPutsATaggedLoggerInTheContext(t *testing.T) {
	buf := &syncBuffer{}
	srv := newRequestLogRouter(buf, func(r chi.Router) {
		r.Get("/ctx", func(w http.ResponseWriter, r *http.Request) {
			loggerFrom(r.Context()).Info("handler line")
		})
	})
	defer srv.Close()

	getWithRequestID(t, srv.URL+"/ctx", "req-ctx")

	lines := waitForLine(t, buf, "Request completed")
	for _, msg := range []string{"handler line", "Request completed"} {
		if got := findLine(t, lines, msg)["request_id"]; got != "req-ctx" {
			t.Errorf("%q request_id = %v, want req-ctx", msg, got)
		}
	}
}
