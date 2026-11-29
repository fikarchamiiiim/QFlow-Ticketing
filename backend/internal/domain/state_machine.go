package domain

// TicketAction represents a lifecycle action triggered on a queue ticket.
type TicketAction string

const (
	ActionCallNext   TicketAction = "CALL_NEXT"
	ActionRecall     TicketAction = "RECALL"
	ActionStartServe TicketAction = "START_SERVE"
	ActionHold       TicketAction = "HOLD"
	ActionResume     TicketAction = "RESUME"
	ActionSkip       TicketAction = "SKIP"
	ActionRequeue    TicketAction = "REQUEUE"
	ActionComplete   TicketAction = "COMPLETE"
	ActionTransfer   TicketAction = "TRANSFER"
	ActionCancel     TicketAction = "CANCEL"
)

var validTransitions = map[TicketStatus]map[TicketAction]TicketStatus{
	StatusWaiting: {
		ActionCallNext: StatusCalled,
		ActionCancel:   StatusCancelled,
	},
	StatusCalled: {
		ActionRecall:     StatusCalled,
		ActionStartServe: StatusServing,
		ActionSkip:       StatusSkipped,
		ActionCancel:     StatusCancelled,
	},
	StatusServing: {
		ActionHold:     StatusHold,
		ActionComplete: StatusCompleted,
		ActionTransfer: StatusTransferred,
	},
	StatusHold: {
		ActionResume: StatusServing,
		ActionSkip:   StatusSkipped,
		ActionCancel: StatusCancelled,
	},
	StatusSkipped: {
		ActionRequeue: StatusWaiting,
	},
}

// ValidateTransition enforces the ticket state transition guard matrix.
func ValidateTransition(from TicketStatus, action TicketAction) (TicketStatus, error) {
	allowedActions, ok := validTransitions[from]
	if !ok {
		return "", ErrInvalidStateTransition(from, action)
	}
	nextStatus, ok := allowedActions[action]
	if !ok {
		return "", ErrInvalidStateTransition(from, action)
	}
	return nextStatus, nil
}

// IsTerminalStatus returns true if no further transitions are allowed from the status.
func IsTerminalStatus(status TicketStatus) bool {
	switch status {
	case StatusCompleted, StatusTransferred, StatusCancelled:
		return true
	default:
		return false
	}
}
