package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/deylon999/cryptofolio/internal/auth"
	"github.com/deylon999/cryptofolio/internal/httpapi"
	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type memHoldings struct {
	mu   sync.Mutex
	held map[uuid.UUID]portfolio.Holding
}

func (m *memHoldings) AddHolding(_ context.Context, h portfolio.Holding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held[h.ID] = h
	return nil
}

func (m *memHoldings) Holding(_ context.Context, userID, id uuid.UUID) (portfolio.Holding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.held[id]
	if !ok || h.UserID != userID {
		return portfolio.Holding{}, portfolio.ErrNotFound
	}
	return h, nil
}

func (m *memHoldings) Holdings(_ context.Context, userID uuid.UUID) ([]portfolio.Holding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []portfolio.Holding
	for _, h := range m.held {
		if h.UserID == userID {
			out = append(out, h)
		}
	}
	return out, nil
}

func (m *memHoldings) UpdateHolding(_ context.Context, h portfolio.Holding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.held[h.ID]; !ok {
		return portfolio.ErrNotFound
	}
	m.held[h.ID] = h
	return nil
}

func (m *memHoldings) DeleteHolding(_ context.Context, userID, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.held[id]; !ok || h.UserID != userID {
		return portfolio.ErrNotFound
	}
	delete(m.held, id)
	return nil
}

type memUsers struct {
	mu      sync.Mutex
	byEmail map[string]auth.User
}

func (m *memUsers) CreateUser(_ context.Context, u auth.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, taken := m.byEmail[u.Email]; taken {
		return auth.ErrEmailTaken
	}
	m.byEmail[u.Email] = u
	return nil
}

func (m *memUsers) UserByEmail(_ context.Context, email string) (auth.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byEmail[email]
	if !ok {
		return auth.User{}, auth.ErrUserNotFound
	}
	return u, nil
}

type fixedPrices map[string]string

func (p fixedPrices) Prices(context.Context, []string, string) (map[string]decimal.Decimal, time.Time, error) {
	quotes := make(map[string]decimal.Decimal, len(p))
	for id, price := range p {
		quotes[id] = decimal.RequireFromString(price)
	}
	return quotes, time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC), nil
}

func newTestAPI(t *testing.T, quotes fixedPrices, ping func(context.Context) error) http.Handler {
	t.Helper()
	tokens := auth.NewIssuer("test-secret-that-is-long-enough", time.Hour)
	users := auth.NewService(&memUsers{byEmail: map[string]auth.User{}}, tokens)
	folio := portfolio.NewService(&memHoldings{held: map[uuid.UUID]portfolio.Holding{}}, quotes)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return httpapi.NewRouter(log, users, folio, tokens, ping)
}

func call(t *testing.T, h http.Handler, method, path, token string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func register(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/v1/auth/register", "",
		`{"email":"sam@example.com","password":"correct horse battery"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: got %d, body %s", rec.Code, rec.Body)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode token: %v", err)
	}
	return out.Token
}

func TestHoldingsRequireAToken(t *testing.T) {
	h := newTestAPI(t, fixedPrices{}, alive)

	for _, path := range []string{"/v1/holdings", "/v1/portfolio/summary"} {
		if rec := call(t, h, http.MethodGet, path, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without a token: got %d, want 401", path, rec.Code)
		}
	}
	if rec := call(t, h, http.MethodGet, "/v1/holdings", "not.a.token", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("garbage token: got %d, want 401", rec.Code)
	}
}

func TestCreateThenSummarize(t *testing.T) {
	h := newTestAPI(t, fixedPrices{"bitcoin": "62000", "ethereum": "3000"}, alive)
	token := register(t, h)

	created := call(t, h, http.MethodPost, "/v1/holdings", token,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"0.35","buy_price":"41200.50","bought_at":"2024-11-02T00:00:00Z"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: got %d, body %s", created.Code, created.Body)
	}
	// суммы обязаны уходить строками: JSON-число у клиента станет float64
	if !bytes.Contains(created.Body.Bytes(), []byte(`"quantity":"0.35"`)) {
		t.Errorf("quantity is not serialised as a string: %s", created.Body)
	}
	if loc := created.Header().Get("Location"); !strings.HasPrefix(loc, "/v1/holdings/") {
		t.Errorf("Location header is %q", loc)
	}
	if !bytes.Contains(created.Body.Bytes(), []byte(`"bought_at":"2024-11-02T00:00:00Z"`)) {
		t.Errorf("timestamps must go out as UTC: %s", created.Body)
	}

	second := call(t, h, http.MethodPost, "/v1/holdings", token,
		`{"coin_id":"ethereum","symbol":"eth","quantity":"2","buy_price":"1800","bought_at":"2024-12-15T00:00:00Z"}`)
	if second.Code != http.StatusCreated {
		t.Fatalf("create second: got %d, body %s", second.Code, second.Body)
	}

	rec := call(t, h, http.MethodGet, "/v1/portfolio/summary?vs=usd", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("summary: got %d, body %s", rec.Code, rec.Body)
	}
	var summary struct {
		Currency    string `json:"currency"`
		CostBasis   string `json:"cost_basis"`
		MarketValue string `json:"market_value"`
		PL          string `json:"pl"`
		Positions   []struct {
			CoinID string `json:"coin_id"`
			Symbol string `json:"symbol"`
		} `json:"positions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}

	// 0.35 * 41200.50 + 2 * 1800 = 14420.175 + 3600
	if summary.CostBasis != "18020.175" {
		t.Errorf("cost basis: got %s, want 18020.175", summary.CostBasis)
	}
	// 0.35 * 62000 + 2 * 3000 = 21700 + 6000
	if summary.MarketValue != "27700" {
		t.Errorf("market value: got %s, want 27700", summary.MarketValue)
	}
	if summary.PL != "9679.825" {
		t.Errorf("p/l: got %s, want 9679.825", summary.PL)
	}
	if len(summary.Positions) != 2 || summary.Positions[0].CoinID != "bitcoin" {
		t.Fatalf("positions: %+v", summary.Positions)
	}
	if summary.Positions[0].Symbol != "BTC" {
		t.Errorf("symbol should be upper-cased on the way in, got %q", summary.Positions[0].Symbol)
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	h := newTestAPI(t, fixedPrices{}, alive)
	token := register(t, h)

	bad := []string{
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"0","buy_price":"100","bought_at":"2024-11-02T00:00:00Z"}`,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"1","buy_price":"-1","bought_at":"2024-11-02T00:00:00Z"}`,
		`{"coin_id":"Bit Coin","symbol":"btc","quantity":"1","buy_price":"100","bought_at":"2024-11-02T00:00:00Z"}`,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"1","buy_price":"100"}`,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"1","buy_price":"100","bought_at":"2024-11-02T00:00:00Z","surprise":true}`,
	}
	for _, body := range bad {
		rec := call(t, h, http.MethodPost, "/v1/holdings", token, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("got %d for %s", rec.Code, body)
		}
	}
}

func alive(context.Context) error { return nil }

func TestHealthzFollowsTheDatabase(t *testing.T) {
	if rec := call(t, newTestAPI(t, fixedPrices{}, alive), http.MethodGet, "/healthz", "", ""); rec.Code != http.StatusOK {
		t.Errorf("здоровая база: got %d, want 200", rec.Code)
	}

	down := func(context.Context) error { return errors.New("connection refused") }
	rec := call(t, newTestAPI(t, fixedPrices{}, down), http.MethodGet, "/healthz", "", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("база лежит: got %d, want 503", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"down"`)) {
		t.Errorf("тело ответа: %s", rec.Body)
	}
}
