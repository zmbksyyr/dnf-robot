package dnf

import (
	"encoding/binary"
	"math"
	"net"
	"time"

	foundationlog "robot/internal/foundation/log"
)

// Resource simulation deliberately uses the available projection or USERINFO
// baseline. It does not require every client-specific passive or equipment rule.
func (r *RobotVo) initializeSimulatedResourcesUnsafe() {
	p := &r.characterResources
	if p.loginInitialized || p.simulationInitialized || !r.characterBaseInfo.known {
		return
	}
	hp := p.definitionHP
	if hp <= 0 {
		hp = int32(binary.LittleEndian.Uint32(r.characterBaseInfo.stats[:4]) / 10)
	}
	mp := p.definitionMP
	if mp <= 0 {
		mp = int32(r.characterBaseInfo.baseMP())
	}
	if hp <= 0 || mp <= 0 {
		return
	}
	if !p.hpObserved {
		p.hp = hp
	}
	if !p.mpObserved {
		p.mp = mp
	}
	p.maxHP, p.maxMP = hp, mp
	p.simulationInitialized, p.syncPending = true, true
	foundationlog.Robotf("[PARTY_RESOURCE_SIMULATION] uid=%d hp=%d mp=%d max_hp=%d max_mp=%d\n", r.UID, p.hp, p.mp, hp, mp)
}

// Robot owns a simple payment rule: the authored base cost, or 2% maximum MP.
// Equipment/passive emulation is not a prerequisite for ordinary visual combat.
func (r *RobotVo) partySkillPaymentCostUnsafe(candidate partySkillCandidate) (int32, bool) {
	p := &r.characterResources
	actor := r.partyDungeonWorld.actors[partyDungeonPlayerReference(r.partySelfPeer.uniqueID)]
	if !p.loginInitialized && !p.simulationInitialized && !p.mpObserved && !actor.mpKnown {
		// Before USERINFO, keep action-only protocol traffic without inventing MP.
		return 0, !r.characterBaseInfo.known
	}
	if len(candidate.baseMPByLevel) > 0 {
		level := min(max(candidate.level, 1), len(candidate.baseMPByLevel))
		return int32(min(max(0, candidate.baseMPByLevel[level-1]), math.MaxInt32)), true
	}
	return max(1, p.maxMP/50), true
}

// Ordinary melee attacks use one shared range, wind-up and recovery model.
// Authored animation boxes remain diagnostic; no client executable is required.
func (r *RobotVo) flushPartyReceivedHitUnsafe(conn *net.UDPConn, now time.Time) {
	if r.partyDungeonEnteredAt.IsZero() || r.partyDungeonLoading ||
		now.Sub(r.partyDungeonLastAt) > partyDungeonActivityTimeout {
		return
	}
	peer := r.partyPeerForSlotUnsafe(0)
	if !r.shouldFollowPartyPeerUnsafe(peer) {
		return
	}
	r.seedPartyResourcesUnsafe()
	self := partyDungeonPlayerReference(r.partySelfPeer.uniqueID)
	victim := r.partyDungeonWorld.actors[self]
	if victim.dead || !victim.hpKnown || victim.hp <= 0 || victim.position.known != 7 ||
		!victim.lastHitAt.IsZero() && now.Sub(victim.lastHitAt) < 750*time.Millisecond {
		return
	}
	for ref, attacker := range r.partyDungeonWorld.actors {
		monster := attacker.monster
		if !partyDungeonMonster(ref) || monster == nil || attacker.dead ||
			attacker.room != victim.room || attacker.position.known != 7 ||
			attacker.teamKnown && victim.teamKnown && attacker.team == victim.team {
			continue
		}
		dx := victim.position.x - attacker.position.x
		if math.Abs(float64(dx)) > 90 || math.Abs(float64(victim.position.y-attacker.position.y)) > 30 ||
			math.Abs(float64(victim.position.z-attacker.position.z)) > 45 ||
			attacker.directionKnown && (attacker.direction == 0 && dx > 15 || attacker.direction != 0 && dx < -15) {
			monster.simulatedAttackAt = time.Time{}
			continue
		}
		if !monster.simulatedHitAt.IsZero() && now.Sub(monster.simulatedHitAt) < 1500*time.Millisecond {
			continue
		}
		if monster.simulatedAttackAt.IsZero() {
			monster.simulatedAttackAt = now
			continue
		}
		if now.Sub(monster.simulatedAttackAt) < 200*time.Millisecond {
			continue
		}
		maximum := max(r.characterResources.maxHP, victim.hp)
		damage := max(1, maximum*int32(2+partySkillChoice(r.UID, monster.simulatedAttackAt, 3))/100)
		hp := max(0, victim.hp-damage)
		records := buildPartySimulatedHit(ref, self, victim.position, damage, hp, partySkillToken(r.UID, now))
		if _, err := r.sendPartyReliableUnsafe(conn, peer, r.partyDungeonFlags, records, "received-hit", now); err != nil {
			return
		}
		// Commit once after transport acceptance. Reliable retries reuse the same
		// resulting HP and never run the subtraction again.
		monster.simulatedHitAt, monster.simulatedAttackAt = now, time.Time{}
		for _, body := range records {
			r.partyDungeonWorld.observe(body, now)
			r.recordPartyDungeonBodyUnsafe(peer.accID, "TX", body)
		}
		r.rememberPartyResourcesUnsafe()
		r.partyDungeonWorld.hitRecoverAt = now.Add(350 * time.Millisecond)
		r.partyBasicAttackStep, r.partyBasicAttackTarget = 0, [4]byte{}
		foundationlog.Robotf("[PARTY_RECEIVED_HIT] uid=%d attacker=%x before=%d damage=%d hp=%d simulated=true\n", r.UID, ref, victim.hp, damage, hp)
		return
	}
}

func buildPartySimulatedHit(attacker, victim [4]byte, position partyDungeonPosition, damage, hp int32, token uint16) [][]byte {
	// HIT and HP_DAMAGE retain the shared wire layout. Only the gameplay
	// decision and numbers are simulated; these are real peer state packets.
	hit := make([]byte, 29)
	copy(hit[:4], attacker[:])
	copy(hit[4:8], victim[:])
	binary.LittleEndian.PutUint32(hit[8:12], math.Float32bits(position.x))
	binary.LittleEndian.PutUint16(hit[12:14], uint16(position.y))
	binary.LittleEndian.PutUint16(hit[14:16], 31)
	binary.LittleEndian.PutUint16(hit[16:18], 24)
	binary.LittleEndian.PutUint16(hit[18:20], 10)
	binary.LittleEndian.PutUint16(hit[20:22], 20)
	binary.LittleEndian.PutUint16(hit[23:25], token)
	result := make([]byte, 44)
	copy(result, hit[:22])
	binary.LittleEndian.PutUint32(result[22:26], uint32(damage))
	binary.LittleEndian.PutUint32(result[26:30], uint32(damage))
	binary.LittleEndian.PutUint32(result[30:34], uint32(hp))
	var records [][]byte
	for i, payload := range [][]byte{hit, result} {
		body := make([]byte, 7+len(payload))
		body[0], body[1] = 2, byte(19+i)
		checksum := partyPayloadChecksum(payload)
		copy(body[3:7], checksum[:])
		for j, value := range payload {
			body[7+j] = value ^ 0x7e
		}
		records = append(records, body)
	}
	return records
}
