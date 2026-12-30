package filter

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Ages 11 to 17 as digits or words.
const ages = `(?:1[1-7]|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|egaro|baro|tero|choddo|ponero|sholo|shotero|sotero|এগারো|বারো|তেরো|চৌদ্দ|পনেরো|ষোল|ষোলো|সতেরো)`

// compile readies one line of underage.txt. {age} stands for an age under 18
// and {end} for the end of a sentence.
func compile(line string) (*regexp.Regexp, error) {
	line = norm.NFKC.String(line)
	line = strings.NewReplacer("{age}", ages, "{end}", `(?:\.| \.|$)`).Replace(line)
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

func (l *lists) saysUnderage(text string) bool {
	s := sentence(text)
	match := func(list []*regexp.Regexp) bool {
		for _, re := range list {
			if re.MatchString(s) {
				return true
			}
		}
		return false
	}
	return match(l.underage) && !match(l.except)
}
