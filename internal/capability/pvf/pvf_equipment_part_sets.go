package pvf

import (
	"strings"

	"robot/internal/shared"
)

// Retain raw declarations rather than choosing a winner for repeated fields.
// Malformed or nested definitions cannot establish a known absence/reference.
func equipmentPartSetIndices(tokens []pvfDefinitionToken) ([]int, bool) {
	paired := make(map[string]bool)
	for _, token := range tokens {
		if token.kind == 5 && strings.HasPrefix(token.text, "[/") {
			paired["["+token.text[2:]] = true
		}
	}
	var indices []int
	var stack []string
	known := true
	for i, token := range tokens {
		if token.kind != 5 {
			continue
		}
		if token.text == "[part set index]" {
			if len(stack) != 0 {
				known = false
			} else if i+1 < len(tokens) && tokens[i+1].kind == 2 {
				indices = append(indices, int(tokens[i+1].value))
			} else {
				known = false
			}
			if i+2 < len(tokens) && tokens[i+2].kind != 5 {
				known = false
			}
		}
		if strings.HasPrefix(token.text, "[/") {
			if len(stack) == 0 || stack[len(stack)-1] != "["+token.text[2:] {
				known = false
			} else {
				stack = stack[:len(stack)-1]
			}
		} else if paired[token.text] || token.text == "[if]" || token.text == "[then]" || token.text == "[set ability]" || token.text == "[piece set ability]" {
			stack = append(stack, token.text)
		}
	}
	return indices, known && len(stack) == 0
}

// The native 26 global slot names, also used by USERINFO. Effect-part sets
// have a different registry and must not enter this attribute catalog.
var equipmentPartSetSlotNames = [...]string{
	"[hat avatar]", "[hair avatar]", "[face avatar]", "[coat avatar]", "[pants avatar]",
	"[shoes avatar]", "[breast avatar]", "[waist avatar]", "[skin avatar]", "[aurora avatar]",
	"[weapon]", "[title name]", "[coat]", "[shoulder]", "[pants]", "[shoes]", "[waist]",
	"[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[creature]",
	"[artifact red]", "[artifact blue]", "[artifact green]",
}

func parseEquipmentPartSetRegistry(tokens []pvfDefinitionToken) ([]shared.EquipmentPartSetResources, bool) {
	var out []shared.EquipmentPartSetResources
	seen := make(map[int]bool)
	for len(tokens) > 0 {
		if tokens[0].kind != 5 || tokens[0].text != "[equipment part set]" {
			return nil, false
		}
		end := 1
		for end < len(tokens) && tokens[end].kind != 5 {
			end++
		}
		if end == len(tokens) || tokens[end].text != "[/equipment part set]" {
			return nil, false
		}
		row := tokens[1:end]
		if len(row) < 6 || (len(row)-2)%4 != 0 || row[0].kind != 2 || row[0].value < 0 || row[1].kind != 7 || row[1].text == "" {
			return nil, false
		}
		set := shared.EquipmentPartSetResources{Index: int(row[0].value), Path: normalizePVFPath("equipment/" + row[1].text)}
		if seen[set.Index] {
			return nil, false
		}
		seen[set.Index] = true
		for pos := 2; pos < len(row); pos += 4 {
			m := row[pos : pos+4]
			if m[0].kind != 7 || m[1].kind != 7 || m[2].kind != 2 || m[3].kind != 2 {
				return nil, false
			}
			slot := -1
			for i, name := range equipmentPartSetSlotNames {
				if m[1].text == name {
					slot = i
					break
				}
			}
			if slot < 0 || len(set.Members) >= 26 {
				return nil, false
			}
			set.Members = append(set.Members, shared.EquipmentPartSetMember{Name: m[0].spelling, Slot: slot, Data: [2]int32{m[2].value, m[3].value}})
		}
		out = append(out, set)
		tokens = tokens[end+1:]
	}
	return out, true
}

func parseEquipmentPartSetAbilities(tokens []pvfDefinitionToken) ([]shared.EquipmentPartSetAbility, bool) {
	var out []shared.EquipmentPartSetAbility
	keys := make(map[int]bool)
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if token.kind != 5 {
			continue
		}
		if token.text == "[/set ability]" || token.text == "[/piece set ability]" {
			return nil, false
		}
		if token.text != "[set ability]" && token.text != "[piece set ability]" {
			continue
		}
		key, start := 0, i+1
		if token.text == "[piece set ability]" {
			if start == len(tokens) || tokens[start].kind != 2 {
				return nil, false
			}
			key, start = int(tokens[start].value), start+1
		}
		if keys[key] {
			return nil, false
		}
		keys[key] = true
		end, close := start, "[/"+token.text[1:]
		for end < len(tokens) && !(tokens[end].kind == 5 && tokens[end].text == close) {
			if tokens[end].kind == 5 && (tokens[end].text == "[set ability]" || tokens[end].text == "[piece set ability]" || tokens[end].text == "[/set ability]" || tokens[end].text == "[/piece set ability]") {
				return nil, false
			}
			end++
		}
		if end == len(tokens) {
			return nil, false
		}
		mp, unknown := equipmentSkillMP(tokens[start:end])
		out = append(out, shared.EquipmentPartSetAbility{Pieces: key, SkillMP: mp, SkillMPUnknown: unknown})
		i = end
	}
	return out, true
}

func extractEquipmentPartSets(archive *pvfArchive) ([]shared.EquipmentPartSetResources, bool) {
	file := archive.files["etc/equipmentpartset.etc"]
	if file == nil {
		return nil, false
	}
	tokens, valid := archive.definitionTokensWithLiteralWhitespace(file.Data, true)
	if !valid {
		return nil, false
	}
	sets, valid := parseEquipmentPartSetRegistry(tokens)
	if !valid {
		return nil, false
	}
	for i := range sets {
		file := archive.files[sets[i].Path]
		if file == nil {
			sets[i].AbilitiesUnknown = true
			continue
		}
		tokens, valid := archive.definitionTokens(file.Data)
		if !valid {
			sets[i].AbilitiesUnknown = true
			continue
		}
		sets[i].Abilities, valid = parseEquipmentPartSetAbilities(tokens)
		if !valid {
			sets[i].AbilitiesUnknown = true
		}
	}
	return sets, true
}
