package campus

import "testing"

func TestParse(t *testing.T) {
	good := map[string]string{
		"a@buet.ac.bd":                  "buet.ac.bd",
		"  A.B@UGRAD.CSE.BUET.AC.BD \n": "buet.ac.bd",
		"x@du.ac.bd":                    "du.ac.bd",
		"x@bu.ac.bd":                    "bu.ac.bd",
		"x@bu.edu.bd":                   "bu.edu.bd", // different from bu.ac.bd
		"x@g.bracu.ac.bd":               "bracu.ac.bd",
		"x@northsouth.edu":              "northsouth.edu",
		"x@student.aiub.edu":            "aiub.edu",
		"x@iut-dhaka.edu":               "iut-dhaka.edu",
		"first+tag@std.ewubd.edu":       "ewubd.edu",
		"x@cse.iubat.edu":               "iubat.edu",
	}
	for in, want := range good {
		if _, got, ok := Parse(in); !ok || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	bad := []string{
		"", "buet.ac.bd", "@buet.ac.bd", "x@gmail.com", "x@ac.bd", "x@edu.bd",
		"x@buet.ac.bd.evil.com", "x@evil-northsouth.edu", "x@northsouth.edu.co",
		"x@harvard.edu", "x@.buet.ac.bd", "x@buet..ac.bd", "x@buet.ac.bd.",
		"a@gmail.com@buet.ac.bd", "a b@buet.ac.bd", "a@buet.ac.bd@gmail.com",
		"a\r\nbcc:z@buet.ac.bd", "<a>@buet.ac.bd",
	}
	for _, in := range bad {
		if _, id, ok := Parse(in); ok {
			t.Errorf("Parse(%q) accepted as %q", in, id)
		}
	}
}
