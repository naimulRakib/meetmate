// Package campus turns a university email address into a campus id.
package campus

import (
	"regexp"
	"strings"
)

var bdDomain = regexp.MustCompile(`(?:^|\.)([a-z0-9-]+)\.(ac|edu)\.bd$`)

// Universities outside .ac.bd / .edu.bd. Subdomains are accepted too.
var extra = []string{
	"northsouth.edu", "aiub.edu", "ewubd.edu", "aust.edu",
	"sust.edu", "juniv.edu", "iubat.edu", "iut-dhaka.edu",
}

var (
	localPart  = regexp.MustCompile(`^[a-z0-9._%+-]{1,64}$`)
	domainPart = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)
)

// Normalize lowercases and trims an email address.
func Normalize(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// FromDomain returns the campus id for a mail domain: the registrable part,
// so ugrad.cse.buet.ac.bd and buet.ac.bd are both buet.ac.bd.
func FromDomain(domain string) (string, bool) {
	if len(domain) > 253 || !domainPart.MatchString(domain) {
		return "", false
	}
	if m := bdDomain.FindStringSubmatch(domain); m != nil {
		return m[1] + "." + m[2] + ".bd", true
	}
	for _, d := range extra {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return d, true
		}
	}
	return "", false
}

// Parse normalizes an address and returns it with its campus id. The domain is
// the part after the last "@". Anything from the first "+" of the local part is
// dropped, so aliases of one mailbox are one person; the code goes to the plain
// address. Dots stay: they can name different mailboxes.
func Parse(email string) (address, id string, ok bool) {
	address = Normalize(email)
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return "", "", false
	}
	local, domain := address[:at], address[at+1:]
	local, _, _ = strings.Cut(local, "+")
	if !localPart.MatchString(local) {
		return "", "", false
	}
	id, ok = FromDomain(domain)
	if !ok {
		return "", "", false
	}
	return local + "@" + domain, id, true
}

// Campuses known by the letters in front of their domain, and those that are not.
var (
	byLetters = strings.Fields(`buet.ac.bd kuet.ac.bd ruet.ac.bd cuet.ac.bd duet.ac.bd du.ac.bd ru.ac.bd cu.ac.bd ku.ac.bd
		bau.edu.bd sau.edu.bd bup.edu.bd mist.ac.bd pstu.ac.bd hstu.ac.bd mbstu.ac.bd nstu.edu.bd just.edu.bd
		bracu.ac.bd iub.edu.bd uiu.ac.bd ulab.edu.bd aiub.edu aust.edu sust.edu iubat.edu`)
	names = map[string]string{
		"jnu.ac.bd": "JnU", "juniv.edu": "JU", "northsouth.edu": "NSU", "ewubd.edu": "EWU", "iut-dhaka.edu": "IUT",
		"daffodilvarsity.edu.bd": "Daffodil", "test.invalid": "Test campus",
	}
)

func init() {
	for _, d := range byLetters {
		letters, _, _ := strings.Cut(d, ".")
		names[d] = strings.ToUpper(letters)
	}
}

// Name is the short name people know a campus by. For one not listed it is the
// domain: two universities can share the same letters (bu.ac.bd and bu.edu.bd).
func Name(id string) string {
	if n := names[id]; n != "" {
		return n
	}
	return id
}
