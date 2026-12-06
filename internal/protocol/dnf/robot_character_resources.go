package dnf

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"

	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

// Current resources retain peer updates, committed payments and Robot recovery.
// Existing login projections may provide a baseline; simple simulation supports
// other jobs without requiring a complete client equipment/passive model.
type characterResourcePool struct {
	hp, mp                      int32
	equipmentHP                 int32
	equipmentMP                 int32
	definitionHP                int32
	definitionMP                int32
	titlebookDefaultKnown       bool
	titlebookCollectionKnown    bool
	armorMasteryKnown           bool
	titlebook                   characterTitlebookInfo
	definitionGeneration        uint64
	definitionTitlebookRevision uint64
	hpObserved                  bool
	mpObserved                  bool
	loginInitialized            bool
	simulationInitialized       bool
	maxHP, maxMP                int32
	vitality, spirit            int32
	hpRate, mpRate              float32
	mpRegen                     int32
	mpRegenKnown                bool
	weaponType                  int
	weaponTypeKnown             bool
	equipmentComplete           bool
	// Qualified equipment and selected avatar abilities. Attack reinforcement,
	// enchants and actor effects still need their respective bank passes.
	equipmentCombat         shared.EquipmentCombatStats
	equipmentCombatKnown    bool
	equipmentReduction      shared.EquipmentDamageReduction
	equipmentReductionKnown bool
	// Final primary-stat terms applied to the equipment defense prefix. Actor
	// passives, enchants and runtime effects still belong to later bank passes.
	definitionCombat shared.EquipmentCombatStats
	equipmentSkillMP [26][]shared.EquipmentSkillMP
	// A part-set's exact suffix count selects the secondary definition for
	// this slot. Native payment visits primary then secondary in each slot.
	equipmentPartSetSkillMP [26][]shared.EquipmentSkillMP
	equipmentSkillMPUnknown bool
	equipmentSource         characterBasicInfo
	equipmentLevel          characterLevelInfo
	equipmentJob            int
	syncPending             bool
	nextRecoveryAt          time.Time
}

func (r *RobotVo) initializeCharacterResourcesUnsafe() {
	info := r.characterBaseInfo
	pool := &r.characterResources
	generation := shared.CharacterResourceGeneration()
	if pool.equipmentComplete && pool.equipmentSource == info && pool.equipmentLevel == r.characterLevel && pool.equipmentJob == r.partySkillJob && pool.definitionGeneration == generation && pool.definitionTitlebookRevision == pool.titlebook.revision && r.partySkillLoaded {
		r.initializeLoginResourcesUnsafe()
		return
	}
	pool.equipmentComplete, pool.weaponTypeKnown = false, false
	pool.equipmentCombat, pool.equipmentCombatKnown = shared.EquipmentCombatStats{}, false
	pool.equipmentReduction, pool.equipmentReductionKnown = shared.EquipmentDamageReduction{}, false
	pool.definitionCombat = shared.EquipmentCombatStats{}
	pool.titlebookDefaultKnown = false
	pool.titlebookCollectionKnown = false
	pool.armorMasteryKnown = false
	pool.definitionHP, pool.definitionMP = 0, 0
	pool.equipmentSkillMP = [26][]shared.EquipmentSkillMP{}
	pool.equipmentPartSetSkillMP = [26][]shared.EquipmentSkillMP{}
	pool.equipmentSkillMPUnknown = false
	if !info.known || !info.equipment.known || !r.characterLevel.known || !r.partySkillLoaded {
		return
	}
	hp := int(binary.LittleEndian.Uint32(info.stats[0:4]) / 10)
	mp := int(info.baseMP())
	vitality := int(binary.LittleEndian.Uint16(info.stats[0xa:0xc]) / 10)
	spirit := int(binary.LittleEndian.Uint16(info.stats[0xe:0x10]) / 10)
	hpRate, mpRate := float32(1), float32(1)
	equipped := make(map[int]bool)
	partSetCounts := make(map[int]int)
	var partSetBySlot [26]int
	for slot := range partSetBySlot {
		partSetBySlot[slot] = -1
	}
	partSetUnknown := false
	var sets []shared.EquipmentResourceSet
	weaponType, weaponTypeKnown := 0, false
	var armorWeights shared.ArmorMasteryWeights
	armorInputsKnown := true
	var combat shared.EquipmentCombatStats
	combatKnown := true
	var reduction shared.EquipmentDamageReduction
	reductionKnown := true
	add := func(stat shared.ResourceStats) {
		hp += stat.HP
		mp += stat.MP
		vitality += stat.Vitality
		spirit += stat.Spirit
		hpRate += stat.HPRate
		mpRate += stat.MPRate
		combatKnown = combatKnown && !stat.CombatUnknown
		combat.PhysicalAttack += stat.Combat.PhysicalAttack
		combat.PhysicalDefense += stat.Combat.PhysicalDefense
		combat.MagicalAttack += stat.Combat.MagicalAttack
		combat.MagicalDefense += stat.Combat.MagicalDefense
		reductionKnown = reductionKnown && !stat.CombatUnknown
		reduction.PhysicalFlat += stat.Reduction.PhysicalFlat
		reduction.MagicalFlat += stat.Reduction.MagicalFlat
		reduction.PhysicalPercent += stat.Reduction.PhysicalPercent
		reduction.MagicalPercent += stat.Reduction.MagicalPercent
	}
	for slot, record := range info.equipment.slots {
		id := int(info.equipment.itemID(slot))
		if id == 0 {
			continue
		}
		item, ok := shared.ResourceEquipment(id)
		if !ok || item.Resources == nil {
			foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=equipment_resource_unknown slot=%d item=%d\n", r.UID, r.CID, slot, id)
			return
		}
		if item.Level > int(r.characterLevel.level) {
			continue
		}
		if item.CharacterItemCheck {
			// Native 0x78f44d rejects an enabled check with an empty active
			// replacement list. USERINFO does not include that runtime list.
			foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=character_item_check_unresolved slot=%d item=%d\n", r.UID, r.CID, slot, id)
			return
		}
		if skill := item.RequiredSkill; skill > 0 && (skill >= len(r.partySkillLevels) || r.partySkillLevels[skill] == 0) {
			// An equipped item without its required mastery is inactive in the
			// original client, including its weapon rate and part-set membership.
			continue
		}
		if len(item.UseJob) > 0 {
			usable := false
			for _, job := range item.UseJob {
				if job == 100 || job == r.partySkillJob {
					usable = true
					break
				}
			}
			if !usable {
				continue
			}
		}
		if item.Durability > 0 {
			endurance, known := info.equipment.nativeEndurance(slot)
			if !known {
				foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=equipment_endurance_unknown slot=%d item=%d\n", r.UID, r.CID, slot, id)
				return
			}
			if endurance == 0 {
				continue
			}
		}
		equipped[id] = true
		if slot >= 12 && slot <= 16 {
			upgrade, known := info.equipment.nativeUpgradeValue(slot)
			armorInputsKnown = armorWeights.Add(slot, item.SubType, item.Grade, item.Rarity, int(upgrade)) && known && armorInputsKnown
		}
		if !item.PartSetIndicesKnown && len(item.PartSetIndices) > 0 {
			// A present but older/partial declaration cannot be treated as an
			// empty set reference. Payment must remain conservative.
			partSetUnknown = true
		}
		seenPartSets := make(map[int]bool, len(item.PartSetIndices))
		for _, index := range item.PartSetIndices {
			if seenPartSets[index] {
				continue
			}
			seenPartSets[index] = true
			if index < 0 {
				partSetUnknown = true
			}
			partSetBySlot[slot] = index
			partSetCounts[index]++
		}
		if len(seenPartSets) > 1 {
			// Multiple distinct native declarations require the item's
			// runtime selection state, which USERINFO does not carry.
			partSetUnknown = true
		}
		res := item.Resources
		pool.equipmentSkillMP[slot] = res.SkillMP
		pool.equipmentSkillMPUnknown = pool.equipmentSkillMPUnknown || res.SkillMPUnknown
		instance := item.InstanceStats(info.equipment.nativeAttributeSeed(slot))
		if !instance.ResourceKnown {
			foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=equipment_late_resource_roll_unknown slot=%d item=%d\n", r.UID, r.CID, slot, id)
			return
		}
		add(instance.Resources)
		combatKnown = combatKnown && instance.CombatKnown
		combat.PhysicalAttack += instance.Combat.PhysicalAttack
		combat.PhysicalDefense += instance.Combat.PhysicalDefense
		combat.MagicalAttack += instance.Combat.MagicalAttack
		combat.MagicalDefense += instance.Combat.MagicalDefense
		upgrade, upgradeKnown := info.equipment.nativeUpgradeValue(slot)
		bonus, bonusKnown := item.ReinforcementDefense(slot, int(upgrade))
		reductionKnown = reductionKnown && bonusKnown && (slot < 12 || slot > 19 || upgradeKnown)
		reduction.PhysicalFlat += bonus.PhysicalFlat
		reduction.MagicalFlat += bonus.MagicalFlat
		reduction.PhysicalPercent += bonus.PhysicalPercent
		reduction.MagicalPercent += bonus.MagicalPercent
		if slot < 10 && len(res.Options) > 0 {
			// Avatars use the enchant DWORD for their one-based selected
			// ability. A malformed record cannot be treated as option zero.
			if len(record) < 20 {
				foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=avatar_option_unknown slot=%d item=%d\n", r.UID, r.CID, slot, id)
				return
			}
			option := int(binary.LittleEndian.Uint32([]byte(record[16:20]))) - 1
			if option >= 0 {
				if option >= len(res.Options) {
					foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=avatar_option_out_of_range slot=%d item=%d option=%d\n", r.UID, r.CID, slot, id, option+1)
					return
				}
				add(res.Options[option])
			}
		}
		if item.ItemType == 1 || strings.EqualFold(item.Slot, "weapon") {
			if weaponTypeKnown {
				foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=multiple_weapons\n", r.UID, r.CID)
				return
			}
			if item.SubType < 0 {
				foundationlog.Robotf("[CHARACTER_RESOURCE_SKIP] uid=%d cid=%d reason=weapon_type_unknown item=%d subtype=%d\n", r.UID, r.CID, id, item.SubType)
				return
			}
			weaponType, weaponTypeKnown = item.SubType, true
		}
		sets = append(sets, res.Sets...)
	}
	if len(partSetCounts) > 0 {
		if !shared.EquipmentPartSetsKnown() {
			partSetUnknown = true
		} else {
			for slot, index := range partSetBySlot {
				if index < 0 {
					continue
				}
				count := partSetCounts[index]
				// The native lookup counts matching items from this slot onward
				// and selects one exact key for this secondary definition.
				partSetCounts[index]--
				set, ok := shared.EquipmentPartSet(index)
				if !ok || set.AbilitiesUnknown {
					partSetUnknown = true
					continue
				}
				for _, ability := range set.Abilities {
					if ability.Pieces <= 0 {
						// Zero and negative keys have no safely reconstructed
						// activation threshold in the Robot route.
						if len(ability.SkillMP) > 0 || ability.SkillMPUnknown {
							partSetUnknown = true
						}
						continue
					}
					if count != ability.Pieces {
						continue
					}
					if ability.SkillMPUnknown {
						partSetUnknown = true
						continue
					}
					pool.equipmentPartSetSkillMP[slot] = ability.SkillMP
				}
			}
		}
	}
	pool.equipmentSkillMPUnknown = pool.equipmentSkillMPUnknown || partSetUnknown
	appliedSets := make(map[string]bool)
	for _, set := range sets {
		key := fmt.Sprint(set.Items, ":", set.Pieces)
		if appliedSets[key] {
			continue
		}
		count := 0
		for _, id := range set.Items {
			if equipped[id] {
				count++
			}
		}
		if set.Pieces > 0 && count >= set.Pieces {
			appliedSets[key] = true
			add(shared.ResourceStats{HP: set.HP, MP: set.MP, Vitality: set.Vitality, Spirit: set.Spirit})
		}
	}
	// The native final bank adds the primary-stat term to the equipment rate.
	maxHP := max(1, int32(float32(hp)*float32(hpRate+float32(vitality)/250)))
	maxMP := max(1, int32(float32(mp)*float32(mpRate+float32(spirit)/250)))
	regen, regenKnown := info.baseMPRegen(r.partySkillJob)
	// Preserve earlier observations and a pending room sync if PVF/profile
	// loading finished after the first resource packet.
	pool.equipmentHP, pool.equipmentMP = maxHP, maxMP
	pool.vitality, pool.spirit = int32(vitality), int32(spirit)
	pool.hpRate, pool.mpRate = hpRate, mpRate
	pool.mpRegen, pool.mpRegenKnown = regen, regenKnown
	// No active weapon uses the unarmed entry (index zero).
	pool.weaponType, pool.weaponTypeKnown = weaponType, true
	pool.equipmentComplete = true
	pool.equipmentCombat, pool.equipmentCombatKnown = combat, combatKnown
	pool.equipmentReduction, pool.equipmentReductionKnown = reduction, reductionKnown
	pool.equipmentSource, pool.equipmentLevel, pool.equipmentJob = info, r.characterLevel, r.partySkillJob
	pool.definitionGeneration = generation
	pool.definitionTitlebookRevision = pool.titlebook.revision
	var occupied [4][]bool
	for category, collection := range pool.titlebook.categories {
		if collection.known {
			occupied[category] = make([]bool, characterTitlebookCapacities[category])
			for slot := range collection.slots {
				occupied[category][slot] = true
			}
		}
	}
	// USERINFO uses global slots: title 11, magic stone 21.
	effects, defaultKnown, collectionKnown := shared.TitlebookResourceEffects(occupied, info.equipment.itemID(11))
	pool.titlebookDefaultKnown, pool.titlebookCollectionKnown = defaultKnown, collectionKnown
	mastery, masteryKnown := shared.ArmorMasteryResourceBonus(r.partySkillJob, r.partySkillLevels[:], armorWeights)
	pool.armorMasteryKnown = masteryKnown && armorInputsKnown
	if defaultKnown && pool.armorMasteryKnown {
		// Apply percentages sequentially, starting with the existing bank's
		// rates. Aggregating -90% and +10% first changes float32 rounding.
		definitionHP, definitionMP, vit, spi := hp, mp, vitality, spirit
		hpMultiplier, mpMultiplier := hpRate, mpRate
		vitMultiplier, spiMultiplier := float32(1), float32(1)
		for _, effect := range effects {
			var flat *int
			var rate *float32
			switch effect.Stat {
			case 13:
				flat, rate = &definitionHP, &hpMultiplier
			case 48:
				flat, rate = &definitionMP, &mpMultiplier
			case 3:
				flat, rate = &vit, &vitMultiplier
			case 2:
				flat, rate = &spi, &spiMultiplier
			default:
				continue
			}
			if effect.Percent {
				*rate += float32(effect.Value * float32(0.01))
			} else {
				*flat += int(effect.Value)
			}
		}
		// Native armor mastery follows the titlebook bank and precedes the
		// primary-stat multipliers. Login reconstruction below separately
		// determines whether these inputs can establish current resources.
		definitionHP += int(mastery.HP)
		definitionMP += int(mastery.MP)
		vit += int(mastery.Vitality)
		spi += int(mastery.Spirit)
		finalVit := max(0, int32(float32(vit)*vitMultiplier))
		finalSpi := max(0, int32(float32(spi)*spiMultiplier))
		if constants, known := shared.CharacterDamageFormula(); known {
			pool.definitionCombat = combat
			pool.definitionCombat.PhysicalDefense += int(float32(float32(finalVit) * constants[22]))
			pool.definitionCombat.MagicalDefense += int(float32(float32(finalSpi) * constants[23]))
		}
		finalHPRate := hpMultiplier + float32(float32(finalVit)/250)
		finalMPRate := mpMultiplier + float32(float32(finalSpi)/250)
		pool.definitionHP = max(1, int32(float32(definitionHP)*finalHPRate))
		pool.definitionMP = max(1, int32(float32(definitionMP)*finalMPRate))
	}
	r.initializeLoginResourcesUnsafe()
	foundationlog.Robotf("[CHARACTER_COMBAT_DEFENSE] uid=%d cid=%d equipment_known=%t reduction_known=%t equipment_physical=%d equipment_magical=%d projected_physical=%d projected_magical=%d physical_flat=%d magical_flat=%d physical_percent=%g magical_percent=%g\n", r.UID, r.CID, pool.equipmentCombatKnown, pool.equipmentReductionKnown, combat.PhysicalDefense, combat.MagicalDefense, pool.definitionCombat.PhysicalDefense, pool.definitionCombat.MagicalDefense, reduction.PhysicalFlat, reduction.MagicalFlat, reduction.PhysicalPercent, reduction.MagicalPercent)
	foundationlog.Robotf("[CHARACTER_RESOURCE_EQUIPMENT] uid=%d cid=%d source=pvf_equipment hp=%d mp=%d vitality=%d spirit=%d hp_rate=%g mp_rate=%g weapon_type=%d mp_regen=%d mp_regen_known=%t titlebook_default_known=%t titlebook_collection_known=%t armor_mastery_known=%t mastery_hp=%d mastery_mp=%d mastery_vitality=%d mastery_spirit=%d definition_hp=%d definition_mp=%d login_initialized=%t\n", r.UID, r.CID, maxHP, maxMP, vitality, spirit, hpRate, mpRate, weaponType, regen, regenKnown, pool.titlebookDefaultKnown, pool.titlebookCollectionKnown, pool.armorMasteryKnown, mastery.HP, mastery.MP, mastery.Vitality, mastery.Spirit, pool.definitionHP, pool.definitionMP, pool.loginInitialized)
}

func (r *RobotVo) seedPartyResourcesUnsafe() {
	r.initializeCharacterResourcesUnsafe()
	r.initializeSimulatedResourcesUnsafe()
	if r.partySelfPeer.uniqueID == 0 {
		return
	}
	if r.partyDungeonWorld.actors == nil {
		r.partyDungeonWorld.actors = make(map[[4]byte]partyDungeonActor)
	}
	ref := partyDungeonPlayerReference(r.partySelfPeer.uniqueID)
	actor := r.partyDungeonWorld.actors[ref]
	if !actor.hpKnown && (r.characterResources.hpObserved || r.characterResources.loginInitialized || r.characterResources.simulationInitialized) {
		actor.hp, actor.hpKnown = r.characterResources.hp, true
		actor.dead = actor.hp <= 0
	}
	if !actor.mpKnown && (r.characterResources.mpObserved || r.characterResources.loginInitialized || r.characterResources.simulationInitialized) {
		actor.mp, actor.mpKnown = r.characterResources.mp, true
	}
	r.partyDungeonWorld.actors[ref] = actor
}

func (r *RobotVo) rememberPartyResourcesUnsafe() {
	if r.partySelfPeer.uniqueID == 0 {
		return
	}
	actor := r.partyDungeonWorld.actors[partyDungeonPlayerReference(r.partySelfPeer.uniqueID)]
	if actor.hpKnown {
		if r.characterResources.simulationInitialized {
			r.characterResources.maxHP = max(r.characterResources.maxHP, actor.hp)
		}
		r.characterResources.syncPending = r.characterResources.syncPending || !r.characterResources.hpObserved || r.characterResources.hp != actor.hp
		r.characterResources.hp = actor.hp
		r.characterResources.hpObserved = true
	}
	if actor.mpKnown {
		if r.characterResources.simulationInitialized {
			r.characterResources.maxMP = max(r.characterResources.maxMP, actor.mp)
		}
		r.characterResources.syncPending = r.characterResources.syncPending || !r.characterResources.mpObserved || r.characterResources.mp != actor.mp
		r.characterResources.mp = actor.mp
		r.characterResources.mpObserved = true
	}
}

// partySkillMPCostUnsafe returns a cost only when every definition input used
// by this client-side payment is known. It deliberately has no max-MP or other
// percentage fallback.
func (r *RobotVo) partySkillMPCostUnsafe(candidate partySkillCandidate) (int32, bool) {
	if len(candidate.baseMPByLevel) == 0 {
		// Before USERINFO, preserve legacy action-only traffic without claiming
		// a resource payment. A logged-in character requires an explicit table.
		return 0, !r.characterBaseInfo.known
	}
	level := min(max(candidate.level, 1), len(candidate.baseMPByLevel))
	base := max(0, int32(candidate.baseMPByLevel[level-1]))
	if !candidate.mpRules.Known {
		return base, !r.characterBaseInfo.known
	}
	// Robot emits direct skill states, without the native input-command
	// recognizer. Like a hotkey cast (command flag zero), it pays the normal
	// cost even when the definition offers a command-input discount.
	r.initializeCharacterResourcesUnsafe()
	if r.characterBaseInfo.known && (!r.characterResources.equipmentComplete || r.characterResources.equipmentSkillMPUnknown) {
		return 0, false
	}
	// Native 0x911160 visits primary then secondary in each of 26 slots,
	// summing matching rows within each definition before a float32 store.
	// Flat pass 1 precedes the weapon multiplier and truncation; percentage
	// pass 0 follows them.
	cost := r.applyEquipmentSkillMPUnsafe(float32(base), candidate.skillIndex, false)
	if cost < 0 || float64(cost) >= math.MaxInt32 {
		return 0, false
	}
	base = int32(cost)
	rate := float32(1)
	if r.partySkillJob == 2 || r.partySkillJob == 5 {
		if r.characterBaseInfo.known && !r.partySkillInfoKnown {
			return 0, false
		}
		var known bool
		rate, known = shared.SubweaponMasteryMPRate(r.partySkillJob, int(candidate.skillIndex), int(r.partySkillLevels[21]))
		if !known {
			return 0, false
		}
	}
	switch candidate.mpRules.WeaponEffect {
	case 0:
	case 1, 2:
		if !r.characterResources.equipmentComplete || !r.characterResources.weaponTypeKnown {
			return 0, false
		}
		weaponRate, known := shared.CharacterWeaponMPRate(r.partySkillJob, r.characterResources.weaponType, candidate.mpRules.WeaponEffect)
		if !known {
			return 0, false
		}
		rate = float32(rate * weaponRate)
	default:
		return 0, false
	}
	cost = float32(base) * rate
	if cost < 0 || float64(cost) >= math.MaxInt32 {
		return 0, false
	}
	cost = float32(int32(cost))
	cost = r.applyEquipmentSkillMPUnsafe(cost, candidate.skillIndex, true)
	if cost < 0 || float64(cost) >= math.MaxInt32 {
		return 0, false
	}
	return int32(cost), true
}

func (r *RobotVo) applyEquipmentSkillMPUnsafe(cost float32, skill byte, percent bool) float32 {
	for slot, primary := range r.characterResources.equipmentSkillMP {
		for _, options := range [2][]shared.EquipmentSkillMP{primary, r.characterResources.equipmentPartSetSkillMP[slot]} {
			var sum int32
			for _, option := range options {
				if (option.Job == r.partySkillJob || option.Job == 11) && option.Skill == int(skill) && option.Percent == percent {
					sum += int32(option.Value)
				}
			}
			if percent {
				contribution := float32(float32(sum) * float32(0.01))
				contribution = float32(contribution * cost)
				cost = float32(cost + contribution)
			} else {
				cost = float32(float64(cost) + float64(sum))
			}
		}
	}
	return cost
}
