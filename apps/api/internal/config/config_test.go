package config_test

import (
	"log/slog"
	"net/netip"
	"slices"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/config"
)

const (
	portKey     = "PORT"
	logLevelKey = "LOG_LEVEL"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadAppliesDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(nil))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 8080 {
		t.Errorf("Port = %d, want 8080", cfg.Port)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want INFO", cfg.LogLevel)
	}
}

func TestLoadReadsEnvironment(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(map[string]string{portKey: "9090", logLevelKey: "debug"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 9090 {
		t.Errorf("Port = %d, want 9090", cfg.Port)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want DEBUG", cfg.LogLevel)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	cases := map[string]map[string]string{
		"port not a number": {portKey: "abc"},
		"port out of range": {portKey: "70000"},
		"port zero":         {portKey: "0"},
		"unknown log level": {logLevelKey: "loud"},
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := config.Load(env(values)); err == nil {
				t.Fatalf("Load(%v) error = nil, want an error", values)
			}
		})
	}
}

func TestLoadReadsDatabaseURL(t *testing.T) {
	t.Parallel()

	url := "postgres://horizon@localhost:5432/horizon?sslmode=disable"
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": url}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != url {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, url)
	}
}

const (
	signupKey  = "SIGNUP_ENABLED"
	secureKey  = "COOKIE_SECURE"
	proxiesKey = "TRUSTED_PROXIES"
	baseURLKey = "APP_BASE_URL"
	publicURL  = "https://money.example.test"
	off        = "false"
)

func TestLoadAppliesAccountDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(map[string]string{portKey: "9090"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.SignUpEnabled {
		t.Error("SignUpEnabled = false, want true by default")
	}
	if !cfg.CookieSecure {
		t.Error("CookieSecure = false, want true by default")
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("TrustedProxies = %v, want none by default", cfg.TrustedProxies)
	}
	if cfg.AppBaseURL != "http://localhost:9090" {
		t.Errorf("AppBaseURL = %q, want http://localhost:9090 (it follows PORT)", cfg.AppBaseURL)
	}
}

func TestLoadReadsAccountSettings(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(map[string]string{
		signupKey:  off,
		proxiesKey: " 10.0.0.0/8, 127.0.0.1 ,::1",
		baseURLKey: publicURL + "/",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.SignUpEnabled {
		t.Error("SignUpEnabled = true, want false")
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("::1/128"),
	}
	if !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
	if cfg.AppBaseURL != publicURL {
		t.Errorf("AppBaseURL = %q, want %q without the trailing slash", cfg.AppBaseURL, publicURL)
	}
}

func TestLoadRejectsInvalidAccountSettings(t *testing.T) {
	t.Parallel()

	cases := map[string]map[string]string{
		"sign-up not a boolean":         {signupKey: "maybe"},
		"cookie setting not a boolean":  {secureKey: "yes"},
		"a proxy that is not an IP":     {proxiesKey: "proxy.local"},
		"a proxy prefix out of range":   {proxiesKey: "10.0.0.0/33"},
		"an empty proxy in the list":    {proxiesKey: "10.0.0.1,,10.0.0.2"},
		"a base URL without a scheme":   {baseURLKey: "money.example.test"},
		"a base URL of another scheme":  {baseURLKey: "ftp://money.example.test"},
		"a base URL without a host":     {baseURLKey: "https://"},
		"a base URL with a path":        {baseURLKey: publicURL + "/money"},
		"a base URL with a query":       {baseURLKey: publicURL + "?a=1"},
		"an https URL, insecure cookie": {baseURLKey: publicURL, secureKey: off},
		"plain HTTP on the LAN, secure cookie": {
			baseURLKey: "http://192.168.1.10:8080",
		},
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := config.Load(env(values)); err == nil {
				t.Fatalf("Load(%v) error = nil, want an error", values)
			}
		})
	}
}

func TestLoadMatchesTheCookieToTheBaseURL(t *testing.T) {
	t.Parallel()

	cases := map[string]map[string]string{
		"https with a secure cookie":           {baseURLKey: publicURL},
		"plain HTTP on the LAN, plain cookie":  {baseURLKey: "http://192.168.1.10:8080", secureKey: off},
		"localhost with a plain cookie":        {baseURLKey: "http://localhost:8080", secureKey: off},
		"localhost with a secure cookie":       {baseURLKey: "http://localhost:8080"},
		"127.0.0.1 with a plain cookie":        {baseURLKey: "http://127.0.0.1:8080", secureKey: off},
		"the IPv6 loopback with a safe cookie": {baseURLKey: "http://[::1]:8080"},
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := config.Load(env(values)); err != nil {
				t.Fatalf("Load(%v) error = %v", values, err)
			}
		})
	}
}
