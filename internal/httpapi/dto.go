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

type transactionRequest struct {
	CoinID     string          `json:"coin_id"`
	Symbol     string          `json:"symbol"`
	Side       portfolio.Side  `json:"side"`
	Quantity   decimal.Decimal `json:"quantity"`
	Price      decimal.Decimal `json:"price"`
	Currency   string          `json:"currency"`
	ExecutedAt time.Time       `json:"executed_at"`
	Note       string          `json:"note"`
}

type transactionPatchRequest struct {
	Quantity   *decimal.Decimal `json:"quantity"`
	Price      *decimal.Decimal `json:"price"`
	ExecutedAt *time.Time       `json:"executed_at"`
	Note       *string          `json:"note"`
}

type transactionResponse struct {
	ID         uuid.UUID       `json:"id"`
	CoinID     string          `json:"coin_id"`
	Symbol     string          `json:"symbol"`
	Side       portfolio.Side  `json:"side"`
	Quantity   decimal.Decimal `json:"quantity"`
	Price      decimal.Decimal `json:"price"`
	Currency   string          `json:"currency"`
	ExecutedAt time.Time       `json:"executed_at"`
	Note       string          `json:"note"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type positionResponse struct {
	CoinID       string          `json:"coin_id"`
	Symbol       string          `json:"symbol"`
	Quantity     decimal.Decimal `json:"quantity"`
	AvgBuyPrice  decimal.Decimal `json:"avg_buy_price"`
	CurrentPrice decimal.Decimal `json:"current_price"`
	CostBasis    decimal.Decimal `json:"cost_basis"`
	MarketValue  decimal.Decimal `json:"market_value"`
	UnrealizedPL decimal.Decimal `json:"unrealized_pl"`
	RealizedPL   decimal.Decimal `json:"realized_pl"`
	PL           decimal.Decimal `json:"pl"`
	PLPercent    decimal.Decimal `json:"pl_percent"`
	Share        decimal.Decimal `json:"share"`
}

type summaryResponse struct {
	Currency     string             `json:"currency"`
	CostBasis    decimal.Decimal    `json:"cost_basis"`
	MarketValue  decimal.Decimal    `json:"market_value"`
	UnrealizedPL decimal.Decimal    `json:"unrealized_pl"`
	RealizedPL   decimal.Decimal    `json:"realized_pl"`
	PL           decimal.Decimal    `json:"pl"`
	PLPercent    decimal.Decimal    `json:"pl_percent"`
	PricedAt     *time.Time         `json:"priced_at"`
	Positions    []positionResponse `json:"positions"`
	Unpriced     []string           `json:"unpriced,omitempty"`
}

// timestamptz приезжает из postgres в зоне сессии, поэтому только что
// записанная строка и прочитанная обратно форматируются по-разному. Прибиваем
// формат к UTC здесь, чтобы наружу всегда уходил Z.
func toTransaction(t portfolio.Transaction) transactionResponse {
	return transactionResponse{
		ID:         t.ID,
		CoinID:     t.CoinID,
		Symbol:     t.Symbol,
		Side:       t.Side,
		Quantity:   t.Quantity,
		Price:      t.Price,
		Currency:   t.Currency,
		ExecutedAt: t.ExecutedAt.UTC(),
		Note:       t.Note,
		CreatedAt:  t.CreatedAt.UTC(),
		UpdatedAt:  t.UpdatedAt.UTC(),
	}
}

func toSummary(s portfolio.Summary) summaryResponse {
	out := summaryResponse{
		Currency:     s.Currency,
		CostBasis:    s.CostBasis,
		MarketValue:  s.MarketValue,
		UnrealizedPL: s.UnrealizedPL,
		RealizedPL:   s.RealizedPL,
		PL:           s.PL,
		PLPercent:    s.PLPercent,
		Positions:    make([]positionResponse, 0, len(s.Positions)),
		Unpriced:     s.Unpriced,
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
			UnrealizedPL: p.UnrealizedPL,
			RealizedPL:   p.RealizedPL,
			PL:           p.PL,
			PLPercent:    p.PLPercent,
			Share:        p.Share,
		})
	}
	return out
}
