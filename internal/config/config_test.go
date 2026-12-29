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
		"http":      {"EMAIL_HMAC_KEY": key, "SMTP_HOST": "h", "SMTP_FROM": "f", "APP_ORIGIN": "http://x.example"},
	} {
		if load(m) == nil {
			t.Errorf("%s: must refuse to start", name)
		}
	}
	prod, err := From(func(k string) string {
		return map[string]string{"EMAIL_HMAC_KEY": key, "SMTP_HOST": "h", "SMTP_FROM": "f", "APP_ORIGIN": "https://x.example/"}[k]
	})
	if err != nil || len(prod.AllowedOrigins()) != 1 || !prod.AllowedOrigins()["https://x.example"] {
		t.Error("production allows only APP_ORIGIN", prod.AllowedOrigins(), err)
	}
}
