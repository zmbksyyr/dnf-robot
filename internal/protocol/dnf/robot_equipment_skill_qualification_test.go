package dnf

import (
	"encoding/binary"
	"testing"

	"robot/internal/protocol/dnf/crypt"
	"robot/internal/shared"
)

func TestEquipmentSkillRequirementRefreshesWeaponStatsAndPartSetPayment(t *testing.T) {
	// Fixed fc88 PVF: glove 605002 belongs to set 117 and requires skill 199.
	// Native 0x78f6d0 accepts a required skill only at a nonzero learned level.
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{
		{ID: 605002, ItemType: 1, SubType: 3, RequiredSkill: 199, UseJob: []int{1},
			Resources: &shared.EquipmentResources{MP: 60, Combat: [2]shared.EquipmentCombatStats{{PhysicalAttack: 189}}}, PartSetIndices: []int{117}, PartSetIndicesKnown: true},
		{ID: 9001, Resources: &shared.EquipmentResources{}, PartSetIndices: []int{117}, PartSetIndicesKnown: true},
		{ID: 9002, Resources: &shared.EquipmentResources{}, PartSetIndices: []int{117}, PartSetIndicesKnown: true},
	})
	if err := shared.SetCharacterResourceDefinitions(&shared.CharacterResourceDefinitions{
		Version: 1, EquipmentPartSetsKnown: true,
		EquipmentPartSets: []shared.EquipmentPartSetResources{{Index: 117, Path: "equipment/test.equ",
			Members: []shared.EquipmentPartSetMember{{Name: "glove", Slot: 10}},
			Abilities: []shared.EquipmentPartSetAbility{{Pieces: 3,
				SkillMP: []shared.EquipmentSkillMP{{Job: 1, Skill: 67, Percent: true, Value: -20}}}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		shared.SetResourceEquipment(nil)
		_ = shared.SetCharacterResourceDefinitions(nil)
	})
	r := NewRobotVo(nil)
	r.State = StateRun
	r.Cipher = crypt.NewDNFCipher()
	if err := r.Cipher.Initialize(make([]byte, r.Cipher.KeySize())); err != nil {
		t.Fatal(err)
	}
	r.characterLevel = characterLevelInfo{known: true, level: 70}
	r.characterBaseInfo = characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1400)
	for slot, id := range map[int]uint32{10: 605002, 12: 9001, 13: 9002} {
		record := make([]byte, 27)
		record[0] = byte(slot)
		binary.LittleEndian.PutUint32(record[1:5], id)
		r.characterBaseInfo.equipment.slots[slot] = string(record)
	}
	candidate := partySkillCandidate{skillIndex: 67, level: 1, baseMPByLevel: []int{100}, mpRules: shared.SkillMPRules{Known: true}}
	for _, level := range []byte{0, 1, 0, 1} {
		// Real incoming learned-skill parsing/reset path, with unchanged USERINFO.
		body := []byte{0, 0, 1, 0, 199, level, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		packet := makeEncryptedPartyRecvPacket(t, r.Cipher, 19, body)
		r.parsePacket(packet)
		r.partySkillLoaded, r.partySkillJob = true, 1
		cost, known := r.partySkillMPCostUnsafe(candidate)
		wantMP, wantWeapon, wantCost := int32(140), 0, int32(100)
		if level > 0 {
			// This fixture's seed zero gives quality 4: MP 60 becomes 66.
			wantMP, wantWeapon, wantCost = 206, 3, 80
		}
		pool := r.characterResources
		if !known || cost != wantCost || !pool.equipmentComplete || pool.equipmentMP != wantMP || pool.weaponType != wantWeapon {
			t.Fatalf("required skill level=%d: cost=%d/%t MP bank=%d weapon=%d; want %d/%d/%d", level, cost, known, pool.equipmentMP, pool.weaponType, wantCost, wantMP, wantWeapon)
		}
		wantAttack := 0
		if level > 0 {
			wantAttack = 203
		}
		if !pool.equipmentCombatKnown || pool.equipmentCombat.PhysicalAttack != wantAttack {
			t.Fatalf("required skill level=%d combat prefix=%+v known=%t", level, pool.equipmentCombat, pool.equipmentCombatKnown)
		}
		if pool.hpObserved || pool.mpObserved {
			t.Fatal("equipment eligibility initialized current resources")
		}
		t.Logf("required skill level=%d MP bank=%d weapon=%d skill cost=%d", level, pool.equipmentMP, pool.weaponType, cost)
	}
}

func TestPartSetUnknownIsScopedToEquippedReferences(t *testing.T) {
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{
		{ID: 9001, Resources: &shared.EquipmentResources{}, PartSetIndices: []int{2}, PartSetIndicesKnown: true},
		{ID: 9002, Resources: &shared.EquipmentResources{}, PartSetIndices: []int{30052}, PartSetIndicesKnown: true},
	})
	if err := shared.SetCharacterResourceDefinitions(&shared.CharacterResourceDefinitions{Version: 1, EquipmentPartSetsKnown: true,
		EquipmentPartSets: []shared.EquipmentPartSetResources{
			{Index: 2, Path: "equipment/valid.equ", Members: []shared.EquipmentPartSetMember{{Slot: 10}}},
			{Index: 30052, Path: "equipment/incomplete.equ", Members: []shared.EquipmentPartSetMember{{Slot: 10}}, AbilitiesUnknown: true},
		}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shared.SetResourceEquipment(nil); _ = shared.SetCharacterResourceDefinitions(nil) })
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 20}, characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	candidate := partySkillCandidate{skillIndex: 5, level: 1, baseMPByLevel: []int{1}, mpRules: shared.SkillMPRules{Known: true}}
	for _, id := range []uint32{9001, 9002} {
		record := make([]byte, 27)
		record[0] = 10
		binary.LittleEndian.PutUint32(record[1:5], id)
		r.characterBaseInfo.equipment.slots[10] = string(record)
		cost, known := r.partySkillMPCostUnsafe(candidate)
		if known != (id == 9001) || known && cost != 1 {
			t.Fatalf("item=%d payment=%d/%t", id, cost, known)
		}
	}
}
