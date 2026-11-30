// Package config reads the process configuration from environment variables (12-factor).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Config is the process configuration. Business parameters never live here: they are typed columns in
// the database.
type Config struct {
	Port     int
	LogLevel slog.Level
	// DatabaseURL is the Postgres connection string. serve and migrate require it; healthcheck does not.
	DatabaseURL string

	// SignUpEnabled lets new people create accounts. Self-hosters turn it off once theirs exist.
	SignUpEnabled bool
	// CookieSecure marks the session cookie Secure. It is off only for plain-HTTP installs.
	CookieSecure bool
	// TrustedProxies are the proxies whose X-Forwarded-For names the client's address.
	TrustedProxies []netip.Prefix
	// AppBaseURL is the install's public origin, with no trailing slash, such as https://money.example.
	AppBaseURL string
}

// Load builds a Config from getenv, applying defaults and rejecting invalid values.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{Port: 8080, LogLevel: slog.LevelInfo, DatabaseURL: getenv("DATABASE_URL")}
	var errs []error

	if raw := getenv("PORT"); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, fmt.Errorf("PORT must be a number between 1 and 65535, got %q", raw))
		} else {
			cfg.Port = port
		}
	}

	if raw := getenv("LOG_LEVEL"); raw != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(strings.ToUpper(raw))); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL must be debug, info, warn or error, got %q", raw))
		}
	}

	var err error
	if cfg.SignUpEnabled, err = boolean(getenv, "SIGNUP_ENABLED"); err != nil {
		errs = append(errs, err)
	}
	if cfg.CookieSecure, err = boolean(getenv, "COOKIE_SECURE"); err != nil {
		errs = append(errs, err)
	}
	if cfg.TrustedProxies, err = proxies(getenv("TRUSTED_PROXIES")); err != nil {
		errs = append(errs, err)
	}
	if cfg.AppBaseURL, err = baseURL(getenv("APP_BASE_URL"), cfg.Port); err != nil {
		errs = append(errs, err)
	} else if err := cookieMatchesURL(cfg.CookieSecure, cfg.AppBaseURL); err != nil {
		errs = append(errs, err)
	}

	return cfg, errors.Join(errs...)
}

// boolean reads a variable that defaults to true.
func boolean(getenv func(string) string, key string) (bool, error) {
	raw := getenv(key)
	if raw == "" {
		return true, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return true, fmt.Errorf("%s must be true or false, got %q", key, raw)
	}
	return v, nil
}

// proxies reads a comma-separated list of CIDRs and single addresses.
func proxies(raw string) ([]netip.Prefix, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.TrimSpace(item)
		if prefix, err := netip.ParsePrefix(item); err == nil {
			out = append(out, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES must list IP addresses or CIDRs separated by commas, got %q", item)
		}
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

// baseURL reads the public origin: http or https, a host, and nothing after it but an optional slash.
// It defaults to http://localhost:<port>.
func baseURL(raw string, port int) (string, error) {
	if raw == "" {
		return "http://localhost:" + strconv.Itoa(port), nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("APP_BASE_URL must be an http or https origin such as https://money.example.com, got %q", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

// cookieMatchesURL refuses a cookie setting the public URL contradicts: an https install whose session
// cookie is not Secure, or a plain-HTTP install whose browsers would drop a Secure cookie and fail every
// log-in. Loopback addresses are exempt, since browsers treat them as secure either way.
func cookieMatchesURL(secure bool, base string) error {
	u, _ := url.Parse(base) // baseURL already checked it
	if isLoopback(u.Hostname()) {
		return nil
	}
	if u.Scheme == "https" && !secure {
		return errors.New("COOKIE_SECURE=false sends the session cookie without Secure on an https APP_BASE_URL; remove it")
	}
	if u.Scheme == "http" && secure {
		return errors.New("APP_BASE_URL is plain http, where browsers drop the Secure session cookie; " +
			"serve it over https, or set COOKIE_SECURE=false for a plain-HTTP install")
	}
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}
