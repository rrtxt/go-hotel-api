package response

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"rrtxt/go-hotel-api/internal/apperror"

	"github.com/gin-gonic/gin"
)

// statusClientClosedRequest is nginx's status for a client that disconnected.
const statusClientClosedRequest = 499

// Envelope is the shape of every API response.
type Envelope struct {
	Success bool       `json:"success"`
	Data    any        `json:"data,omitempty"`
	Meta    *Meta      `json:"meta,omitempty"`
	Error   *ErrorBody `json:"error,omitempty"`
}

// Meta holds pagination info for list endpoints.
type Meta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

func NewMeta(page, limit int, total int64) *Meta {
	totalPages := 0
	if limit > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return &Meta{Page: page, Limit: limit, Total: total, TotalPages: totalPages}
}

type ErrorBody struct {
	Code    string                `json:"code"`
	Message string                `json:"message"`
	Details []apperror.FieldError `json:"details,omitempty"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{Success: true, Data: data})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Envelope{Success: true, Data: data})
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func Paginated(c *gin.Context, data any, meta *Meta) {
	c.JSON(http.StatusOK, Envelope{Success: true, Data: data, Meta: meta})
}

// Error writes err as an error response. *apperror.AppError values use their
// own status and message; any other error is logged and returned as a
// generic 500 so internal details never leak to clients. If the request's
// context ended, it returns 503 on a deadline or an unlogged 499 on a cancel.
func Error(c *gin.Context, err error) {
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) || appErr.Status == 0 {
		switch ctxErr := c.Request.Context().Err(); {
		case errors.Is(ctxErr, context.DeadlineExceeded):
			appErr = apperror.Timeout("request took too long, please try again").Wrap(err)
		case errors.Is(ctxErr, context.Canceled):
			c.AbortWithStatus(statusClientClosedRequest)
			return
		default:
			appErr = apperror.Internal(err)
		}
	}

	if appErr.Status >= http.StatusInternalServerError {
		slog.ErrorContext(c.Request.Context(), "request failed",
			"method", c.Request.Method,
			"path", c.FullPath(),
			"error", err,
		)
	}

	c.AbortWithStatusJSON(appErr.Status, Envelope{
		Success: false,
		Error: &ErrorBody{
			Code:    appErr.Code,
			Message: appErr.Message,
			Details: appErr.Details,
		},
	})
}
