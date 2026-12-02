package pvf

import "robot/internal/shared"

func extractArmorMasteries(archive *pvfArchive) []shared.CharacterArmorMastery {
	var out []shared.CharacterArmorMastery
	for job, list := range skillJobLists {
		wanted := make(map[int]bool)
		for armor := 0; armor < 5; armor++ {
			for _, skill := range shared.ArmorMasterySkills(job, armor) {
				wanted[skill] = true
			}
		}
		for _, skill := range parsePVFList(archive.text("skill/" + list)) {
			if !wanted[skill.ID] {
				continue
			}
			file := archive.files["skill/"+skill.Path]
			if file == nil {
				continue
			}
			tokens, valid := archive.definitionTokens(file.Data)
			if !valid {
				continue
			}
			if data, known := parseArmorMasteryStatic(tokens); known {
				out = append(out, shared.CharacterArmorMastery{Job: job, Skill: skill.ID, Static: data})
			}
		}
	}
	return out
}

func parseArmorMasteryStatic(tokens []pvfDefinitionToken) ([]int32, bool) {
	// Select ordinary data before mode-specific overrides.
	for i, token := range tokens {
		if token.kind == 5 && (token.text == "[pvp]" || token.text == "[dungeon]") {
			tokens = tokens[:i]
			break
		}
	}
	section, known := characterResourceSection(tokens, "static data")
	if !known || len(section) > 4096 {
		return nil, false
	}
	data := make([]int32, len(section))
	for i, token := range section {
		if token.kind != 2 {
			return nil, false
		}
		data[i] = int32(token.value)
	}
	return data, true
}
