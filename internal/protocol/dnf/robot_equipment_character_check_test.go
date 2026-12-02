package dnf

import (
	"encoding/binary"
	"testing"

	"robot/internal/shared"
)

func TestRuntimeCharacterItemCheckCannotProduceAnEquipmentBank(t *testing.T) {
	shared.SetResourceEquipment([]shared.EquipmentCatalogItem{
		{ID: 11286, CharacterItemCheck: true, Resources: &shared.EquipmentResources{HP: 400, Vitality: 60,
			SkillMP: []shared.EquipmentSkillMP{{Job: 0, Skill: 1, Value: -10}}}},
		{ID: 10000, Resources: &shared.EquipmentResources{}},
	})
	t.Cleanup(func() { shared.SetResourceEquipment(nil) })
	r := &RobotVo{partySkillLoaded: true, characterLevel: characterLevelInfo{known: true, level: 20},
		characterBaseInfo: characterBasicInfo{known: true, equipment: characterEquipmentInfo{known: true}}}
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[0:4], 1800)
	binary.LittleEndian.PutUint32(r.characterBaseInfo.stats[4:8], 1400)
	record := make([]byte, 27)
	record[0] = 12
	for _, id := range []uint32{11286, 10000, 11286} {
		binary.LittleEndian.PutUint32(record[1:5], id)
		r.characterBaseInfo.equipment.slots[12] = string(record)
		r.initializeCharacterResourcesUnsafe()
		if r.characterResources.equipmentComplete != (id == 10000) {
			t.Fatalf("item %d: resource completeness=%t", id, r.characterResources.equipmentComplete)
		}
		_, payable := r.partySkillMPCostUnsafe(partySkillCandidate{skillIndex: 1, level: 1,
			baseMPByLevel: []int{20}, mpRules: shared.SkillMPRules{Known: true}})
		if payable != (id == 10000) {
			t.Fatalf("unresolved equipment supplied a payment modifier: item=%d payable=%t", id, payable)
		}
		if r.characterResources.hpObserved || r.characterResources.mpObserved {
			t.Fatal("equipment replacement initialized current HP/MP")
		}
	}
}
