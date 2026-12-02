package shared

import (
	"fmt"
	"math"
	"slices"
)

// EquipmentReinforcement retains the native 17-column upgrade.etc rows. Rows
// start at reinforcement level one; the last six columns are the alternate mode.
type EquipmentReinforcement struct {
	Level  [4]float32    `json:"level"`
	Rarity [6]float32    `json:"rarity"`
	Rows   [][17]float32 `json:"rows"`
}

type EquipmentDamageReduction struct {
	PhysicalFlat    int     `json:"physical_flat,omitempty"`
	MagicalFlat     int     `json:"magical_flat,omitempty"`
	PhysicalPercent float32 `json:"physical_percent,omitempty"`
	MagicalPercent  float32 `json:"magical_percent,omitempty"`
}

func (s *characterResourceDefinitionsSnapshot) setReinforcement(table *EquipmentReinforcement) error {
	if table == nil {
		return nil
	}
	copy := *table
	copy.Rows = slices.Clone(table.Rows)
	if len(copy.Rows) == 0 || len(copy.Rows) > 255 {
		return fmt.Errorf("invalid reinforcement row count %d", len(copy.Rows))
	}
	valid := func(v float32) bool { return v >= 0 && !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	for _, v := range copy.Level {
		if !valid(v) || v == 0 {
			return fmt.Errorf("invalid reinforcement level divisor %g", v)
		}
	}
	for _, v := range copy.Rarity {
		if !valid(v) {
			return fmt.Errorf("invalid reinforcement rarity weight %g", v)
		}
	}
	for _, row := range copy.Rows {
		for _, v := range row {
			if !valid(v) {
				return fmt.Errorf("invalid reinforcement table value %g", v)
			}
		}
	}
	s.reinforcement = &copy
	return nil
}

// ReinforcementDefense follows 0x122faa0 and 0x79e63a/0x79e72d, then the
// ordinary equipment-bank branch of 0x785150. Armor and accessories truncate
// each item's fixed reduction before the character sums them.
func (item EquipmentCatalogItem) ReinforcementDefense(slot, upgrade int) (EquipmentDamageReduction, bool) {
	var out EquipmentDamageReduction
	if upgrade == 0 || slot < 12 || slot > 19 {
		return out, true
	}
	s := characterResourceDefinitions.Load()
	if s == nil || s.reinforcement == nil {
		return out, false
	}
	table := s.reinforcement
	if upgrade < 1 || upgrade > len(table.Rows) || item.Grade < 0 || item.Grade >= 100 || item.Rarity < 0 || item.Rarity >= len(table.Rarity) {
		return out, false
	}
	row, weight := table.Rows[upgrade-1], table.Rarity[item.Rarity]
	index, divisor := 1, table.Level[1]
	if slot >= 17 {
		index, divisor = 3, table.Level[2]
	}
	level := float32(float32(item.Grade)/divisor) + 1
	flat := int(float32(float32(level*row[index]) * weight))
	percent := float32(row[index+1] * weight)
	if slot < 17 {
		out.PhysicalFlat, out.PhysicalPercent = flat, percent
	} else {
		out.MagicalFlat, out.MagicalPercent = flat, percent
	}
	return out, true
}
