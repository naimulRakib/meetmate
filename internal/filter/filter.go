// Package filter finds abusive words and under-18 statements in a message. It
// keeps and logs nothing about what it reads.
package filter

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Level int

const (
	Clean    Level = iota
	Mild           // delivered hidden
	Severe         // not delivered
	Scam           // money or account fraud: not delivered
	Underage       // not delivered, ends the chat
)

var files = []string{"mild.txt", "severe.txt", "underage.txt", "underage-except.txt", "scam.txt", "caution.txt"}

type lists struct {
	words    *automaton
	underage []*regexp.Regexp
	except   []*regexp.Regexp
	scam     []*regexp.Regexp
	caution  []*regexp.Regexp
	stamp    string // names, sizes and times of the files read
}

type Filter struct {
	dir     string
	current atomic.Pointer[lists]
}

// Load reads the word lists in dir.
func Load(dir string) (*Filter, error) {
	f := &Filter{dir: dir}
	_, err := f.Reload()
	return f, err
}

func (f *Filter) stamp() (string, error) {
	var b strings.Builder
	for _, name := range files {
		info, err := os.Stat(filepath.Join(f.dir, name))
		if err != nil {
			return "", fmt.Errorf("filter list %s: %w", name, errors.Unwrap(err))
		}
		fmt.Fprintf(&b, "%s %d %d;", name, info.Size(), info.ModTime().UnixNano())
	}
	return b.String(), nil
}

// Reload reads the files again if they changed. On an error the previous lists
// stay in use.
func (f *Filter) Reload() (changed bool, err error) {
	stamp, err := f.stamp()
	if err != nil {
		return false, err
	}
	if old := f.current.Load(); old != nil && old.stamp == stamp {
		return false, nil
	}
	next := &lists{words: newAutomaton(), stamp: stamp}
	for name, level := range map[string]Level{"mild.txt": Mild, "severe.txt": Severe} {
		lines, err := read(filepath.Join(f.dir, name))
		if err != nil {
			return false, err
		}
		for _, line := range lines {
			if words := tokens(line); len(words) > 0 {
				next.words.add(" "+strings.Join(words, " ")+" ", level)
			}
		}
	}
	next.words.build()
	for name, into := range map[string]*[]*regexp.Regexp{"underage.txt": &next.underage, "underage-except.txt": &next.except,
		"scam.txt": &next.scam, "caution.txt": &next.caution} {
		lines, err := read(filepath.Join(f.dir, name))
		if err != nil {
			return false, err
		}
		for i, line := range lines {
			re, err := compile(line)
			if err != nil {
				return false, fmt.Errorf("%s, pattern %d: %w", name, i+1, err)
			}
			*into = append(*into, re)
		}
	}
	f.current.Store(next)
	return true, nil
}

func read(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err.(*fs.PathError)
	}
	defer file.Close()
	var out []string
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out, sc.Err()
}

// Check says how a message should be treated.
func (f *Filter) Check(text string) Level {
	l := f.current.Load()
	s := sentence(text)
	if l.saysUnderage(s) {
		return Underage
	}
	if matches(l.scam, s) {
		return Scam
	}
	worst := Clean
	for _, words := range variants(text) {
		worst = max(worst, l.words.find(" "+strings.Join(words, " ")+" "))
	}
	return worst
}

// Caution reports whether the reader should be reminded not to give money, codes
// or IDs to a stranger.
func (f *Filter) Caution(text string) bool {
	return matches(f.current.Load().caution, sentence(text))
}

func matches(list []*regexp.Regexp, s string) bool {
	for _, re := range list {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// base is the normalization everything starts from: compatibility forms (full
// width and styled letters), no invisible characters, lower case, ASCII digits.
func base(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r): // zero width and other invisibles
			return -1
		case r >= '০' && r <= '৯':
			return '0' + r - '০'
		case r == '’' || r == '\'': // i'm -> im
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKC.String(text))
}

var swaps = map[rune]rune{'0': 'o', '1': 'i', '3': 'e', '4': 'a', '5': 's', '7': 't', '@': 'a', '$': 's', '!': 'i'}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) }

func isLatin(r rune) bool { return r >= 'a' && r <= 'z' }

// tokens splits into words, undoing letter-number swaps inside Latin words.
func tokens(text string) []string {
	var out []string
	for _, field := range strings.Fields(base(text)) {
		runes := []rune(field)
		latin := strings.IndexFunc(field, isLatin) >= 0
		for i, r := range runes {
			to, ok := swaps[r]
			if !ok || !latin {
				continue
			}
			// A symbol counts only when a letter follows: "sh!t", not "hi!".
			if !unicode.IsNumber(r) {
				j := i + 1
				for j < len(runes) && (runes[j] == '!' || runes[j] == '@' || runes[j] == '$') {
					j++
				}
				if j == len(runes) || !isWord(runes[j]) {
					continue
				}
			}
			runes[i] = to
		}
		out = append(out, strings.FieldsFunc(string(runes), func(r rune) bool { return !isWord(r) })...)
	}
	return joinSpelled(out)
}

// joinSpelled turns "f u c k" back into one word.
func joinSpelled(words []string) []string {
	var out []string
	for i := 0; i < len(words); {
		j := i
		for j < len(words) && len(words[j]) == 1 && isLatin(rune(words[j][0])) {
			j++
		}
		if j-i >= 3 {
			out = append(out, strings.Join(words[i:j], ""))
			i = j
			continue
		}
		out = append(out, words[i])
		i++
	}
	return out
}

// squeeze shortens runs of three or more of a character to keep runes.
func squeeze(word string, keep int) string {
	runes := []rune(word)
	var out []rune
	for i := 0; i < len(runes); {
		j := i
		for j < len(runes) && runes[j] == runes[i] {
			j++
		}
		n := j - i
		if n >= 3 {
			n = keep
		}
		out = append(out, runes[i:i+n]...)
		i = j
	}
	return string(out)
}

// variants are the readings of a message. Stretched letters ("fuuuck") may stand
// for one or two; ordinary double letters are left alone, so "good" stays "good".
func variants(text string) [][]string {
	words := tokens(text)
	out := [][]string{words}
	for _, keep := range []int{1, 2} {
		other := make([]string, len(words))
		same := true
		for i, w := range words {
			other[i] = squeeze(w, keep)
			same = same && other[i] == w
		}
		if !same {
			out = append(out, other)
		}
	}
	return out
}
