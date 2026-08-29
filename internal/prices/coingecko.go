// Package prices ходит за спотовыми ценами в публичный API CoinGecko.
//
// Бесплатный тариф даёт пару десятков запросов в минуту на IP и начинает
// отдавать 429 сильно раньше, если долбить пачками. Поэтому каждый запрос идёт
// через короткий TTL-кэш, а одновременные промахи по одним и тем же монетам
// схлопываются в один поход наружу через singleflight.
package prices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/sync/singleflight"
)

var (
	ErrUnsupportedCurrency = errors.New("unsupported currency")
	ErrUpstream            = errors.New("price provider unavailable")
)

const (
	defaultBaseURL = "https://api.coingecko.com/api/v3"
	requestTimeout = 8 * time.Second
	maxResponse    = 1 << 20
)

var supported = map[string]bool{
	"usd": true,
	"eur": true,
	"gbp": true,
	"jpy": true,
	"rub": true,
	"btc": true,
	"eth": true,
}

func SupportedCurrency(vs string) bool { return supported[vs] }

type Client struct {
	base  string
	key   string
	http  *http.Client
	cache *cache
	group singleflight.Group
}

func NewClient(baseURL, apiKey string, ttl time.Duration) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if ttl <= 0 {
		ttl = time.Minute
	}
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		key:   apiKey,
		http:  &http.Client{Timeout: requestTimeout},
		cache: newCache(ttl, time.Now),
	}
}

// Prices возвращает цену по каждой монете, которую знает провайдер. Незнакомых
// id в мапе просто не будет. Второе значение — самый старый fetch из тех, что
// попали в ответ, чтобы вызывающий видел худшую свежесть.
func (c *Client) Prices(ctx context.Context, coinIDs []string, vs string) (map[string]decimal.Decimal, time.Time, error) {
	if !supported[vs] {
		return nil, time.Time{}, fmt.Errorf("%w: %s", ErrUnsupportedCurrency, vs)
	}

	quotes := make(map[string]decimal.Decimal, len(coinIDs))
	var oldest time.Time
	var missing []string
	for _, id := range coinIDs {
		q, fresh := c.cache.get(id, vs)
		if !fresh {
			missing = append(missing, id)
			continue
		}
		if q.known {
			quotes[id] = q.price
		}
		if oldest.IsZero() || q.at.Before(oldest) {
			oldest = q.at
		}
	}
	if len(missing) == 0 {
		return quotes, oldest, nil
	}

	sort.Strings(missing)
	fetched, at, err := c.fetch(ctx, missing, vs)
	if err != nil {
		return nil, time.Time{}, err
	}
	for id, price := range fetched {
		quotes[id] = price
	}
	if oldest.IsZero() || at.Before(oldest) {
		oldest = at
	}
	return quotes, oldest, nil
}

// TODO: разбить на пачки. CoinGecko отлупит URL где-то после нескольких сотен
// id; ни один личный портфель близко не подходит, но предел настоящий.
func (c *Client) fetch(ctx context.Context, coinIDs []string, vs string) (map[string]decimal.Decimal, time.Time, error) {
	key := vs + "|" + strings.Join(coinIDs, ",")
	shared, err, _ := c.group.Do(key, func() (any, error) {
		// кто зашёл первым, тот держит запрос за всех остальных, поэтому дедлайн
		// у него свой, а не от контекста этого вызывающего
		reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), requestTimeout)
		defer cancel()

		prices, err := c.request(reqCtx, coinIDs, vs)
		if err != nil {
			return nil, err
		}
		at := time.Now()
		for _, id := range coinIDs {
			price, known := prices[id]
			c.cache.put(id, vs, quote{price: price, known: known, at: at})
		}
		return fetchResult{prices: prices, at: at}, nil
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	res := shared.(fetchResult)
	return res.prices, res.at, nil
}

type fetchResult struct {
	prices map[string]decimal.Decimal
	at     time.Time
}

func (c *Client) request(ctx context.Context, coinIDs []string, vs string) (map[string]decimal.Decimal, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(coinIDs, vs), nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.key != "" {
		req.Header.Set("x-cg-demo-api-key", c.key)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s", ErrUpstream, resp.Status)
	}

	// Незнакомые id приходят как 200 с отсутствующим ключом, так что короткий
	// ответ — это "нет такой монеты", а не "запрос не удался". Цены разбираем
	// через json.Number: float64 округлил бы их прямо на входе.
	var body map[string]map[string]json.Number
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: decode response: %w", ErrUpstream, err)
	}

	prices := make(map[string]decimal.Decimal, len(body))
	for id, byCurrency := range body {
		raw, ok := byCurrency[vs]
		if !ok {
			continue
		}
		price, err := decimal.NewFromString(raw.String())
		if err != nil {
			return nil, fmt.Errorf("%w: %s price %q: %w", ErrUpstream, id, raw, err)
		}
		prices[id] = price
	}
	return prices, nil
}

func (c *Client) url(coinIDs []string, vs string) string {
	q := url.Values{
		"ids":           {strings.Join(coinIDs, ",")},
		"vs_currencies": {vs},
		"precision":     {"full"},
	}
	return c.base + "/simple/price?" + q.Encode()
}
