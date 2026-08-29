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

type TransactionRepo struct {
	pool *pgxpool.Pool
}

func NewTransactionRepo(pool *pgxpool.Pool) *TransactionRepo {
	return &TransactionRepo{pool: pool}
}

const transactionColumns = `id, user_id, coin_id, symbol, side, quantity, price, currency, executed_at, note, created_at, updated_at`

func (r *TransactionRepo) AddTransaction(ctx context.Context, t portfolio.Transaction) error {
	const q = `INSERT INTO transactions (` + transactionColumns + `)
	           VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	_, err := r.pool.Exec(ctx, q,
		t.ID, t.UserID, t.CoinID, t.Symbol, t.Side, t.Quantity, t.Price,
		t.Currency, t.ExecutedAt, t.Note, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert transaction: %w", err)
	}
	return nil
}

func (r *TransactionRepo) Transaction(ctx context.Context, userID, id uuid.UUID) (portfolio.Transaction, error) {
	const q = `SELECT ` + transactionColumns + ` FROM transactions WHERE id = $1 AND user_id = $2`
	t, err := scanTransaction(r.pool.QueryRow(ctx, q, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return portfolio.Transaction{}, portfolio.ErrNotFound
	}
	if err != nil {
		return portfolio.Transaction{}, fmt.Errorf("select transaction: %w", err)
	}
	return t, nil
}

func (r *TransactionRepo) Transactions(ctx context.Context, userID uuid.UUID) ([]portfolio.Transaction, error) {
	const q = `SELECT ` + transactionColumns + ` FROM transactions
	           WHERE user_id = $1 ORDER BY executed_at DESC, created_at DESC`
	return r.query(ctx, q, userID)
}

func (r *TransactionRepo) TransactionsForCoin(ctx context.Context, userID uuid.UUID, coinID string) ([]portfolio.Transaction, error) {
	const q = `SELECT ` + transactionColumns + ` FROM transactions
	           WHERE user_id = $1 AND coin_id = $2 ORDER BY executed_at, created_at`
	return r.query(ctx, q, userID, coinID)
}

func (r *TransactionRepo) UpdateTransaction(ctx context.Context, t portfolio.Transaction) error {
	const q = `UPDATE transactions
	           SET quantity = $1, price = $2, executed_at = $3, note = $4, updated_at = $5
	           WHERE id = $6 AND user_id = $7`
	tag, err := r.pool.Exec(ctx, q, t.Quantity, t.Price, t.ExecutedAt, t.Note, t.UpdatedAt, t.ID, t.UserID)
	if err != nil {
		return fmt.Errorf("update transaction: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return portfolio.ErrNotFound
	}
	return nil
}

func (r *TransactionRepo) DeleteTransaction(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM transactions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("delete transaction: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return portfolio.ErrNotFound
	}
	return nil
}

func (r *TransactionRepo) query(ctx context.Context, sql string, args ...any) ([]portfolio.Transaction, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("select transactions: %w", err)
	}
	defer rows.Close()

	txs := []portfolio.Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		txs = append(txs, t)
	}
	return txs, rows.Err()
}

func scanTransaction(row pgx.Row) (portfolio.Transaction, error) {
	var t portfolio.Transaction
	var side string
	err := row.Scan(&t.ID, &t.UserID, &t.CoinID, &t.Symbol, &side, &t.Quantity, &t.Price,
		&t.Currency, &t.ExecutedAt, &t.Note, &t.CreatedAt, &t.UpdatedAt)
	t.Side = portfolio.Side(side)
	return t, err
}
