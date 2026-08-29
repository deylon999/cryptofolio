package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/deylon999/cryptofolio/internal/auth"
	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/deylon999/cryptofolio/internal/prices"
	"github.com/go-chi/chi/v5/middleware"
)

type errorBody struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	if v != nil {
		if err := json.NewEncoder(&buf).Encode(v); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %s", portfolio.ErrInvalidInput, err)
	}
	return nil
}

func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusInternalServerError, "internal error"
	switch {
	case errors.Is(err, portfolio.ErrNotFound):
		status, msg = http.StatusNotFound, "transaction not found"
	case errors.Is(err, portfolio.ErrInvalidInput),
		errors.Is(err, portfolio.ErrCurrencyMismatch),
		errors.Is(err, prices.ErrUnsupportedCurrency),
		errors.Is(err, auth.ErrInvalidInput):
		status, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, auth.ErrBadCredentials):
		status, msg = http.StatusUnauthorized, "invalid email or password"
	case errors.Is(err, auth.ErrEmailTaken):
		status, msg = http.StatusConflict, "email already registered"
	// Запрос сам по себе корректный, он не сходится с историей по монете,
	// поэтому 409, а не 400.
	case errors.Is(err, portfolio.ErrOversold):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, prices.ErrUpstream):
		status, msg = http.StatusServiceUnavailable, "price provider unavailable"
	}
	if status == http.StatusInternalServerError {
		a.log.Error("request failed",
			"err", err,
			"method", r.Method,
			"path", r.URL.Path,
			"request_id", middleware.GetReqID(r.Context()))
	}
	writeJSON(w, status, errorBody{Error: msg})
}
