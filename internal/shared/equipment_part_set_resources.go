package shared

import (
	"fmt"
	"slices"
)

// EquipmentPartSetResources comes from etc/equipmentpartset.etc, independently
// of equipment.lst. Ability keys are exact native map keys; zero denotes
// [set ability]. The catalog is only declarative; runtime consumers must
// resolve equipped references and known piece thresholds before activation.
type EquipmentPartSetResources struct {
	Index            int                       `json:"index"`
	Path             string                    `json:"path"`
	Members          []EquipmentPartSetMember  `json:"members"`
	Abilities        []EquipmentPartSetAbility `json:"abilities"`
	AbilitiesUnknown bool                      `json:"abilities_unknown,omitempty"`
}

type EquipmentPartSetMember struct {
	Name string   `json:"name"`
	Slot int      `json:"slot"`
	Data [2]int32 `json:"data"` // Preserve the registry's two integers verbatim.
}

type EquipmentPartSetAbility struct {
	Pieces         int                `json:"pieces"`
	SkillMP        []EquipmentSkillMP `json:"skill_mp,omitempty"`
	SkillMPUnknown bool               `json:"skill_mp_unknown,omitempty"`
}

func cloneEquipmentPartSet(set EquipmentPartSetResources) EquipmentPartSetResources {
	set.Members = slices.Clone(set.Members)
	set.Abilities = slices.Clone(set.Abilities)
	for i := range set.Abilities {
		set.Abilities[i].SkillMP = slices.Clone(set.Abilities[i].SkillMP)
	}
	return set
}

func (s *characterResourceDefinitionsSnapshot) setEquipmentPartSets(definitions *CharacterResourceDefinitions) error {
	if !definitions.EquipmentPartSetsKnown && len(definitions.EquipmentPartSets) != 0 {
		return fmt.Errorf("unknown equipment part-set catalog contains definitions")
	}
	s.partSetsKnown = definitions.EquipmentPartSetsKnown
	s.partSets = make(map[int]EquipmentPartSetResources, len(definitions.EquipmentPartSets))
	for _, set := range definitions.EquipmentPartSets {
		if set.Index < 0 || set.Path == "" || len(set.Members) == 0 || len(set.Members) > 26 {
			return fmt.Errorf("invalid equipment part set index=%d path=%q members=%d", set.Index, set.Path, len(set.Members))
		}
		if _, duplicate := s.partSets[set.Index]; duplicate {
			return fmt.Errorf("duplicate equipment part set %d", set.Index)
		}
		for _, member := range set.Members {
			if member.Slot < 0 || member.Slot >= 26 {
				return fmt.Errorf("invalid equipment part-set member slot %d", member.Slot)
			}
		}
		keys := make(map[int]bool, len(set.Abilities))
		for _, ability := range set.Abilities {
			if int(int32(ability.Pieces)) != ability.Pieces || keys[ability.Pieces] {
				return fmt.Errorf("invalid or duplicate equipment part-set key %d", ability.Pieces)
			}
			keys[ability.Pieces] = true
			for _, mp := range ability.SkillMP {
				if mp.Job < 0 || mp.Job > 11 || mp.Skill < 0 || int(int32(mp.Skill)) != mp.Skill || int(int32(mp.Value)) != mp.Value {
					return fmt.Errorf("invalid equipment part-set MP entry %+v", mp)
				}
			}
		}
		s.partSets[set.Index] = cloneEquipmentPartSet(set)
	}
	return nil
}

func EquipmentPartSetsKnown() bool {
	snapshot := characterResourceDefinitions.Load()
	return snapshot != nil && snapshot.partSetsKnown
}

func EquipmentPartSet(index int) (EquipmentPartSetResources, bool) {
	snapshot := characterResourceDefinitions.Load()
	if snapshot == nil || !snapshot.partSetsKnown {
		return EquipmentPartSetResources{}, false
	}
	set, ok := snapshot.partSets[index]
	return cloneEquipmentPartSet(set), ok
}
