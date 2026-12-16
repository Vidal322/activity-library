package api

import (
	"net/http"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/Vidal322/activity-library/internal/ratelimit"
)

func clientKey(r *http.Request) string {
	if ip := middleware.GetClientIP(r.Context()); ip != "" {
		return ip
	}

	return r.RemoteAddr
}

func (s *Server) limitByIP(l *ratelimit.Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := clientKey(r)
			if ok, wait := l.Allow(key); !ok {
				s.writeRateLimited(w, r, wait, "limit", "ip", "ip", key, "path", r.URL.Path)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
