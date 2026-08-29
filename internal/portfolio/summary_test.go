package portfolio

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

var entered time.Time

// tx проставляет created_at по возрастанию, чтобы сделки одного дня
// раскладывались в том порядке, в каком их перечислили в тесте.
func tx(coinID, symbol string, side Side, qty, price, day string) Transaction {
	executed, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	entered = entered.Add(time.Second)
	return Transaction{
		ID:         uuid.New(),
		CoinID:     coinID,
		Symbol:     symbol,
		Side:       side,
		Quantity:   dec(qty),
		Price:      dec(price),
		Currency:   "usd",
		ExecutedAt: executed,
		CreatedAt:  entered,
	}
}

func TestSummarize(t *testing.T) {
	pricedAt := time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		txs    []Transaction
		quotes map[string]decimal.Decimal

		costBasis   string
		marketValue string
		unrealized  string
		realized    string
		pl          string
		plPercent   string
		positions   int
		unpriced    []string
	}{
		{
			name: "две покупки одной монеты сворачиваются в позицию",
			txs: []Transaction{
				tx("bitcoin", "BTC", Buy, "0.25", "40000", "2025-01-10"),
				tx("bitcoin", "BTC", Buy, "0.25", "60000", "2025-02-11"),
			},
			quotes:      map[string]decimal.Decimal{"bitcoin": dec("62000")},
			costBasis:   "25000",
			marketValue: "31000",
			unrealized:  "6000",
			realized:    "0",
			pl:          "6000",
			plPercent:   "24",
			positions:   1,
		},
		{
			// ради этого и NUMERIC вместо float64: 0.1 + 0.2 обязано дать 0.3
			name: "дробные количества не плывут",
			txs: []Transaction{
				tx("ethereum", "ETH", Buy, "0.1", "2000", "2025-01-10"),
				tx("ethereum", "ETH", Buy, "0.2", "2000", "2025-01-11"),
			},
			quotes:      map[string]decimal.Decimal{"ethereum": dec("3000")},
			costBasis:   "600",
			marketValue: "900",
			unrealized:  "300",
			realized:    "0",
			pl:          "300",
			plPercent:   "50",
			positions:   1,
		},
		{
			name: "частичная продажа фиксирует прибыль и уменьшает базу",
			txs: []Transaction{
				tx("bitcoin", "BTC", Buy, "2", "50000", "2025-01-10"),
				tx("bitcoin", "BTC", Sell, "1", "60000", "2025-06-01"),
			},
			quotes:      map[string]decimal.Decimal{"bitcoin": dec("70000")},
			costBasis:   "50000",
			marketValue: "70000",
			unrealized:  "20000",
			realized:    "10000",
			pl:          "30000",
			plPercent:   "30",
			positions:   1,
		},
		{
			name: "закрытая позиция остаётся в сводке с одной реализованной прибылью",
			txs: []Transaction{
				tx("solana", "SOL", Buy, "10", "20", "2025-01-10"),
				tx("solana", "SOL", Sell, "10", "35", "2025-07-01"),
			},
			quotes:      map[string]decimal.Decimal{},
			costBasis:   "0",
			marketValue: "0",
			unrealized:  "0",
			realized:    "150",
			pl:          "150",
			plPercent:   "75",
			positions:   1,
		},
		{
			name:        "airdrop достался бесплатно и не делит на ноль",
			txs:         []Transaction{tx("jupiter-exchange-solana", "JUP", Buy, "500", "0", "2025-01-10")},
			quotes:      map[string]decimal.Decimal{"jupiter-exchange-solana": dec("0.42")},
			costBasis:   "0",
			marketValue: "210",
			unrealized:  "210",
			realized:    "0",
			pl:          "210",
			plPercent:   "0",
			positions:   1,
		},
		{
			name: "монета без котировки не попадает в итоги",
			txs: []Transaction{
				tx("bitcoin", "BTC", Buy, "1", "50000", "2025-01-10"),
				tx("not-a-real-coin", "FAKE", Buy, "10", "100", "2025-01-11"),
			},
			quotes:      map[string]decimal.Decimal{"bitcoin": dec("45000")},
			costBasis:   "50000",
			marketValue: "45000",
			unrealized:  "-5000",
			realized:    "0",
			pl:          "-5000",
			plPercent:   "-10",
			positions:   1,
			unpriced:    []string{"not-a-real-coin"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := summarize(tt.txs, tt.quotes, "usd", pricedAt)
			if err != nil {
				t.Fatalf("summarize: %v", err)
			}
			equal(t, "cost basis", got.CostBasis, tt.costBasis)
			equal(t, "market value", got.MarketValue, tt.marketValue)
			equal(t, "нереализованная", got.UnrealizedPL, tt.unrealized)
			equal(t, "реализованная", got.RealizedPL, tt.realized)
			equal(t, "итого", got.PL, tt.pl)
			equal(t, "процент", got.PLPercent, tt.plPercent)
			if len(got.Positions) != tt.positions {
				t.Errorf("позиций: got %d, want %d", len(got.Positions), tt.positions)
			}
			if len(got.Unpriced) != len(tt.unpriced) {
				t.Fatalf("unpriced: got %v, want %v", got.Unpriced, tt.unpriced)
			}
			for i, id := range tt.unpriced {
				if got.Unpriced[i] != id {
					t.Errorf("unpriced[%d]: got %q, want %q", i, got.Unpriced[i], id)
				}
			}
		})
	}
}

func TestSellUsesAverageCostNotLastPrice(t *testing.T) {
	txs := []Transaction{
		tx("solana", "SOL", Buy, "10", "20", "2025-01-10"),
		tx("solana", "SOL", Buy, "30", "60", "2025-02-10"),
		tx("solana", "SOL", Sell, "10", "100", "2025-03-10"),
	}
	got, err := summarize(txs, map[string]decimal.Decimal{"solana": dec("80")}, "usd", time.Now())
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	p := got.Positions[0]
	// (10*20 + 30*60) / 40 = 50, продали 10 по 100, значит 500 реализованных
	equal(t, "средняя цена", p.AvgBuyPrice, "50")
	equal(t, "реализованная", p.RealizedPL, "500")
	equal(t, "остаток", p.Quantity, "30")
	equal(t, "база остатка", p.CostBasis, "1500")
}

// Средняя цена тут 23.333..., и умножение её обратно на количество оставило бы
// хвост в шестнадцатом знаке вместо ровного нуля.
func TestClosingPositionLeavesNoDust(t *testing.T) {
	txs := []Transaction{
		tx("cardano", "ADA", Buy, "1", "10", "2025-01-10"),
		tx("cardano", "ADA", Buy, "1", "20", "2025-01-11"),
		tx("cardano", "ADA", Buy, "1", "40", "2025-01-12"),
		tx("cardano", "ADA", Sell, "3", "30", "2025-05-01"),
	}
	got, err := summarize(txs, map[string]decimal.Decimal{}, "usd", time.Now())
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	p := got.Positions[0]
	if !p.CostBasis.IsZero() {
		t.Errorf("база после полного выхода: %s, ожидался ровный ноль", p.CostBasis)
	}
	equal(t, "реализованная", p.RealizedPL, "20") // 90 выручки против 70 затрат
	equal(t, "остаток", p.Quantity, "0")
}

func TestRebuyAfterClosingStartsFresh(t *testing.T) {
	txs := []Transaction{
		tx("bitcoin", "BTC", Buy, "1", "50000", "2025-01-10"),
		tx("bitcoin", "BTC", Sell, "1", "60000", "2025-02-10"),
		tx("bitcoin", "BTC", Buy, "1", "55000", "2025-03-10"),
	}
	got, err := summarize(txs, map[string]decimal.Decimal{"bitcoin": dec("70000")}, "usd", time.Now())
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	p := got.Positions[0]
	equal(t, "средняя цена", p.AvgBuyPrice, "55000")
	equal(t, "реализованная", p.RealizedPL, "10000")
	equal(t, "нереализованная", p.UnrealizedPL, "15000")
	equal(t, "итого", p.PL, "25000")
	// вложено 55000 в остаток плюс 50000 в проданное
	equal(t, "процент", p.PLPercent, "23.81")
}

func TestSellingMoreThanHeldIsRejected(t *testing.T) {
	txs := []Transaction{
		tx("bitcoin", "BTC", Buy, "1", "50000", "2025-01-10"),
		tx("bitcoin", "BTC", Sell, "2", "60000", "2025-02-10"),
	}
	_, err := summarize(txs, map[string]decimal.Decimal{"bitcoin": dec("60000")}, "usd", time.Now())
	if !errors.Is(err, ErrOversold) {
		t.Fatalf("got %v, want ErrOversold", err)
	}
}

// Из базы сделки приходят в обратном порядке, так что продажа, датированная
// раньше покрывающей её покупки, обязана отлететь независимо от порядка в срезе.
func TestOrderOfTransactionsMatters(t *testing.T) {
	txs := []Transaction{
		tx("bitcoin", "BTC", Buy, "1", "50000", "2025-03-01"),
		tx("bitcoin", "BTC", Sell, "1", "60000", "2025-02-01"),
	}
	_, err := summarize(txs, map[string]decimal.Decimal{"bitcoin": dec("60000")}, "usd", time.Now())
	if !errors.Is(err, ErrOversold) {
		t.Fatalf("got %v, want ErrOversold", err)
	}
}

func TestSummarizeRejectsMixedCurrencies(t *testing.T) {
	txs := []Transaction{tx("bitcoin", "BTC", Buy, "1", "50000", "2025-01-10")}
	txs[0].Currency = "eur"

	_, err := summarize(txs, map[string]decimal.Decimal{"bitcoin": dec("60000")}, "usd", time.Now())
	if !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("got %v, want ErrCurrencyMismatch", err)
	}
}

func TestSummarizeOrdersPositionsByValue(t *testing.T) {
	txs := []Transaction{
		tx("cardano", "ADA", Buy, "1000", "0.5", "2025-01-10"),
		tx("bitcoin", "BTC", Buy, "1", "50000", "2025-01-11"),
		tx("ethereum", "ETH", Buy, "5", "2000", "2025-01-12"),
	}
	quotes := map[string]decimal.Decimal{
		"cardano":  dec("0.6"),
		"bitcoin":  dec("60000"),
		"ethereum": dec("3000"),
	}
	got, err := summarize(txs, quotes, "usd", time.Now())
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	for i, id := range []string{"bitcoin", "ethereum", "cardano"} {
		if got.Positions[i].CoinID != id {
			t.Fatalf("позиция %d: got %s, want %s", i, got.Positions[i].CoinID, id)
		}
	}
}

func equal(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(dec(want)) {
		t.Errorf("%s: got %s, want %s", what, got, want)
	}
}
