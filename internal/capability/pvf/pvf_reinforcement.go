package pvf

import (
	"math"
	"strconv"

	"robot/internal/shared"
)

func extractReinforcement(archive *pvfArchive) *shared.EquipmentReinforcement {
	file := archive.files["etc/upgrade.etc"]
	if file == nil {
		return nil
	}
	tokens, valid := archive.definitionTokens(file.Data)
	if !valid {
		return nil
	}
	var out shared.EquipmentReinforcement
	for _, field := range []struct {
		tag    string
		values []float32
	}{{"level", out.Level[:]}, {"stat weights by rarity", out.Rarity[:]}} {
		section, known := characterResourceSection(tokens, field.tag)
		if !known || len(section) != len(field.values) {
			return nil
		}
		for i, token := range section {
			value, ok := reinforcementNumber(token)
			if !ok {
				return nil
			}
			field.values[i] = value
		}
	}
	section, known := characterResourceSection(tokens, "table")
	if !known || len(section) == 0 || len(section)%17 != 0 || len(section) > 255*17 {
		return nil
	}
	out.Rows = make([][17]float32, len(section)/17)
	for i, token := range section {
		value, ok := reinforcementNumber(token)
		if !ok {
			return nil
		}
		out.Rows[i/17][i%17] = value
	}
	return &out
}

func reinforcementNumber(token pvfDefinitionToken) (float32, bool) {
	var value float32
	switch token.kind {
	case 2:
		value = float32(token.value)
	case 4:
		value = math.Float32frombits(uint32(token.value))
	case 0:
		parsed, err := strconv.ParseFloat(token.text, 32)
		if err != nil {
			return 0, false
		}
		value = float32(parsed)
	default:
		return 0, false
	}
	return value, value >= 0 && !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}
