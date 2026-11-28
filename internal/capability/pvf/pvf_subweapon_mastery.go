package pvf

import "robot/internal/shared"

func extractSubweaponMasteries(archive *pvfArchive) []shared.CharacterSubweaponMastery {
	var out []shared.CharacterSubweaponMastery
	for _, source := range []struct {
		job  int
		list string
		path string
	}{
		{2, "gunnerskill.lst", "gunner/subweaponmastery.skl"},
		{5, "atgunnerskill.lst", "atgunner/subweaponmastery.skl"},
	} {
		for _, skill := range parsePVFList(archive.text("skill/" + source.list)) {
			if skill.ID != 21 || skill.Path != source.path {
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
			entry, known := parseSubweaponMastery(tokens)
			if known {
				entry.Job = source.job
				out = append(out, entry)
			}
		}
	}
	return out
}

func parseSubweaponMastery(tokens []pvfDefinitionToken) (shared.CharacterSubweaponMastery, bool) {
	var out shared.CharacterSubweaponMastery
	dungeon, known := characterResourceSection(tokens, "dungeon")
	if !known {
		return out, false
	}
	static, known := characterResourceSection(dungeon, "static data")
	if !known || len(static) == 0 || len(static) > 4096 {
		return out, false
	}
	for _, token := range static {
		if token.kind != 2 {
			return shared.CharacterSubweaponMastery{}, false
		}
		out.Targets = append(out.Targets, int(token.value))
	}
	levels, known := characterResourceSection(dungeon, "level info")
	if !known || len(levels) < 4 || levels[0].kind != 2 || levels[0].value != 3 || (len(levels)-1)%3 != 0 || len(levels) > 1+255*3 {
		return shared.CharacterSubweaponMastery{}, false
	}
	for i, token := range levels[1:] {
		if token.kind != 2 {
			return shared.CharacterSubweaponMastery{}, false
		}
		if i%3 == 0 {
			out.MPReductionByLevel = append(out.MPReductionByLevel, float32(token.value))
		}
	}
	return out, true
}
