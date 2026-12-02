package dnf

import (
	"math"
	"net"
	"time"

	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

const (
	partyBasicAttackInterval = 1200 * time.Millisecond
	// Original male-mage and male-fighter captures used approximately 312 ms
	// between stages. Allow a little more time; this is not an animation speed formula.
	partyBasicComboInterval = 350 * time.Millisecond
	partySwordComboInterval = 600 * time.Millisecond
)

// Intervals between the stages captured from the original client. They leave
// a margin over those samples; they are not an animation-speed formula.
var partyBasicAttackIntervals = map[int][]time.Duration{
	0: {partySwordComboInterval, partySwordComboInterval}, // 545/540 ms
	1: {350 * time.Millisecond, 250 * time.Millisecond, 450 * time.Millisecond},
	2: {200 * time.Millisecond},                         // Revolver/bowgun preparation, then a separately owned bullet.
	3: {450 * time.Millisecond, 700 * time.Millisecond}, // 376/625 ms
	4: {350 * time.Millisecond, 350 * time.Millisecond, 550 * time.Millisecond},
	5: {200 * time.Millisecond},                                                 // Female revolver preparation: 186/187/189 ms in original captures.
	6: {550 * time.Millisecond, 350 * time.Millisecond, 450 * time.Millisecond}, // 500/314/310 and 500/312/374 ms
	7: {partyBasicComboInterval, partyBasicComboInterval, partyBasicComboInterval},
	8: {partyBasicComboInterval, partyBasicComboInterval, partyBasicComboInterval},
	9: {400 * time.Millisecond, 350 * time.Millisecond}, // 314/313, 373/311 and 313/314 ms
}

func (r *RobotVo) tryPartyBasicAttackUnsafe(conn *net.UDPConn, now time.Time) bool {
	intervals, supported := partyBasicAttackIntervals[r.partySkillJob]
	if !shared.PartySkillEnabled() || !r.partySkillLoaded || (!supported && r.partySkillJob != 10) || now.Before(r.partyBasicAttackNextAt) {
		return false
	}
	peer := r.partyPeerForSlotUnsafe(0)
	if !r.shouldFollowPartyPeerUnsafe(peer) || r.partyReliablePurposePendingUnsafe(peer.slot, "skill-") {
		return false
	}
	self := partyDungeonPlayerReference(r.partySelfPeer.uniqueID)
	if !r.partyDungeonWorld.playerCanAct(r.partySelfPeer.uniqueID) {
		return false
	}
	room, roomKnown := r.partyDungeonWorld.combatRoom(self, partyDungeonPlayerReference(peer.uniqueID))
	if !roomKnown {
		r.partyBasicAttackStep = 0
		r.partyBasicAttackTarget = [4]byte{}
		return false
	}
	position := r.partyDungeonWorld.actors[self].position
	targetID, target, ok := r.partyDungeonWorld.nearestTarget(self, position)
	if r.partyBasicAttackStep != 0 && (!ok || targetID != r.partyBasicAttackTarget) {
		r.partyBasicAttackStep = 0
		r.partyBasicAttackTarget = [4]byte{}
		return false
	}
	inRange := partyCloseAttackInRange(position, target)
	gunnerWeapon, gunner := r.partyGunnerWeaponUnsafe()
	if r.partySkillJob == 5 && !gunner {
		return false
	}
	if r.partySkillJob == 2 && !gunner {
		intervals = nil
	}
	if gunner {
		inRange = position.known&3 == 3 && target.known&3 == 3 &&
			math.Abs(float64(target.x-position.x)) <= gunnerWeapon.attackDistance() && math.Abs(float64(target.y-position.y)) <= 25
	}
	if !ok || !inRange {
		r.partyBasicAttackStep = 0
		r.partyBasicAttackTarget = [4]byte{}
		return false
	}
	if r.partySkillJob == 10 {
		return r.sendPartyCreatorBasicAttackUnsafe(conn, peer, now, position, target, targetID)
	}
	// Face the selected enemy without changing position, then start the swing
	// in the same ordered reliable frame. This also handles a monster crossing
	// behind an actor that has already stopped walking into attack range.
	face, ok := buildPartyAttackFacing(r.partySelfPeer.uniqueID, position, target, room)
	if !ok {
		return false
	}
	step := r.partyBasicAttackStep
	stateData := []byte{step}
	if gunner && step == 1 {
		stateData = []byte{0, 0}
		if target.z < 60 {
			stateData[1] = 1
		}
	}
	attack := buildPartySkillStateBody(r.partySelfPeer.uniqueID, 8, stateData, partySkillToken(r.UID, now))
	if r.partyDungeonLegacySkills {
		attack = buildPartyLegacySkillStateBody(r.partySelfPeer.uniqueID, 8, stateData, partySkillToken(r.UID, now))
	}
	if _, err := r.sendPartyReliableUnsafe(conn, peer, r.partyDungeonFlags, [][]byte{face, attack}, "skill-cast", now); err != nil {
		return false
	}
	r.partyDungeonWorld.observe(face, now)
	r.partyDungeonWorld.observe(attack, now)
	if r.partySkillJob == 8 {
		r.queuePartyMageProjectileUnsafe(now, step, position, target)
	}
	if gunner && step == 1 {
		r.queuePartyGunnerBulletUnsafe(now, position, target, gunnerWeapon)
	}
	r.partyDungeonWorld.noteTargetAttack(targetID, now)
	r.recordPartyDungeonBodyUnsafe(peer.accID, "TX", attack)
	r.partyBasicAttackNextAt = now.Add(partyBasicAttackInterval)
	r.partyBasicAttackStep = 0
	r.partyBasicAttackTarget = [4]byte{}
	if int(step) < len(intervals) {
		r.partyBasicAttackStep = step + 1
		r.partyBasicAttackTarget = targetID
		interval := intervals[step]
		if gunner {
			interval = gunnerWeapon.prepareDelay
		}
		r.partyBasicAttackNextAt = now.Add(interval)
	}
	r.partySkillRecoverAt = now.Add(partySkillRecoverDelay)
	r.partyDungeonFollow = nil
	foundationlog.Robotf("[PARTY_DUNGEON_ATTACK] uid=%d job=%d state=8 step=%d target=%x recover_in=%s\n", r.UID, r.partySkillJob, step, targetID, partySkillRecoverDelay)
	return true
}

// The approach policy shared by normal swings and the native uppercut skills.
// It is a casting distance, not a replacement for the client's collision box.
func partyCloseAttackInRange(position, target partyDungeonPosition) bool {
	return position.known&3 == 3 && target.known&3 == 3 &&
		math.Abs(float64(target.x-position.x)) <= 100 && math.Abs(float64(target.y-position.y)) <= 25
}

func buildPartyAttackFacing(uniqueID uint16, position, target partyDungeonPosition, room [2]byte) ([]byte, bool) {
	self := partyDungeonPlayerReference(uniqueID)
	entry := partyDungeonMotion{entity: self, controller: self, modes: 0x415555, flags: [3]byte{room[0], room[1], 0x10}}
	if target.x >= position.x {
		entry.flags[2] |= 0x20
	}
	for i, value := range []float32{position.x, position.y} {
		entry.modes &^= 3 << uint((9+i)*2)
		entry.values[9+i] = math.Float32bits(value)
	}
	return buildPartyDungeonMotion([]partyDungeonMotion{entry})
}
