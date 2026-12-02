package shared

import (
	"fmt"
	"slices"
)

// CharacterArmorMastery retains the ordinary static vector before PVP overrides.
// Native vector lookups return zero for missing indices.
type CharacterArmorMastery struct {
	Job    int     `json:"job"`
	Skill  int     `json:"skill"`
	Static []int32 `json:"static"`
}

// ArmorMasterySkills follows native 0x854bd0's learned-skill priority.
func ArmorMasterySkills(job, armor int) []int {
	var skills []int
	switch armor {
	case 0:
		switch job {
		case 0:
			skills = []int{93}
		case 1, 7:
			skills = []int{97}
		case 2, 5:
			skills = []int{91}
		case 3:
			skills = []int{107, 108}
		case 4:
			skills = []int{68}
		case 6:
			skills = []int{63}
		}
		skills = append(skills, 187)
		if job == 8 {
			skills = append(skills, 36)
		}
	case 1:
		switch job {
		case 2, 5:
			skills = []int{55, 61}
		case 3:
			skills = []int{67, 102}
		case 6:
			skills = []int{61, 64, 60}
		case 8:
			skills = []int{37}
		}
		skills = append(skills, 185)
	case 2:
		switch job {
		case 0:
			skills = []int{94}
		case 1, 7:
			skills = []int{56, 57}
		case 4:
			skills = []int{91}
		case 6:
			skills = []int{62}
		}
		skills = append(skills, 172)
	case 3:
		switch job {
		case 0:
			skills = []int{56}
		case 1:
			skills = []int{73}
		case 2, 5:
			skills = []int{92}
		case 4:
			skills = []int{96, 126}
		}
		skills = append(skills, 173)
		if job == 7 {
			skills = append(skills, 73)
		}
	case 4:
		switch job {
		case 0:
			skills = []int{61}
		case 4:
			skills = []int{34, 92}
		}
		skills = append(skills, 196)
	}
	return skills
}

func (s *characterResourceDefinitionsSnapshot) setArmorMasteries(entries []CharacterArmorMastery) error {
	s.armorMasteries = make(map[[2]int][]int32, len(entries))
	for _, entry := range entries {
		key := [2]int{entry.Job, entry.Skill}
		if entry.Job < 0 || entry.Job > 10 || entry.Skill <= 0 || entry.Skill > 255 || len(entry.Static) > 4096 {
			return fmt.Errorf("invalid armor mastery job=%d skill=%d", entry.Job, entry.Skill)
		}
		if _, exists := s.armorMasteries[key]; exists {
			return fmt.Errorf("duplicate armor mastery %v", key)
		}
		s.armorMasteries[key] = slices.Clone(entry.Static)
	}
	return nil
}

// ArmorMasteryWeights accumulates eligible equipment in USERINFO slot order.
type ArmorMasteryWeights struct {
	Weight, Level [5]float32
}

// The effective level uses PVF [grade], independently of wearing [minimum level].
func (w *ArmorMasteryWeights) Add(slot, armor, grade, rarity, upgrade int) bool {
	weights := [...]float32{.30, .20, .25, .15, .10}
	rarityLevels := [...]int{0, 0, 3, 6, 7, 4}
	if slot < 12 || slot > 16 || armor < 0 || armor >= 5 || rarity < 0 || rarity >= len(rarityLevels) {
		return false
	}
	weight := weights[slot-12]
	effective := grade + rarityLevels[rarity] + (upgrade&31)/3
	w.Weight[armor] = float32(w.Weight[armor] + weight)
	w.Level[armor] = float32(w.Level[armor] + float32(weight*float32(effective)))
	return true
}

type armorMasteryStats struct {
	flat  [4]int32 // HP, MP, vitality, spirit
	level [4]float32
}

// ArmorMasteryResourceBonus follows 0x997560/0x997910's vector updates, then
// 0x996ab0's per-type truncation. It does not establish current HP or MP.
func ArmorMasteryResourceBonus(job int, learned []byte, weights ArmorMasteryWeights) (ResourceBonus, bool) {
	s := characterResourceDefinitions.Load()
	var banks [5]armorMasteryStats
	for armor := range banks {
		skill := 0
		for _, candidate := range ArmorMasterySkills(job, armor) {
			if candidate < len(learned) && learned[candidate] > 0 {
				skill = candidate
				break
			}
		}
		if skill == 0 {
			banks[armor] = armorMasteryStats{}
			continue
		}
		if s == nil {
			return ResourceBonus{}, false
		}
		data, known := s.armorMasteries[[2]int{job, skill}]
		if !known {
			return ResourceBonus{}, false
		}
		value := func(index int) int32 {
			if index >= len(data) {
				return 0
			}
			return data[index]
		}
		ordinary := func(target int) {
			for stat, index := range [...]int{8, 10, 6, 2} {
				banks[target].flat[stat] = value(index)
				banks[target].level[stat] = float32(float32(value(index+1)) * float32(.1))
			}
		}
		// Extras divide by ten; ordinary coefficients multiply by float32(.1).
		pair := func(target, stat, index int, add bool) {
			flat, coefficient := value(index), float32(float32(value(index+1))/10)
			if add {
				banks[target].flat[stat] += flat
				banks[target].level[stat] = float32(banks[target].level[stat] + coefficient)
			} else {
				banks[target].flat[stat], banks[target].level[stat] = flat, coefficient
			}
		}
		ordinary(armor)
		if armor == 0 {
			// Cloth replaces flat extras and adds level coefficients.
			for i, stat := range [...]int{3, 2} {
				index := 18 + i*2
				banks[0].flat[stat] = value(index)
				banks[0].level[stat] = float32(banks[0].level[stat] + float32(float32(value(index+1))/10))
			}
		}
		switch job {
		case 0:
			switch skill {
			case 56:
				pair(3, 0, 15, true)
			case 61:
				pair(4, 3, 20, true)
				pair(4, 1, 22, true)
				pair(4, 2, 24, true)
			}
		case 1, 7:
			switch skill {
			case 57:
				pair(2, 2, 20, false)
			case 73:
				pair(3, 3, 17, false)
				pair(3, 2, 19, false)
			}
		case 2, 5:
			if skill == 61 {
				pair(1, 3, 20, false)
			}
		case 3:
			switch skill {
			case 67:
				pair(1, 3, 20, false)
			case 102:
				pair(1, 3, 18, false)
			}
		case 4:
			switch skill {
			case 34:
				pair(4, 0, 20, false)
				pair(4, 1, 22, false)
				pair(4, 2, 24, false)
				pair(4, 3, 26, false)
			case 96:
				pair(3, 0, 19, false)
			case 126:
				pair(3, 3, 18, false)
				pair(3, 2, 20, false)
			case 92:
				pair(4, 0, 20, false)
			}
		case 6:
			switch skill {
			case 60, 61, 62, 64:
				ordinary(2)
				pair(2, 3, 15, false)
				pair(2, 1, 17, false)
			case 63:
				ordinary(0)
				pair(0, 3, 16, false)
				pair(0, 1, 18, false)
			}
		case 8:
			if skill == 37 {
				pair(1, 3, 18, false)
			}
		}
	}
	var totals [4]int32
	for armor, bank := range banks {
		for stat := range totals {
			flat := float32(float32(bank.flat[stat]) * weights.Weight[armor])
			level := float32(bank.level[stat] * weights.Level[armor])
			totals[stat] += int32(float32(flat + level))
		}
	}
	return ResourceBonus{HP: totals[0], MP: totals[1], Vitality: totals[2], Spirit: totals[3]}, true
}
