package httpapi

import (
	"fmt"
	"net/http"

	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (a *api) createHolding(w http.ResponseWriter, r *http.Request) {
	var in holdingRequest
	if err := decodeJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	h, err := a.folio.Add(r.Context(), callerID(r), portfolio.NewHolding{
		CoinID:      in.CoinID,
		Symbol:      in.Symbol,
		Quantity:    in.Quantity,
		BuyPrice:    in.BuyPrice,
		BuyCurrency: in.BuyCurrency,
		BoughtAt:    in.BoughtAt,
		Note:        in.Note,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/holdings/"+h.ID.String())
	writeJSON(w, http.StatusCreated, toHolding(h))
}

func (a *api) listHoldings(w http.ResponseWriter, r *http.Request) {
	held, err := a.folio.Holdings(r.Context(), callerID(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]holdingResponse, 0, len(held))
	for _, h := range held {
		out = append(out, toHolding(h))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) getHolding(w http.ResponseWriter, r *http.Request) {
	id, err := holdingID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h, err := a.folio.Holding(r.Context(), callerID(r), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toHolding(h))
}

func (a *api) patchHolding(w http.ResponseWriter, r *http.Request) {
	id, err := holdingID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var in holdingPatchRequest
	if err := decodeJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	h, err := a.folio.Update(r.Context(), callerID(r), id, portfolio.HoldingPatch{
		Quantity: in.Quantity,
		BuyPrice: in.BuyPrice,
		BoughtAt: in.BoughtAt,
		Note:     in.Note,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toHolding(h))
}

func (a *api) deleteHolding(w http.ResponseWriter, r *http.Request) {
	id, err := holdingID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.folio.Delete(r.Context(), callerID(r), id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func holdingID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: id must be a uuid", portfolio.ErrInvalidInput)
	}
	return id, nil
}
