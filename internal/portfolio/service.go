package portfolio

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const defaultCurrency = "usd"

type Repository interface {
	AddHolding(ctx context.Context, h Holding) error
	Holding(ctx context.Context, userID, id uuid.UUID) (Holding, error)
	Holdings(ctx context.Context, userID uuid.UUID) ([]Holding, error)
	UpdateHolding(ctx context.Context, h Holding) error
	DeleteHolding(ctx context.Context, userID, id uuid.UUID) error
}

type PriceSource interface {
	Prices(ctx context.Context, coinIDs []string, vs string) (map[string]decimal.Decimal, time.Time, error)
}

type Service struct {
	repo   Repository
	prices PriceSource
}

func NewService(repo Repository, prices PriceSource) *Service {
	return &Service{repo: repo, prices: prices}
}

func (s *Service) Add(ctx context.Context, userID uuid.UUID, in NewHolding) (Holding, error) {
	now := time.Now().UTC()
	h := Holding{
		ID:          uuid.New(),
		UserID:      userID,
		CoinID:      strings.ToLower(strings.TrimSpace(in.CoinID)),
		Symbol:      strings.ToUpper(strings.TrimSpace(in.Symbol)),
		Quantity:    in.Quantity,
		BuyPrice:    in.BuyPrice,
		BuyCurrency: currencyOr(in.BuyCurrency, defaultCurrency),
		BoughtAt:    in.BoughtAt.UTC(),
		Note:        strings.TrimSpace(in.Note),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := h.validate(); err != nil {
		return Holding{}, err
	}
	if err := s.repo.AddHolding(ctx, h); err != nil {
		return Holding{}, fmt.Errorf("add holding: %w", err)
	}
	return h, nil
}

func (s *Service) Holding(ctx context.Context, userID, id uuid.UUID) (Holding, error) {
	return s.repo.Holding(ctx, userID, id)
}

func (s *Service) Holdings(ctx context.Context, userID uuid.UUID) ([]Holding, error) {
	return s.repo.Holdings(ctx, userID)
}

// Монету и её тикер поменять нельзя: покупка другой монеты — это другая покупка.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, patch HoldingPatch) (Holding, error) {
	h, err := s.repo.Holding(ctx, userID, id)
	if err != nil {
		return Holding{}, err
	}
	if patch.Quantity != nil {
		h.Quantity = *patch.Quantity
	}
	if patch.BuyPrice != nil {
		h.BuyPrice = *patch.BuyPrice
	}
	if patch.BoughtAt != nil {
		h.BoughtAt = patch.BoughtAt.UTC()
	}
	if patch.Note != nil {
		h.Note = strings.TrimSpace(*patch.Note)
	}
	if err := h.validate(); err != nil {
		return Holding{}, err
	}
	h.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateHolding(ctx, h); err != nil {
		return Holding{}, fmt.Errorf("update holding: %w", err)
	}
	return h, nil
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.repo.DeleteHolding(ctx, userID, id)
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID, vs string) (Summary, error) {
	vs = currencyOr(vs, defaultCurrency)

	held, err := s.repo.Holdings(ctx, userID)
	if err != nil {
		return Summary{}, fmt.Errorf("load holdings: %w", err)
	}
	if len(held) == 0 {
		return Summary{Currency: vs, Positions: []Position{}}, nil
	}

	quotes, pricedAt, err := s.prices.Prices(ctx, coinIDsOf(held), vs)
	if err != nil {
		return Summary{}, fmt.Errorf("fetch prices: %w", err)
	}
	return summarize(held, quotes, vs, pricedAt)
}

func coinIDsOf(held []Holding) []string {
	uniq := make(map[string]struct{}, len(held))
	for _, h := range held {
		uniq[h.CoinID] = struct{}{}
	}
	ids := make([]string, 0, len(uniq))
	for id := range uniq {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func currencyOr(v, fallback string) string {
	if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
		return v
	}
	return fallback
}
