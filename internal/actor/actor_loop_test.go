package actor

import (
	"testing"
	"time"

	robotcap "robot/internal/capability/robot"
)

func TestEnqueueAfterActorExit(t *testing.T) {
	a := NewActor(1, ModeManual, &partyWaitRuntime{})
	a.Start()
	a.RequestStop()
	<-a.Done()
	for _, timeout := range []time.Duration{0, 2 * time.Second} {
		result, accepted := a.Enqueue(CommandLogout, timeout)
		if accepted || result.OK || result.State != robotcap.ActionStateCancelled {
			t.Fatalf("stopped actor accepted command: accepted=%t result=%+v", accepted, result)
		}
	}
}

type stoppingRuntime struct {
	partyWaitRuntime
	releasing chan struct{}
	finish    chan struct{}
}

func (r *stoppingRuntime) Logout(uid int) robotcap.ActionResult {
	close(r.releasing)
	<-r.finish
	return robotcap.ActionResult{UID: uid, OK: true, State: robotcap.ActionStateClosed}
}

func TestEnqueueDuringActorExit(t *testing.T) {
	runtime := &stoppingRuntime{releasing: make(chan struct{}), finish: make(chan struct{})}
	a := NewActor(1, ModeManual, runtime)
	a.Start()
	if !a.AssignAndWait(101, time.Second) {
		t.Fatal("actor assignment failed")
	}
	a.RequestStop()
	<-runtime.releasing
	result := make(chan robotcap.ActionResult, 1)
	go func() {
		res, _ := a.Enqueue(CommandLogout, 3*time.Second)
		result <- res
	}()
	deadline := time.After(time.Second)
	for len(a.cmds) == 0 {
		select {
		case <-deadline:
			close(runtime.finish)
			t.Fatal("command was not queued during release")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	close(runtime.finish)
	<-a.Done()
	select {
	case res := <-result:
		if res.UID != 101 || res.OK || res.State != robotcap.ActionStateCancelled {
			t.Fatalf("unexecuted command returned %+v", res)
		}
	case <-time.After(time.Second):
		t.Fatal("command kept waiting after actor exited")
	}
}

func TestManualLogoutResultSurvivesActorExit(t *testing.T) {
	a := NewActor(1, ModeManual, &partyWaitRuntime{})
	a.Start()
	if !a.AssignAndWait(101, time.Second) {
		t.Fatal("actor assignment failed")
	}
	res, accepted := a.Enqueue(CommandLogout, time.Second)
	<-a.Done()
	if !accepted || !res.OK || res.UID != 101 || res.State != robotcap.ActionStateAttachedOffline {
		t.Fatalf("completed logout lost its result: accepted=%t result=%+v", accepted, res)
	}
}
