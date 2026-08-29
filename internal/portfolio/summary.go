package portfolio

import (
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

var hundred = decimal.NewFromInt(100)

type Position struct {
	CoinID       string
	Symbol       string
	Quantity     decimal.Decimal
	AvgBuyPrice  decimal.Decimal
	CurrentPrice decimal.Decimal
	CostBasis    decimal.Decimal
	MarketValue  decimal.Decimal
	PL           decimal.Decimal
	PLPercent    decimal.Decimal
	Share        decimal.Decimal
}

type Summary struct {
	Currency    string
	CostBasis   decimal.Decimal
	MarketValue decimal.Decimal
	PL          decimal.Decimal
	PLPercent   decimal.Decimal
	PricedAt    time.Time
	Positions   []Position
	Unpriced    []string
}

// summarize сворачивает все лоты одной монеты в позицию. В итоги попадают
// только монеты с ценой — тогда cost basis и market value всегда про один и тот
// же набор. То, что провайдер не отдал, уезжает в Unpriced, а не считается нулём.
func summarize(held []Holding, quotes map[string]decimal.Decimal, vs string, pricedAt time.Time) (Summary, error) {
	sum := Summary{Currency: vs, PricedAt: pricedAt, Positions: make([]Position, 0, len(held))}

	byCoin := make(map[string]*Position, len(held))
	seen := make([]string, 0, len(held))
	for _, h := range held {
		if h.BuyCurrency != vs {
			return Summary{}, fmt.Errorf("%w: %s was bought in %s, summary requested in %s",
				ErrCurrencyMismatch, h.CoinID, h.BuyCurrency, vs)
		}
		p, ok := byCoin[h.CoinID]
		if !ok {
			p = &Position{CoinID: h.CoinID, Symbol: h.Symbol}
			byCoin[h.CoinID] = p
			seen = append(seen, h.CoinID)
		}
		p.Quantity = p.Quantity.Add(h.Quantity)
		p.CostBasis = p.CostBasis.Add(h.costBasis())
	}

	for _, id := range seen {
		p := byCoin[id]
		price, ok := quotes[id]
		if !ok {
			sum.Unpriced = append(sum.Unpriced, id)
			continue
		}
		// Div округляет на decimal.DivisionPrecision, это 16 знаков. Ценам с
		// запасом хватает, но avg_buy_price всё равно величина для показа:
		// обратно вывести из неё cost basis нельзя.
		p.AvgBuyPrice = p.CostBasis.Div(p.Quantity)
		p.CurrentPrice = price
		p.MarketValue = price.Mul(p.Quantity)
		p.PL = p.MarketValue.Sub(p.CostBasis)
		p.PLPercent = percent(p.PL, p.CostBasis)

		sum.CostBasis = sum.CostBasis.Add(p.CostBasis)
		sum.MarketValue = sum.MarketValue.Add(p.MarketValue)
		sum.Positions = append(sum.Positions, *p)
	}

	sum.PL = sum.MarketValue.Sub(sum.CostBasis)
	sum.PLPercent = percent(sum.PL, sum.CostBasis)
	for i := range sum.Positions {
		sum.Positions[i].Share = percent(sum.Positions[i].MarketValue, sum.MarketValue)
	}

	sort.Slice(sum.Positions, func(i, j int) bool {
		if c := sum.Positions[j].MarketValue.Cmp(sum.Positions[i].MarketValue); c != 0 {
			return c < 0
		}
		return sum.Positions[i].CoinID < sum.Positions[j].CoinID
	})
	sort.Strings(sum.Unpriced)

	return sum, nil
}

// airdrop-ы лежат в базе с buy_price = 0, так что нулевой знаменатель тут
// нормальный портфель, а не кривой ввод
func percent(part, whole decimal.Decimal) decimal.Decimal {
	if whole.IsZero() {
		return decimal.Zero
	}
	return part.Div(whole).Mul(hundred).Round(2)
}
