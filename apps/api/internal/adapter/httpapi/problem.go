package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// Problem is an RFC 9457 problem detail with a stable code clients translate (spec §6).
type Problem struct { //nolint:errname // RFC 9457 names it a problem, and the name shows in the OpenAPI document
	Type   string          `json:"type" doc:"Always about:blank; the code says what went wrong."`
	Title  string          `json:"title" doc:"The HTTP status text."`
	Status int             `json:"status" doc:"The HTTP status."`
	Code   string          `json:"code" doc:"Stable error code, such as movement.amount_not_positive." example:"workspace.not_found"`
	Errors []ProblemDetail `json:"errors,omitempty" doc:"What exactly was refused, when there is more to say."`

	headers http.Header
}

// ProblemDetail points at one refused part of a request or one record in the way.
type ProblemDetail struct {
	Location string `json:"location,omitempty" doc:"Where: a request field (body.name) or a record (movements/<id>)."`
	Message  string `json:"message,omitempty" doc:"What: a validation message, or the record's date."`
}

func (p *Problem) Error() string { return p.Code }

// GetStatus is the HTTP status Huma writes.
func (p *Problem) GetStatus() int { return p.Status }

// GetHeaders are the headers Huma sends with the problem, such as Retry-After.
func (p *Problem) GetHeaders() http.Header { return p.headers }

// ContentType makes every problem application/problem+json.
func (p *Problem) ContentType(string) string { return "application/problem+json" }

func newProblem(status int, code string) *Problem {
	return &Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code}
}

// Codes whose status is not the 422 every other broken rule gets.
var codeStatus = map[string]int{
	domain.ErrInvalidID.Code:      http.StatusBadRequest,
	domain.ErrInvalidDate.Code:    http.StatusBadRequest,
	domain.ErrInvalidMonth.Code:   http.StatusBadRequest,
	domain.ErrInvalidYear.Code:    http.StatusBadRequest,
	domain.ErrInvalidAmount.Code:  http.StatusBadRequest,
	domain.ErrInvalidPercent.Code: http.StatusBadRequest,

	domain.ErrInvalidCredentials.Code: http.StatusUnauthorized,
	domain.ErrSignUpDisabled.Code:     http.StatusForbidden,
	domain.ErrRateLimited.Code:        http.StatusTooManyRequests,

	domain.ErrWorkspaceNotFound.Code: http.StatusNotFound,
	domain.ErrMovementNotFound.Code:  http.StatusNotFound,
	domain.ErrTransferNotFound.Code:  http.StatusNotFound,
	domain.ErrTagNotFound.Code:       http.StatusNotFound,
	domain.ErrTokenNotFound.Code:     http.StatusNotFound,
	domain.ErrUserNotFound.Code:      http.StatusNotFound,

	domain.ErrTagNameTaken.Code:          http.StatusConflict,
	domain.ErrEmailTaken.Code:            http.StatusConflict,
	domain.ErrWorkspaceHasTransfers.Code: http.StatusConflict,
	domain.ErrCurrencyFrozen.Code:        http.StatusConflict,
	domain.ErrDataBeforeStart.Code:       http.StatusConflict,
}

// StatusOf is the HTTP status of an error a use case returned: the status of its domain code, or 500
// for anything unexpected.
func StatusOf(err error) int {
	rule, ok := errors.AsType[*domain.Error](err)
	if !ok {
		return http.StatusInternalServerError
	}
	if status, ok := codeStatus[rule.Code]; ok {
		return status
	}
	return http.StatusUnprocessableEntity
}

// problemFrom turns a use case's error into the problem a handler returns. An unexpected error says
// nothing about itself: it was logged where it happened.
func problemFrom(err error) error {
	rule, ok := errors.AsType[*domain.Error](err)
	if !ok {
		return newProblem(http.StatusInternalServerError, "internal")
	}
	p := newProblem(StatusOf(err), rule.Code)
	if limited, ok := errors.AsType[*app.RateLimitedError](err); ok {
		p.headers = http.Header{"Retry-After": {strconv.Itoa(int(limited.Wait.Seconds()))}}
	}
	if before, ok := errors.AsType[*app.DataBeforeStartError](err); ok {
		for _, item := range before.Items {
			p.Errors = append(p.Errors, ProblemDetail{Location: item.Kind + "s/" + item.ID.String(), Message: item.Date.String()})
		}
	}
	return p
}

// Codes of the problems Huma raises itself, by status.
var humaCodes = map[int]string{
	http.StatusUnauthorized:          "auth.unauthenticated",
	http.StatusNotFound:              "route.not_found",
	http.StatusMethodNotAllowed:      "route.method_not_allowed",
	http.StatusNotAcceptable:         "request.not_acceptable",
	http.StatusRequestEntityTooLarge: "request.too_large",
	http.StatusUnsupportedMediaType:  "request.unsupported_media_type",
	http.StatusInternalServerError:   "internal",
}

var humaErrorsOnce sync.Once

// useProblems makes Huma write its own errors (schema validation, unreadable bodies, the refused caller)
// as Problems. A request that breaks the schema is a 400 request.invalid, with what was refused.
func useProblems() {
	humaErrorsOnce.Do(func() {
		huma.NewError = func(status int, _ string, errs ...error) huma.StatusError {
			code, ok := humaCodes[status]
			if !ok {
				status, code = http.StatusBadRequest, "request.invalid"
			}
			p := newProblem(status, code)
			if code != "request.invalid" {
				return p
			}
			for _, err := range errs {
				var detailer huma.ErrorDetailer
				if errors.As(err, &detailer) {
					d := detailer.ErrorDetail()
					p.Errors = append(p.Errors, ProblemDetail{Location: d.Location, Message: d.Message})
				}
			}
			return p
		}
	})
}
