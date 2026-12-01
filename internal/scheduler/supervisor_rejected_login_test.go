package scheduler

import (
	"sync/atomic"
	"testing"
	"time"

	actormodel "robot/internal/actor"
	robotcap "robot/internal/capability/robot"
	robotconfig "robot/internal/capability/robotconfig"
)

type rejectedLoginRuntime struct {
	actorTestRuntime
	rejected atomic.Bool
}

func (r *rejectedLoginRuntime) Status(uid int) (robotcap.RuntimeStatus, bool) {
	if uid == 101 && r.rejected.Load() {
		return robotcap.RuntimeStatus{UID: uid, StateName: robotcap.RuntimeStateWrong, DisconnectReason: 36}, true
	}
	return robotcap.RuntimeStatus{}, false
}

func (r *rejectedLoginRuntime) Logout(uid int) robotcap.ActionResult {
	if uid == 101 {
		r.rejected.Store(false)
	}
	return robotcap.ActionResult{UID: uid, OK: true}
}

func TestSupervisorRejectedLoginFreesSlotWithoutDeletingAccount(t *testing.T) {
	runtime := &rejectedLoginRuntime{}
	runtime.rejected.Store(true)
	// No database is attached: rejected accounts must never enter CleanupRobots.
	manager := testRobotManagerWithConfig(t, "")
	supervisor := NewRobotSupervisor(manager, runtime)
	actors := ensureSupervisorActors(t, supervisor, 2)
	for i, actor := range actors {
		uid := 101 + i
		if !actor.AssignAndWait(uid, time.Second) || !supervisor.ledger.TryLeaseUID(uid, actor) {
			t.Fatalf("assign uid %d", uid)
		}
	}

	supervisor.recycleUnhealthyActors(time.Now(), robotconfig.RuntimeConfig{SchedulerBadFailures: 3})
	if actors[0].UIDValue() != 0 || supervisor.ledger.HasUID(101) {
		t.Fatal("rejected account still occupies its automatic slot")
	}
	if supervisor.ledger.BlockedCount() != 0 {
		t.Fatal("rejected account entered the destructive broken-account queue")
	}
	if actors[1].UIDValue() != 102 || supervisor.ledger.ActorForUID(102) != actors[1] {
		t.Fatal("healthy account lost its session ownership")
	}
	if supervisor.ledger.TryLeaseUID(101, actors[0]) {
		t.Fatal("automatic scheduling retried the rejected account")
	}
	if !supervisor.ledger.TryLeaseUID(103, actors[0]) || !actors[0].AssignAndWait(103, time.Second) {
		t.Fatal("freed slot could not accept a replacement account")
	}
	manual, existing, ok := supervisor.ledger.ReserveManualActor(101, runtime)
	if !ok || existing || manual.ModeValue() != actormodel.ModeManual || !manual.AssignAndWait(101, time.Second) {
		t.Fatal("explicit retry could not attach the preserved account")
	}
	if result, ok := manual.Enqueue(actormodel.CommandOnline, time.Second); !ok || !result.OK {
		t.Fatalf("explicit retry was rejected: %+v, accepted=%v", result, ok)
	}
}
