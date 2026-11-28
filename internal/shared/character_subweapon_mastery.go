package shared

import (
	"fmt"
	"math"
	"slices"
)

// CharacterSubweaponMastery preserves the dungeon data consumed by the native
// gunner skill-21 updater. Targets include the entire static-data vector.
type CharacterSubweaponMastery struct {
	Job                int       `json:"job"`
	Targets            []int     `json:"targets"`
	MPReductionByLevel []float32 `json:"mp_reduction_by_level"`
}

func (s *characterResourceDefinitionsSnapshot) setSubweaponMasteries(entries []CharacterSubweaponMastery) error {
	s.subweaponMasteries = make(map[int]CharacterSubweaponMastery)
	for _, entry := range entries {
		if entry.Job != 2 && entry.Job != 5 || len(entry.Targets) == 0 || len(entry.Targets) > 4096 || len(entry.MPReductionByLevel) == 0 || len(entry.MPReductionByLevel) > 255 {
			return fmt.Errorf("invalid subweapon mastery job=%d", entry.Job)
		}
		if _, duplicate := s.subweaponMasteries[entry.Job]; duplicate {
			return fmt.Errorf("duplicate subweapon mastery job=%d", entry.Job)
		}
		for _, value := range entry.MPReductionByLevel {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return fmt.Errorf("invalid subweapon mastery MP reduction job=%d", entry.Job)
			}
		}
		entry.Targets = slices.Clone(entry.Targets)
		entry.MPReductionByLevel = slices.Clone(entry.MPReductionByLevel)
		s.subweaponMasteries[entry.Job] = entry
	}
	return nil
}

// SubweaponMasteryMPRate applies only the native gunner passive. Other passive
// and runtime sources are not represented by this result.
func SubweaponMasteryMPRate(job, skill, level int) (float32, bool) {
	if job != 2 && job != 5 || level <= 0 {
		return 1, true
	}
	s := characterResourceDefinitions.Load()
	if s == nil {
		return 0, false
	}
	entry, known := s.subweaponMasteries[job]
	if !known {
		return 0, false
	}
	// Native level-data lookup returns zero outside its table, rather than
	// repeating the final row. The resulting reduction factor is identity.
	if level > len(entry.MPReductionByLevel) {
		return 1, true
	}
	// The original client's single-precision x87 mode rounds the percentage
	// product before subtracting it from one (30% becomes 0.7000000477).
	percent := float32(entry.MPReductionByLevel[level-1] * float32(0.01))
	factor := float32(1 - percent)
	rate := float32(1)
	for _, target := range entry.Targets {
		if target == skill {
			rate = max(0, float32(rate*factor))
		}
	}
	return rate, true
}
