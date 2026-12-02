package dnf

import (
	"time"

	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

type partyWorldBox struct {
	x, y, z, w, h, d float32
}

type partyMonsterContact struct {
	attacker, victim [4]byte
	frame            int
	attack, damage   partyWorldBox
}

func (actor partyDungeonActor) worldBox(box shared.AnimationBox) (partyWorldBox, bool) {
	if actor.position.known != 7 || !actor.directionKnown {
		return partyWorldBox{}, false
	}
	x := float32(box.X)
	if actor.direction == 0 {
		x = -x - float32(box.W)
	}
	// Native checkHitCollision (0x876f47 / 0x877095) mirrors the local box,
	// then adds the actor's integer X/Y/Z getters, independently on each axis.
	return partyWorldBox{
		x: x + float32(int32(actor.position.x)), y: float32(box.Y) + float32(int32(actor.position.y)),
		z: float32(box.Z) + float32(int32(actor.position.z)),
		w: float32(box.W), h: float32(box.H), d: float32(box.D),
	}, true
}

func (a partyWorldBox) intersects(b partyWorldBox) bool {
	// Native 0x1090040 excludes zero extents and separates boxes only with
	// strict > comparisons: touching faces/edges count as geometric overlap.
	return a.w != 0 && a.h != 0 && a.d != 0 && b.w != 0 && b.h != 0 && b.d != 0 &&
		a.x+a.w >= b.x && b.x+b.w >= a.x &&
		a.y+a.h >= b.y && b.y+b.h >= a.y &&
		a.z+a.d >= b.z && b.z+b.d >= a.z
}

func (world *partyDungeonWorld) updateMonsterContacts(self [4]byte, job int, now time.Time) {
	previous := len(world.contacts)
	world.contacts = world.contacts[:0]
	victim, exists := world.actors[self]
	if !exists || victim.dead || !victim.standing {
		return
	}
	damageBoxes, known := shared.CharacterStandingDamageBoxes(job)
	if !known {
		return
	}
	for ref, attacker := range world.actors {
		if attacker.dead || attacker.monster == nil || attacker.room != victim.room {
			continue
		}
		frame, active := attacker.monster.predictedFrame()
		if !active {
			continue
		}
		for _, box := range frame.Boxes {
			if box.Kind != 15 {
				continue
			}
			attack, known := attacker.worldBox(box)
			if !known {
				continue
			}
			for _, box := range damageBoxes {
				damage, known := victim.worldBox(box)
				if known && attack.intersects(damage) {
					world.contacts = append(world.contacts, partyMonsterContact{attacker: ref, victim: self,
						frame: attacker.monster.animation.frame, attack: attack, damage: damage})
				}
			}
		}
	}
	// Authority, attack-info and damage calculation are separate from this
	// animation prediction; geometric overlap does not establish a received hit.
	if partyDebugEnabled() && len(world.contacts) > 0 && previous == 0 {
		foundationlog.Robotf("[PARTY_MONSTER_CONTACT] self=%x job=%d pairs=%d at_ms=%d predicted=true\n", self, job, len(world.contacts), now.UnixMilli())
	}
}
