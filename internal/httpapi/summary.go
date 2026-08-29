package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/deylon999/cryptofolio/internal/prices"
)

func (a *api) summary(w http.ResponseWriter, r *http.Request) {
	vs := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("vs")))
	if vs == "" {
		vs = "usd"
	}
	if !prices.SupportedCurrency(vs) {
		a.fail(w, r, fmt.Errorf("%w: %s", prices.ErrUnsupportedCurrency, vs))
		return
	}
	s, err := a.folio.Summary(r.Context(), callerID(r), vs)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSummary(s))
}
