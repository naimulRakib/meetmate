package auth

import (
	"bytes"
	"regexp"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newOTP() (*OTP, *clock)         { c := &clock{time.Unix(1_800_000_000, 0)}; return NewOTP(c.now), c }
func wrong(code string) string       { return code[:5] + string('0'+(code[5]-'0'+1)%10) }

func TestOTPCodeAndAttempts(t *testing.T) {
	o, _ := newOTP()
	k := []byte("k")
	code, _, res := o.Issue(k)
	if res != OK || !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Fatal(code, res)
	}
	if bytes.Contains(o.entries["k"].hash, []byte(code)) {
		t.Fatal("code stored unhashed")
	}
	for i := 1; i < MaxAttempts; i++ {
		if left, res := o.Check(k, wrong(code)); res != Wrong || left != MaxAttempts-i {
			t.Fatal(i, left, res)
		}
	}
	if _, res := o.Check(k, wrong(code)); res != TooMany {
		t.Fatal("5th wrong try", res)
	}
	if _, res := o.Check(k, code); res != TooMany {
		t.Fatal("right code after 5 wrong tries", res)
	}
}

func TestOTPExpiryAndSingleUse(t *testing.T) {
	o, c := newOTP()
	code, _, _ := o.Issue([]byte("a"))
	c.add(CodeLifetime)
	if _, res := o.Check([]byte("a"), code); res != Expired {
		t.Fatal(res)
	}
	code, _, _ = o.Issue([]byte("a"))
	if _, res := o.Check([]byte("a"), code); res != OK {
		t.Fatal(res)
	}
	if _, res := o.Check([]byte("a"), code); res != Expired {
		t.Fatal("code used twice", res)
	}
}

func TestOTPResendAndDailyLimit(t *testing.T) {
	o, c := newOTP()
	k := []byte("k")
	o.Issue(k)
	c.add(ResendWait - time.Second)
	if _, retry, res := o.Issue(k); res != Wait || retry != time.Second {
		t.Fatal(retry, res)
	}
	c.add(time.Second)
	for i := 2; i <= PerDay; i++ {
		if _, _, res := o.Issue(k); res != OK {
			t.Fatal(i, res)
		}
		c.add(ResendWait)
	}
	if _, _, res := o.Issue(k); res != DailyLimit {
		t.Fatal("6th send in a day", res)
	}
	o.Undo(k) // a failed send gives the slot back
	if _, _, res := o.Issue(k); res != OK {
		t.Fatal("after undo", res)
	}
	c.add(24 * time.Hour)
	o.Sweep()
	if len(o.entries) != 0 {
		t.Fatal("not swept")
	}
}

func TestIPLimitAndTokens(t *testing.T) {
	c := &clock{time.Unix(0, 0).Add(time.Hour)}
	l := NewIPLimit(2, c.now)
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") || !l.Allow("b") {
		t.Fatal("limit")
	}
	c.add(time.Hour)
	if !l.Allow("a") {
		t.Fatal("window")
	}
	tok, hash := NewToken()
	if len(tok) != 43 || !bytes.Equal(hash, HashToken(tok)) {
		t.Fatal("token")
	}
}
