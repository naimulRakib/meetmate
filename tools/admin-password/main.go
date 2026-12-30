// Sets the admin password: go run ./tools/admin-password
// Only its Argon2id hash is written to .env.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"golang.org/x/term"

	"meetmate/internal/auth"
)

func main() {
	log.SetFlags(0)
	printOnly := flag.Bool("print", false, "print the .env line instead of writing it")
	flag.Parse()

	stdin := bufio.NewReader(os.Stdin)
	ask := func(prompt string) string {
		if term.IsTerminal(int(os.Stdin.Fd())) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			if err != nil {
				log.Fatal(err)
			}
			return string(b)
		}
		line, _ := stdin.ReadString('\n')
		return strings.TrimRight(line, "\r\n")
	}

	password := ask(fmt.Sprintf("New admin password (at least %d characters): ", auth.MinPassword))
	if len([]rune(password)) < auth.MinPassword {
		log.Fatalf("too short: use at least %d characters", auth.MinPassword)
	}
	if term.IsTerminal(int(os.Stdin.Fd())) && ask("Again: ") != password {
		log.Fatal("the two did not match")
	}
	line := "ADMIN_PASSWORD_HASH=" + auth.HashPassword(password)
	if *printOnly {
		fmt.Println(line)
		return
	}

	old, err := os.ReadFile(".env")
	if err != nil {
		log.Fatal("no .env here. Run go run ./tools/start once, from the project folder.")
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(old), "\n"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "ADMIN_PASSWORD_HASH=") {
			out = append(out, l)
		}
	}
	out = append(out, line)
	if err := os.WriteFile(".env", []byte(strings.Join(out, "\n")+"\n"), 0o600); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Saved to .env. Restart the server, then open http://127.0.0.1:8081")
}
