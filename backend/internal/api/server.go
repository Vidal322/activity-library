package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/config"
	"github.com/Vidal322/activity-library/internal/mail"
	"github.com/Vidal322/activity-library/internal/ratelimit"
)

const (
	readTimeout      = 10 * time.Second
	handlerTimeout   = 30 * time.Second
	writeTimeout     = handlerTimeout + 5*time.Second
	idleTimeout      = time.Minute
	shutdownTimeout  = 15 * time.Second
	readinessTimeout = 2 * time.Second

	limiterSweepInterval = time.Minute
)

// Server carries the dependencies every handler shares. Handler methods hang
// off it, so adding a dependency widens this struct rather than every route.
type Server struct {
	config config.Config
	pool   *pgxpool.Pool
	mailer mail.Mailer
	logger *slog.Logger

	loginIPLimiter    *ratelimit.Limiter
	loginEmailLimiter *ratelimit.Limiter
	signupLimiter     *ratelimit.Limiter
	invitationLimiter *ratelimit.Limiter
	uploadLimiter     *ratelimit.Limiter
}

func NewServer(cfg config.Config, pool *pgxpool.Pool, mailer mail.Mailer) *Server {
	return newServer(cfg, pool, mailer, time.Now)
}

func newServer(cfg config.Config, pool *pgxpool.Pool, mailer mail.Mailer, now func() time.Time) *Server {
	rl := cfg.LoginRate

	return &Server{
		config: cfg,
		pool:   pool,
		mailer: mailer,
		logger: slog.Default(),

		loginIPLimiter:    ratelimit.New(rl.PerIP, rl.PerIPWindow, now),
		loginEmailLimiter: ratelimit.New(rl.PerEmail, rl.PerEmailWindow, now),
		signupLimiter:     ratelimit.New(rl.PerIP, rl.PerIPWindow, now),
		invitationLimiter: ratelimit.New(rl.PerIP, rl.PerIPWindow, now),
		uploadLimiter:     ratelimit.New(rl.PerIP, rl.PerIPWindow, now),
	}
}

func (s *Server) serve(h http.Handler) error {
	srv := &http.Server{
		Addr:         s.config.Addr,
		Handler:      h,
		WriteTimeout: writeTimeout,
		ReadTimeout:  readTimeout,
		IdleTimeout:  idleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for _, l := range []*ratelimit.Limiter{s.loginIPLimiter, s.loginEmailLimiter, s.signupLimiter, s.invitationLimiter, s.uploadLimiter} {
		go l.RunSweeper(ctx, limiterSweepInterval)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	slog.Info("Server has started at addr", "address", s.config.Addr)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		stop() // restore default signal handling so a second Ctrl+C aborts immediately
		slog.Info("Server is shutting down", "timeout", shutdownTimeout)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}

		slog.Info("Server stopped gracefully")
		return nil
	}
}
