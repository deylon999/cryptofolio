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
	ErrNotFound         = errors.New("holding not found")
	ErrInvalidInput     = errors.New("invalid input")
	ErrCurrencyMismatch = errors.New("holdings do not share one buy currency")
)

const maxNoteLen = 280

// id у CoinGecko — это слаг: "bitcoin", "avalanche-2", "the-open-network"
var coinID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Holding struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	CoinID      string
	Symbol      string
	Quantity    decimal.Decimal
	BuyPrice    decimal.Decimal
	BuyCurrency string
	BoughtAt    time.Time
	Note        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type NewHolding struct {
	CoinID      string
	Symbol      string
	Quantity    decimal.Decimal
	BuyPrice    decimal.Decimal
	BuyCurrency string
	BoughtAt    time.Time
	Note        string
}

// nil здесь значит "ключа не было в теле PATCH", и это не то же самое,
// что присланный null
type HoldingPatch struct {
	Quantity *decimal.Decimal
	BuyPrice *decimal.Decimal
	BoughtAt *time.Time
	Note     *string
}

func (h Holding) validate() error {
	switch {
	case !coinID.MatchString(h.CoinID) || len(h.CoinID) > 64:
		return fmt.Errorf(`%w: coin_id must be a coingecko id such as "bitcoin"`, ErrInvalidInput)
	case h.Symbol == "" || len(h.Symbol) > 16:
		return fmt.Errorf("%w: symbol must be between 1 and 16 characters", ErrInvalidInput)
	case !h.Quantity.IsPositive():
		return fmt.Errorf("%w: quantity must be greater than zero", ErrInvalidInput)
	case h.BuyPrice.IsNegative():
		return fmt.Errorf("%w: buy_price cannot be negative", ErrInvalidInput)
	case h.BoughtAt.IsZero():
		return fmt.Errorf("%w: bought_at is required", ErrInvalidInput)
	case len(h.Note) > maxNoteLen:
		return fmt.Errorf("%w: note is longer than %d characters", ErrInvalidInput, maxNoteLen)
	}
	return nil
}

func (h Holding) costBasis() decimal.Decimal {
	return h.BuyPrice.Mul(h.Quantity)
}
