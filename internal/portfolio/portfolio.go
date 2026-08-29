package portfolio

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	ErrNotFound         = errors.New("transaction not found")
	ErrInvalidInput     = errors.New("invalid input")
	ErrCurrencyMismatch = errors.New("transactions do not share one currency")
	ErrOversold         = errors.New("not enough coins")
)

const maxNoteLen = 280

// id у CoinGecko — это слаг: "bitcoin", "avalanche-2", "the-open-network"
var coinID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

type Transaction struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	CoinID     string
	Symbol     string
	Side       Side
	Quantity   decimal.Decimal
	Price      decimal.Decimal
	Currency   string
	ExecutedAt time.Time
	Note       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type NewTransaction struct {
	CoinID     string
	Symbol     string
	Side       Side
	Quantity   decimal.Decimal
	Price      decimal.Decimal
	Currency   string
	ExecutedAt time.Time
	Note       string
}

// nil здесь значит "ключа не было в теле PATCH", и это не то же самое,
// что присланный null. Монету и сторону сделки поменять нельзя: это была бы
// другая сделка, а вся история по монете считается от неё.
type Patch struct {
	Quantity   *decimal.Decimal
	Price      *decimal.Decimal
	ExecutedAt *time.Time
	Note       *string
}

func (t Transaction) validate() error {
	switch {
	case !coinID.MatchString(t.CoinID) || len(t.CoinID) > 64:
		return fmt.Errorf(`%w: coin_id must be a coingecko id such as "bitcoin"`, ErrInvalidInput)
	case t.Symbol == "" || len(t.Symbol) > 16:
		return fmt.Errorf("%w: symbol must be between 1 and 16 characters", ErrInvalidInput)
	case t.Side != Buy && t.Side != Sell:
		return fmt.Errorf(`%w: side must be "buy" or "sell"`, ErrInvalidInput)
	case !t.Quantity.IsPositive():
		return fmt.Errorf("%w: quantity must be greater than zero", ErrInvalidInput)
	case t.Price.IsNegative():
		return fmt.Errorf("%w: price cannot be negative", ErrInvalidInput)
	case t.ExecutedAt.IsZero():
		return fmt.Errorf("%w: executed_at is required", ErrInvalidInput)
	case len(t.Note) > maxNoteLen:
		return fmt.Errorf("%w: note is longer than %d characters", ErrInvalidInput, maxNoteLen)
	}
	return nil
}
