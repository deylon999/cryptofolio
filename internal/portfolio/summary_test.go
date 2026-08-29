package portfolio

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func lot(coinID, symbol, qty, price string) Holding {
	return Holding{
		CoinID:      coinID,
		Symbol:      symbol,
		Quantity:    dec(qty),
		BuyPrice:    dec(price),
		BuyCurrency: "usd",
		BoughtAt:    time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC),
	}
}

func TestSummarize(t *testing.T) {
	pricedAt := time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		held   []Holding
		quotes map[string]decimal.Decimal

		costBasis   string
		marketValue string
		pl          string
		plPercent   string
		positions   int
		unpriced    []string
	}{
		{
			name: "two buys of the same coin fold into one position",
			held: []Holding{
				lot("bitcoin", "BTC", "0.25", "40000"),
				lot("bitcoin", "BTC", "0.25", "60000"),
			},
			quotes:      map[string]decimal.Decimal{"bitcoin": dec("62000")},
			costBasis:   "25000",
			marketValue: "31000",
			pl:          "6000",
			plPercent:   "24",
			positions:   1,
		},
		{
			// ради этого и NUMERIC вместо float64: 0.1 + 0.2 обязано дать 0.3
			name: "fractional quantities do not drift",
			held: []Holding{
				lot("ethereum", "ETH", "0.1", "2000"),
				lot("ethereum", "ETH", "0.2", "2000"),
			},
			quotes:      map[string]decimal.Decimal{"ethereum": dec("3000")},
			costBasis:   "600",
			marketValue: "900",
			pl:          "300",
			plPercent:   "50",
			positions:   1,
		},
		{
			name:        "an airdrop cost nothing and must not divide by zero",
			held:        []Holding{lot("jupiter-exchange-solana", "JUP", "500", "0")},
			quotes:      map[string]decimal.Decimal{"jupiter-exchange-solana": dec("0.42")},
			costBasis:   "0",
			marketValue: "210",
			pl:          "210",
			plPercent:   "0",
			positions:   1,
		},
		{
			name: "a coin the provider does not quote is excluded from the totals",
			held: []Holding{
				lot("bitcoin", "BTC", "1", "50000"),
				lot("not-a-real-coin", "FAKE", "10", "100"),
			},
			quotes:      map[string]decimal.Decimal{"bitcoin": dec("45000")},
			costBasis:   "50000",
			marketValue: "45000",
			pl:          "-5000",
			plPercent:   "-10",
			positions:   1,
			unpriced:    []string{"not-a-real-coin"},
		},
		{
			name:        "nothing priced at all leaves an empty summary rather than zeroes",
			held:        []Holding{lot("bitcoin", "BTC", "1", "50000")},
			quotes:      map[string]decimal.Decimal{},
			costBasis:   "0",
			marketValue: "0",
			pl:          "0",
			plPercent:   "0",
			positions:   0,
			unpriced:    []string{"bitcoin"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := summarize(tt.held, tt.quotes, "usd", pricedAt)
			if err != nil {
				t.Fatalf("summarize: %v", err)
			}
			equal(t, "cost basis", got.CostBasis, tt.costBasis)
			equal(t, "market value", got.MarketValue, tt.marketValue)
			equal(t, "p/l", got.PL, tt.pl)
			equal(t, "p/l percent", got.PLPercent, tt.plPercent)
			if len(got.Positions) != tt.positions {
				t.Errorf("positions: got %d, want %d", len(got.Positions), tt.positions)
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

func TestSummarizeWeightedAverage(t *testing.T) {
	held := []Holding{
		lot("solana", "SOL", "10", "20"),
		lot("solana", "SOL", "30", "60"),
	}
	got, err := summarize(held, map[string]decimal.Decimal{"solana": dec("100")}, "usd", time.Now())
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	p := got.Positions[0]
	equal(t, "quantity", p.Quantity, "40")
	equal(t, "average buy price", p.AvgBuyPrice, "50")
	equal(t, "share", p.Share, "100")
}

func TestSummarizeRejectsMixedCurrencies(t *testing.T) {
	held := []Holding{lot("bitcoin", "BTC", "1", "50000")}
	held[0].BuyCurrency = "eur"

	_, err := summarize(held, map[string]decimal.Decimal{"bitcoin": dec("60000")}, "usd", time.Now())
	if !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("got %v, want ErrCurrencyMismatch", err)
	}
}

func TestSummarizeOrdersPositionsByValue(t *testing.T) {
	held := []Holding{
		lot("cardano", "ADA", "1000", "0.5"),
		lot("bitcoin", "BTC", "1", "50000"),
		lot("ethereum", "ETH", "5", "2000"),
	}
	quotes := map[string]decimal.Decimal{
		"cardano":  dec("0.6"),
		"bitcoin":  dec("60000"),
		"ethereum": dec("3000"),
	}
	got, err := summarize(held, quotes, "usd", time.Now())
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	want := []string{"bitcoin", "ethereum", "cardano"}
	for i, id := range want {
		if got.Positions[i].CoinID != id {
			t.Fatalf("position %d: got %s, want %s", i, got.Positions[i].CoinID, id)
		}
	}
}

func equal(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(dec(want)) {
		t.Errorf("%s: got %s, want %s", what, got, want)
	}
}
