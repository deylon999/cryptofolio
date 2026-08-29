package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HoldingRepo struct {
	pool *pgxpool.Pool
}

func NewHoldingRepo(pool *pgxpool.Pool) *HoldingRepo {
	return &HoldingRepo{pool: pool}
}

const holdingColumns = `id, user_id, coin_id, symbol, quantity, buy_price, buy_currency, bought_at, note, created_at, updated_at`

func (r *HoldingRepo) AddHolding(ctx context.Context, h portfolio.Holding) error {
	const q = `INSERT INTO holdings (` + holdingColumns + `)
	           VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	_, err := r.pool.Exec(ctx, q,
		h.ID, h.UserID, h.CoinID, h.Symbol, h.Quantity, h.BuyPrice,
		h.BuyCurrency, h.BoughtAt, h.Note, h.CreatedAt, h.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert holding: %w", err)
	}
	return nil
}

func (r *HoldingRepo) Holding(ctx context.Context, userID, id uuid.UUID) (portfolio.Holding, error) {
	const q = `SELECT ` + holdingColumns + ` FROM holdings WHERE id = $1 AND user_id = $2`
	h, err := scanHolding(r.pool.QueryRow(ctx, q, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return portfolio.Holding{}, portfolio.ErrNotFound
	}
	if err != nil {
		return portfolio.Holding{}, fmt.Errorf("select holding: %w", err)
	}
	return h, nil
}

func (r *HoldingRepo) Holdings(ctx context.Context, userID uuid.UUID) ([]portfolio.Holding, error) {
	const q = `SELECT ` + holdingColumns + ` FROM holdings WHERE user_id = $1 ORDER BY bought_at DESC, id`
	rows, err := r.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("select holdings: %w", err)
	}
	defer rows.Close()

	held := []portfolio.Holding{}
	for rows.Next() {
		h, err := scanHolding(rows)
		if err != nil {
			return nil, fmt.Errorf("scan holding: %w", err)
		}
		held = append(held, h)
	}
	return held, rows.Err()
}

func (r *HoldingRepo) UpdateHolding(ctx context.Context, h portfolio.Holding) error {
	const q = `UPDATE holdings
	           SET quantity = $1, buy_price = $2, bought_at = $3, note = $4, updated_at = $5
	           WHERE id = $6 AND user_id = $7`
	tag, err := r.pool.Exec(ctx, q, h.Quantity, h.BuyPrice, h.BoughtAt, h.Note, h.UpdatedAt, h.ID, h.UserID)
	if err != nil {
		return fmt.Errorf("update holding: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return portfolio.ErrNotFound
	}
	return nil
}

func (r *HoldingRepo) DeleteHolding(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM holdings WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("delete holding: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return portfolio.ErrNotFound
	}
	return nil
}

func scanHolding(row pgx.Row) (portfolio.Holding, error) {
	var h portfolio.Holding
	err := row.Scan(&h.ID, &h.UserID, &h.CoinID, &h.Symbol, &h.Quantity, &h.BuyPrice,
		&h.BuyCurrency, &h.BoughtAt, &h.Note, &h.CreatedAt, &h.UpdatedAt)
	return h, err
}
