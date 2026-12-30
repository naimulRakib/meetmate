package chat

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxChars = 1000

var (
	link = regexp.MustCompile(`(?i)(https?://|www\.|\bt\.me/|[a-z0-9-]+\.(com|net|org|edu|bd|io|me|co|info|xyz|app|link|ly|gg|tv|in|uk|ai|dev|site|online|shop|live|page)\b)`)
	// A run of digits with the separators people put inside phone numbers.
	digitRun = regexp.MustCompile(`\+?[0-9](?:[0-9\s\-().,_/*]*[0-9])?`)
	bdMobile = regexp.MustCompile(`01[3-9][0-9]{8}`)
)

// asciiDigits turns Bangla and other decimal digits into 0-9 and drops
// invisible characters used to split a number or link.
func asciiDigits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r):
			return -1
		case r >= '০' && r <= '৯':
			return '0' + r - '০'
		case r >= '０' && r <= '９': // full-width
			return '0' + r - '０'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r == '．' || r == '。':
			return '.'
		}
		return r
	}, s)
}

func hasPhone(s string) bool {
	for _, run := range digitRun.FindAllString(s, -1) {
		var d strings.Builder
		for _, r := range run {
			if r >= '0' && r <= '9' {
				d.WriteRune(r)
			}
		}
		n := d.String()
		if bdMobile.MatchString(n) || len(n) >= 11 || (strings.HasPrefix(run, "+") && len(n) >= 8) {
			return true
		}
	}
	return false
}

// blank reports whether nothing in s can be seen. Some characters count as
// letters or symbols but draw nothing.
func blank(s string) bool {
	for _, r := range s {
		switch r {
		case '\u115f', '\u1160', '\u3164', '\uffa0', '\u2800':
			continue
		}
		if !unicode.IsSpace(r) && !unicode.In(r, unicode.C, unicode.M) {
			return false
		}
	}
	return true
}

// check returns why a message may not be sent, or "" when it may.
func check(text string) string {
	if !utf8.ValidString(text) || blank(text) {
		return "empty"
	}
	if utf8.RuneCountInString(text) > maxChars {
		return "long"
	}
	s := asciiDigits(text)
	if link.MatchString(s) {
		return "link"
	}
	if hasPhone(s) {
		return "phone"
	}
	return ""
}
