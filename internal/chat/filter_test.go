package chat

import (
	"strings"
	"testing"
	"time"
)

func TestFilter(t *testing.T) {
	want := map[string]string{
		"আমার roll ১২৩৪, তোমার?":        "",
		"২০২৬ সালে ভর্তি, ৩.৭৫ CGPA":    "",
		"ঠিক আছে.আমি যাই":               "",
		"node.js শিখছি... e.g. basics":  "",
		"দেখা হবে ৫টায়":                "",
		"http://x.y":                    "link",
		"www.facebook":                  "link",
		"fb.com/abc তে এসো":             "link",
		"আমার site: me.example.XYZ":     "link",
		"t.me/abc":                      "link",
		"goo\u200bgle.com":              "link",
		"01712345678":                   "phone",
		"০১৭১২৩৪৫৬৭৮":                   "phone",
		"০১৭-১২ ৩৪ ৫৬ ৭৮":               "phone",
		"call +880 1712-345678":         "phone",
		"০১৭\u200c১২৩৪৫৬৭৮":             "phone",
		"+44 20 7946 0958":              "phone",
		"   ":                           "empty",
		strings.Repeat("ক", maxChars):   "",
		strings.Repeat("ক", maxChars+1): "long",
	}
	for in, w := range want {
		if got := check(in); got != w {
			t.Errorf("check(%.40q) = %q, want %q", in, got, w)
		}
	}
}

func TestBucket(t *testing.T) {
	now := time.Unix(0, 0)
	b := newBucket(2, 1, now)
	if !b.take(now) || !b.take(now) || b.take(now) || !b.take(now.Add(time.Second)) {
		t.Fatal("bucket")
	}
}

func TestBlankMessages(t *testing.T) {
	for _, s := range []string{"", " \n", "\u200b\u200d", "\u200e\u200f", "\u3164", "\u2800\u2800", "\u115f\u1160", "\uffa0", "\ufe0f"} {
		if check(s) != "empty" {
			t.Errorf("%+q was sent as a blank bubble", s)
		}
	}
	for _, s := range []string{"?", "১", "👍", "👩\u200d👩", "\u200bক"} {
		if check(s) != "" {
			t.Errorf("%+q refused", s)
		}
	}
}
