package dnf

import (
	"math"
	"testing"
	"time"

	"robot/internal/shared"
)

func TestMonsterContactUsesCombatTickWorldGeometryAndCurrentStandingState(t *testing.T) {
	now := time.Unix(100, 0)
	attack := shared.AnimationBox{Kind: 15, X: 23, Y: -10, Z: 7, W: 31, H: 20, D: 32}
	damage := shared.AnimationBox{Kind: 14, X: -17, Y: -5, W: 30, H: 10, D: 97}
	shared.SetCharacterAnimations([]shared.CharacterAnimations{{Job: 0, Waiting: shared.MonsterMotion{Known: true,
		Frames: []shared.AnimationFrame{{DelayMS: 120, Boxes: []shared.AnimationBox{damage}}}}}})
	t.Cleanup(func() { shared.SetCharacterAnimations(nil) })
	self, ref := partyDungeonPlayerReference(1), [4]byte{0x11, 2, 2, 0}
	monster := &partyDungeonMonsterState{definitionKnown: true, definition: shared.MonsterDefinition{AttackSpeed: []int{400, 400},
		Motions: []shared.MonsterMotion{{Known: true, Frames: []shared.AnimationFrame{
			{DelayMS: 80}, {DelayMS: 80}, {DelayMS: 80}, {DelayMS: 80, Boxes: []shared.AnimationBox{attack}}, {DelayMS: 200},
		}}}}}
	r := &RobotVo{partySelfPeer: partyIPPeer{uniqueID: 1}, partySkillLoaded: true,
		partyDungeonEnteredAt: now, partyDungeonLastAt: now,
		partyDungeonWorld: partyDungeonWorld{actors: map[[4]byte]partyDungeonActor{ref: {monster: monster}}}}
	world := &r.partyDungeonWorld
	// Captured native position/direction for the attacker, with a standing
	// victim at the exact mirrored attack boundary: [498,529] meets [529,559].
	for _, item := range []struct {
		ref [4]byte
		x   float32
	}{{ref, 552}, {self, 546}} {
		entry := partyDungeonMotion{entity: item.ref, controller: item.ref, modes: 0x555555}
		entry.modes &^= 3 << 18
		entry.modes &^= 3 << 20
		entry.values[9], entry.values[10] = math.Float32bits(item.x), math.Float32bits(346)
		if item.ref == self {
			entry.flags[2] = 0x20
		}
		body, _ := buildPartyDungeonMotion([]partyDungeonMotion{entry})
		world.observe(body, now)
	}
	world.observe(buildPartyLegacySkillStateBody(1, 0, nil, 1), now)
	world.observeActorEvent(5, []byte{0x11, 2, 2, 0, 8, 1, 0, 0, 1, 0}, now)
	for _, sample := range []struct{ ms, contacts int }{{599, 0}, {600, 1}, {799, 1}, {800, 0}} {
		r.flushPartyDungeonSkillUnsafe(nil, now.Add(time.Duration(sample.ms)*time.Millisecond))
		if len(world.contacts) != sample.contacts {
			t.Fatalf("at %d ms contacts=%+v, want %d", sample.ms, world.contacts, sample.contacts)
		}
		if len(world.contacts) > 0 && world.contacts[0].attack != (partyWorldBox{498, 336, 7, 31, 20, 32}) {
			t.Fatalf("wrong mirror/translation: %+v", world.contacts[0])
		}
		if world.actors[self].hpKnown || world.actors[self].mpKnown || !world.actors[self].lastHitAt.IsZero() {
			t.Fatal("predicted geometry established a real received hit/resource")
		}
	}
	world.observe(buildPartyLegacySkillStateBody(1, 8, []byte{0}, 2), now)
	r.flushPartyDungeonSkillUnsafe(nil, now.Add(650*time.Millisecond))
	if len(world.contacts) != 0 {
		t.Fatal("player attack inherited standing geometry")
	}
}

func TestWorldOverlapIncludesFacesAndRejectsZeroExtents(t *testing.T) {
	a := partyWorldBox{498, 336, 7, 31, 20, 32}
	for _, sample := range []struct {
		box  partyWorldBox
		want bool
	}{
		{partyWorldBox{529, 346, 7, 30, 10, 97}, true},
		{partyWorldBox{529.001, 346, 7, 30, 10, 97}, false},
		{partyWorldBox{500, 356, 39, 30, 10, 97}, true},
		{partyWorldBox{500, 356.001, 39, 30, 10, 97}, false},
		{partyWorldBox{500, 346, 39.001, 30, 10, 97}, false},
		{partyWorldBox{500, 346, 7, 0, 10, 97}, false},
	} {
		if a.intersects(sample.box) != sample.want || sample.box.intersects(a) != sample.want {
			t.Fatalf("native boundary mismatch: %+v want %t", sample.box, sample.want)
		}
	}
}
