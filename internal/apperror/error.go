package apperror

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/go-playground/validator/v10"
)

// Machine-readable error codes returned to clients.
const (
	CodeBadRequest   = "BAD_REQUEST"
	CodeValidation   = "VALIDATION_ERROR"
	CodeUnauthorized = "UNAUTHORIZED"
	CodeForbidden    = "FORBIDDEN"
	CodeNotFound     = "NOT_FOUND"
	CodeConflict     = "CONFLICT"
	CodeTimeout      = "TIMEOUT"
	CodeInternal     = "INTERNAL_ERROR"
)

// FieldError describes a single invalid input field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// AppError is an error that knows how it should be presented over HTTP.
// Message and Details are safe to show to clients; Err is the underlying
// cause and is only logged.
type AppError struct {
	Code    string
	Message string
	Status  int
	Details []FieldError
	Err     error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// Is reports a match when the target AppError has the same Code, so callers
// can do errors.Is(err, apperror.ErrNotFound).
func (e *AppError) Is(target error) bool {
	t, ok := target.(*AppError)
	return ok && t.Code == e.Code
}

// Sentinels for errors.Is checks. Use the constructors below to create errors.
var (
	ErrBadRequest   = &AppError{Code: CodeBadRequest}
	ErrValidation   = &AppError{Code: CodeValidation}
	ErrUnauthorized = &AppError{Code: CodeUnauthorized}
	ErrForbidden    = &AppError{Code: CodeForbidden}
	ErrNotFound     = &AppError{Code: CodeNotFound}
	ErrConflict     = &AppError{Code: CodeConflict}
	ErrTimeout      = &AppError{Code: CodeTimeout}
	ErrInternal     = &AppError{Code: CodeInternal}
)

func New(status int, code, message string) *AppError {
	return &AppError{Code: code, Message: message, Status: status}
}

// Wrap attaches an underlying cause to the error.
func (e *AppError) Wrap(err error) *AppError {
	e.Err = err
	return e
}

func BadRequest(message string) *AppError {
	return New(http.StatusBadRequest, CodeBadRequest, message)
}

func Unauthorized(message string) *AppError {
	return New(http.StatusUnauthorized, CodeUnauthorized, message)
}

func Forbidden(message string) *AppError {
	return New(http.StatusForbidden, CodeForbidden, message)
}

func NotFound(message string) *AppError {
	return New(http.StatusNotFound, CodeNotFound, message)
}

func Conflict(message string) *AppError {
	return New(http.StatusConflict, CodeConflict, message)
}

// Timeout reports that the server gave up on a request that took too long.
func Timeout(message string) *AppError {
	return New(http.StatusServiceUnavailable, CodeTimeout, message)
}

// Internal hides the cause from clients behind a generic message.
func Internal(err error) *AppError {
	return New(http.StatusInternalServerError, CodeInternal, "internal server error").Wrap(err)
}

// Validation converts binding/validator errors into a 422 with per-field
// details. Non-validator errors (e.g. malformed JSON) become a 400.
func Validation(err error) *AppError {
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return BadRequest("invalid request").Wrap(err)
	}

	details := make([]FieldError, 0, len(verrs))
	for _, fe := range verrs {
		details = append(details, FieldError{
			Field:   fe.Field(),
			Message: validationMessage(fe),
		})
	}

	appErr := New(http.StatusUnprocessableEntity, CodeValidation, "validation failed").Wrap(err)
	appErr.Details = details
	return appErr
}

func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "min":
		return "must be at least " + fe.Param()
	case "max":
		return "must be at most " + fe.Param()
	case "gt":
		return "must be greater than " + fe.Param()
	case "gte":
		return "must be greater than or equal to " + fe.Param()
	case "lt":
		return "must be less than " + fe.Param()
	case "lte":
		return "must be less than or equal to " + fe.Param()
	case "oneof":
		return "must be one of: " + fe.Param()
	case "datetime":
		if fe.Param() == "2006-01-02" {
			return "must be a date in YYYY-MM-DD format"
		}
		return "must match format " + fe.Param()
	default:
		return "failed on '" + fe.Tag() + "' validation"
	}
}
