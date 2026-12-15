package auth

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Throttle slows down password guessing and email abuse on the public auth
// endpoints, on top of the global per-IP request limit. Counters live in
// memory per API process: one API container is the supported setup; several
// instances would each keep their own counters.
type Throttle struct {
	loginIP      *counter // failed password / Firebase logins per client IP
	loginAccount *counter // failed password logins per account (email)
	register     *counter // sign-ups per client IP
	forgotIP     *counter // reset requests per client IP (429 when over)
	forgotEmail  *counter // reset emails per address (silently not sent when over)
	resetIP      *counter // invalid reset tokens per client IP
}

// NewThrottle returns the production limits.
func NewThrottle() *Throttle {
	return &Throttle{
		loginIP:      newCounter(20, 15*time.Minute),
		loginAccount: newCounter(10, 15*time.Minute),
		register:     newCounter(10, time.Hour),
		forgotIP:     newCounter(5, 15*time.Minute),
		forgotEmail:  newCounter(3, time.Hour),
		resetIP:      newCounter(10, 15*time.Minute),
	}
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// tooMany writes a 429 with Retry-After in whole seconds.
func tooMany(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte(`{"error":"too many attempts, try again later"}`))
}

// counter counts events per key in a fixed window that starts with the first
// event. A key is blocked once it reaches limit, until the window ends.
type counter struct {
	mu     sync.Mutex
	m      map[string]hit
	limit  int
	window time.Duration
	now    func() time.Time
}

type hit struct {
	start time.Time
	n     int
}

func newCounter(limit int, window time.Duration) *counter {
	return &counter{m: make(map[string]hit), limit: limit, window: window, now: time.Now}
}

// retryAfter is how long key stays blocked; 0 means it is allowed.
func (c *counter) retryAfter(key string) time.Duration {
	if c == nil || key == "" {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	h, ok := c.m[key]
	if !ok {
		return 0
	}
	left := c.window - c.now().Sub(h.start)
	if left <= 0 {
		delete(c.m, key)
		return 0
	}
	if h.n >= c.limit {
		return left
	}
	return 0
}

func (c *counter) add(key string) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.m) > 10000 {
		for k, h := range c.m {
			if now.Sub(h.start) >= c.window {
				delete(c.m, k)
			}
		}
	}
	h := c.m[key]
	if now.Sub(h.start) >= c.window {
		h = hit{start: now}
	}
	h.n++
	c.m[key] = h
}

func (c *counter) reset(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}
