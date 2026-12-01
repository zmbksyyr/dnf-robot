package dnf

import (
	"encoding/binary"
	"math"
	"net"
	"time"

	foundationlog "robot/internal/foundation/log"
)

// Creator's unselected-element mouse attack creates a stationary object at
// the cursor, without state8 or a resource payment. The original client sends
// one dummy word and destroys the object when its 750 ms animation finishes,
// including after a HIT; one object can hit several enemies.
func buildPartyCreatorMicroAttack(owner, unique uint16, target partyDungeonPosition, right bool, key uint32) ([]byte, [4]byte) {
	data := make([]byte, 49)
	ownerRef := partyDungeonPlayerReference(owner)
	copy(data[2:6], ownerRef[:])
	binary.LittleEndian.PutUint16(data[6:8], 0xffff)
	binary.LittleEndian.PutUint16(data[10:12], 1)
	binary.LittleEndian.PutUint32(data[12:16], 24353)
	reference := [4]byte{0, 0xf0, byte(unique), byte(unique >> 8)}
	copy(data[20:24], reference[:])
	if right {
		data[25] = 1
	}
	for i, value := range [...]float32{target.x, target.y, target.z} {
		binary.LittleEndian.PutUint32(data[26+i*4:], uint32(int32(math.Round(float64(value)))))
	}
	binary.LittleEndian.PutUint32(data[38:42], 2)
	data[47] = 1
	body, _ := buildPartyPassiveObjectBody(data, owner, key)
	return body, reference
}

func (r *RobotVo) sendPartyCreatorBasicAttackUnsafe(conn *net.UDPConn, peer partyIPPeer, now time.Time, position, target partyDungeonPosition, targetID [4]byte) bool {
	unique, key := r.nextPartyObjectIdentityUnsafe(now)
	body, reference := buildPartyCreatorMicroAttack(r.partySelfPeer.uniqueID, unique, target, target.x >= position.x, key)
	if _, err := r.sendPartyReliableUnsafe(conn, peer, r.partyDungeonFlags, [][]byte{body}, "skill-object", now); err != nil {
		return false
	}
	r.partyBasicProjectiles = append(r.partyBasicProjectiles, partyBasicProjectile{
		created: true, expires: now.Add(750 * time.Millisecond),
		body: body, reference: reference, objectIndex: 24353,
	})
	r.recordPartyDungeonBodyUnsafe(peer.accID, "TX", body)
	r.partyDungeonWorld.noteTargetAttack(targetID, now)
	r.partyBasicAttackNextAt = now.Add(500 * time.Millisecond)
	foundationlog.Robotf("[PARTY_DUNGEON_ATTACK] uid=%d job=10 object=24353 ref=%x target=%x\n", r.UID, reference, targetID)
	return true
}
