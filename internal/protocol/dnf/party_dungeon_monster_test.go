package dnf

import (
	"encoding/binary"
	"testing"
	"time"

	"robot/internal/shared"
)

func TestRoomMonsterIdentitySurvivesPeerStatesAndExpiresWithRoom(t *testing.T) {
	shared.SetMonsterCatalog([]shared.MonsterDefinition{{ID: 19,
		Combat:  &shared.MonsterCombatDefinition{Percent: [6]float32{100, 100, 90, 90, 90, 90}},
		Motions: []shared.MonsterMotion{{Animation: "goblin/attack1.ani", Known: true}}}},
		[][24]int32{{1, 5, 5, 5, 5, 51, 45, 11, 14, 11, 14}})
	t.Cleanup(func() { shared.SetMonsterDefinitions(nil) })
	r := &RobotVo{State: StateRun, Cipher: newPartyTestCipher(t), Conn: &captureSessionConn{}}
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, mustPartyHex(t, capturedRoomBody)))
	first, second := [4]byte{0x11, 2, 0x2b, 0x55}, [4]byte{0x11, 2, 0x2c, 0x55}
	actor := r.partyDungeonWorld.actors[first]
	if actor.monster == nil || actor.monster.mobIndex != 19 || actor.monster.level != 1 || !actor.monster.definitionKnown || actor.position.known != 0 || actor.hpKnown {
		t.Fatalf("room did not bind definition independently of motion/resources: %+v", actor)
	}
	if !actor.monster.combatKnown || actor.monster.authoredCombat.PhysicalAttack != 9 || actor.monster.authoredCombat.Strength != 5 {
		t.Fatalf("room identity did not bind authored combat: %+v", actor.monster)
	}
	if monster := r.partyDungeonWorld.actors[second].monster; monster == nil || monster.definitionKnown || monster.mobIndex != 20 {
		t.Fatalf("missing catalog entry must retain identity: %+v", monster)
	}
	now := time.Now()
	// Adapt the captured ordinary state-8/one-byte-index layout to this room's
	// tutorial reference. Motion and resource updates must retain its identity.
	r.partyDungeonWorld.observeActorEvent(5, mustPartyHex(t, "11022b550801000094ae"), now)
	r.partyDungeonWorld.observeActorEvent(12, mustPartyHex(t, "11022b55320000006400000000000000"), now)
	entry := partyDungeonMotion{entity: first, controller: first, modes: 0x555555, flags: [3]byte{0, 1, 0}}
	body, _ := buildPartyDungeonMotion([]partyDungeonMotion{entry})
	r.partyDungeonWorld.observe(body, now)
	actor = r.partyDungeonWorld.actors[first]
	motion, known := actor.monster.authoredAttackMotion()
	if actor.monster.mobIndex != 19 || !actor.monster.stateAt.Equal(now) || !known || motion.Animation != "goblin/attack1.ani" || actor.position.known != 7 || !actor.hpKnown || actor.hp != 50 {
		t.Fatalf("peer updates lost room definition or attack state: %+v", actor)
	}
	r.partyDungeonWorld.observeActorEvent(5, mustPartyHex(t, "11022b550000002ef7"), now.Add(time.Second))
	if _, known := actor.monster.authoredAttackMotion(); known {
		t.Fatal("nonattack state retained the previous attack motion")
	}
	next := mustPartyHex(t, capturedRoomBody)
	binary.LittleEndian.PutUint32(next[13+8:], 70001)
	next[13+12] = 73
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, next))
	actor = r.partyDungeonWorld.actors[first]
	if actor.monster.mobIndex != 70001 || actor.monster.level != 73 || actor.monster.definitionKnown || actor.monster.combatKnown || !actor.monster.stateAt.IsZero() || actor.position.known != 0 || actor.hpKnown {
		t.Fatalf("reused room reference inherited previous definition/state: %+v", actor)
	}
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, padPartyBlock(mustPartyHex(t, "000100ccc3e84900000000ff"))))
	if len(r.partyDungeonWorld.actors) != 0 {
		t.Fatal("cleared-room padding created monster definitions")
	}
}

func TestMonsterCapturedStatePacketKeepsTokenAndUnknownIdentitySeparate(t *testing.T) {
	now := time.Now()
	world := partyDungeonWorld{}
	// Original 2026-12-02 resourcehit-pair receive; no START_MAP identity has
	// been supplied. The peer's monster state cannot establish its PVF index.
	world.observe(mustPartyHex(t, "020500f3bb47f26f7cc502767f7e7eead0"), now)
	ref := [4]byte{0x11, 2, 0xbb, 0x7c}
	if world.actors[ref].monster != nil || world.actors[ref].hpKnown || world.actors[ref].mpKnown {
		t.Fatal("peer state invented definition or resources")
	}
}

func TestMonsterAnimationAdvancesInCombatTickWithCapturedNativeBoundaries(t *testing.T) {
	// Original Goblin Attack1, observed 2026-12-02: native rate 40,
	// frame start/end fields [0,200], [200,400], [400,600],
	// [600,800], [800,1300]. Only frame 3 has an attack box.
	now := time.Unix(100, 0)
	frames := []shared.AnimationFrame{{DelayMS: 80}, {DelayMS: 80}, {DelayMS: 80},
		{DelayMS: 80, Boxes: []shared.AnimationBox{{Kind: 15, X: 23, Y: -10, Z: 7, W: 31, H: 20, D: 32}}}, {DelayMS: 200}}
	monster := &partyDungeonMonsterState{definitionKnown: true,
		definition: shared.MonsterDefinition{AttackSpeed: []int{400, 400}, Motions: []shared.MonsterMotion{{Known: true, Frames: frames}}}}
	ref := [4]byte{0x11, 2, 0x24, 0x24}
	r := &RobotVo{partyDungeonEnteredAt: now, partyDungeonLastAt: now,
		partyDungeonWorld: partyDungeonWorld{actors: map[[4]byte]partyDungeonActor{ref: {monster: monster}}}}
	r.partyDungeonWorld.observeActorEvent(5, mustPartyHex(t, "110224240801000094ae"), now)
	for _, sample := range []struct{ ms, frame int }{
		{0, 0}, {199, 0}, {200, 1}, {399, 1}, {400, 2}, {599, 2},
		{600, 3}, {799, 3}, {800, 4}, {1299, 4}, {1300, -1},
	} {
		r.flushPartyDungeonSkillUnsafe(nil, now.Add(time.Duration(sample.ms)*time.Millisecond))
		animation := monster.animation
		frame, active := monster.predictedFrame()
		if !animation.known || animation.frame != sample.frame || active != (sample.frame >= 0) ||
			animation.rate != 40 || (len(frame.Boxes) == 1) != (sample.frame == 3) {
			t.Fatalf("at %d ms: animation=%+v frame=%+v active=%t", sample.ms, animation, frame, active)
		}
		if r.partyDungeonWorld.actors[ref].hpKnown || r.partyDungeonWorld.actors[ref].mpKnown {
			t.Fatal("animation prediction established resources")
		}
	}
	// A new state cancels the active frame immediately; it must not leave a
	// previous attack box available until the next scheduled combat tick.
	r.partyDungeonWorld.observeActorEvent(5, mustPartyHex(t, "110224240000002ef7"), now.Add(1400*time.Millisecond))
	if _, active := monster.predictedFrame(); active {
		t.Fatal("state transition retained attack geometry")
	}
}

func TestMonsterAnimationPredictionKeepsUnknownRuntimeInputsUnknown(t *testing.T) {
	now := time.Unix(100, 0)
	monster := &partyDungeonMonsterState{state: 8, stateData: []byte{0}, stateAt: now, definitionKnown: true,
		definition: shared.MonsterDefinition{AttackSpeed: []int{400, 500}, Motions: []shared.MonsterMotion{{Known: true, Frames: []shared.AnimationFrame{{DelayMS: 80}}}}}}
	if monster.predictAnimation(now).known {
		t.Fatal("level-dependent speed replaced with a fixed rate")
	}
	monster.definition.AttackSpeed = []int{400, 400}
	monster.definition.Motions[0].Known = false
	if monster.predictAnimation(now).known {
		t.Fatal("partial animation used for collision timing")
	}
	monster.definition.Motions[0].Known = true
	monster.stateData = []byte{0, 1}
	if monster.predictAnimation(now).known {
		t.Fatal("scripted request replaced with an ordinary attack")
	}
}
