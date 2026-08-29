package httpapi

import (
	"fmt"
	"net/http"

	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (a *api) createTransaction(w http.ResponseWriter, r *http.Request) {
	var in transactionRequest
	if err := decodeJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.folio.Add(r.Context(), callerID(r), portfolio.NewTransaction{
		CoinID:     in.CoinID,
		Symbol:     in.Symbol,
		Side:       in.Side,
		Quantity:   in.Quantity,
		Price:      in.Price,
		Currency:   in.Currency,
		ExecutedAt: in.ExecutedAt,
		Note:       in.Note,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/transactions/"+t.ID.String())
	writeJSON(w, http.StatusCreated, toTransaction(t))
}

func (a *api) listTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := a.folio.Transactions(r.Context(), callerID(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]transactionResponse, 0, len(txs))
	for _, t := range txs {
		out = append(out, toTransaction(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := transactionID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.folio.Transaction(r.Context(), callerID(r), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransaction(t))
}

func (a *api) patchTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := transactionID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var in transactionPatchRequest
	if err := decodeJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.folio.Update(r.Context(), callerID(r), id, portfolio.Patch{
		Quantity:   in.Quantity,
		Price:      in.Price,
		ExecutedAt: in.ExecutedAt,
		Note:       in.Note,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransaction(t))
}

func (a *api) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := transactionID(r)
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

func transactionID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: id must be a uuid", portfolio.ErrInvalidInput)
	}
	return id, nil
}
