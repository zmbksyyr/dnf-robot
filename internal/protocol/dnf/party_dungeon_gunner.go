package dnf

import (
	"encoding/binary"
	"math"
	"time"
)

// Original male-gunner/bowgun captures use two state8 records: [0] to
// prepare, [0,0] or [0,1] to fire. Object 22013/22014 follows 63 ms later.
// Unlike a mage bullet it contains the client's compressed motion descriptor:
// speed 750, duration 450 ms and an explicit facing bit. Its attack script
// applies the owner's weapon damage; these fields do not encode damage.
func (r *RobotVo) partyGunnerBowgunUnsafe() bool {
	return r.partySkillJob == 2 && r.characterResources.weaponTypeKnown && r.characterResources.weaponType == 4
}

func buildPartyGunnerBowgun(owner, unique uint16, position partyDungeonPosition, right, down bool, rotation [3]int16, key uint32) ([]byte, [4]byte) {
	data := make([]byte, 25, 74)
	ownerRef := partyDungeonPlayerReference(owner)
	copy(data[2:6], ownerRef[:])
	binary.LittleEndian.PutUint32(data[6:10], 0xffffffff)
	binary.LittleEndian.PutUint16(data[10:12], 1)
	object := uint32(22013)
	z := int32(119)
	if down {
		object, z = 22014, 90
	}
	binary.LittleEndian.PutUint32(data[12:16], object)
	reference := [4]byte{0, 0xf0, byte(unique), byte(unique >> 8)}
	copy(data[20:24], reference[:])
	data[24] = 1 // Native motion descriptor, rather than the mage's simple XYZ.
	mask := uint32(0x04cfff00)
	if !right {
		mask |= 1 << 4
	}
	for i, angle := range rotation {
		if angle == 0 {
			mask |= 1 << uint(7-i)
		}
	}
	data = binary.LittleEndian.AppendUint32(data, mask)
	dx := int32(47)
	if !right {
		dx = -dx
	}
	for _, value := range []int32{int32(math.Round(float64(position.x))) + dx, int32(math.Round(float64(position.y))), int32(math.Round(float64(position.z))) + z, 750, 750} {
		data = binary.LittleEndian.AppendUint32(data, uint32(value))
	}
	for _, angle := range rotation {
		if angle != 0 {
			data = binary.LittleEndian.AppendUint16(data, uint16(angle))
		}
	}
	data = binary.LittleEndian.AppendUint32(data, 450)
	data = append(data, 100, 100)
	// Empty script data, no extra target, default scale. Preserve the captured
	// final partial word, which the rolling object mask leaves unencrypted.
	data = append(data, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0)
	body, _ := buildPartyPassiveObjectBody(data, owner, key)
	return body, reference
}

func (r *RobotVo) queuePartyGunnerBowgunUnsafe(now time.Time, position, target partyDungeonPosition) {
	down := target.z < 60
	rotation := [3]int16{}
	if down {
		// The captured downward shot uses this pitch; horizontal travel and
		// collision still execute in the receiving monster controller.
		rotation[1] = -17
	}
	unique, key := r.nextPartyObjectIdentityUnsafe(now)
	body, reference := buildPartyGunnerBowgun(r.partySelfPeer.uniqueID, unique, position, target.x >= position.x, down, rotation, key)
	object := uint32(22013)
	if down {
		object = 22014
	}
	r.partyBasicProjectiles = append(r.partyBasicProjectiles, partyBasicProjectile{
		due: now.Add(63 * time.Millisecond), lifetime: 450 * time.Millisecond,
		body: body, reference: reference, objectIndex: object, stopOnHit: true,
	})
}
