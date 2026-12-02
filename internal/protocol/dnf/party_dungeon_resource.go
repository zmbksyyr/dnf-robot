package dnf

import (
	"encoding/binary"
	"net"
	"time"

	foundationlog "robot/internal/foundation/log"
)

// USE_SKILL carries the resulting MP, not the amount consumed. Put it before
// SET_STATE in the same reliable frame so retransmission cannot pay twice.
func buildPartyUseSkillBody(unique uint16, skill, level byte, mp int32) []byte {
	payload := make([]byte, 11)
	ref := partyDungeonPlayerReference(unique)
	copy(payload, ref[:])
	payload[4], payload[5] = skill, level
	binary.LittleEndian.PutUint32(payload[6:10], uint32(mp))
	body := make([]byte, 7+len(payload))
	body[0], body[1] = 2, 25
	checksum := partyPayloadChecksum(payload)
	copy(body[3:7], checksum[:])
	for i, value := range payload {
		body[7+i] = value ^ 0x7e
	}
	return body
}

func (r *RobotVo) sendPartySkillCastUnsafe(conn *net.UDPConn, now time.Time, candidate partySkillCandidate) bool {
	r.seedPartyResourcesUnsafe()
	self := partyDungeonPlayerReference(r.partySelfPeer.uniqueID)
	actor := r.partyDungeonWorld.actors[self]
	previousMP := actor.mp
	var use []byte
	var paidMP int32
	cost, known := r.partySkillPaymentCostUnsafe(candidate)
	if !known || r.characterBaseInfo.known && !actor.mpKnown && cost > 0 {
		return false
	}
	if actor.mpKnown {
		if cost > 0 && actor.mp < cost {
			return false
		}
		paidMP = actor.mp - cost
		use = buildPartyUseSkillBody(r.partySelfPeer.uniqueID, candidate.skillIndex, byte(candidate.level), paidMP)
	}
	if !r.sendPartySkillRecordsUnsafe(conn, now, candidate.state, candidate.stateData, "CAST", use) {
		return false
	}
	if use != nil {
		// Apply the exact value sent only after the transport accepts the frame.
		actor.mp = paidMP
		actor.lastSkill, actor.skillLevel, actor.lastSkillAt = candidate.skillIndex, byte(candidate.level), now
		r.partyDungeonWorld.actors[self] = actor
		r.rememberPartyResourcesUnsafe()
		foundationlog.Robotf("[PARTY_SKILL_MP] uid=%d cid=%d skill=%d level=%d before=%d after=%d\n", r.UID, r.CID, candidate.skillIndex, candidate.level, previousMP, actor.mp)
	}
	return true
}

func buildPartyResourceBody(command byte, unique uint16, value int32) []byte {
	size := 8
	if command == 12 {
		size = 16
	}
	payload := make([]byte, size)
	ref := partyDungeonPlayerReference(unique)
	copy(payload, ref[:])
	binary.LittleEndian.PutUint32(payload[4:], uint32(value))
	if command == 12 {
		binary.LittleEndian.PutUint32(payload[12:], 0xffffffff)
	}
	body := make([]byte, 7+size)
	body[0], body[1] = 2, command
	checksum := partyPayloadChecksum(payload)
	copy(body[3:7], checksum[:])
	for i, value := range payload {
		body[7+i] = value ^ 0x7e
	}
	return body
}

// Recovery is Robot gameplay, independent of client equipment/passive formulas.
// Once per second restore 1% HP and 2% MP, at least one point, capped at maxima.
// A delayed tick never banks missed recovery; zero HP never revives a character.
func (r *RobotVo) recoverPartyResourcesUnsafe(now time.Time) {
	pool := &r.characterResources
	if pool.nextRecoveryAt.IsZero() {
		pool.nextRecoveryAt = now.Add(time.Second)
		return
	}
	if now.Before(pool.nextRecoveryAt) {
		return
	}
	pool.nextRecoveryAt = now.Add(time.Second)
	self := partyDungeonPlayerReference(r.partySelfPeer.uniqueID)
	actor := r.partyDungeonWorld.actors[self]
	if actor.dead || actor.hpKnown && actor.hp <= 0 {
		return
	}
	previousHP, previousMP := pool.hp, pool.mp
	if actor.hpKnown && pool.hp > 0 && pool.hp < pool.maxHP {
		pool.hp += min(pool.maxHP-pool.hp, max(1, pool.maxHP/100))
		actor.hp = pool.hp
	}
	if actor.mpKnown && pool.mp >= 0 && pool.mp < pool.maxMP {
		pool.mp += min(pool.maxMP-pool.mp, max(1, pool.maxMP/50))
		actor.mp = pool.mp
	}
	if pool.hp != previousHP || pool.mp != previousMP {
		pool.syncPending = true
		r.partyDungeonWorld.actors[self] = actor
		foundationlog.Robotf("[PARTY_RESOURCE_RECOVER] uid=%d hp=%d->%d mp=%d->%d\n", r.UID, previousHP, pool.hp, previousMP, pool.mp)
	}
}

func (r *RobotVo) flushPartyResourcesUnsafe(conn *net.UDPConn, now time.Time) {
	r.initializeCharacterResourcesUnsafe()
	pool := &r.characterResources
	if r.partyDungeonEnteredAt.IsZero() || r.partyDungeonLoading {
		pool.nextRecoveryAt = time.Time{}
		return
	}
	r.seedPartyResourcesUnsafe()
	if !r.partyDungeonLastAt.IsZero() && now.Sub(r.partyDungeonLastAt) <= partyDungeonActivityTimeout {
		r.recoverPartyResourcesUnsafe(now)
	} else {
		pool.nextRecoveryAt = time.Time{}
	}
	// Current values include local simulation, peer updates and committed costs.
	if !pool.syncPending || (!pool.hpObserved && !pool.mpObserved && !pool.loginInitialized && !pool.simulationInitialized) {
		return
	}
	peer := r.partyPeerForSlotUnsafe(0)
	if !r.shouldFollowPartyPeerUnsafe(peer) {
		return
	}
	var records [][]byte
	if pool.hpObserved || pool.loginInitialized || pool.simulationInitialized {
		records = append(records, buildPartyResourceBody(12, r.partySelfPeer.uniqueID, pool.hp))
	}
	if pool.mpObserved || pool.loginInitialized || pool.simulationInitialized {
		records = append(records, buildPartyResourceBody(13, r.partySelfPeer.uniqueID, pool.mp))
	}
	if _, err := r.sendPartyReliableUnsafe(conn, peer, r.partyDungeonFlags, records, "resources", now); err != nil {
		return
	}
	pool.syncPending = false
	for _, body := range records {
		r.recordPartyDungeonBodyUnsafe(peer.accID, "TX", body)
	}
}
