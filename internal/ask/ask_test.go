package ask

import (
	"strings"
	"testing"
)

func TestQuestions(t *testing.T) {
	if len(list) != 8 {
		t.Fatal(len(list), "categories")
	}
	seen := map[string]bool{}
	for c, cat := range list {
		if cat.Key == "" || cat.Bn == "" || cat.En == "" || len(cat.Ask) < 12 || len(cat.Ask) > 99 {
			t.Error("category", c+1, cat.Key, len(cat.Ask))
		}
		for i, q := range cat.Ask {
			if q[0] == "" || q[1] == "" || seen[q[0]] || seen[q[1]] {
				t.Error("empty or twice:", q)
			}
			seen[q[0]], seen[q[1]] = true, true
			if strings.Contains(q[0], "আপনি") || strings.Contains(q[0], "আপনার") {
				t.Error("says আপনি:", q[0])
			}
			if got := Text((c+1)*100 + i + 1); !strings.HasSuffix(got, q[0]) {
				t.Error(c, i, got)
			}
		}
	}
	for _, n := range []int{-101, -1, 0, 2, 99, 100, 199, 900, 901, 1 << 40} {
		if Text(n) != "" {
			t.Error(n, "means something:", Text(n))
		}
	}
}
