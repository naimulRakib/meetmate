package filter

// automaton is Aho-Corasick over runes. Patterns and text are both padded with
// spaces, so only whole words match.
type automaton struct{ nodes []acNode }

type acNode struct {
	next  map[rune]int
	fail  int
	level Level // worst level of any pattern ending here
}

func newAutomaton() *automaton { return &automaton{nodes: []acNode{{next: map[rune]int{}}}} }

func (a *automaton) add(pattern string, level Level) {
	at := 0
	for _, r := range pattern {
		to, ok := a.nodes[at].next[r]
		if !ok {
			to = len(a.nodes)
			a.nodes = append(a.nodes, acNode{next: map[rune]int{}})
			a.nodes[at].next[r] = to
		}
		at = to
	}
	a.nodes[at].level = max(a.nodes[at].level, level)
}

// build links each node to its longest proper suffix, breadth first.
func (a *automaton) build() {
	queue := []int{}
	for _, child := range a.nodes[0].next {
		queue = append(queue, child)
	}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for r, child := range a.nodes[at].next {
			f := a.step(a.nodes[at].fail, r)
			a.nodes[child].fail = f
			a.nodes[child].level = max(a.nodes[child].level, a.nodes[f].level)
			queue = append(queue, child)
		}
	}
}

func (a *automaton) step(at int, r rune) int {
	for {
		if to, ok := a.nodes[at].next[r]; ok {
			return to
		}
		if at == 0 {
			return 0
		}
		at = a.nodes[at].fail
	}
}

func (a *automaton) find(text string) (worst Level) {
	at := 0
	for _, r := range text {
		at = a.step(at, r)
		worst = max(worst, a.nodes[at].level)
	}
	return worst
}
