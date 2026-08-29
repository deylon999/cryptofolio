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

type memTransactions struct {
	mu  sync.Mutex
	txs map[uuid.UUID]portfolio.Transaction
}

func (m *memTransactions) AddTransaction(_ context.Context, t portfolio.Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.txs[t.ID] = t
	return nil
}

func (m *memTransactions) Transaction(_ context.Context, userID, id uuid.UUID) (portfolio.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.txs[id]
	if !ok || t.UserID != userID {
		return portfolio.Transaction{}, portfolio.ErrNotFound
	}
	return t, nil
}

func (m *memTransactions) Transactions(_ context.Context, userID uuid.UUID) ([]portfolio.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []portfolio.Transaction
	for _, t := range m.txs {
		if t.UserID == userID {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memTransactions) TransactionsForCoin(_ context.Context, userID uuid.UUID, coinID string) ([]portfolio.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []portfolio.Transaction
	for _, t := range m.txs {
		if t.UserID == userID && t.CoinID == coinID {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memTransactions) UpdateTransaction(_ context.Context, t portfolio.Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.txs[t.ID]; !ok {
		return portfolio.ErrNotFound
	}
	m.txs[t.ID] = t
	return nil
}

func (m *memTransactions) DeleteTransaction(_ context.Context, userID, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.txs[id]; !ok || t.UserID != userID {
		return portfolio.ErrNotFound
	}
	delete(m.txs, id)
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

func alive(context.Context) error { return nil }

func newTestAPI(t *testing.T, quotes fixedPrices, ping func(context.Context) error) http.Handler {
	t.Helper()
	tokens := auth.NewIssuer("test-secret-that-is-long-enough", time.Hour)
	users := auth.NewService(&memUsers{byEmail: map[string]auth.User{}}, tokens)
	folio := portfolio.NewService(&memTransactions{txs: map[uuid.UUID]portfolio.Transaction{}}, quotes)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return httpapi.NewRouter(log, users, folio, tokens, ping)
}

func call(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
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

func create(t *testing.T, h http.Handler, token, body string) string {
	t.Helper()
	rec := call(t, h, http.MethodPost, "/v1/transactions", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d, body %s", rec.Code, rec.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode id: %v", err)
	}
	return out.ID
}

func TestTransactionsRequireAToken(t *testing.T) {
	h := newTestAPI(t, fixedPrices{}, alive)

	for _, path := range []string{"/v1/transactions", "/v1/portfolio/summary"} {
		if rec := call(t, h, http.MethodGet, path, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s без токена: got %d, want 401", path, rec.Code)
		}
	}
	if rec := call(t, h, http.MethodGet, "/v1/transactions", "not.a.token", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("мусорный токен: got %d, want 401", rec.Code)
	}
}

func TestBuySellAndSummarize(t *testing.T) {
	h := newTestAPI(t, fixedPrices{"bitcoin": "62000", "ethereum": "3000"}, alive)
	token := register(t, h)

	created := call(t, h, http.MethodPost, "/v1/transactions", token,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"2","price":"50000","executed_at":"2025-01-10T00:00:00Z"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("покупка: got %d, body %s", created.Code, created.Body)
	}
	// суммы обязаны уходить строками: JSON-число у клиента станет float64
	if !bytes.Contains(created.Body.Bytes(), []byte(`"quantity":"2"`)) {
		t.Errorf("quantity сериализован не строкой: %s", created.Body)
	}
	// side по умолчанию — покупка
	if !bytes.Contains(created.Body.Bytes(), []byte(`"side":"buy"`)) {
		t.Errorf("side по умолчанию должен быть buy: %s", created.Body)
	}
	if !bytes.Contains(created.Body.Bytes(), []byte(`"executed_at":"2025-01-10T00:00:00Z"`)) {
		t.Errorf("время обязано уходить в UTC: %s", created.Body)
	}

	create(t, h, token, `{"coin_id":"bitcoin","symbol":"btc","side":"sell","quantity":"1","price":"60000","executed_at":"2025-06-01T00:00:00Z"}`)
	create(t, h, token, `{"coin_id":"ethereum","symbol":"eth","quantity":"2","price":"1800","executed_at":"2025-02-15T00:00:00Z"}`)

	rec := call(t, h, http.MethodGet, "/v1/portfolio/summary?vs=usd", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("сводка: got %d, body %s", rec.Code, rec.Body)
	}
	var summary struct {
		CostBasis    string `json:"cost_basis"`
		MarketValue  string `json:"market_value"`
		UnrealizedPL string `json:"unrealized_pl"`
		RealizedPL   string `json:"realized_pl"`
		PL           string `json:"pl"`
		Positions    []struct {
			CoinID     string `json:"coin_id"`
			Symbol     string `json:"symbol"`
			Quantity   string `json:"quantity"`
			RealizedPL string `json:"realized_pl"`
		} `json:"positions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("разбор сводки: %v", err)
	}

	// осталось 1 BTC по 50000 и 2 ETH по 1800
	if summary.CostBasis != "53600" {
		t.Errorf("cost basis: got %s, want 53600", summary.CostBasis)
	}
	// 1 * 62000 + 2 * 3000
	if summary.MarketValue != "68000" {
		t.Errorf("market value: got %s, want 68000", summary.MarketValue)
	}
	if summary.UnrealizedPL != "14400" {
		t.Errorf("нереализованная: got %s, want 14400", summary.UnrealizedPL)
	}
	// продали 1 BTC по 60000 при средней 50000
	if summary.RealizedPL != "10000" {
		t.Errorf("реализованная: got %s, want 10000", summary.RealizedPL)
	}
	if summary.PL != "24400" {
		t.Errorf("итого: got %s, want 24400", summary.PL)
	}
	if len(summary.Positions) != 2 || summary.Positions[0].CoinID != "bitcoin" {
		t.Fatalf("позиции: %+v", summary.Positions)
	}
	if summary.Positions[0].Symbol != "BTC" {
		t.Errorf("тикер должен подниматься в верхний регистр, got %q", summary.Positions[0].Symbol)
	}
	if summary.Positions[0].Quantity != "1" {
		t.Errorf("остаток по btc: got %s, want 1", summary.Positions[0].Quantity)
	}
}

func TestCannotSellMoreThanHeld(t *testing.T) {
	h := newTestAPI(t, fixedPrices{"bitcoin": "62000"}, alive)
	token := register(t, h)
	create(t, h, token, `{"coin_id":"bitcoin","symbol":"btc","quantity":"1","price":"50000","executed_at":"2025-01-10T00:00:00Z"}`)

	rec := call(t, h, http.MethodPost, "/v1/transactions", token,
		`{"coin_id":"bitcoin","symbol":"btc","side":"sell","quantity":"2","price":"60000","executed_at":"2025-06-01T00:00:00Z"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("продажа сверх остатка: got %d, want 409, body %s", rec.Code, rec.Body)
	}
}

// Удалить покупку, из-под которой уже продано, нельзя: иначе история перестанет
// сходиться задним числом.
func TestDeletingABuyThatIsAlreadySoldIsRejected(t *testing.T) {
	h := newTestAPI(t, fixedPrices{"bitcoin": "62000"}, alive)
	token := register(t, h)

	buy := create(t, h, token, `{"coin_id":"bitcoin","symbol":"btc","quantity":"1","price":"50000","executed_at":"2025-01-10T00:00:00Z"}`)
	create(t, h, token, `{"coin_id":"bitcoin","symbol":"btc","side":"sell","quantity":"1","price":"60000","executed_at":"2025-06-01T00:00:00Z"}`)

	rec := call(t, h, http.MethodDelete, "/v1/transactions/"+buy, token, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("удаление покрывающей покупки: got %d, want 409, body %s", rec.Code, rec.Body)
	}

	// уменьшить её количество тоже нельзя
	patch := call(t, h, http.MethodPatch, "/v1/transactions/"+buy, token, `{"quantity":"0.5"}`)
	if patch.Code != http.StatusConflict {
		t.Fatalf("урезание покрывающей покупки: got %d, want 409, body %s", patch.Code, patch.Body)
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	h := newTestAPI(t, fixedPrices{}, alive)
	token := register(t, h)

	bad := []string{
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"0","price":"100","executed_at":"2025-01-10T00:00:00Z"}`,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"1","price":"-1","executed_at":"2025-01-10T00:00:00Z"}`,
		`{"coin_id":"Bit Coin","symbol":"btc","quantity":"1","price":"100","executed_at":"2025-01-10T00:00:00Z"}`,
		`{"coin_id":"bitcoin","symbol":"btc","side":"short","quantity":"1","price":"100","executed_at":"2025-01-10T00:00:00Z"}`,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"1","price":"100"}`,
		`{"coin_id":"bitcoin","symbol":"btc","quantity":"1","price":"100","executed_at":"2025-01-10T00:00:00Z","surprise":true}`,
	}
	for _, body := range bad {
		if rec := call(t, h, http.MethodPost, "/v1/transactions", token, body); rec.Code != http.StatusBadRequest {
			t.Errorf("got %d for %s", rec.Code, body)
		}
	}
}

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
