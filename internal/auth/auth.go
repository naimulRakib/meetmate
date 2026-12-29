// Package auth holds pass keys, session tokens, one-time codes and IP limits.
// Nothing here ever keeps a raw email address or code.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"sync"
	"time"
)

const SessionLifetime = 180 * 24 * time.Hour

// PassKey is HMAC-SHA256(key, email): the only trace of an address we keep.
func PassKey(key []byte, email string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(email))
	return m.Sum(nil)
}

// NewToken returns a 256-bit session token and the hash that gets stored.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 32)
	rand.Read(b) // never fails since Go 1.24
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

const (
	CodeLifetime = 5 * time.Minute
	MaxAttempts  = 5
	ResendWait   = 60 * time.Second
	PerDay       = 5
)

type Result int

const (
	OK Result = iota
	Wait
	DailyLimit
	Wrong
	Expired
	TooMany
)

type entry struct {
	hash     []byte // nil once used or never issued
	expires  time.Time
	attempts int
	sends    []time.Time // within the last 24 h
}

// OTP keeps pending codes in RAM, hashed, keyed by pass key.
type OTP struct {
	mu      sync.Mutex
	secret  []byte
	entries map[string]*entry
	now     func() time.Time
}

func NewOTP(now func() time.Time) *OTP {
	secret := make([]byte, 32)
	rand.Read(secret)
	return &OTP{secret: secret, entries: map[string]*entry{}, now: now}
}

// Issue makes a new code, replacing any earlier one. When refused, retry says
// how long to wait.
func (o *OTP) Issue(passKey []byte) (code string, retry time.Duration, res Result) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := o.now()
	e := o.entries[string(passKey)]
	if e == nil {
		e = &entry{}
		o.entries[string(passKey)] = e
	}
	e.sends = recent(e.sends, now)
	if n := len(e.sends); n > 0 {
		if n >= PerDay {
			return "", e.sends[0].Add(24 * time.Hour).Sub(now), DailyLimit
		}
		if wait := e.sends[n-1].Add(ResendWait).Sub(now); wait > 0 {
			return "", wait, Wait
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	code = fmt.Sprintf("%06d", n.Int64())
	e.hash, e.expires, e.attempts = PassKey(o.secret, code), now.Add(CodeLifetime), 0
	e.sends = append(e.sends, now)
	return code, ResendWait, OK
}

// Undo forgets the last Issue, for a mail that could not be sent.
func (o *OTP) Undo(passKey []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if e := o.entries[string(passKey)]; e != nil && len(e.sends) > 0 {
		e.sends = e.sends[:len(e.sends)-1]
		e.hash = nil
	}
}

// Check tests a code. left is the number of tries remaining after a wrong one.
func (o *OTP) Check(passKey []byte, code string) (left int, res Result) {
	o.mu.Lock()
	defer o.mu.Unlock()
	e := o.entries[string(passKey)]
	if e == nil || e.hash == nil || !o.now().Before(e.expires) {
		return 0, Expired
	}
	if e.attempts >= MaxAttempts {
		return 0, TooMany
	}
	e.attempts++
	if !hmac.Equal(e.hash, PassKey(o.secret, code)) {
		if e.attempts >= MaxAttempts {
			return 0, TooMany
		}
		return MaxAttempts - e.attempts, Wrong
	}
	e.hash = nil
	return 0, OK
}

// Sweep drops entries with no live code and no send in the last day.
func (o *OTP) Sweep() {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := o.now()
	for k, e := range o.entries {
		e.sends = recent(e.sends, now)
		if len(e.sends) == 0 && (e.hash == nil || !now.Before(e.expires)) {
			delete(o.entries, k)
		}
	}
}

func recent(sends []time.Time, now time.Time) []time.Time {
	for len(sends) > 0 && now.Sub(sends[0]) >= 24*time.Hour {
		sends = sends[1:]
	}
	return sends
}

// IPLimit allows a number of requests per address per hour. It is loose on
// purpose: a whole campus may share one address.
type IPLimit struct {
	mu     sync.Mutex
	max    int
	now    func() time.Time
	window time.Time
	counts map[string]int
}

func NewIPLimit(perHour int, now func() time.Time) *IPLimit {
	return &IPLimit{max: perHour, now: now, counts: map[string]int{}}
}

func (l *IPLimit) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); now.Sub(l.window) >= time.Hour {
		l.window, l.counts = now, map[string]int{}
	}
	l.counts[ip]++
	return l.counts[ip] <= l.max
}
