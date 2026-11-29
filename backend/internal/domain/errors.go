package domain

import "fmt"

// Standard domain/API error codes specified in the QFlow technical contract.
const (
	ErrCodeUnauthorized           = "UNAUTHORIZED"
	ErrCodeForbidden              = "FORBIDDEN"
	ErrCodeNotFound               = "NOT_FOUND"
	ErrCodeValidation             = "VALIDATION_ERROR"
	ErrCodeBranchClosed           = "BRANCH_CLOSED"
	ErrCodeServiceClosed          = "SERVICE_CLOSED"
	ErrCodeQueueEmpty             = "QUEUE_EMPTY"
	ErrCodeCounterBusy            = "COUNTER_BUSY"
	ErrCodeCounterNotOpen         = "COUNTER_NOT_OPEN"
	ErrCodeMaxRecallReached       = "MAX_RECALL_REACHED"
	ErrCodeRecallCooldown         = "RECALL_COOLDOWN"
	ErrCodeInvalidStateTransition = "INVALID_STATE_TRANSITION"
	ErrCodeRequeueWindowExpired   = "REQUEUE_WINDOW_EXPIRED"
	ErrCodeRateLimited            = "RATE_LIMITED"
	ErrCodeConflict               = "CONFLICT"
	ErrCodeInternal               = "INTERNAL_ERROR"
)

// AppError represents a structured domain error independent of HTTP transport.
type AppError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// NewAppError creates a structured AppError with optional details.
func NewAppError(code, message string, details map[string]any) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Details: details,
	}
}

func ErrUnauthorized(msg string) *AppError {
	return NewAppError(ErrCodeUnauthorized, msg, nil)
}

func ErrForbidden(msg string) *AppError {
	return NewAppError(ErrCodeForbidden, msg, nil)
}

func ErrNotFound(msg string) *AppError {
	return NewAppError(ErrCodeNotFound, msg, nil)
}

func ErrValidation(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeValidation, msg, details)
}

func ErrConflict(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeConflict, msg, details)
}

func ErrBranchClosed(msg string) *AppError {
	return NewAppError(ErrCodeBranchClosed, msg, nil)
}

func ErrServiceClosed(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeServiceClosed, msg, details)
}

func ErrQueueEmpty(msg string) *AppError {
	return NewAppError(ErrCodeQueueEmpty, msg, nil)
}

func ErrCounterBusy(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeCounterBusy, msg, details)
}

func ErrCounterNotOpen(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeCounterNotOpen, msg, details)
}

func ErrMaxRecallReached(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeMaxRecallReached, msg, details)
}

func ErrRecallCooldown(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeRecallCooldown, msg, details)
}

func ErrInvalidStateTransition(current TicketStatus, action TicketAction) *AppError {
	return NewAppError(
		ErrCodeInvalidStateTransition,
		fmt.Sprintf("cannot perform action %s when ticket status is %s", action, current),
		map[string]any{
			"current_status": current,
			"action":         action,
		},
	)
}

func ErrRequeueWindowExpired(msg string, details map[string]any) *AppError {
	return NewAppError(ErrCodeRequeueWindowExpired, msg, details)
}
