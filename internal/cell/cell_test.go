package cell

import (
	"crypto/rand"
	"testing"
)

func TestSamePersonSameCell(t *testing.T) {
	for _, n := range []int{1, 2, 3, 100, Max} {
		counts := make([]int, n)
		for range 20_000 {
			key := make([]byte, 32)
			rand.Read(key)
			c := Of(key, n)
			if got, ok := FromToken(Tag(key, "secret"), n); !ok || got != c {
				t.Fatal(n, got, c)
			}
			counts[c]++
			// Splitting cells keeps everybody in a child of their old cell.
			if Of(key, 2*n)%n != c || Of(key, 5*n)%n != c {
				t.Fatal("a split would move someone to a stranger's cell")
			}
		}
		if n <= 100 {
			for c, got := range counts {
				if want := 20_000 / n; got < want*6/10 || got > want*14/10 {
					t.Errorf("cell %d of %d holds %d, want about %d", c, n, got, want)
				}
			}
		}
	}
}

func TestBadTags(t *testing.T) {
	for _, s := range []string{"", "abc", "zzzz.x", "12.x", "123456.x", "oldtokenwithoutdot"} {
		if _, ok := FromToken(s, 4); ok {
			t.Errorf("%q accepted", s)
		}
	}
}
