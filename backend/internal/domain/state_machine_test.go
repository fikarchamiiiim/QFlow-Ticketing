package domain

import (
	"errors"
	"testing"
)

func TestValidateTransition_Matrix(t *testing.T) {
	type testCase struct {
		name       string
		from       TicketStatus
		action     TicketAction
		wantStatus TicketStatus
	}

	validCases := []testCase{
		{name: "WAITING -> CALL_NEXT", from: StatusWaiting, action: ActionCallNext, wantStatus: StatusCalled},
		{name: "WAITING -> CANCEL", from: StatusWaiting, action: ActionCancel, wantStatus: StatusCancelled},
		{name: "CALLED -> RECALL", from: StatusCalled, action: ActionRecall, wantStatus: StatusCalled},
		{name: "CALLED -> START_SERVE", from: StatusCalled, action: ActionStartServe, wantStatus: StatusServing},
		{name: "CALLED -> SKIP", from: StatusCalled, action: ActionSkip, wantStatus: StatusSkipped},
		{name: "CALLED -> CANCEL", from: StatusCalled, action: ActionCancel, wantStatus: StatusCancelled},
		{name: "SERVING -> HOLD", from: StatusServing, action: ActionHold, wantStatus: StatusHold},
		{name: "SERVING -> COMPLETE", from: StatusServing, action: ActionComplete, wantStatus: StatusCompleted},
		{name: "SERVING -> TRANSFER", from: StatusServing, action: ActionTransfer, wantStatus: StatusTransferred},
		{name: "HOLD -> RESUME", from: StatusHold, action: ActionResume, wantStatus: StatusServing},
		{name: "HOLD -> SKIP", from: StatusHold, action: ActionSkip, wantStatus: StatusSkipped},
		{name: "HOLD -> CANCEL", from: StatusHold, action: ActionCancel, wantStatus: StatusCancelled},
		{name: "SKIPPED -> REQUEUE", from: StatusSkipped, action: ActionRequeue, wantStatus: StatusWaiting},
	}

	validSet := make(map[TicketStatus]map[TicketAction]TicketStatus)
	for _, tc := range validCases {
		if validSet[tc.from] == nil {
			validSet[tc.from] = make(map[TicketAction]TicketStatus)
		}
		validSet[tc.from][tc.action] = tc.wantStatus
	}

	allStatuses := []TicketStatus{
		StatusWaiting, StatusCalled, StatusServing, StatusHold,
		StatusSkipped, StatusCompleted, StatusTransferred, StatusCancelled,
	}
	allActions := []TicketAction{
		ActionCallNext, ActionRecall, ActionStartServe, ActionHold,
		ActionResume, ActionSkip, ActionRequeue, ActionComplete,
		ActionTransfer, ActionCancel,
	}

	for _, st := range allStatuses {
		for _, act := range allActions {
			t.Run(string(st)+"_"+string(act), func(t *testing.T) {
				got, err := ValidateTransition(st, act)
				wantNext, shouldSucceed := validSet[st][act]
				if shouldSucceed {
					if err != nil {
						t.Fatalf("expected valid transition to %s, got err=%v", wantNext, err)
					}
					if got != wantNext {
						t.Fatalf("expected %s, got %s", wantNext, got)
					}
					return
				}

				var appErr *AppError
				if !errors.As(err, &appErr) || appErr.Code != ErrCodeInvalidStateTransition {
					t.Fatalf("expected INVALID_STATE_TRANSITION for (%s, %s), got err=%v", st, act, err)
				}
			})
		}
	}
}

func TestIsTerminalStatus(t *testing.T) {
	tests := []struct {
		status   TicketStatus
		terminal bool
	}{
		{StatusWaiting, false},
		{StatusCalled, false},
		{StatusServing, false},
		{StatusHold, false},
		{StatusSkipped, false},
		{StatusCompleted, true},
		{StatusTransferred, true},
		{StatusCancelled, true},
	}

	for _, tc := range tests {
		if got := IsTerminalStatus(tc.status); got != tc.terminal {
			t.Fatalf("IsTerminalStatus(%s) = %v, want %v", tc.status, got, tc.terminal)
		}
	}
}
