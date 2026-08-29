package prices

import (
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// Кэшируем и промахи тоже. Без этого один опечатанный id в портфеле дёргал бы
// апстрим на каждый запрос сводки.
type quote struct {
	price decimal.Decimal
	known bool
	at    time.Time
}

type cache struct {
	mu  sync.RWMutex
	ttl time.Duration
	now func() time.Time

	// Отсюда ничего не вытесняется. Ключей столько, сколько монет реально держат
	// пользователи, а запись весит десятки байт. Перестанет быть правдой в тот
	// день, когда сюда придут произвольные запросы.
	quotes map[string]quote
}

func newCache(ttl time.Duration, now func() time.Time) *cache {
	return &cache{ttl: ttl, now: now, quotes: make(map[string]quote)}
}

func (c *cache) get(coinID, vs string) (quote, bool) {
	c.mu.RLock()
	q, ok := c.quotes[coinID+"|"+vs]
	c.mu.RUnlock()
	if !ok || c.now().Sub(q.at) >= c.ttl {
		return quote{}, false
	}
	return q, true
}

func (c *cache) put(coinID, vs string, q quote) {
	c.mu.Lock()
	c.quotes[coinID+"|"+vs] = q
	c.mu.Unlock()
}
