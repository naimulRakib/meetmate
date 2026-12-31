package filter

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Ages 11 to 17 as digits or words.
const ages = `(?:1[1-7]|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|egaro|baro|tero|choddo|ponero|sholo|shotero|sotero|এগারো|বারো|তেরো|চৌদ্দ|পনেরো|ষোল|ষোলো|সতেরো)`

const wallets = `(?:bkash|bikash|bksh|b kash|nagad|nogod|nagod|rocket|upay|বিকাশ|বিকাশে|বিকাশের|নগদ|নগদে|রকেট|রকেটে|উপায়)`

// compile readies one line of a pattern file. {wallet} is a mobile money service.
// {age} stands for an age under 18
// and {end} for the end of a sentence.
func compile(line string) (*regexp.Regexp, error) {
	line = norm.NFKC.String(line)
	line = strings.NewReplacer("{age}", ages, "{wallet}", wallets, "{end}", `(?:\.| \.|$)`).Replace(line)
	return regexp.Compile(norm.NFKC.String(line))
}

// sentence prepares text for the patterns: words split by one space, sentence
// ends kept as ".".
func sentence(text string) string {
	s := strings.Map(func(r rune) rune {
		switch {
		case r == '.' || r == '!' || r == '?' || r == ',' || r == '।':
			return '.'
		case unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r):
			return r
		}
		return ' '
	}, base(text))
	s = strings.ReplaceAll(s, ".", " . ")
	return strings.Join(strings.Fields(s), " ")
}

// saysUnderage looks in a prepared sentence for a statement that the writer is under 18. Phrases about
// another time ("when I was 16", "15 years ago") are cut out first, and excuse
// nothing else in the message.
func (l *lists) saysUnderage(s string) bool {
	for _, re := range l.except {
		s = re.ReplaceAllString(s, " ~ ")
	}
	return matches(l.underage, s)
}
