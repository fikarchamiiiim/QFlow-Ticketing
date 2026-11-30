package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
)

// Success writes the standard QFlow success JSON envelope.
func Success(c *gin.Context, status int, data any) {
	reqID, _ := c.Get(middleware.ContextKeyRequestID)
	c.JSON(status, gin.H{
		"data": data,
		"meta": gin.H{
			"timestamp":  time.Now().Format(time.RFC3339),
			"request_id": reqID,
		},
	})
}

// Error maps domain errors to HTTP status codes and writes the standard error JSON envelope.
func Error(c *gin.Context, err error) {
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		status := mapErrorCodeToHTTP(appErr.Code)
		c.JSON(status, gin.H{
			"error": gin.H{
				"code":    appErr.Code,
				"message": appErr.Message,
				"details": appErr.Details,
			},
		})
		return
	}

	_ = c.Error(err)
	c.JSON(http.StatusInternalServerError, gin.H{
		"error": gin.H{
			"code":    domain.ErrCodeInternal,
			"message": "internal server error",
		},
	})
}

func mapErrorCodeToHTTP(code string) int {
	switch code {
	case domain.ErrCodeUnauthorized:
		return http.StatusUnauthorized
	case domain.ErrCodeForbidden:
		return http.StatusForbidden
	case domain.ErrCodeNotFound:
		return http.StatusNotFound
	case domain.ErrCodeValidation:
		return http.StatusBadRequest
	case domain.ErrCodeBranchClosed, domain.ErrCodeServiceClosed:
		return http.StatusUnprocessableEntity
	case domain.ErrCodeRateLimited:
		return http.StatusTooManyRequests
	case domain.ErrCodeConflict,
		domain.ErrCodeQueueEmpty,
		domain.ErrCodeCounterBusy,
		domain.ErrCodeCounterNotOpen,
		domain.ErrCodeMaxRecallReached,
		domain.ErrCodeRecallCooldown,
		domain.ErrCodeInvalidStateTransition,
		domain.ErrCodeRequeueWindowExpired:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
