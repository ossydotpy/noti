package ratelimit

import (
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type keyState struct {
	tokens float64
	last   time.Time
}

type Bucket struct {
	mu              sync.Mutex
	capacity        float64
	refillPerSecond float64
	states          map[string]*keyState
	now             func() time.Time
}

const maxTrackedBuckets = 1024

func NewBucket(limitPerMin int) *Bucket {
	capacity := float64(limitPerMin)
	return &Bucket{
		capacity:        capacity,
		refillPerSecond: capacity / 60,
		states:          map[string]*keyState{},
		now:             time.Now,
	}
}

func (b *Bucket) evictIdle(now time.Time) {
	if len(b.states) <= maxTrackedBuckets || b.refillPerSecond <= 0 {
		return
	}
	idleFor := time.Duration(b.capacity / b.refillPerSecond * float64(time.Second))
	for key, state := range b.states {
		if now.Sub(state.last) >= idleFor {
			delete(b.states, key)
		}
	}
}

func (b *Bucket) Allow(key string) (bool, int) {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.evictIdle(now)
	state, present := b.states[key]
	if !present {
		state = &keyState{tokens: b.capacity, last: now}
		b.states[key] = state
	}
	elapsed := now.Sub(state.last).Seconds()
	if elapsed > 0 {
		state.tokens += elapsed * b.refillPerSecond
		if state.tokens > b.capacity {
			state.tokens = b.capacity
		}
		state.last = now
	}
	if state.tokens >= 1 {
		state.tokens--
		return true, 0
	}
	retryAfter := int(math.Ceil((1 - state.tokens) / b.refillPerSecond))
	if retryAfter < 1 {
		retryAfter = 1
	}
	return false, retryAfter
}

type Limiter struct {
	Mint    *Bucket
	Refresh *Bucket
	Feed    *Bucket
}

func NewLimiter(mintPerMin int, refreshPerMin int, feedPerMin int) *Limiter {
	return &Limiter{
		Mint:    NewBucket(mintPerMin),
		Refresh: NewBucket(refreshPerMin),
		Feed:    NewBucket(feedPerMin),
	}
}

func ClientIP(r *http.Request) string {
	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		for _, hop := range strings.Split(forwarded, ",") {
			ip := strings.TrimSpace(hop)
			if ip != "" && net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
