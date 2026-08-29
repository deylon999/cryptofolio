//go:build integration

// Запуск: make test-integration (перед этим docker compose up -d db).
//
// Один тест, не набор. Проверяем ровно две вещи: миграции накатываются, и
// NUMERIC(38,18) доезжает до decimal.Decimal без потери цифр. Остальное в
// репозитории — обычный SQL.
package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/deylon999/cryptofolio/internal/auth"
	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/deylon999/cryptofolio/internal/storage/postgres"
	"github.com/deylon999/cryptofolio/migrations"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestTransactionRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := postgres.NewUserRepo(pool)
	owner := auth.User{
		ID:           uuid.New(),
		Email:        uuid.NewString() + "@example.com",
		PasswordHash: "not a real hash",
		CreatedAt:    time.Now().UTC(),
	}
	if err := users.CreateUser(ctx, owner); err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, owner.ID)
	})

	repo := postgres.NewTransactionRepo(pool)
	buy := portfolio.Transaction{
		ID:         uuid.New(),
		UserID:     owner.ID,
		CoinID:     "bitcoin",
		Symbol:     "BTC",
		Side:       portfolio.Buy,
		Quantity:   decimal.RequireFromString("0.123456789012345678"),
		Price:      decimal.RequireFromString("41200.50"),
		Currency:   "usd",
		ExecutedAt: time.Date(2024, 11, 2, 0, 0, 0, 0, time.UTC),
		Note:       "dca",
		CreatedAt:  time.Now().UTC().Truncate(time.Microsecond),
		UpdatedAt:  time.Now().UTC().Truncate(time.Microsecond),
	}
	if err := repo.AddTransaction(ctx, buy); err != nil {
		t.Fatalf("add: %v", err)
	}

	got, err := repo.Transaction(ctx, owner.ID, buy.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !got.Quantity.Equal(buy.Quantity) {
		t.Errorf("quantity: got %s, want %s", got.Quantity, buy.Quantity)
	}
	if !got.Price.Equal(buy.Price) {
		t.Errorf("price: got %s, want %s", got.Price, buy.Price)
	}
	if got.Side != portfolio.Buy {
		t.Errorf("side: got %q, want buy", got.Side)
	}
	if !got.ExecutedAt.Equal(buy.ExecutedAt) {
		t.Errorf("executed at: got %s, want %s", got.ExecutedAt, buy.ExecutedAt)
	}
	if got.Note != buy.Note {
		t.Errorf("note: got %q, want %q", got.Note, buy.Note)
	}

	sell := buy
	sell.ID = uuid.New()
	sell.Side = portfolio.Sell
	sell.Quantity = decimal.RequireFromString("0.1")
	sell.ExecutedAt = time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	if err := repo.AddTransaction(ctx, sell); err != nil {
		t.Fatalf("add sell: %v", err)
	}

	forCoin, err := repo.TransactionsForCoin(ctx, owner.ID, "bitcoin")
	if err != nil || len(forCoin) != 2 {
		t.Fatalf("по монете: %d записей, err %v", len(forCoin), err)
	}
	if forCoin[0].Side != portfolio.Buy || forCoin[1].Side != portfolio.Sell {
		t.Errorf("история должна приходить в хронологическом порядке, got %q then %q",
			forCoin[0].Side, forCoin[1].Side)
	}

	if _, err := repo.Transaction(ctx, uuid.New(), buy.ID); !errors.Is(err, portfolio.ErrNotFound) {
		t.Errorf("чужую сделку читать нельзя, got %v", err)
	}

	got.Quantity = decimal.RequireFromString("2")
	got.UpdatedAt = time.Now().UTC()
	if err := repo.UpdateTransaction(ctx, got); err != nil {
		t.Fatalf("update: %v", err)
	}
	after, err := repo.Transaction(ctx, owner.ID, buy.ID)
	if err != nil || !after.Quantity.Equal(decimal.RequireFromString("2")) {
		t.Fatalf("после правки: %+v, err %v", after, err)
	}

	if err := repo.DeleteTransaction(ctx, owner.ID, buy.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repo.DeleteTransaction(ctx, owner.ID, buy.ID); !errors.Is(err, portfolio.ErrNotFound) {
		t.Errorf("повторное удаление: got %v, want ErrNotFound", err)
	}
}
