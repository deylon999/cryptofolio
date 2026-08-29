package httpapi

import (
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
}

func NewRouter(log *slog.Logger, users *auth.Service, folio *portfolio.Service, tokens auth.Issuer) http.Handler {
	a := &api{users: users, folio: folio, log: log}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	// accessLog снаружи Recoverer, иначе паника не попадёт в лог теми самыми 500
	r.Use(accessLog(log))
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestSize(64 << 10))
	r.Use(middleware.Timeout(20 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(rateLimit(10, time.Minute))
			r.Post("/auth/register", a.register)
			r.Post("/auth/login", a.login)
		})

		r.Group(func(r chi.Router) {
			r.Use(authenticate(tokens))
			r.Route("/holdings", func(r chi.Router) {
				r.Get("/", a.listHoldings)
				r.Post("/", a.createHolding)
				r.Get("/{id}", a.getHolding)
				r.Patch("/{id}", a.patchHolding)
				r.Delete("/{id}", a.deleteHolding)
			})
			r.Get("/portfolio/summary", a.summary)
		})
	})

	return r
}
