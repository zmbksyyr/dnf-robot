package pvf

import (
	"math"
	"strconv"

	"robot/internal/shared"
)

func extractDamageFormula(archive *pvfArchive) *shared.DamageFormulaConstants {
	file := archive.files["etc/etcparameter.etc"]
	if file == nil {
		return nil
	}
	tokens, valid := archive.definitionTokens(file.Data)
	if !valid {
		return nil
	}
	// This is an unpaired numeric section, terminated by the next kind-5 tag.
	for i, token := range tokens {
		if token.kind != 5 || token.text != "[damage fomula constant]" {
			continue
		}
		start, end := i+1, i+1
		for end < len(tokens) && tokens[end].kind != 5 {
			end++
		}
		if end-start != 27 {
			return nil
		}
		var constants shared.DamageFormulaConstants
		for index, token := range tokens[start:end] {
			var value float32
			switch token.kind {
			case 2:
				value = float32(token.value)
			case 4:
				value = math.Float32frombits(uint32(token.value))
			case 0:
				parsed, err := strconv.ParseFloat(token.text, 32)
				if err != nil {
					return nil
				}
				value = float32(parsed)
			default:
				return nil
			}
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return nil
			}
			constants[index] = value
		}
		return &constants
	}
	return nil
}
