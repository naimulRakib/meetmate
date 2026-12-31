package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"meetmate/internal/cell"
)

func (c *Config) cells(get func(string) string) error {
	c.Cells = 1
	if v := get("CELLS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > cell.Max {
			return fmt.Errorf("CELLS must be 1 to %d", cell.Max)
		}
		c.Cells = n
	}
	if v := get("CELL"); v != "" || c.Cells > 1 {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n >= c.Cells {
			return fmt.Errorf("CELL must be 0 to %d, a different one for each cell", c.Cells-1)
		}
		c.Cell = n
	}
	c.FrontAddr = get("FRONT_ADDR")
	c.CookieDomain = get("COOKIE_DOMAIN")
	if v := strings.TrimRight(get("CELL_URL"), "/"); v != "" {
		if err := socketURL(v, c.Dev); err != nil {
			return fmt.Errorf("CELL_URL: %w", err)
		}
		c.CellURL = v
	}
	return nil
}

func socketURL(v string, dev bool) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.Path != "" || strings.ContainsAny(v, " ;,'") {
		return errors.New("must look like wss://c0.example.com")
	}
	if u.Scheme != "wss" && !(dev && u.Scheme == "ws") {
		return errors.New("must start with wss:// outside dev mode")
	}
	return nil
}

// Front is what the front door needs to know. It has no database.
type Front struct {
	Listen     string
	WebDir     string
	HMACKey    []byte
	TrustProxy bool
	Cells      []*url.URL // private addresses, in the order of their numbers
	Sockets    []string   // public chat addresses the page may use
}

func LoadFront(path string) (Front, error) { return load(path, FrontFrom) }

func FrontFrom(get func(string) string) (Front, error) {
	f := Front{Listen: get("FRONT_ADDR"), WebDir: get("WEB_DIR"), HMACKey: []byte(get("EMAIL_HMAC_KEY")), TrustProxy: get("TRUST_PROXY") == "1"}
	if f.Listen == "" {
		f.Listen = ":8080"
	}
	if f.WebDir == "" {
		f.WebDir = "./web/dist"
	}
	if len(f.HMACKey) < 32 {
		return f, errors.New("EMAIL_HMAC_KEY is missing or shorter than 32 characters; it must be the same as in every cell")
	}
	for _, v := range strings.Fields(strings.ReplaceAll(get("CELL_ADDRS"), ",", " ")) {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return f, fmt.Errorf("CELL_ADDRS: %q is not an http address", v)
		}
		f.Cells = append(f.Cells, u)
	}
	if len(f.Cells) == 0 || len(f.Cells) > cell.Max {
		return f, errors.New("CELL_ADDRS must list the address of every cell, starting with cell 0")
	}
	for _, v := range strings.Fields(strings.ReplaceAll(get("CELL_SOCKETS"), ",", " ")) {
		// A star covers all subdomains, so the header stays short: wss://*.example.com
		if err := socketURL(v, get("MEETMATE_DEV") == "1"); err != nil {
			return f, fmt.Errorf("CELL_SOCKETS: %w", err)
		}
		f.Sockets = append(f.Sockets, v)
	}
	return f, nil
}
