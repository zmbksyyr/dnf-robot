package dnf

import (
	"testing"
	"time"

	"robot/internal/shared"
)

func completedLoginResourceRobot(t *testing.T, now time.Time) (*RobotVo, [4]byte) {
	r, self, _ := basicAttackTestRobot(t, now)
	r.State, r.partyDungeonEnteredAt = StateRun, time.Time{}
	r.partySkillJob, r.partySkillInfoKnown = 0, true
	r.characterLevel = characterLevelInfo{known: true, identityKnown: true, job: 0, growth: 0, level: 20}
	r.characterBaseInfo = characterBasicInfo{known: true, stamina: 100}
	// The native local pool observed after login was 809/525. This fixture
	// starts at the completed-bank boundary; actual PVF input is replayed
	// separately in integration checks.
	r.characterResources = characterResourcePool{equipmentComplete: true, armorMasteryKnown: true,
		titlebookDefaultKnown: true, titlebookCollectionKnown: true, definitionHP: 809, definitionMP: 525,
		equipmentSource: r.characterBaseInfo, equipmentLevel: r.characterLevel, equipmentJob: 0,
		definitionGeneration: shared.CharacterResourceGeneration()}
	return r, self
}

func TestNativeLoginResourcesFeedRoomSyncAndSkillPayment(t *testing.T) {
	now := time.Now()
	r, self := completedLoginResourceRobot(t, now)
	r.seedPartyResourcesUnsafe()
	if actor := r.partyDungeonWorld.actors[self]; actor.hp != 809 || actor.mp != 525 || !actor.hpKnown || !actor.mpKnown {
		t.Fatalf("native login did not initialize local state: %+v", actor)
	}
	r.partyDungeonEnteredAt = now
	r.partyDungeonLoading = false
	sender, receiver := comboTestTransport(t, r)
	r.flushPartyResourcesUnsafe(sender, now)
	buf := make([]byte, 4096)
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	n, _, err := receiver.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	peer := partyDungeonWorld{}
	bodies, ok := partyDungeonFrameBodies(buf[:n])
	if !ok || len(bodies) != 2 {
		t.Fatalf("missing login resource sync: %x", buf[:n])
	}
	for _, body := range bodies {
		peer.observe(body, now)
	}
	if actor := peer.actors[self]; actor.hp != 809 || actor.mp != 525 {
		t.Fatalf("peer did not receive initialized state: %+v", actor)
	}
	if !r.sendPartySkillCastUnsafe(sender, now, partySkillCandidate{skillIndex: 1, state: 20, level: 1,
		baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true}}) {
		t.Fatal("initialized MP did not permit the paid cast")
	}
	if r.partyDungeonWorld.actors[self].mp != 519 {
		t.Fatal("payment did not reduce initialized MP")
	}
	r.markPartyDungeonEnteredUnsafe(now.Add(time.Second))
	if r.partyDungeonWorld.actors[self].mp != 519 {
		t.Fatal("next room refilled spent MP")
	}
}

func TestNativeResourceRefreshPreservesDamageAndPayment(t *testing.T) {
	r, self := completedLoginResourceRobot(t, time.Now())
	r.seedPartyResourcesUnsafe()
	r.partyDungeonWorld.observe(buildPartyResourceBody(12, r.partySelfPeer.uniqueID, 805), time.Now())
	r.partyDungeonWorld.observe(buildPartyResourceBody(13, r.partySelfPeer.uniqueID, 519), time.Now())
	r.rememberPartyResourcesUnsafe()
	r.characterResources.definitionHP, r.characterResources.definitionMP = 1618, 1050
	r.initializeLoginResourcesUnsafe()
	if actor := r.partyDungeonWorld.actors[self]; actor.hp != 1610 || actor.mp != 1038 {
		t.Fatalf("refresh healed damage or payment: %+v", actor)
	}
	r.characterResources.definitionHP, r.characterResources.definitionMP = 809, 525
	r.initializeLoginResourcesUnsafe()
	if actor := r.partyDungeonWorld.actors[self]; actor.hp != 805 || actor.mp != 519 {
		t.Fatalf("returning bank lost resource fractions: %+v", actor)
	}
}

func TestNativeLoginResourcesRequireSupportedLoginInputs(t *testing.T) {
	for _, change := range []func(*RobotVo){
		func(r *RobotVo) { r.characterLevel.identityKnown = false },
		func(r *RobotVo) { r.characterLevel.growth = 1 },
		func(r *RobotVo) { r.characterLevel.job = 8 },
		func(r *RobotVo) { r.characterBaseInfo.stamina = 80 },
		func(r *RobotVo) { r.characterResources.titlebookCollectionKnown = false },
		func(r *RobotVo) { r.characterResources.armorMasteryKnown = false },
		func(r *RobotVo) { r.partyDungeonEnteredAt = time.Now() },
	} {
		r, _ := completedLoginResourceRobot(t, time.Now())
		change(r)
		r.initializeLoginResourcesUnsafe()
		if r.characterResources.loginInitialized {
			t.Fatal("unsupported input established current resources")
		}
	}
}
