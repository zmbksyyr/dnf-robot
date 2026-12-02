package pvf

import "robot/internal/shared"

func extractMonsterBaseParameters(archive *pvfArchive) [][24]int32 {
	file := archive.files["monster/commonmonsterbaseparameter.tbl"]
	if file == nil {
		return nil
	}
	tokens, valid := archive.definitionTokens(file.Data)
	if !valid || len(tokens) == 0 || len(tokens)%24 != 0 {
		return nil
	}
	rows := make([][24]int32, len(tokens)/24)
	for index, token := range tokens {
		if token.kind != 2 {
			return nil
		}
		rows[index/24][index%24] = token.value
	}
	for index, row := range rows {
		if row[0] != int32(index+1) {
			return nil
		}
	}
	return rows
}

func monsterCombatDefinition(tokens []pvfDefinitionToken) *shared.MonsterCombatDefinition {
	out := &shared.MonsterCombatDefinition{Percent: [6]float32{100, 100, 100, 100, 100, 100}}
	stats := map[string]int{"[strength]": 0, "[intelligence]": 1,
		"[equipment_physical_attack]": 2, "[equipment_physical_defense]": 3,
		"[equipment_magical_attack]": 4, "[equipment_magical_defense]": 5}
	inside := false
	for index, token := range tokens {
		// The category itself is a type-5 section; its stat names are type-7
		// literals in real .mob resources (text fixtures may use type 5).
		if token.kind != 5 && token.kind != 7 {
			continue
		}
		switch token.text {
		case "[ability category]":
			inside = true
		case "[/ability category]":
			inside = false
		case "[physical_attack]", "[physical_defense]", "[magical_attack]", "[magical_defense]":
			if inside {
				// These older declarations belong to the separate legacy base table.
				return nil
			}
		default:
			stat, relevant := stats[token.text]
			if !inside || !relevant {
				continue
			}
			// Keep other authored operations unresolved until their bank pass is
			// implemented. Ordinary integer '*' is the observed common-monster route.
			if index+2 >= len(tokens) || tokens[index+1].kind != 7 || tokens[index+1].text != "*" || tokens[index+2].kind != 2 {
				return nil
			}
			if index+3 < len(tokens) && (len(tokens[index+3].text) == 0 || tokens[index+3].text[0] != '[') {
				return nil
			}
			out.Percent[stat] = float32(tokens[index+2].value)
		}
	}
	return out
}
