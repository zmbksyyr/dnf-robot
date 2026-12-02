package dnf

import (
	"encoding/binary"
	"testing"
	"time"
)

func simulatedHitTestRobot(t *testing.T, now time.Time) (*RobotVo, [4]byte, [4]byte) {
	t.Helper()
	r, self, enemy := basicAttackTestRobot(t, now)
	victim := r.partyDungeonWorld.actors[self]
	victim.hp, victim.hpKnown = 200, true
	victim.mp, victim.mpKnown = 100, true
	r.partyDungeonWorld.actors[self] = victim
	attacker := r.partyDungeonWorld.actors[enemy]
	attacker.position.x = victim.position.x - 60
	attacker.direction, attacker.directionKnown = 1, true
	attacker.monster = &partyDungeonMonsterState{state: 8, stateAt: now.Add(-300 * time.Millisecond)}
	r.partyDungeonWorld.actors[enemy] = attacker
	r.rememberPartyResourcesUnsafe()
	return r, self, enemy
}

func TestSimulatedReceivedHitSendsAndCommitsOnceAcrossTicksAndRetry(t *testing.T) {
	now := time.Now()
	r, self, enemy := simulatedHitTestRobot(t, now)
	sender, receiver := comboTestTransport(t, r)
	r.flushPartyReceivedHitUnsafe(sender, now)
	buffer := make([]byte, 4096)
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	n, _, err := receiver.ReadFromUDP(buffer)
	if err != nil {
		t.Fatal(err)
	}
	bodies, ok := partyDungeonFrameBodies(buffer[:n])
	if !ok || len(bodies) != 2 || bodies[0][1] != 19 || bodies[1][1] != 20 {
		t.Fatalf("missing HIT/HP_DAMAGE pair: %x", buffer[:n])
	}
	remote := partyDungeonWorld{}
	for _, body := range bodies {
		remote.observe(body, now)
	}
	got := r.partyDungeonWorld.actors[self]
	if got.hp >= 200 || got.hp <= 0 || got.lastHitFrom != enemy || remote.actors[self].hp != got.hp || r.characterResources.hp != got.hp {
		t.Fatalf("local/pool/peer disagree: local=%+v peer=%+v", got, remote.actors[self])
	}
	for _, delay := range []time.Duration{100 * time.Millisecond, 800 * time.Millisecond} {
		r.flushPartyReceivedHitUnsafe(sender, now.Add(delay))
	}
	r.flushPartyReliableUnsafe(sender, now.Add(800*time.Millisecond))
	if r.partyDungeonWorld.actors[self].hp != got.hp {
		t.Fatal("a tick or reliable retry paid for the same attack twice")
	}
	r.markPartyDungeonEnteredUnsafe(now.Add(time.Second))
	r.seedPartyResourcesUnsafe()
	if r.partyDungeonWorld.actors[self].hp != got.hp || r.partyDungeonWorld.actors[self].mp != 100 {
		t.Fatal("room entry refilled consumed resources")
	}
}

func TestSimulatedReceivedHitGatesAndFailedSend(t *testing.T) {
	for _, name := range []string{"loading", "dead", "other room", "out of range", "behind", "windup", "expired", "friendly", "recent hit", "idle", "send failure"} {
		t.Run(name, func(t *testing.T) {
			now := time.Now()
			r, self, enemy := simulatedHitTestRobot(t, now)
			attacker := r.partyDungeonWorld.actors[enemy]
			victim := r.partyDungeonWorld.actors[self]
			switch name {
			case "loading":
				r.partyDungeonLoading = true
			case "dead":
				victim.dead = true
			case "other room":
				attacker.room[0]++
			case "out of range":
				attacker.position.y += 100
			case "behind":
				attacker.direction = 0
			case "windup":
				attacker.monster.stateAt = now
			case "expired":
				attacker.monster.stateAt = now.Add(-2 * time.Second)
			case "friendly":
				attacker.teamKnown, victim.teamKnown = true, true
			case "recent hit":
				victim.lastHitAt = now.Add(-100 * time.Millisecond)
			case "idle":
				attacker.monster.state = 0
			}
			r.partyDungeonWorld.actors[enemy], r.partyDungeonWorld.actors[self] = attacker, victim
			sender, _ := comboTestTransport(t, r)
			if name == "send failure" {
				sender.Close()
			}
			r.flushPartyReceivedHitUnsafe(sender, now)
			if r.partyDungeonWorld.actors[self].hp != 200 || !attacker.monster.simulatedHitAt.IsZero() {
				t.Fatal("ineligible attack or failed send consumed HP/attack")
			}
			if name == "send failure" {
				sender, _ := comboTestTransport(t, r)
				// Keep the same attack eligible after transport backoff.
				attacker.monster.stateAt = now.Add(2 * time.Second)
				r.flushPartyReceivedHitUnsafe(sender, now.Add(2300*time.Millisecond))
				if r.partyDungeonWorld.actors[self].hp >= 200 {
					t.Fatal("failed transport prevented a later eligible attack")
				}
			}
		})
	}
}

func TestSimulatedResourcesSupportEveryJobAndPreserveConsumption(t *testing.T) {
	for job := 0; job <= 10; job++ {
		now := time.Now()
		r, self, _ := basicAttackTestRobot(t, now)
		r.partySkillJob = job
		r.characterBaseInfo.known = true
		binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[:4], 2000)
		binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1000)
		r.seedPartyResourcesUnsafe()
		if actor := r.partyDungeonWorld.actors[self]; actor.hp != 200 || actor.mp != 100 {
			t.Fatalf("job %d has no usable simulation baseline: %+v", job, actor)
		}
		cost, known := r.partySkillPaymentCostUnsafe(partySkillCandidate{level: 1, baseMPByLevel: []int{6}})
		if !known || cost != 6 {
			t.Fatalf("job %d missing modifiers blocked authored cost: %d/%t", job, cost, known)
		}
		cost, known = r.partySkillPaymentCostUnsafe(partySkillCandidate{level: 1})
		if !known || cost != 2 {
			t.Fatalf("job %d missing table blocked simulated cost: %d/%t", job, cost, known)
		}
		actor := r.partyDungeonWorld.actors[self]
		actor.hp, actor.mp = 180, 94
		r.partyDungeonWorld.actors[self] = actor
		r.rememberPartyResourcesUnsafe()
		r.markPartyDungeonEnteredUnsafe(now.Add(time.Second))
		r.seedPartyResourcesUnsafe()
		if actor = r.partyDungeonWorld.actors[self]; actor.hp != 180 || actor.mp != 94 {
			t.Fatalf("job %d resource loss reset on room change: %+v", job, actor)
		}
	}
}
