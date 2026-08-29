package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/deylon999/cryptofolio/internal/auth"
	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type api struct {
	users *auth.Service
	folio *portfolio.Service
	log   *slog.Logger
	ping  func(context.Context) error
}

func NewRouter(log *slog.Logger, users *auth.Service, folio *portfolio.Service, tokens auth.Issuer, ping func(context.Context) error) http.Handler {
	a := &api{users: users, folio: folio, log: log, ping: ping}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	// accessLog снаружи Recoverer, иначе паника не попадёт в лог теми самыми 500
	r.Use(accessLog(log))
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestSize(64 << 10))
	r.Use(middleware.Timeout(20 * time.Second))

	r.Get("/healthz", a.health)

	r.Route("/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(rateLimit(10, time.Minute))
			r.Post("/auth/register", a.register)
			r.Post("/auth/login", a.login)
		})

		r.Group(func(r chi.Router) {
			r.Use(authenticate(tokens))
			r.Route("/transactions", func(r chi.Router) {
				r.Get("/", a.listTransactions)
				r.Post("/", a.createTransaction)
				r.Get("/{id}", a.getTransaction)
				r.Patch("/{id}", a.patchTransaction)
				r.Delete("/{id}", a.deleteTransaction)
			})
			r.Get("/portfolio/summary", a.summary)
		})
	})

	return r
}

func (a *api) health(w http.ResponseWriter, r *http.Request) {
	// Свой таймаут: если база висит, проверка живости не должна повиснуть с ней.
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := a.ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
