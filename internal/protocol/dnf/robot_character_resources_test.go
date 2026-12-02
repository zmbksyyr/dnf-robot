package dnf

import (
	"encoding/binary"
	"testing"
	"time"

	"robot/internal/shared"
)

func TestEquippedCreatureEggAppliesOwnNativeResourceBank(t *testing.T) {
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{
		{ID: 63031, ItemType: 30, SubType: 1, Resources: &shared.EquipmentResources{MPRate: .05}},
		{ID: 63032, ItemType: 30, Resources: &shared.EquipmentResources{HP: 9999, MP: 9999}},
	})
	t.Cleanup(func() { shared.SetResourceEquipment(nil) })
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 20},
		characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	// Native account 17100801: 63031 contributes 5% to the equipment MP bank.
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[0:4], 6060)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 3430)
	binary.LittleEndian.PutUint16(r.characterBaseInfo.stats[10:12], 240)
	binary.LittleEndian.PutUint16(r.characterBaseInfo.stats[14:16], 520)
	record := make([]byte, 31)
	record[0] = 22
	binary.LittleEndian.PutUint32(record[1:5], 63031)
	r.characterBaseInfo.equipment.slots[22] = string(record)
	r.initializeCharacterResourcesUnsafe()
	if p := r.characterResources; !p.equipmentComplete || p.equipmentHP != 664 || p.equipmentMP != 431 || p.mpRate != 1.05 || p.hpObserved || p.mpObserved {
		t.Fatalf("equipped egg's own bank differs from native: %+v", p)
	}
}

func TestArmorMasteryProjectionMatchesCapturedBankAndUsesEquipmentEligibility(t *testing.T) {
	definitions := shared.CharacterResourceDefinitions{Version: 1, TitlebookDefaultKnown: true,
		ArmorMasteries: []shared.CharacterArmorMastery{{Job: 0, Skill: 185, Static: []int32{10, 5, 0, 0, 0, 0, 0, 0, 0, 50, 100, 50, 0, 20, 200, 100}}}}
	definitions.DamageFormula = &shared.DamageFormulaConstants{22: 5, 23: 5, 0: 250, 2: 200}
	definitions.Reinforcement = &shared.EquipmentReinforcement{Level: [4]float32{8, 8, 8, 24}, Rarity: [6]float32{.4, .7, 1, 1.25, 1.5, 1.1}, Rows: make([][17]float32, 10)}
	for i, value := range map[int]float32{7: 1.1, 8: 1.285, 9: 1.465, 10: 1.835} {
		definitions.Reinforcement.Rows[i-1][1] = value
	}
	if err := shared.SetCharacterResourceDefinitions(&definitions); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil); shared.SetResourceEquipment(nil) })
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 20},
		characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	r.partySkillLevels[185] = 1
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[0:4], 5560)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1400)
	binary.LittleEndian.PutUint16(r.characterBaseInfo.stats[10:12], 420)
	binary.LittleEndian.PutUint16(r.characterBaseInfo.stats[14:16], 860)
	var items []shared.EquipmentCatalogItem
	for i, upgrade := range []byte{9, 10, 7, 7, 8} {
		slot, id := 12+i, 9000+i
		record := make([]byte, 27)
		record[0], record[9] = byte(slot), upgrade
		binary.LittleEndian.PutUint32(record[1:5], uint32(id))
		binary.LittleEndian.PutUint16(record[10:12], 1)
		r.characterBaseInfo.equipment.slots[slot] = string(record)
		res := &shared.EquipmentResources{}
		res.Combat[0].PhysicalDefense = []int{591, 380, 474, 327, 206}[i]
		if i == 0 {
			res.MPRate = .05
		}
		items = append(items, shared.EquipmentCatalogItem{ID: id, Level: 20, Grade: 22, Rarity: 2, SubType: 1, Durability: 20, Resources: res})
	}
	// Captured avatars: two selected 660 magical-defense options and skin's
	// selected 3.5 physical reduction explain the native bank's remaining terms.
	items[0].Resources.Combat[0].MagicalDefense = 2499
	for _, slot := range []int{2, 6, 8} {
		id := 9500 + slot
		record := make([]byte, 27)
		record[0] = byte(slot)
		binary.LittleEndian.PutUint32(record[1:5], uint32(id))
		binary.LittleEndian.PutUint32(record[16:20], 1)
		r.characterBaseInfo.equipment.slots[slot] = string(record)
		options := []shared.ResourceStats{{Combat: shared.EquipmentCombatStats{MagicalDefense: 660}}, {}}
		if slot == 8 {
			options = []shared.ResourceStats{{Reduction: shared.EquipmentDamageReduction{PhysicalPercent: 3.5}}, {Reduction: shared.EquipmentDamageReduction{MagicalPercent: 3.5}}}
		}
		items = append(items, shared.EquipmentCatalogItem{ID: id, Resources: &shared.EquipmentResources{Options: options}})
	}
	shared.SetResourceEquipment(items)
	r.initializeCharacterResourcesUnsafe()
	if p := r.characterResources; !p.armorMasteryKnown || p.definitionHP != 809 || p.definitionMP != 525 || p.hpObserved || p.mpObserved {
		t.Fatalf("captured mastery projection=%+v", p)
	}
	if p := r.characterResources; !p.equipmentCombatKnown || !p.equipmentReductionKnown || p.equipmentReduction.PhysicalFlat != 23 || p.equipmentReduction.PhysicalPercent != 3.5 || p.definitionCombat.PhysicalDefense != 2188 || p.definitionCombat.MagicalDefense != 4249 {
		t.Fatalf("captured reinforcement and final vitality term=%+v", p)
	}
	for _, slot := range []int{2, 8} {
		record := []byte(r.characterBaseInfo.equipment.slots[slot])
		binary.LittleEndian.PutUint32(record[16:20], 2)
		r.characterBaseInfo.equipment.slots[slot] = string(record)
	}
	r.initializeCharacterResourcesUnsafe()
	if p := r.characterResources; p.definitionCombat.MagicalDefense != 3589 || p.equipmentReduction.PhysicalPercent != 0 || p.equipmentReduction.MagicalPercent != 3.5 {
		t.Fatalf("avatar selection retained previous combat option: %+v", p)
	}
	// A broken coat contributes neither ordinary attributes nor mastery weight.
	record := []byte(r.characterBaseInfo.equipment.slots[12])
	binary.LittleEndian.PutUint16(record[10:12], 0)
	r.characterBaseInfo.equipment.slots[12] = string(record)
	r.initializeCharacterResourcesUnsafe()
	if p := r.characterResources; p.definitionHP >= 809 || p.definitionMP >= 525 || p.hpObserved || p.mpObserved {
		t.Fatalf("inactive armor retained mastery: %+v", p)
	}
	if p := r.characterResources; p.equipmentReduction.PhysicalFlat != 18 || p.definitionCombat.PhysicalDefense != 1597 {
		t.Fatalf("inactive armor retained defense or reinforcement: %+v", p)
	}
}

func TestLoginLoadsResourceProfileWithoutDungeonAndAcceptsLaterUserInfo(t *testing.T) {
	for _, attributesFirst := range []bool{false, true} {
		r := NewRobotVo(nil)
		r.Cipher = newPartyTestCipher(t)
		r.UID, r.CID, r.State, r.SelectCharacSent, r.characterUniqueID = 42, 1, StateRun, true, 2
		r.characterLevel = characterLevelInfo{known: true, level: 20}
		r.partySkillLoad = func(_ uint32, cid int) (partySkillProfile, error) { return partySkillProfile{cid: cid, job: 0}, nil }
		shared.SetResourceEquipment([]shared.EquipmentCatalogItem{{ID: 10400, Resources: &shared.EquipmentResources{}}, {ID: 12400, Resources: &shared.EquipmentResources{}}})
		t.Cleanup(func() { shared.SetResourceEquipment(nil) })
		packet := func(typ uint16, body []byte) robotInboundPacket {
			raw := makePartyRecvPacket(typ, body)
			return robotInboundPacket{typ: typ, size: len(raw), data: raw, isAnti: true}
		}
		info := packet(2, mustPartyHex(t, capturedCharacterBaseInfo))
		r.mu.Lock()
		if attributesFirst {
			r.handleCharacterInfoUnsafe(info)
		}
		r.handleLearnedSkillsUnsafe(packet(11, []byte{0x11, 0, 1, 1, 185, 1, 0}))
		r.mu.Unlock()
		waitForPartySkillProfile(t, r)
		r.mu.Lock()
		if !attributesFirst {
			r.handleCharacterInfoUnsafe(info)
		}
		complete, observed := r.characterResources.equipmentComplete, r.characterResources.hpObserved || r.characterResources.mpObserved
		entered := !r.partyDungeonEnteredAt.IsZero()
		r.mu.Unlock()
		if !complete || observed || entered {
			t.Fatalf("attributesFirst=%t complete=%t currentObserved=%t entered=%t", attributesFirst, complete, observed, entered)
		}
	}
}

func TestSimulationUsesBaseResourcesAndObservedPaymentSurvivesRooms(t *testing.T) {
	info, ok := parseCharacterBasicInfo(mustPartyHex(t, capturedCharacterBaseInfo), 2)
	if !ok {
		t.Fatal("captured login")
	}
	now := time.Now()
	r, self, _ := basicAttackTestRobot(t, now)
	r.characterBaseInfo = info
	r.characterLevel = characterLevelInfo{known: true, level: 1}
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{
		{ID: 10400, Resources: &shared.EquipmentResources{}},
		{ID: 12400, Resources: &shared.EquipmentResources{}},
	})
	t.Cleanup(func() { shared.SetResourceEquipment(nil) })
	r.seedPartyResourcesUnsafe()
	actor := r.partyDungeonWorld.actors[self]
	if !actor.mpKnown || !actor.hpKnown || actor.mp != 140 || actor.hp != 180 || r.characterResources.equipmentMP != 142 || !r.characterResources.simulationInitialized {
		t.Fatalf("base simulation did not initialize independently of the incomplete equipment bank: actor=%+v", actor)
	}
	// Received values replace the initial simulation and feed later payments.
	r.partyDungeonWorld.observe(buildPartyResourceBody(13, r.partySelfPeer.uniqueID, 639), now)
	r.rememberPartyResourcesUnsafe()
	sender, _ := comboTestTransport(t, r)
	if !r.sendPartySkillCastUnsafe(sender, now, partySkillCandidate{skillIndex: 1, state: 20, level: 1, baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true}}) {
		t.Fatal("cast failed")
	}
	if r.characterResources.mp != 633 {
		t.Fatalf("observation did not feed payment: %+v", r.characterResources)
	}
	r.markPartyDungeonEnteredUnsafe(now.Add(time.Second))
	if r.partyDungeonWorld.actors[self].mp != 633 {
		t.Fatal("room restored spent MP")
	}
	r.clearPartyDungeonRuntimeUnsafe()
	r.partySkillLoaded = true
	r.seedPartyResourcesUnsafe()
	if r.partyDungeonWorld.actors[self].mp != 633 {
		t.Fatal("dungeon reentry restored spent MP")
	}
	// A new login starts a fresh simulation, without the previous session's MP.
	r.characterResources = characterResourcePool{}
	r.partyDungeonWorld = partyDungeonWorld{}
	r.seedPartyResourcesUnsafe()
	if r.partyDungeonWorld.actors[self].mp != 140 {
		t.Fatal("new login retained the previous session's MP")
	}
}

func TestPartySkillMPCostUsesPVFWeaponRateAndRejectsUnknownWeapon(t *testing.T) {
	setSwordmanWeaponResourceTestDefinition(t)
	weapon := make([]byte, 23)
	weapon[0] = 10
	binary.LittleEndian.PutUint32(weapon[1:5], 9001)
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{{ID: 9001, ItemType: 1, Slot: "weapon", SubType: 1, Resources: &shared.EquipmentResources{}}})
	t.Cleanup(func() { shared.SetResourceEquipment(nil) })
	r := &RobotVo{partySkillLoaded: true, partySkillJob: 0, characterLevel: characterLevelInfo{known: true, level: 1}}
	r.characterBaseInfo = characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true, slots: [26]string{10: string(weapon)}}}
	r.initializeCharacterResourcesUnsafe()
	if !r.characterResources.equipmentComplete || !r.characterResources.weaponTypeKnown {
		t.Fatalf("resource pool did not retain weapon type: %+v", r.characterResources)
	}
	physical := partySkillCandidate{level: 1, baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true, WeaponEffect: 1}}
	if got, ok := r.partySkillMPCostUnsafe(physical); !ok || got != 5 {
		t.Fatalf("physical weapon cost=%d known=%t, want 5/true", got, ok)
	}
	magical := partySkillCandidate{level: 1, baseMPByLevel: []int{17}, mpRules: shared.SkillMPRules{Known: true, WeaponEffect: 2}}
	if got, ok := r.partySkillMPCostUnsafe(magical); !ok || got != 17 {
		t.Fatalf("magical weapon cost=%d known=%t, want 17/true", got, ok)
	}
	r.characterBaseInfo.equipment.known = false
	if _, ok := r.partySkillMPCostUnsafe(physical); ok {
		t.Fatal("unknown weapon type produced an effective cost")
	}
}

func TestCharacterResourcePoolDoesNotInventMissingEquipment(t *testing.T) {
	info := characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}
	var record [23]byte
	record[0] = 10
	binary.LittleEndian.PutUint32(record[1:5], 9999)
	info.equipment.slots[10] = string(record[:])
	r := &RobotVo{partySkillLoaded: true, partySkillJob: 0, characterLevel: characterLevelInfo{known: true, level: 1}, characterBaseInfo: info}
	shared.SetResourceEquipment(nil)
	r.initializeCharacterResourcesUnsafe()
	if r.characterResources.equipmentComplete {
		t.Fatalf("missing equipment catalog became known pool: %+v", r.characterResources)
	}
}

func TestPostLoginUnknownSkillInputsDoNotCast(t *testing.T) {
	for _, tc := range []struct {
		name      string
		candidate partySkillCandidate
		mpKnown   bool
	}{
		{"missing base table", partySkillCandidate{mpRules: shared.SkillMPRules{Known: true}}, true},
		{"unknown definition rules", partySkillCandidate{baseMPByLevel: []int{6}}, true},
		{"unknown current MP", partySkillCandidate{baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true}}, false},
		{"command discount with missing equipment", partySkillCandidate{baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true, CommandReductionPermille: 20}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			r, self, _ := basicAttackTestRobot(t, now)
			r.characterBaseInfo.known = true
			actor := r.partyDungeonWorld.actors[self]
			actor.mp, actor.mpKnown = 77, tc.mpKnown
			r.partyDungeonWorld.actors[self] = actor
			candidate := tc.candidate
			candidate.skillIndex, candidate.state, candidate.level, candidate.itemCostFree = 46, 28, 1, true
			r.partySkillCandidates = []partySkillCandidate{candidate}
			if _, ready := r.nextPartySkillCandidateUnsafe(now); ready {
				t.Fatal("selected a skill with unknown payment inputs")
			}
			sender, _ := comboTestTransport(t, r)
			if r.sendPartySkillCastUnsafe(sender, now, candidate) || r.partyDungeonWorld.actors[self].mp != 77 {
				t.Fatal("unknown payment was sent or changed MP")
			}
		})
	}
}

func TestWeaponReducedCostIsUsedForSkillAndStateSelection(t *testing.T) {
	setSwordmanWeaponResourceTestDefinition(t)
	now := time.Now()
	r, self, _ := basicAttackTestRobot(t, now)
	r.characterBaseInfo = characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}
	r.characterLevel = characterLevelInfo{known: true, level: 1}
	weapon := make([]byte, 27)
	weapon[0] = 10
	binary.LittleEndian.PutUint32(weapon[1:5], 9001)
	r.characterBaseInfo.equipment.slots[10] = string(weapon)
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{{ID: 9001, ItemType: 1, SubType: 1, Resources: &shared.EquipmentResources{}}})
	t.Cleanup(func() { shared.SetResourceEquipment(nil) })
	actor := r.partyDungeonWorld.actors[self]
	actor.mp, actor.mpKnown = 5, true
	r.partyDungeonWorld.actors[self] = actor
	r.partySkillCandidates = []partySkillCandidate{
		{skillIndex: 46, state: 28, level: 1, itemCostFree: true, baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true, WeaponEffect: 1}},
		{skillIndex: 46, state: 29, level: 1, itemCostFree: true, baseMPByLevel: []int{6}, mpRules: shared.SkillMPRules{Known: true}},
	}
	for range 20 {
		chosen, ready := r.nextPartySkillCandidateUnsafe(now)
		if !ready || chosen.state != 28 {
			t.Fatalf("state selection disagrees with reduced cost: %+v ready=%t", chosen, ready)
		}
	}
	sender, _ := comboTestTransport(t, r)
	if !r.sendPartySkillCastUnsafe(sender, now, r.partySkillCandidates[0]) || r.partyDungeonWorld.actors[self].mp != 0 {
		t.Fatal("affordable reduced-cost cast did not spend exactly five MP")
	}
	// An equipment refresh must not retain the old weapon's reduction.
	r.characterBaseInfo.equipment.slots[10] = ""
	if cost, known := r.partySkillMPCostUnsafe(r.partySkillCandidates[0]); !known || cost != 6 {
		t.Fatalf("unarmed cost=%d known=%t, want 6/true", cost, known)
	}
	r.partySkillJob = 8
	if _, known := r.partySkillMPCostUnsafe(r.partySkillCandidates[0]); known {
		t.Fatal("swordman weapon rates were reused for another job")
	}
}

func setSwordmanWeaponResourceTestDefinition(t *testing.T) {
	t.Helper()
	if err := shared.SetCharacterResourceDefinitions(&shared.CharacterResourceDefinitions{Version: 1,
		Weapons: []shared.CharacterWeaponResources{{Job: 0, SkillInfo: [][4]float32{{1, 1, 1.15, 1.05}, {.95, .95, 1.05, 1}}}}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil) })
}

func TestTitlebookDefaultProjectionMatchesRecordedNativePoolAndRefreshes(t *testing.T) {
	definitions := shared.CharacterResourceDefinitions{Version: 1, TitlebookDefaultKnown: true,
		TitlebookDefault: []shared.ResourceEffect{{Stat: 13, Percent: true, Value: 100}, {Stat: 48, Percent: true, Value: 100}, {Stat: 3, Percent: true, Value: -90}, {Stat: 2, Percent: true, Value: -90}}}
	if err := shared.SetCharacterResourceDefinitions(&definitions); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil) })
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 20},
		characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	// Original Windows Lv20 bank before its 17 titlebook effects: 1035/615,
	// vitality 98, spirit 84. The recorded full pool was 2107/1249.
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[0:4], 10350)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 6150)
	binary.LittleEndian.PutUint16(r.characterBaseInfo.stats[0xa:0xc], 980)
	binary.LittleEndian.PutUint16(r.characterBaseInfo.stats[0xe:0x10], 840)
	r.initializeCharacterResourcesUnsafe()
	if pool := r.characterResources; !pool.titlebookDefaultKnown || pool.definitionHP != 2107 || pool.definitionMP != 1249 || pool.hpObserved || pool.mpObserved {
		t.Fatalf("recorded native titlebook projection=%+v", pool)
	}
	definitions.TitlebookDefault[0].Value = 0
	if err := shared.SetCharacterResourceDefinitions(&definitions); err != nil {
		t.Fatal(err)
	}
	r.initializeCharacterResourcesUnsafe()
	if r.characterResources.definitionHP != 1072 {
		t.Fatalf("catalog reload reused previous projection: %+v", r.characterResources)
	}
	_ = shared.SetCharacterResourceDefinitions(nil)
	r.initializeCharacterResourcesUnsafe()
	if r.characterResources.titlebookDefaultKnown || r.characterResources.definitionHP != 0 {
		t.Fatal("missing titlebook definition retained a known projection")
	}
}

func TestWeaponCostUsesJobSpecificCatalogAndReload(t *testing.T) {
	r := &RobotVo{partySkillLoaded: true, partySkillJob: 8, characterLevel: characterLevelInfo{known: true, level: 1},
		characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	definitions := shared.CharacterResourceDefinitions{Version: 1,
		Weapons: []shared.CharacterWeaponResources{{Job: 8, SkillInfo: [][4]float32{{1.2, 1, .7, 1}}}}}
	if err := shared.SetCharacterResourceDefinitions(&definitions); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil) })
	candidate := partySkillCandidate{level: 1, baseMPByLevel: []int{10}, mpRules: shared.SkillMPRules{Known: true, WeaponEffect: 1}}
	if cost, known := r.partySkillMPCostUnsafe(candidate); !known || cost != 12 {
		t.Fatalf("job-specific physical cost=%d known=%t", cost, known)
	}
	candidate.mpRules.WeaponEffect = 2
	if cost, known := r.partySkillMPCostUnsafe(candidate); !known || cost != 7 {
		t.Fatalf("job-specific magical cost=%d known=%t", cost, known)
	}
	definitions.Weapons[0].SkillInfo[0][2] = .5
	if err := shared.SetCharacterResourceDefinitions(&definitions); err != nil {
		t.Fatal(err)
	}
	if cost, known := r.partySkillMPCostUnsafe(candidate); !known || cost != 5 {
		t.Fatalf("catalog reload cost=%d known=%t", cost, known)
	}
	_ = shared.SetCharacterResourceDefinitions(nil)
	if _, known := r.partySkillMPCostUnsafe(candidate); known {
		t.Fatal("missing catalog fell back to a hardcoded weapon rate")
	}
}

func TestLateEquipmentInitializationPreservesObservedResources(t *testing.T) {
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 1},
		characterBaseInfo:  characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}},
		characterResources: characterResourcePool{hp: 123, mp: 77, hpObserved: true, mpObserved: true, syncPending: true}}
	r.initializeCharacterResourcesUnsafe()
	if pool := r.characterResources; !pool.equipmentComplete || pool.hp != 123 || pool.mp != 77 || !pool.hpObserved || !pool.mpObserved || !pool.syncPending {
		t.Fatalf("late initialization overwrote observed state: %+v", pool)
	}
	r.characterBaseInfo.equipment.known = false
	r.initializeCharacterResourcesUnsafe()
	if pool := r.characterResources; pool.equipmentComplete || pool.weaponTypeKnown || pool.hp != 123 || pool.mp != 77 {
		t.Fatalf("refresh retained stale equipment or lost observations: %+v", pool)
	}
}

func TestEquipmentBankAppliesSelectedOptionSetAndEligibility(t *testing.T) {
	set := shared.EquipmentResourceSet{Items: []int{9001, 9002}, Pieces: 2, HP: 30, MP: 40}
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{
		{ID: 9001, Level: 1, UseJob: []int{0}, Durability: 20, Resources: &shared.EquipmentResources{HP: 10, MP: 20, Vitality: 250, Spirit: 250, Sets: []shared.EquipmentResourceSet{set}}},
		{ID: 9002, Resources: &shared.EquipmentResources{Options: []shared.ResourceStats{{HP: 1000}, {HP: 20, MP: 30}}, Sets: []shared.EquipmentResourceSet{set}}},
		{ID: 9003, Durability: 20, Resources: &shared.EquipmentResources{HP: 1000}},
		{ID: 9004, Level: 2, Resources: &shared.EquipmentResources{HP: 1000}},
		{ID: 9005, UseJob: []int{8}, Resources: &shared.EquipmentResources{HP: 1000}},
	})
	t.Cleanup(func() { shared.SetResourceEquipment(nil) })
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 1},
		characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[0:4], 2000)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1000)
	for slot, id := range map[int]uint32{10: 9001, 0: 9002, 11: 9003, 12: 9004, 13: 9005} {
		record := make([]byte, 27)
		record[0] = byte(slot)
		binary.LittleEndian.PutUint32(record[1:5], id)
		if id == 9001 {
			binary.LittleEndian.PutUint16(record[10:12], 1)
		}
		if id == 9002 {
			binary.LittleEndian.PutUint32(record[16:20], 2)
		}
		r.characterBaseInfo.equipment.slots[slot] = string(record)
	}
	r.initializeCharacterResourcesUnsafe()
	if pool := r.characterResources; !pool.equipmentComplete || pool.equipmentHP != 520 || pool.equipmentMP != 380 || pool.hpObserved || pool.mpObserved {
		t.Fatalf("equipment option/set/eligibility bank = %+v", pool)
	}
}
