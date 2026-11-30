package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

// incomingRequestID is what a client may send as X-Request-Id; anything else is replaced.
var incomingRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type requestInfoKey struct{}

// requestInfo is what the inner handlers learn about a request for its access line.
type requestInfo struct {
	route  string
	userID string
}

func requestInfoOf(ctx context.Context) *requestInfo {
	if info, ok := ctx.Value(requestInfoKey{}).(*requestInfo); ok {
		return info
	}
	return &requestInfo{}
}

// observe gives every request an id, carried in the context and returned in X-Request-Id, and logs one
// http.request.served line when it ends, with ids only.
func observe(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-Id")
		if !incomingRequestID.MatchString(id) {
			id = newRequestID()
		}
		info := &requestInfo{route: "unmatched"}
		ctx := logging.WithRequestID(context.WithValue(r.Context(), requestInfoKey{}, info), id)
		w.Header().Set("X-Request-Id", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")

		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r.WithContext(ctx))

		attrs := []slog.Attr{
			slog.String("method", r.Method),
			slog.String("route", info.route),
			slog.Int("status", sw.status),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		}
		if info.userID != "" {
			attrs = append(attrs, slog.String("user_id", info.userID))
		}
		logger.LogAttrs(ctx, slog.LevelInfo, "http.request.served", attrs...)
	})
}

// Route names a handler outside the Huma API, such as an account page, for the access line.
func Route(route string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestInfoOf(r.Context()).route = route
		h.ServeHTTP(w, r)
	})
}

// NoteCaller puts the signed-in user's id on the request's access line, for handlers outside the Huma
// API.
func NoteCaller(r *http.Request, userID domain.ID) {
	requestInfoOf(r.Context()).userID = userID.String()
}

func newRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return hex.EncodeToString(b)
}

// statusWriter remembers the status a handler wrote.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.status, w.wroteHeader = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
