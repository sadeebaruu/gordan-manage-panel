package main

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// Login throttling. An attempt is counted BEFORE the password is checked, so parallel
// requests cannot all slip past the lock. Password hashing is also limited to a few at a
// time, which caps both guessing speed (from any number of addresses) and CPU use.

const (
	maxAttempts = 5
	lockFor     = 10 * time.Minute
	forgetAfter = 15 * time.Minute
	maxTracked  = 4096
)

type failInfo struct {
	count int
	last  time.Time
	until time.Time
}

type limiter struct {
	mu sync.Mutex
	m  map[string]*failInfo
}

var hashSlots = make(chan struct{}, 2)

// limitKey groups IPv6 clients by /64, since one host usually owns a whole /64.
func limitKey(r *http.Request) string {
	h := clientIP(r)
	if ip := net.ParseIP(h); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return h
}

// attempt reserves one try for key and reports whether it is allowed.
func (l *limiter) attempt(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	f := l.m[key]
	if f == nil {
		if len(l.m) >= maxTracked && !l.evictLocked(now) {
			return false
		}
		f = &failInfo{}
		l.m[key] = f
	}
	if now.Before(f.until) {
		return false
	}
	if now.Sub(f.last) > forgetAfter {
		f.count = 0
	}
	f.last = now
	f.count++
	if f.count >= maxAttempts {
		f.count = 0
		f.until = now.Add(lockFor)
	}
	return true
}

// evictLocked frees room without ever dropping an active lock.
func (l *limiter) evictLocked(now time.Time) bool {
	for k, f := range l.m {
		if now.After(f.until) {
			delete(l.m, k)
		}
	}
	return len(l.m) < maxTracked
}

func (l *limiter) success(key string) {
	l.mu.Lock()
	delete(l.m, key)
	l.mu.Unlock()
}

// hashSlot waits briefly for a free password-hashing slot.
func hashSlot(r *http.Request) (release func(), ok bool) {
	select {
	case hashSlots <- struct{}{}:
		return func() { <-hashSlots }, true
	case <-r.Context().Done():
	case <-time.After(5 * time.Second):
	}
	return nil, false
}
