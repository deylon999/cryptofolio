package prices

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// coingecko подменяет настоящий API: отвечает по тем id, что знает, остальные
// молча выбрасывает — ровно как живой эндпоинт
func coingecko(t *testing.T, known map[string]string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(30 * time.Millisecond)

		body := map[string]map[string]any{}
		for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
			price, ok := known[id]
			if !ok {
				continue
			}
			body[id] = map[string]any{r.URL.Query().Get("vs_currencies"): json.RawMessage(price)}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestPricesCollapsesConcurrentMisses(t *testing.T) {
	srv, calls := coingecko(t, map[string]string{"bitcoin": "62000.5", "ethereum": "3100"})
	c := NewClient(srv.URL, "", time.Minute)

	const callers = 60
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			quotes, _, err := c.Prices(context.Background(), []string{"bitcoin", "ethereum"}, "usd")
			if err != nil {
				errs <- err
				return
			}
			if got := quotes["bitcoin"].String(); got != "62000.5" {
				errs <- errors.New("bitcoin price is " + got)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	if n := calls.Load(); n != 1 {
		t.Fatalf("%d callers produced %d upstream requests, want 1", callers, n)
	}
}

func TestPricesDoesNotRefetchUnknownCoins(t *testing.T) {
	srv, calls := coingecko(t, map[string]string{"bitcoin": "62000"})
	c := NewClient(srv.URL, "", time.Minute)

	for range 3 {
		quotes, _, err := c.Prices(context.Background(), []string{"bitcoin", "made-up-coin"}, "usd")
		if err != nil {
			t.Fatalf("prices: %v", err)
		}
		if _, ok := quotes["made-up-coin"]; ok {
			t.Fatal("an id the provider does not know must not appear in the result")
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("got %d upstream requests, want 1: the miss is not being cached", n)
	}
}

func TestPricesKeepsFullPrecision(t *testing.T) {
	srv, _ := coingecko(t, map[string]string{"shiba-inu": "0.0000123456789012345"})
	c := NewClient(srv.URL, "", time.Minute)

	quotes, _, err := c.Prices(context.Background(), []string{"shiba-inu"}, "usd")
	if err != nil {
		t.Fatalf("prices: %v", err)
	}
	if got := quotes["shiba-inu"].String(); got != "0.0000123456789012345" {
		t.Fatalf("price came back as %s, a float64 round trip would do that", got)
	}
}

func TestPricesSurfacesUpstreamFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "", time.Minute)
	if _, _, err := c.Prices(context.Background(), []string{"bitcoin"}, "usd"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("got %v, want ErrUpstream", err)
	}
}

func TestPricesRejectsUnknownCurrency(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "", time.Minute)
	if _, _, err := c.Prices(context.Background(), []string{"bitcoin"}, "xyz"); !errors.Is(err, ErrUnsupportedCurrency) {
		t.Fatalf("got %v, want ErrUnsupportedCurrency", err)
	}
}
