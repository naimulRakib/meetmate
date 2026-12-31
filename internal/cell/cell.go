// Package cell divides people over independent servers. Each cell is a whole
// MeetMate with its own database, matcher and chats, and strangers only meet
// inside their cell, so cells never talk to each other and adding one adds
// capacity.
//
// A person's cell follows from their pass key alone. The same address therefore
// always lands in the same cell, which keeps its bans, blocks and reports true.
package cell

import (
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// Buckets is how many groups people fall in; a cell holds many of them.
const Buckets = 1 << 16

// Max keeps cells about evenly full.
const Max = 1024

// Bucket of a pass key.
func Bucket(passKey []byte) int { return int(binary.BigEndian.Uint16(passKey)) }

// Of says which of n cells a pass key belongs to.
func Of(passKey []byte, n int) int {
	if n <= 1 {
		return 0
	}
	return Bucket(passKey) % n
}

// Tag puts the bucket in front of a session token, so a request can be sent to
// the right cell without asking a database. It says nothing about the address.
func Tag(passKey []byte, token string) string {
	return hex.EncodeToString(passKey[:2]) + "." + token
}

// FromToken reads the cell back from a tagged token. A changed tag only leads to
// a cell that does not know the token.
func FromToken(token string, n int) (int, bool) {
	tag, _, ok := strings.Cut(token, ".")
	b, err := hex.DecodeString(tag)
	if !ok || err != nil || len(b) != 2 {
		return 0, false
	}
	return Of(b, n), true
}
