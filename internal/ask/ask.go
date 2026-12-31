// Package ask holds the rapid-fire questions of the game. A client sends only a
// number, so a question can never carry someone's own words. The page builds in the
// same file.
//
// A number is the category, from 1, times 100, plus the place in it, from 1. Add new
// questions and categories at the end, so that numbers keep their meaning.
package ask

import (
	_ "embed"
	"encoding/json"
)

// Skip is sent instead of an answer.
const Skip = 1

//go:embed questions.json
var file []byte

var list = func() (l []struct {
	Key, Bn, En string
	Ask         [][2]string // Bangla, English
}) {
	if err := json.Unmarshal(file, &l); err != nil {
		panic("questions.json: " + err.Error())
	}
	return l
}()

// Text is what a number stands for, in Bangla as in most chats, for a report.
// It is empty for a number that means nothing.
func Text(n int) string {
	if n == Skip {
		return "[skipped the question]"
	}
	c, i := n/100-1, n%100-1
	if n < 0 || c < 0 || c >= len(list) || i < 0 || i >= len(list[c].Ask) {
		return ""
	}
	return "[game, " + list[c].En + "] " + list[c].Ask[i][0]
}
