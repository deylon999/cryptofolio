package prices

import (
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

type fakeClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.mu.Unlock()
}

func TestCacheExpiry(t *testing.T) {
	clock := &fakeClock{at: time.Date(2026, 8, 29, 9, 0, 0, 0, time.UTC)}
	c := newCache(time.Minute, clock.now)
	c.put("bitcoin", "usd", quote{price: decimal.NewFromInt(60000), known: true, at: clock.now()})

	if _, fresh := c.get("bitcoin", "usd"); !fresh {
		t.Fatal("entry should be fresh right after it was written")
	}
	clock.advance(59 * time.Second)
	if _, fresh := c.get("bitcoin", "usd"); !fresh {
		t.Fatal("entry should still be fresh one second before the ttl")
	}
	clock.advance(time.Second)
	if _, fresh := c.get("bitcoin", "usd"); fresh {
		t.Fatal("entry should have expired at the ttl")
	}
}

func TestCacheRemembersUnknownCoins(t *testing.T) {
	clock := &fakeClock{at: time.Now()}
	c := newCache(time.Minute, clock.now)
	c.put("not-a-coin", "usd", quote{known: false, at: clock.now()})

	q, fresh := c.get("not-a-coin", "usd")
	if !fresh {
		t.Fatal("a negative result is still a cache hit")
	}
	if q.known {
		t.Fatal("quote should be marked unknown")
	}
}

func TestCacheKeysOnCurrency(t *testing.T) {
	c := newCache(time.Minute, time.Now)
	c.put("bitcoin", "usd", quote{price: decimal.NewFromInt(60000), known: true, at: time.Now()})

	if _, fresh := c.get("bitcoin", "eur"); fresh {
		t.Fatal("a usd quote must not answer a eur lookup")
	}
}
