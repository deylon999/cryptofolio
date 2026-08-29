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

func TestHoldingRoundTrip(t *testing.T) {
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

	repo := postgres.NewHoldingRepo(pool)
	want := portfolio.Holding{
		ID:          uuid.New(),
		UserID:      owner.ID,
		CoinID:      "bitcoin",
		Symbol:      "BTC",
		Quantity:    decimal.RequireFromString("0.123456789012345678"),
		BuyPrice:    decimal.RequireFromString("41200.50"),
		BuyCurrency: "usd",
		BoughtAt:    time.Date(2024, 11, 2, 0, 0, 0, 0, time.UTC),
		Note:        "dca",
		CreatedAt:   time.Now().UTC().Truncate(time.Microsecond),
		UpdatedAt:   time.Now().UTC().Truncate(time.Microsecond),
	}
	if err := repo.AddHolding(ctx, want); err != nil {
		t.Fatalf("add: %v", err)
	}

	got, err := repo.Holding(ctx, owner.ID, want.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !got.Quantity.Equal(want.Quantity) {
		t.Errorf("quantity: got %s, want %s", got.Quantity, want.Quantity)
	}
	if !got.BuyPrice.Equal(want.BuyPrice) {
		t.Errorf("buy price: got %s, want %s", got.BuyPrice, want.BuyPrice)
	}
	if !got.BoughtAt.Equal(want.BoughtAt) {
		t.Errorf("bought at: got %s, want %s", got.BoughtAt, want.BoughtAt)
	}
	if got.Note != want.Note {
		t.Errorf("note: got %q, want %q", got.Note, want.Note)
	}

	if _, err := repo.Holding(ctx, uuid.New(), want.ID); !errors.Is(err, portfolio.ErrNotFound) {
		t.Errorf("a holding must not be readable by another user, got %v", err)
	}

	got.Quantity = decimal.RequireFromString("2")
	got.UpdatedAt = time.Now().UTC()
	if err := repo.UpdateHolding(ctx, got); err != nil {
		t.Fatalf("update: %v", err)
	}
	after, err := repo.Holdings(ctx, owner.ID)
	if err != nil || len(after) != 1 || !after[0].Quantity.Equal(decimal.RequireFromString("2")) {
		t.Fatalf("after update: %+v, err %v", after, err)
	}

	if err := repo.DeleteHolding(ctx, owner.ID, want.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repo.DeleteHolding(ctx, owner.ID, want.ID); !errors.Is(err, portfolio.ErrNotFound) {
		t.Errorf("second delete: got %v, want ErrNotFound", err)
	}
}
