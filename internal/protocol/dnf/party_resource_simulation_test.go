package dnf

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestObservedResourcesAreRetainedWithoutInventingUnknownMaxima(t *testing.T) {
	now := time.Unix(100, 0)
	r, self, _ := basicAttackTestRobot(t, now)
	r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 180), now)
	r.rememberPartyResourcesUnsafe()
	if got := r.characterResources.hp; got != 180 {
		t.Fatalf("initial HP=%d, want 180", got)
	}
	mp := make([]byte, 8)
	copy(mp, self[:])
	binary.LittleEndian.PutUint32(mp[4:], 77)
	r.partyDungeonWorld.observeActorEvent(13, mp, now)
	r.rememberPartyResourcesUnsafe()
	if r.characterResources.mp != 77 || !r.characterResources.mpObserved {
		t.Fatalf("observed MP was not retained: %+v", r.characterResources)
	}
	r.flushPartyResourcesUnsafe(nil, now.Add(100*time.Second))
	if r.characterResources.mp != 77 {
		t.Fatalf("idle flush synthesized MP recovery: %+v", r.characterResources)
	}
	hp := make([]byte, 44)
	copy(hp[4:8], self[:])
	binary.LittleEndian.PutUint32(hp[30:], 123)
	r.partyDungeonWorld.observeActorEvent(20, hp, now.Add(time.Second))
	r.rememberPartyResourcesUnsafe()
	if r.characterResources.hp != 123 || r.partyDungeonWorld.actors[self].hp != 123 {
		t.Fatalf("observed HP damage was not retained: %+v", r.characterResources)
	}
	r.flushPartyResourcesUnsafe(nil, now.Add(101*time.Second))
	if r.characterResources.hp != 123 {
		t.Fatalf("idle flush synthesized HP recovery: %+v", r.characterResources)
	}
}

func TestObservedResourcesRaiseEstimatedMaximaBeforeAndAfterInitialization(t *testing.T) {
	now := time.Now()
	r, _, _ := basicAttackTestRobot(t, now)
	r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 220), now)
	r.rememberPartyResourcesUnsafe()
	r.characterBaseInfo.known = true
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[:4], 2000)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1000)
	r.seedPartyResourcesUnsafe()
	r.partyDungeonWorld.observe(buildPartyResourceBody(13, r.partySelfPeer.uniqueID, 120), now)
	r.rememberPartyResourcesUnsafe()
	if p := r.characterResources; p.maxHP != 220 || p.maxMP != 120 {
		t.Fatalf("observed values exceed simulated maxima: %+v", p)
	}
}

func TestSimpleRecoveryUsesElapsedTicksCapsAndKeepsPendingSync(t *testing.T) {
	now := time.Now()
	r, self, _ := basicAttackTestRobot(t, now)
	r.characterBaseInfo.known = true
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[:4], 2000)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1000)
	r.seedPartyResourcesUnsafe()
	r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 180), now)
	r.partyDungeonWorld.observe(buildPartyResourceBody(13, r.partySelfPeer.uniqueID, 70), now)
	r.rememberPartyResourcesUnsafe()
	sender, receiver := comboTestTransport(t, r)
	r.flushPartyResourcesUnsafe(sender, now)
	buffer := make([]byte, 4096)
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := receiver.ReadFromUDP(buffer); err != nil {
		t.Fatal(err)
	}
	// A failed send retains the actual recovery for later synchronization.
	sender.Close()
	r.flushPartyResourcesUnsafe(sender, now.Add(time.Second))
	if p := r.characterResources; p.hp != 182 || p.mp != 72 || !p.syncPending {
		t.Fatalf("recovery was lost or failed sync was cleared: %+v", p)
	}
	r.flushPartyResourcesUnsafe(sender, now.Add(1100*time.Millisecond))
	if r.characterResources.hp != 182 || r.characterResources.mp != 72 {
		t.Fatal("repeated tick recovered twice")
	}
	sender, receiver = comboTestTransport(t, r)
	r.flushPartyResourcesUnsafe(sender, now.Add(4*time.Second))
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	n, _, err := receiver.ReadFromUDP(buffer)
	if err != nil {
		t.Fatal(err)
	}
	bodies, ok := partyDungeonFrameBodies(buffer[:n])
	if !ok || len(bodies) != 2 {
		t.Fatalf("missing resource synchronization: %x", buffer[:n])
	}
	remote := partyDungeonWorld{}
	for _, body := range bodies {
		remote.observe(body, now)
	}
	if actor := remote.actors[self]; actor.hp != 184 || actor.mp != 74 || r.partyDungeonWorld.actors[self].hp != actor.hp || r.characterResources.syncPending {
		t.Fatalf("delayed tick accumulated or local/peer differ: %+v", actor)
	}
	r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 199), now)
	r.partyDungeonWorld.observe(buildPartyResourceBody(13, r.partySelfPeer.uniqueID, 99), now)
	r.rememberPartyResourcesUnsafe()
	r.flushPartyResourcesUnsafe(sender, now.Add(5*time.Second))
	if p := r.characterResources; p.hp != 200 || p.mp != 100 {
		t.Fatalf("recovery exceeded maxima: %+v", p)
	}
}

func TestSimpleRecoveryContinuesInAQuietRoomAndPausesOutsideIt(t *testing.T) {
	for _, condition := range []string{"loading", "inactive", "left", "dead"} {
		t.Run(condition, func(t *testing.T) {
			now := time.Now()
			r, _, _ := basicAttackTestRobot(t, now)
			r.characterBaseInfo.known = true
			binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[:4], 2000)
			binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1000)
			r.seedPartyResourcesUnsafe()
			r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 180), now)
			r.partyDungeonWorld.observe(buildPartyResourceBody(13, r.partySelfPeer.uniqueID, 70), now)
			r.rememberPartyResourcesUnsafe()
			r.characterResources.nextRecoveryAt = now
			switch condition {
			case "loading":
				r.partyDungeonLoading = true
			case "inactive":
				r.partyDungeonLastAt = now.Add(-partyDungeonActivityTimeout - time.Second)
			case "left":
				r.clearPartyDungeonRuntimeUnsafe()
			case "dead":
				r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 0), now)
				r.rememberPartyResourcesUnsafe()
			}
			previousHP := r.characterResources.hp
			r.flushPartyResourcesUnsafe(nil, now.Add(time.Second))
			if condition == "inactive" {
				if p := r.characterResources; p.hp != 182 || p.mp != 72 {
					t.Fatalf("quiet room did not recover: %+v", p)
				}
			} else if p := r.characterResources; p.hp != previousHP || p.mp != 70 {
				t.Fatalf("%s recovered resources: %+v", condition, p)
			}
		})
	}
}

func TestResourceSyncSendsOnlyObservedValuesAndRetriesFailedSend(t *testing.T) {
	for _, command := range []byte{12, 13} {
		t.Run(map[byte]string{12: "HP only", 13: "MP only"}[command], func(t *testing.T) {
			now := time.Now()
			r, self, _ := basicAttackTestRobot(t, now)
			r.partyDungeonWorld.observe(buildPartyResourceBody(command, r.partySelfPeer.uniqueID, 77), now)
			r.rememberPartyResourcesUnsafe()
			sender, _ := comboTestTransport(t, r)
			sender.Close()
			r.flushPartyResourcesUnsafe(sender, now)
			if !r.characterResources.syncPending {
				t.Fatal("failed sync lost the pending observation")
			}
			sender, receiver := comboTestTransport(t, r)
			// The transport backs off a failed route for two seconds.
			r.flushPartyResourcesUnsafe(sender, now.Add(3*time.Second))
			buf := make([]byte, 4096)
			receiver.SetReadDeadline(time.Now().Add(time.Second))
			n, _, err := receiver.ReadFromUDP(buf)
			if err != nil {
				t.Fatal(err)
			}
			bodies, ok := partyDungeonFrameBodies(buf[:n])
			if !ok || len(bodies) != 1 || bodies[0][1] != command {
				t.Fatalf("sync invented the other resource: %x", buf[:n])
			}
			world := partyDungeonWorld{}
			world.observe(bodies[0], now)
			actor := world.actors[self]
			if command == 12 && (!actor.hpKnown || actor.hp != 77 || actor.mpKnown) || command == 13 && (!actor.mpKnown || actor.mp != 77 || actor.hpKnown) {
				t.Fatalf("synced resource differs from observation: %+v", actor)
			}
			r.rememberPartyResourcesUnsafe()
			if r.characterResources.syncPending {
				t.Fatal("unchanged state scheduled a duplicate resource sync")
			}
			r.markPartyDungeonEnteredUnsafe(now.Add(4 * time.Second))
			if !r.characterResources.syncPending {
				t.Fatal("room entry did not schedule retained resources")
			}
		})
	}
}
