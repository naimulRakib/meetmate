// Package config reads settings from .env and the environment.
package config

import (
	"bufio"
	"errors"
	"net"
	"os"
	"strings"

	"meetmate/internal/hours"
)

type SMTP struct{ Host, Port, User, Password, From string }

type Config struct {
	Dev          bool
	Listen       string // address to listen on
	Origin       string // the public URL users open
	DBPath       string
	WebDir       string
	HMACKey      []byte
	SMTP         SMTP
	TrustProxy   bool // read the client IP from X-Forwarded-For
	FilterDir    string
	AdminAddr    string
	AdminHash    string // Argon2id; empty means the admin server is off
	Hours        hours.Hours
	Operator     string // who runs this MeetMate, shown to users
	Contact      string // their email address
	DailyBackup  bool   // copy the database once a day
	TestLogin    bool   // enter without a mail: dev mode only
	Cell         int    // which cell this is, from 0
	Cells        int    // how many there are; 1 is an ordinary single server
	CellURL      string // where the page opens its chat connection; empty is the page's own address
	FrontAddr    string // the front door's address, for its Origin in dev mode
	CookieDomain string // shares the cookie with cells on subdomains
	Pprof        string // profiling address: dev mode on 127.0.0.1 only
}

// Load reads path (if it exists), lets real environment variables win, and
// applies the production rules.
func Load(path string) (Config, error) { return load(path, From) }

func load[C any](path string, build func(get func(string) string) (C, error)) (C, error) {
	var none C
	file := map[string]string{}
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
			if ok && !strings.HasPrefix(k, "#") {
				file[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		if err := sc.Err(); err != nil {
			return none, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return none, err
	}
	return build(func(k string) string {
		if v, ok := os.LookupEnv(k); ok {
			return v
		}
		return file[k]
	})
}

// From builds a Config out of a lookup function.
func From(get func(string) string) (Config, error) {
	or := func(k, def string) string {
		if v := get(k); v != "" {
			return v
		}
		return def
	}
	c := Config{
		Dev:         get("MEETMATE_DEV") == "1",
		Listen:      or("LISTEN_ADDR", ":8080"),
		Origin:      strings.TrimRight(get("APP_ORIGIN"), "/"),
		DBPath:      or("DB_PATH", "./data/meetmate.db"),
		WebDir:      or("WEB_DIR", "./web/dist"),
		HMACKey:     []byte(get("EMAIL_HMAC_KEY")),
		TrustProxy:  get("TRUST_PROXY") == "1",
		FilterDir:   or("FILTER_DIR", "./config/filter"),
		AdminAddr:   or("ADMIN_ADDR", "127.0.0.1:8081"),
		AdminHash:   get("ADMIN_PASSWORD_HASH"),
		Operator:    get("OPERATOR_NAME"),
		Contact:     get("CONTACT_EMAIL"),
		Pprof:       get("PPROF_ADDR"),
		TestLogin:   get("TEST_LOGIN") == "1",
		DailyBackup: get("DAILY_BACKUP") == "1",
		SMTP: SMTP{
			Host: get("SMTP_HOST"), Port: or("SMTP_PORT", "587"),
			User: get("SMTP_USER"), Password: get("SMTP_PASSWORD"), From: get("SMTP_FROM"),
		},
	}
	var err error
	if c.Hours, err = hours.Parse(get("OPEN_HOURS"), get("OPEN_TIMEZONE")); err != nil {
		return c, err
	}
	if len(c.HMACKey) < 32 {
		return c, errors.New("EMAIL_HMAC_KEY is missing or shorter than 32 characters; set it in .env")
	}
	if err := c.cells(get); err != nil {
		return c, err
	}
	if c.Pprof != "" {
		// Profiles show the insides of a running server.
		if host, _, err := net.SplitHostPort(c.Pprof); !c.Dev || err != nil || host != "127.0.0.1" {
			return c, errors.New("PPROF_ADDR works only in dev mode and only on 127.0.0.1")
		}
	}
	if c.Dev && strings.HasPrefix(c.Origin, "https://") {
		// Dev mode prints codes and relaxes the cookie.
		return c, errors.New("MEETMATE_DEV=1 is only for your own computer: remove it, or remove the https APP_ORIGIN")
	}
	if c.TestLogin && !c.Dev {
		return c, errors.New("TEST_LOGIN=1 lets anyone in without a university mail: it works only with MEETMATE_DEV=1")
	}
	if !c.Dev {
		if strings.TrimSpace(c.Operator) == "" || strings.TrimSpace(c.Contact) == "" {
			return c, errors.New("set OPERATOR_NAME and CONTACT_EMAIL in .env: people must know who runs this and how to reach them")
		}
		if c.SMTP.Host == "" || c.SMTP.From == "" {
			return c, errors.New("no real email sender: set SMTP_HOST and SMTP_FROM, or use MEETMATE_DEV=1 on your own computer")
		}
		if !strings.HasPrefix(c.Origin, "https://") {
			return c, errors.New("APP_ORIGIN must be an https:// URL outside dev mode")
		}
	}
	return c, nil
}

// Port is the port part of the listen address.
func (c Config) Port() string {
	_, p, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return "8080"
	}
	return p
}

// LANAddresses returns this computer's private IPv4 addresses.
func LANAddresses() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip := n.IP.To4(); ip != nil && ip.IsPrivate() {
				out = append(out, ip.String())
			}
		}
	}
	return out
}

// AllowedOrigins lists the Origin values accepted for requests and WebSockets.
func (c Config) AllowedOrigins() map[string]bool {
	m := map[string]bool{}
	if c.Origin != "" {
		m[c.Origin] = true
	}
	if c.Dev {
		for _, h := range append([]string{"localhost", "127.0.0.1"}, LANAddresses()...) {
			m["http://"+net.JoinHostPort(h, c.Port())] = true
			if _, port, err := net.SplitHostPort(c.FrontAddr); err == nil {
				m["http://"+net.JoinHostPort(h, port)] = true
			}
		}
	}
	return m
}
