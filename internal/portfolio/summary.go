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
	UnrealizedPL decimal.Decimal
	RealizedPL   decimal.Decimal
	PL           decimal.Decimal
	PLPercent    decimal.Decimal
	Share        decimal.Decimal
}

type Summary struct {
	Currency     string
	CostBasis    decimal.Decimal
	MarketValue  decimal.Decimal
	UnrealizedPL decimal.Decimal
	RealizedPL   decimal.Decimal
	PL           decimal.Decimal
	PLPercent    decimal.Decimal
	PricedAt     time.Time
	Positions    []Position
	Unpriced     []string
}

// ledger — состояние по одной монете на текущий момент прокрутки истории.
type ledger struct {
	symbol    string
	quantity  decimal.Decimal
	costBasis decimal.Decimal
	realized  decimal.Decimal
	soldCost  decimal.Decimal
}

func (l *ledger) apply(t Transaction) error {
	if t.Side == Buy {
		l.quantity = l.quantity.Add(t.Quantity)
		l.costBasis = l.costBasis.Add(t.Price.Mul(t.Quantity))
		return nil
	}

	if t.Quantity.GreaterThan(l.quantity) {
		return fmt.Errorf("%w: cannot sell %s %s on %s, position holds %s",
			ErrOversold, t.Quantity, t.Symbol, t.ExecutedAt.Format(time.DateOnly), l.quantity)
	}

	// Позицию закрывают целиком — списываем базу ровно в ноль. Через среднюю
	// цену остался бы копеечный хвост: она округляется на шестнадцатом знаке.
	cost := l.costBasis
	if t.Quantity.LessThan(l.quantity) {
		cost = l.costBasis.Div(l.quantity).Mul(t.Quantity)
	}

	l.realized = l.realized.Add(t.Price.Mul(t.Quantity).Sub(cost))
	l.soldCost = l.soldCost.Add(cost)
	l.costBasis = l.costBasis.Sub(cost)
	l.quantity = l.quantity.Sub(t.Quantity)
	return nil
}

// replay прокручивает историю по каждой монете в хронологическом порядке.
// Порядок здесь не косметика: средняя цена на момент продажи зависит от того,
// что было куплено до неё, поэтому сортируем свою копию, а не полагаемся на то,
// в каком порядке сделки пришли из базы.
func replay(txs []Transaction) (map[string]*ledger, []string, error) {
	ordered := make([]Transaction, len(txs))
	copy(ordered, txs)
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if !a.ExecutedAt.Equal(b.ExecutedAt) {
			return a.ExecutedAt.Before(b.ExecutedAt)
		}
		// executed_at обычно указывают с точностью до дня, а покупка и продажа
		// в один день дают разный результат. Внутри дня порядок задаёт то,
		// в каком порядке сделки завели.
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID.String() < b.ID.String()
	})

	books := make(map[string]*ledger, len(ordered))
	seen := make([]string, 0, len(ordered))
	for _, t := range ordered {
		l, ok := books[t.CoinID]
		if !ok {
			l = &ledger{}
			books[t.CoinID] = l
			seen = append(seen, t.CoinID)
		}
		l.symbol = t.Symbol
		if err := l.apply(t); err != nil {
			return nil, nil, err
		}
	}
	return books, seen, nil
}

// В итоги попадают только монеты, по которым есть цена, — тогда cost basis и
// market value всегда про один и тот же набор. Незакотированное уезжает в
// Unpriced, а не считается нулём.
func summarize(txs []Transaction, quotes map[string]decimal.Decimal, vs string, pricedAt time.Time) (Summary, error) {
	for _, t := range txs {
		if t.Currency != vs {
			return Summary{}, fmt.Errorf("%w: %s was recorded in %s, summary requested in %s",
				ErrCurrencyMismatch, t.CoinID, t.Currency, vs)
		}
	}

	books, seen, err := replay(txs)
	if err != nil {
		return Summary{}, err
	}

	sum := Summary{Currency: vs, PricedAt: pricedAt, Positions: make([]Position, 0, len(books))}
	var invested decimal.Decimal

	for _, id := range seen {
		l := books[id]
		price, quoted := quotes[id]

		// Закрытой позиции котировка не нужна: в ней осталась только
		// реализованная прибыль, и она уже посчитана.
		if !quoted && l.quantity.IsPositive() {
			sum.Unpriced = append(sum.Unpriced, id)
			continue
		}

		p := Position{
			CoinID:     id,
			Symbol:     l.symbol,
			Quantity:   l.quantity,
			CostBasis:  l.costBasis,
			RealizedPL: l.realized,
		}
		if l.quantity.IsPositive() {
			p.AvgBuyPrice = l.costBasis.Div(l.quantity)
			p.CurrentPrice = price
			p.MarketValue = price.Mul(l.quantity)
		}
		p.UnrealizedPL = p.MarketValue.Sub(p.CostBasis)
		p.PL = p.UnrealizedPL.Add(p.RealizedPL)

		// Знаменатель процента — всё, что в монету вложили: то, что лежит
		// сейчас, плюс закупочная стоимость проданного.
		coinInvested := l.costBasis.Add(l.soldCost)
		p.PLPercent = percent(p.PL, coinInvested)

		sum.CostBasis = sum.CostBasis.Add(p.CostBasis)
		sum.MarketValue = sum.MarketValue.Add(p.MarketValue)
		sum.RealizedPL = sum.RealizedPL.Add(p.RealizedPL)
		invested = invested.Add(coinInvested)
		sum.Positions = append(sum.Positions, p)
	}

	sum.UnrealizedPL = sum.MarketValue.Sub(sum.CostBasis)
	sum.PL = sum.UnrealizedPL.Add(sum.RealizedPL)
	sum.PLPercent = percent(sum.PL, invested)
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

// airdrop-ы лежат в базе с price = 0, так что нулевой знаменатель тут
// нормальный портфель, а не кривой ввод
func percent(part, whole decimal.Decimal) decimal.Decimal {
	if whole.IsZero() {
		return decimal.Zero
	}
	return part.Div(whole).Mul(hundred).Round(2)
}
