package dnf

import (
	"math"

	foundationlog "robot/internal/foundation/log"
)

// Native 0x85fec0 initializes local resources from the completed bank and town
// stamina. 0x81fca0 then preserves current/previous-maximum across bank refreshes,
// rounding with 0x767630. This is local character state, not a peer observation.
func (r *RobotVo) initializeLoginResourcesUnsafe() {
	p := &r.characterResources
	identity := r.characterLevel
	// The completed bank has native comparisons for an unadvanced swordman at
	// full stamina. Other classes/growths and stamina scaling need their own
	// passive/runtime inputs before this projection can become current state.
	if !identity.identityKnown || identity.job != 0 || identity.growth != 0 ||
		r.partySkillJob != 0 || r.characterBaseInfo.stamina != 100 ||
		!r.partySkillInfoKnown || !p.equipmentComplete || !p.armorMasteryKnown ||
		!p.titlebookDefaultKnown || !p.titlebookCollectionKnown ||
		p.definitionHP <= 0 || p.definitionMP <= 0 {
		return
	}
	if !p.loginInitialized {
		// Initialization belongs to login. A late profile cannot heal a player
		// whose first room has already started without a local resource baseline.
		if r.State != StateRun || !r.partyDungeonEnteredAt.IsZero() {
			return
		}
		if !p.hpObserved {
			p.hp = p.definitionHP
		}
		if !p.mpObserved {
			p.mp = p.definitionMP
		}
		p.loginInitialized = true
	} else {
		if p.hp > 0 {
			p.hp = max(1, nativeResourceRatio(p.hp, p.maxHP, p.definitionHP))
		}
		p.mp = nativeResourceRatio(p.mp, p.maxMP, p.definitionMP)
	}
	changed := p.maxHP != p.definitionHP || p.maxMP != p.definitionMP
	p.maxHP, p.maxMP = p.definitionHP, p.definitionMP
	p.syncPending = p.syncPending || changed
	if changed {
		// Replace the room copy as well: normal seeding only fills unknown
		// fields and must not retain the previous bank's current values.
		ref := partyDungeonPlayerReference(r.partySelfPeer.uniqueID)
		if actor, ok := r.partyDungeonWorld.actors[ref]; ok {
			actor.hp, actor.hpKnown = p.hp, true
			actor.mp, actor.mpKnown = p.mp, true
			r.partyDungeonWorld.actors[ref] = actor
		}
		foundationlog.Robotf("[CHARACTER_RESOURCE_LOGIN] uid=%d cid=%d source=native_login hp=%d mp=%d max_hp=%d max_mp=%d\n", r.UID, r.CID, p.hp, p.mp, p.maxHP, p.maxMP)
	}
}

func nativeResourceRatio(current, previousMax, nextMax int32) int32 {
	if previousMax == nextMax || previousMax <= 0 {
		return current
	}
	value := float32(float32(current) / float32(previousMax))
	value = float32(value * float32(nextMax))
	// Native 0x767630 adds/subtracts 0.5 before truncating toward zero.
	return int32(value + float32(math.Copysign(0.5, float64(value))))
}
