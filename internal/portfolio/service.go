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
	AddTransaction(ctx context.Context, t Transaction) error
	Transaction(ctx context.Context, userID, id uuid.UUID) (Transaction, error)
	Transactions(ctx context.Context, userID uuid.UUID) ([]Transaction, error)
	TransactionsForCoin(ctx context.Context, userID uuid.UUID, coinID string) ([]Transaction, error)
	UpdateTransaction(ctx context.Context, t Transaction) error
	DeleteTransaction(ctx context.Context, userID, id uuid.UUID) error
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

func (s *Service) Add(ctx context.Context, userID uuid.UUID, in NewTransaction) (Transaction, error) {
	now := time.Now().UTC()
	t := Transaction{
		ID:         uuid.New(),
		UserID:     userID,
		CoinID:     strings.ToLower(strings.TrimSpace(in.CoinID)),
		Symbol:     strings.ToUpper(strings.TrimSpace(in.Symbol)),
		Side:       sideOr(in.Side, Buy),
		Quantity:   in.Quantity,
		Price:      in.Price,
		Currency:   currencyOr(in.Currency, defaultCurrency),
		ExecutedAt: in.ExecutedAt.UTC(),
		Note:       strings.TrimSpace(in.Note),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := t.validate(); err != nil {
		return Transaction{}, err
	}
	if err := s.checkHistory(ctx, userID, t.CoinID, func(history []Transaction) []Transaction {
		return append(history, t)
	}); err != nil {
		return Transaction{}, err
	}
	if err := s.repo.AddTransaction(ctx, t); err != nil {
		return Transaction{}, fmt.Errorf("add transaction: %w", err)
	}
	return t, nil
}

func (s *Service) Transaction(ctx context.Context, userID, id uuid.UUID) (Transaction, error) {
	return s.repo.Transaction(ctx, userID, id)
}

func (s *Service) Transactions(ctx context.Context, userID uuid.UUID) ([]Transaction, error) {
	return s.repo.Transactions(ctx, userID)
}

func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, patch Patch) (Transaction, error) {
	t, err := s.repo.Transaction(ctx, userID, id)
	if err != nil {
		return Transaction{}, err
	}
	if patch.Quantity != nil {
		t.Quantity = *patch.Quantity
	}
	if patch.Price != nil {
		t.Price = *patch.Price
	}
	if patch.ExecutedAt != nil {
		t.ExecutedAt = patch.ExecutedAt.UTC()
	}
	if patch.Note != nil {
		t.Note = strings.TrimSpace(*patch.Note)
	}
	if err := t.validate(); err != nil {
		return Transaction{}, err
	}
	if err := s.checkHistory(ctx, userID, t.CoinID, func(history []Transaction) []Transaction {
		return replace(history, t)
	}); err != nil {
		return Transaction{}, err
	}

	t.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateTransaction(ctx, t); err != nil {
		return Transaction{}, fmt.Errorf("update transaction: %w", err)
	}
	return t, nil
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	t, err := s.repo.Transaction(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := s.checkHistory(ctx, userID, t.CoinID, func(history []Transaction) []Transaction {
		return without(history, id)
	}); err != nil {
		return err
	}
	return s.repo.DeleteTransaction(ctx, userID, id)
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID, vs string) (Summary, error) {
	vs = currencyOr(vs, defaultCurrency)

	txs, err := s.repo.Transactions(ctx, userID)
	if err != nil {
		return Summary{}, fmt.Errorf("load transactions: %w", err)
	}
	if len(txs) == 0 {
		return Summary{Currency: vs, Positions: []Position{}}, nil
	}

	quotes, pricedAt, err := s.prices.Prices(ctx, coinIDsOf(txs), vs)
	if err != nil {
		return Summary{}, fmt.Errorf("fetch prices: %w", err)
	}
	return summarize(txs, quotes, vs, pricedAt)
}

// Продажа должна быть обеспечена покупками — и оставаться обеспеченной после
// любой правки: удалить покупку, из-под которой уже продано, тоже нельзя.
// Поэтому прокручиваем всю историю по монете с уже применённым изменением.
//
// Читаем и тут же пишем, без блокировки: два одновременных запроса теоретически
// разойдутся. Для личного портфеля это приемлемо, для общего кошелька
// понадобился бы SELECT ... FOR UPDATE по строкам монеты.
func (s *Service) checkHistory(ctx context.Context, userID uuid.UUID, coinID string, change func([]Transaction) []Transaction) error {
	history, err := s.repo.TransactionsForCoin(ctx, userID, coinID)
	if err != nil {
		return fmt.Errorf("load history: %w", err)
	}
	_, _, err = replay(change(history))
	return err
}

func replace(txs []Transaction, t Transaction) []Transaction {
	out := make([]Transaction, len(txs))
	copy(out, txs)
	for i := range out {
		if out[i].ID == t.ID {
			out[i] = t
		}
	}
	return out
}

func without(txs []Transaction, id uuid.UUID) []Transaction {
	out := make([]Transaction, 0, len(txs))
	for _, t := range txs {
		if t.ID != id {
			out = append(out, t)
		}
	}
	return out
}

func coinIDsOf(txs []Transaction) []string {
	uniq := make(map[string]struct{}, len(txs))
	for _, t := range txs {
		uniq[t.CoinID] = struct{}{}
	}
	ids := make([]string, 0, len(uniq))
	for id := range uniq {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func sideOr(v, fallback Side) Side {
	if v == "" {
		return fallback
	}
	return Side(strings.ToLower(strings.TrimSpace(string(v))))
}

func currencyOr(v, fallback string) string {
	if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
		return v
	}
	return fallback
}
