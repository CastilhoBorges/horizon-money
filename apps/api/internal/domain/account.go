package domain

import (
	"crypto/sha256"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Account limits (golden rule 12; accounts API design §6 and §7). Lengths count characters, never bytes.
const (
	MinEmailLength       = 3
	MaxEmailLength       = 254
	MaxDisplayNameLength = 100

	// MinPasswordLength follows NIST SP 800-63B-4 for a password that is the only factor.
	MinPasswordLength = 15
	MaxPasswordLength = 128

	MinTokenNameLength = 1
	MaxTokenNameLength = 50

	// SessionIdleLimit ends a session that has not been used for this long.
	SessionIdleLimit = 30 * 24 * time.Hour
	// SessionLifetime ends every session this long after it was created, used or not. It is also the
	// cookie's Max-Age, so the server never rewrites the cookie.
	SessionLifetime = 90 * 24 * time.Hour
	// SessionRefresh and TokenRefresh space out the writes that record a session's or a token's use.
	SessionRefresh = time.Hour
	TokenRefresh   = time.Minute

	// AccessTokenPrefix starts every personal access token, so a bearer token can be routed and a
	// leaked one recognized.
	AccessTokenPrefix = "hm_pat_"
)

// RateLimit allows Events per window Per (accounts API design §7).
type RateLimit struct {
	Events int
	Per    time.Duration
}

// The rate limits on the account use cases.
var (
	SignUpLimit          = RateLimit{Events: 5, Per: time.Hour}
	LogInLimit           = RateLimit{Events: 20, Per: 10 * time.Minute}
	LogInFailureLimit    = RateLimit{Events: 5, Per: 15 * time.Minute}
	PasswordFailureLimit = RateLimit{Events: 5, Per: 15 * time.Minute}
	TokenCreationLimit   = RateLimit{Events: 10, Per: time.Hour}
)

// NormalizeEmail trims the email and checks its shape: 3–254 characters, one @ with text on both sides,
// and no spaces or control characters. It keeps the letter case as typed; comparisons ignore it.
func NormalizeEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", ErrEmailInvalid
	}
	if n := utf8.RuneCountInString(s); n < MinEmailLength || n > MaxEmailLength {
		return "", ErrEmailInvalid
	}
	local, host, ok := strings.Cut(s, "@")
	if !ok || local == "" || host == "" || strings.Contains(host, "@") {
		return "", ErrEmailInvalid
	}
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", ErrEmailInvalid
	}
	return s, nil
}

// ValidateDisplayName checks a user's display name: storable text of 1–100 characters.
func ValidateDisplayName(s string) error {
	return validLength(s, 1, MaxDisplayNameLength, ErrDisplayNameLength)
}

// ValidatePassword checks a new password: 15–128 characters of any kind, with no composition rules.
func ValidatePassword(s string) error {
	if !utf8.ValidString(s) {
		return ErrInvalidText
	}
	return validLength(s, MinPasswordLength, MaxPasswordLength, ErrPasswordLength)
}

// ValidateTokenName checks a personal access token's name: storable text of 1–50 characters.
func ValidateTokenName(s string) error {
	return validLength(s, MinTokenNameLength, MaxTokenNameLength, ErrTokenNameLength)
}

// validLength checks storable text whose length in characters lies within min..max.
func validLength(s string, minLen, maxLen int, outside error) error {
	if err := validText(s); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(s); n < minLen || n > maxLen {
		return outside
	}
	return nil
}

// percentText is a percent with up to three integer digits and up to two decimals, such as "27.50".
var percentText = regexp.MustCompile(`^(\d{1,3})(?:\.(\d{1,2}))?$`)

// ParsePercent reads percent text such as "20" or "27.50" into basis points. It checks only the
// format; the range is the caller's rule.
func ParsePercent(s string) (BasisPoints, error) {
	m := percentText.FindStringSubmatch(s)
	if m == nil {
		return 0, ErrInvalidPercent
	}
	whole, _ := strconv.Atoi(m[1]) // the pattern guarantees digits
	hundredths := 0
	if m[2] != "" {
		hundredths, _ = strconv.Atoi((m[2] + "0")[:2])
	}
	return BasisPoints(whole*100 + hundredths), nil
}

// Validate checks the savings band: 0 ≤ min ≤ max ≤ 100%.
func (t SavingsTarget) Validate() error {
	if t.Min < 0 || t.Min > t.Max || t.Max > fullRate {
		return ErrSavingsTargetOutOfOrder
	}
	return nil
}

// TokenHash is the SHA-256 of a session token or a personal access token. Only the hash is stored, and
// lookups go by it. The tokens carry 128 random bits, so a fast hash is enough.
func TokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// IsAccessToken reports whether a bearer token is a personal access token.
func IsAccessToken(token string) bool {
	return strings.HasPrefix(token, AccessTokenPrefix) && len(token) > len(AccessTokenPrefix)
}

// Session is a signed-in browser. Its token is never kept; only its hash is stored.
type Session struct {
	ID         ID
	UserID     ID
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// ActiveAt reports whether the session is still valid at now: used within the idle limit and younger
// than its lifetime.
func (s Session) ActiveAt(now time.Time) bool {
	return now.Before(s.LastSeenAt.Add(SessionIdleLimit)) && now.Before(s.CreatedAt.Add(SessionLifetime))
}

// StaleAt reports whether the session's last use is old enough to record again.
func (s Session) StaleAt(now time.Time) bool { return now.Sub(s.LastSeenAt) >= SessionRefresh }

// AccessToken is a named personal access token. Its value is shown once and never kept.
type AccessToken struct {
	ID         ID
	UserID     ID
	Name       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// StaleAt reports whether the token's last use is unrecorded or old enough to record again.
func (t AccessToken) StaleAt(now time.Time) bool {
	return t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= TokenRefresh
}
