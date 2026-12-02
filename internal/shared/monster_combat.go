package shared

// MonsterCombatDefinition retains the .mob ability-category multipliers for
// the ordinary base-table pass. A nil definition means that pass is unknown.
// Entries follow strength, intelligence, physical attack/defense, magical
// attack/defense. Values are percentages; absence uses the unchanged base.
type MonsterCombatDefinition struct {
	Percent [6]float32 `json:"percent"`
}

type MonsterCombatStats struct {
	Strength, Intelligence          int32
	PhysicalAttack, PhysicalDefense int32
	MagicalAttack, MagicalDefense   int32
}

// AuthoredCombatStats resolves only the ordinary common-monster base pass.
// Difficulty, champion, passive and runtime effects are not part of this bank;
// it neither establishes a received hit nor initializes a monster's current HP.
func (definition MonsterDefinition) AuthoredCombatStats(level int) (MonsterCombatStats, bool) {
	snapshot := monsterSnapshot.Load()
	if definition.Combat == nil || snapshot == nil || level < 1 || level > len(snapshot.base) {
		return MonsterCombatStats{}, false
	}
	row := snapshot.base[level-1]
	if row[0] != int32(level) {
		return MonsterCombatStats{}, false
	}
	columns := [...]int{1, 3, 7, 8, 9, 10}
	var values [6]int32
	for index, column := range columns {
		// Keep the authored integer percentage through the float32 product and
		// truncate the resulting bank value once.
		values[index] = int32(float32(float32(row[column])*definition.Combat.Percent[index]) / 100)
	}
	return MonsterCombatStats{values[0], values[1], values[2], values[3], values[4], values[5]}, true
}
