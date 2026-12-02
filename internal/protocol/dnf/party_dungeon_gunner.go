package dnf

import (
	"encoding/binary"
	"math"
	"time"
)

// Original gunner captures prepare with state8/[0] and fire with [0,0] or
// [0,1]. Their independent bullets share a compressed motion descriptor;
// each weapon retains its captured object, speed, lifetime and muzzle position.
// The attack script applies the owner's weapon damage.
type partyGunnerWeapon struct {
	object            uint32
	speed, upX, downX int32
	upZ, downZ        int32
	downPitch         int16
	lifetime          time.Duration
	prepareDelay      time.Duration
	fireDelay         time.Duration
	attached          bool
}

var partyGunnerWeapons = map[[2]int]partyGunnerWeapon{
	{2, 0}: {object: 22001, speed: 800, upX: 47, downX: 47, upZ: 119, downZ: 90, downPitch: -19, lifetime: 500 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 63 * time.Millisecond},
	{2, 1}: {object: 22004, speed: 700, upX: 47, downX: 47, upZ: 119, downZ: 90, downPitch: -19, lifetime: 400 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 63 * time.Millisecond},
	{2, 2}: {object: 22007, speed: 800, upX: 47, downX: 47, upZ: 119, downZ: 90, downPitch: -19, lifetime: 550 * time.Millisecond, prepareDelay: 250 * time.Millisecond, fireDelay: 125 * time.Millisecond},
	{2, 3}: {object: 22010, upX: 47, downX: 47, upZ: 119, downZ: 90, downPitch: -30, lifetime: 300 * time.Millisecond, prepareDelay: 250 * time.Millisecond, fireDelay: 125 * time.Millisecond, attached: true},
	{2, 4}: {object: 22013, speed: 750, upX: 47, downX: 47, upZ: 119, downZ: 90, downPitch: -17, lifetime: 450 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 63 * time.Millisecond},
	{5, 0}: {object: 22001, speed: 800, upX: 47, downX: 43, upZ: 104, downZ: 79, downPitch: -23, lifetime: 500 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 63 * time.Millisecond},
	{5, 1}: {object: 22004, speed: 700, upX: 47, downX: 43, upZ: 104, downZ: 79, downPitch: -23, lifetime: 400 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 63 * time.Millisecond},
	{5, 2}: {object: 22007, speed: 800, upX: 47, downX: 43, upZ: 104, downZ: 79, downPitch: -19, lifetime: 550 * time.Millisecond, prepareDelay: 250 * time.Millisecond, fireDelay: 125 * time.Millisecond},
	{5, 3}: {object: 22010, upX: 47, downX: 43, upZ: 104, downZ: 79, downPitch: -30, lifetime: 300 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 125 * time.Millisecond, attached: true},
	{5, 4}: {object: 22013, speed: 750, upX: 47, downX: 43, upZ: 104, downZ: 79, downPitch: -19, lifetime: 450 * time.Millisecond, prepareDelay: 200 * time.Millisecond, fireDelay: 63 * time.Millisecond},
}

func (weapon partyGunnerWeapon) attackDistance() float64 {
	if weapon.attached {
		return 140
	}
	return 300
}

func (weapon partyGunnerWeapon) approachDistance() float32 {
	if weapon.attached {
		// The captured blast is short. Stop outside the actor's melee swing;
		// approaching to the ordinary 70–90 pixels lets that swing hit first.
		return 125
	}
	return 240
}

func (r *RobotVo) partyGunnerWeaponUnsafe() (partyGunnerWeapon, bool) {
	weapon, known := partyGunnerWeapons[[2]int{r.partySkillJob, r.characterResources.weaponType}]
	return weapon, known && r.characterResources.weaponTypeKnown
}

func buildPartyGunnerBullet(weapon partyGunnerWeapon, owner, unique uint16, position partyDungeonPosition, right, down bool, rotation [3]int16, key uint32) ([]byte, [4]byte) {
	data := make([]byte, 25, 74)
	ownerRef := partyDungeonPlayerReference(owner)
	copy(data[2:6], ownerRef[:])
	binary.LittleEndian.PutUint32(data[6:10], 0xffffffff)
	if weapon.attached {
		copy(data[6:10], ownerRef[:])
	}
	binary.LittleEndian.PutUint16(data[10:12], 1)
	object, dx, z := weapon.object, weapon.upX, weapon.upZ
	if down {
		object, dx, z = object+1, weapon.downX, weapon.downZ
	}
	binary.LittleEndian.PutUint32(data[12:16], object)
	reference := [4]byte{0, 0xf0, byte(unique), byte(unique >> 8)}
	copy(data[20:24], reference[:])
	data[24] = 1 // Native motion descriptor, rather than the mage's simple XYZ.
	mask := uint32(0x04cfff00)
	if weapon.attached {
		mask = 0x00ffff00
	}
	if !right {
		mask |= 1 << 4
	}
	for i, angle := range rotation {
		if angle == 0 {
			mask |= 1 << uint(7-i)
		}
	}
	data = binary.LittleEndian.AppendUint32(data, mask)
	if !right {
		dx = -dx
	}
	for _, value := range []int32{int32(math.Round(float64(position.x))) + dx, int32(math.Round(float64(position.y))), int32(math.Round(float64(position.z))) + z} {
		data = binary.LittleEndian.AppendUint32(data, uint32(value))
	}
	if !weapon.attached {
		data = binary.LittleEndian.AppendUint32(data, uint32(weapon.speed))
		data = binary.LittleEndian.AppendUint32(data, uint32(weapon.speed))
	}
	for _, angle := range rotation {
		if angle != 0 {
			data = binary.LittleEndian.AppendUint16(data, uint16(angle))
		}
	}
	data = binary.LittleEndian.AppendUint32(data, uint32(weapon.lifetime/time.Millisecond))
	data = append(data, 100, 100)
	// Empty script data, no extra target, default scale. Preserve the captured
	// final partial word, which the rolling object mask leaves unencrypted.
	data = append(data, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0)
	body, _ := buildPartyPassiveObjectBody(data, owner, key)
	return body, reference
}

func (r *RobotVo) queuePartyGunnerBulletUnsafe(now time.Time, position, target partyDungeonPosition, weapon partyGunnerWeapon) {
	down := target.z < 60
	rotation := [3]int16{}
	if down {
		// The captured downward shot uses this pitch; horizontal travel and
		// collision still execute in the receiving monster controller.
		rotation[1] = weapon.downPitch
	}
	unique, key := r.nextPartyObjectIdentityUnsafe(now)
	body, reference := buildPartyGunnerBullet(weapon, r.partySelfPeer.uniqueID, unique, position, target.x >= position.x, down, rotation, key)
	object := weapon.object
	if down {
		object++
	}
	r.partyBasicProjectiles = append(r.partyBasicProjectiles, partyBasicProjectile{
		due: now.Add(weapon.fireDelay), lifetime: weapon.lifetime,
		body: body, reference: reference, objectIndex: object, stopOnHit: !weapon.attached,
	})
}
