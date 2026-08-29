package httpapi

import (
	"time"

	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type tokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type holdingRequest struct {
	CoinID      string          `json:"coin_id"`
	Symbol      string          `json:"symbol"`
	Quantity    decimal.Decimal `json:"quantity"`
	BuyPrice    decimal.Decimal `json:"buy_price"`
	BuyCurrency string          `json:"buy_currency"`
	BoughtAt    time.Time       `json:"bought_at"`
	Note        string          `json:"note"`
}

type holdingPatchRequest struct {
	Quantity *decimal.Decimal `json:"quantity"`
	BuyPrice *decimal.Decimal `json:"buy_price"`
	BoughtAt *time.Time       `json:"bought_at"`
	Note     *string          `json:"note"`
}

type holdingResponse struct {
	ID          uuid.UUID       `json:"id"`
	CoinID      string          `json:"coin_id"`
	Symbol      string          `json:"symbol"`
	Quantity    decimal.Decimal `json:"quantity"`
	BuyPrice    decimal.Decimal `json:"buy_price"`
	BuyCurrency string          `json:"buy_currency"`
	BoughtAt    time.Time       `json:"bought_at"`
	Note        string          `json:"note"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type positionResponse struct {
	CoinID       string          `json:"coin_id"`
	Symbol       string          `json:"symbol"`
	Quantity     decimal.Decimal `json:"quantity"`
	AvgBuyPrice  decimal.Decimal `json:"avg_buy_price"`
	CurrentPrice decimal.Decimal `json:"current_price"`
	CostBasis    decimal.Decimal `json:"cost_basis"`
	MarketValue  decimal.Decimal `json:"market_value"`
	PL           decimal.Decimal `json:"pl"`
	PLPercent    decimal.Decimal `json:"pl_percent"`
	Share        decimal.Decimal `json:"share"`
}

type summaryResponse struct {
	Currency    string             `json:"currency"`
	CostBasis   decimal.Decimal    `json:"cost_basis"`
	MarketValue decimal.Decimal    `json:"market_value"`
	PL          decimal.Decimal    `json:"pl"`
	PLPercent   decimal.Decimal    `json:"pl_percent"`
	PricedAt    *time.Time         `json:"priced_at"`
	Positions   []positionResponse `json:"positions"`
	Unpriced    []string           `json:"unpriced,omitempty"`
}

// timestamptz приезжает из postgres в зоне сессии, поэтому только что
// записанная строка и прочитанная обратно форматируются по-разному. Прибиваем
// формат к UTC здесь, чтобы наружу всегда уходил Z.
func toHolding(h portfolio.Holding) holdingResponse {
	return holdingResponse{
		ID:          h.ID,
		CoinID:      h.CoinID,
		Symbol:      h.Symbol,
		Quantity:    h.Quantity,
		BuyPrice:    h.BuyPrice,
		BuyCurrency: h.BuyCurrency,
		BoughtAt:    h.BoughtAt.UTC(),
		Note:        h.Note,
		CreatedAt:   h.CreatedAt.UTC(),
		UpdatedAt:   h.UpdatedAt.UTC(),
	}
}

func toSummary(s portfolio.Summary) summaryResponse {
	out := summaryResponse{
		Currency:    s.Currency,
		CostBasis:   s.CostBasis,
		MarketValue: s.MarketValue,
		PL:          s.PL,
		PLPercent:   s.PLPercent,
		Positions:   make([]positionResponse, 0, len(s.Positions)),
		Unpriced:    s.Unpriced,
	}
	if !s.PricedAt.IsZero() {
		at := s.PricedAt.UTC()
		out.PricedAt = &at
	}
	for _, p := range s.Positions {
		out.Positions = append(out.Positions, positionResponse{
			CoinID:       p.CoinID,
			Symbol:       p.Symbol,
			Quantity:     p.Quantity,
			AvgBuyPrice:  p.AvgBuyPrice,
			CurrentPrice: p.CurrentPrice,
			CostBasis:    p.CostBasis,
			MarketValue:  p.MarketValue,
			PL:           p.PL,
			PLPercent:    p.PLPercent,
			Share:        p.Share,
		})
	}
	return out
}
