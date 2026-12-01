package scheduler

import (
	"errors"
	"testing"

	robotcap "robot/internal/capability/robot"
	robotconfig "robot/internal/capability/robotconfig"
	"robot/internal/foundation/dbstatus"
)

type capacityRepository struct {
	dbstatus.Database
	robots        []robotcap.Info
	selectedLimit int
	createCalls   int
}

func (r *capacityRepository) SelectRobots(req robotcap.CommandRequest) ([]robotcap.Info, error) {
	r.selectedLimit = req.Count
	if len(r.robots) > req.Count {
		return r.robots[:req.Count], nil
	}
	return r.robots, nil
}

func (r *capacityRepository) EnsureSchema() error {
	r.createCalls++
	return errors.New("creation reached")
}

func TestSupervisorReplacesRejectedAccountsAtCapacity(t *testing.T) {
	for _, spare := range []bool{false, true} {
		name := "create replacement"
		if spare {
			name = "reuse account beyond online limit"
		}
		t.Run(name, func(t *testing.T) {
			repo := &capacityRepository{robots: []robotcap.Info{{UID: 101}, {UID: 102}}}
			if spare {
				repo.robots = append(repo.robots, robotcap.Info{UID: 103})
			}
			manager := testRobotManagerWithConfig(t, "")
			manager.database = repo
			supervisor := NewRobotSupervisor(manager, actorTestRuntime{})
			actors := ensureSupervisorActors(t, supervisor, 2)
			if !supervisor.ledger.TryLeaseUID(101, actors[0]) || !supervisor.ledger.PauseRejectedLease(101, actors[0]) {
				t.Fatal("pause rejected account")
			}
			supervisor.ledger.UnleaseUID(101, actors[0])
			if !supervisor.ledger.TryLeaseUID(102, actors[1]) {
				t.Fatal("lease healthy account")
			}
			rc := robotconfig.RuntimeConfig{MaxOnlineRobots: 2, AutoTargetOnlineCount: 2}
			leases := supervisor.acquireUIDs(rc, actors[:1])
			if spare {
				if len(leases) != 1 || leases[0].uid != 103 || repo.createCalls != 0 {
					t.Fatalf("spare account not reused: leases=%v creations=%d query limit=%d", leases, repo.createCalls, repo.selectedLimit)
				}
			} else if repo.createCalls != 1 {
				t.Fatalf("rejected account consumed replacement capacity: creations=%d", repo.createCalls)
			}
			if supervisor.ledger.ActorForUID(102) != actors[1] || supervisor.ledger.BlockedCount() != 0 {
				t.Fatal("replacement changed healthy ownership or queued account deletion")
			}
		})
	}
}
