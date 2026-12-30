package config

import "testing"

func TestProductionRules(t *testing.T) {
	key := "0123456789012345678901234567890123456789"
	load := func(m map[string]string) error {
		_, err := From(func(k string) string { return m[k] })
		return err
	}
	if load(map[string]string{"MEETMATE_DEV": "1", "EMAIL_HMAC_KEY": key}) != nil {
		t.Error("dev mode with a key must start")
	}
	for name, m := range map[string]map[string]string{
		"no key":    {"MEETMATE_DEV": "1"},
		"no sender": {"EMAIL_HMAC_KEY": key, "APP_ORIGIN": "https://x.example"},
		"test login": {"EMAIL_HMAC_KEY": key, "SMTP_HOST": "h", "SMTP_FROM": "f", "APP_ORIGIN": "https://x.example",
			"OPERATOR_NAME": "o", "CONTACT_EMAIL": "c", "TEST_LOGIN": "1"},
		"public dev": {"MEETMATE_DEV": "1", "EMAIL_HMAC_KEY": key, "APP_ORIGIN": "https://x.example"},
		"http":       {"EMAIL_HMAC_KEY": key, "SMTP_HOST": "h", "SMTP_FROM": "f", "APP_ORIGIN": "http://x.example"},
	} {
		if load(m) == nil {
			t.Errorf("%s: must refuse to start", name)
		}
	}
	full := map[string]string{"EMAIL_HMAC_KEY": key, "SMTP_HOST": "h", "SMTP_FROM": "f", "APP_ORIGIN": "https://x.example/",
		"OPERATOR_NAME": "An Operator", "CONTACT_EMAIL": "help@x.example"}
	for _, name := range []string{"OPERATOR_NAME", "CONTACT_EMAIL"} {
		kept := full[name]
		full[name] = " "
		if load(full) == nil {
			t.Error("must refuse to start without", name)
		}
		full[name] = kept
	}
	prod, err := From(func(k string) string { return full[k] })
	if err != nil || len(prod.AllowedOrigins()) != 1 || !prod.AllowedOrigins()["https://x.example"] {
		t.Error("production allows only APP_ORIGIN", prod.AllowedOrigins(), err)
	}
}

func TestPprofOnlyLocalDev(t *testing.T) {
	load := func(dev, addr string) error {
		origin := "https://x.example"
		if dev == "1" {
			origin = "" // the two together are refused for their own reason
		}
		_, err := From(func(k string) string {
			return map[string]string{"MEETMATE_DEV": dev, "PPROF_ADDR": addr, "EMAIL_HMAC_KEY": "0123456789012345678901234567890123456789",
				"SMTP_HOST": "h", "SMTP_FROM": "f", "APP_ORIGIN": origin, "OPERATOR_NAME": "o", "CONTACT_EMAIL": "c@x.example"}[k]
		})
		return err
	}
	if load("1", "127.0.0.1:6060") != nil {
		t.Error("local dev profiling refused")
	}
	for _, c := range [][2]string{{"", "127.0.0.1:6060"}, {"1", ":6060"}, {"1", "0.0.0.0:6060"}, {"1", "192.168.0.2:6060"}, {"1", "localhost:6060"}} {
		if load(c[0], c[1]) == nil {
			t.Error("pprof allowed", c)
		}
	}
}
