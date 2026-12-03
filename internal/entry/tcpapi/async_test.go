package tcpapi

import (
	"errors"
	"strings"
	"testing"
	"time"

	robotcap "robot/internal/capability/robot"
	"robot/internal/scheduler"
)

func TestAsyncRobotCommandTracksActualOutcome(t *testing.T) {
	commandError := errors.New("online cancelled")
	for _, tt := range []struct {
		name    string
		result  robotcap.CommandResult
		err     error
		state   string
		detail  string
		summary string
	}{
		{"confirmed", robotcap.CommandResult{Requested: 1, Accepted: 1, Confirmed: 1}, nil,
			robotcap.OperationStateDone, "", "requested=1 accepted=1 confirmed=1 failed=0"},
		{"confirmation timeout", robotcap.CommandResult{Requested: 1, Accepted: 1,
			Robots: []robotcap.ActionResult{{UID: 8, State: robotcap.ActionStatePending}}}, nil,
			robotcap.OperationStateFailed, "1/1 robot actions not confirmed", "requested=1 accepted=1 confirmed=0 failed=0"},
		{"partially confirmed", robotcap.CommandResult{Requested: 2, Accepted: 2, Confirmed: 1}, nil,
			robotcap.OperationStateFailed, "1/2 robot actions not confirmed", "requested=2 accepted=2 confirmed=1 failed=0"},
		{"partial failure", robotcap.CommandResult{Requested: 2, Accepted: 1, Confirmed: 1, Failed: 1,
			Robots: []robotcap.ActionResult{{UID: 7, OK: true}, {UID: 8, Message: "actor unavailable"}}}, nil,
			robotcap.OperationStateFailed, "uid=8 actor unavailable", "requested=2 accepted=1 confirmed=1 failed=1"},
		{"all failed", robotcap.CommandResult{Requested: 1, Failed: 1}, nil,
			robotcap.OperationStateFailed, "1/1 robot actions failed", "requested=1 accepted=0 confirmed=0 failed=1"},
		{"command error", robotcap.CommandResult{Requested: 2, Accepted: 1}, commandError,
			robotcap.OperationStateFailed, commandError.Error(), "requested=2 accepted=1 confirmed=0 failed=0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			manager := &scheduler.RobotManager{}
			response := queueRobotAction(manager, t.Name(), "test", func() (string, error) {
				return robotCommandOperationResult(t.Name(), tt.result, tt.err)
			})
			if !strings.Contains(response, `"state":"queued"`) {
				t.Fatalf("submission was not queued: %s", response)
			}
			deadline := time.Now().Add(2 * time.Second)
			for {
				op := manager.RecentOperation()
				if op.State != robotcap.OperationStateRunning {
					if op.State != tt.state || op.Summary != tt.summary || !strings.Contains(op.Error, tt.detail) {
						t.Fatalf("operation = %+v", op)
					}
					if tt.state == robotcap.OperationStateDone && op.Error != "" {
						t.Fatalf("successful operation has error %q", op.Error)
					}
					return
				}
				if time.Now().After(deadline) {
					t.Fatal("queued command did not complete")
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}
