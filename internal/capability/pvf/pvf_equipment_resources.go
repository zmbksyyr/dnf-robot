package pvf

import (
	"strconv"
	"strings"

	"robot/internal/shared"
)

func equipmentResources(body string) *shared.EquipmentResources {
	tokens, _ := textDefinitionTokens(body)
	paired := make(map[string]bool)
	for _, token := range tokens {
		if token.kind == 5 && strings.HasPrefix(token.text, "[/") {
			paired["["+token.text[2:]] = true
		}
	}
	out := &shared.EquipmentResources{}
	out.SkillMP, out.SkillMPUnknown = equipmentSkillMP(tokens)
	var base shared.ResourceStats
	var stack []string
	setIndex := -1
	for i, token := range tokens {
		if token.kind == 5 && strings.HasPrefix(token.text, "[/") {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if token.text == "[/piece set ability]" || token.text == "[/set ability]" {
				setIndex = -1
			}
			continue
		}
		if token.kind == 5 && paired[token.text] {
			if len(stack) == 0 && (token.text == "[piece set ability]" || token.text == "[set ability]") {
				items := pvfSetItemIDs(body)
				pieces := len(items)
				if token.text == "[piece set ability]" && i+1 < len(tokens) {
					pieces = int(tokens[i+1].value)
				}
				out.Sets = append(out.Sets, shared.EquipmentResourceSet{Items: items, Pieces: pieces})
				setIndex = len(out.Sets) - 1
			}
			stack = append(stack, token.text)
			continue
		}
		// Avatar options are one-based in USERINFO's hidden-option DWORD. A job
		// literal immediately following SKILL_LEVEL belongs to that option.
		if len(stack) == 1 && stack[0] == "[avatar select ability]" && token.kind == 7 && strings.HasPrefix(token.text, "[") {
			if i > 0 && tokens[i-1].text == "[skill_level]" {
				continue
			}
			out.Options = append(out.Options, shared.ResourceStats{})
			if i+2 < len(tokens) {
				resourceStat(&out.Options[len(out.Options)-1], token.text, tokens[i+2])
			}
			continue
		}
		if token.kind != 5 || i+1 >= len(tokens) {
			continue
		}
		if len(stack) == 0 {
			resourceStat(&base, token.text, tokens[i+1])
			// Keep both mode values. Native ordinary equipment randomization
			// selects index zero; it does not use the PVP value as a fallback.
			for mode := range out.Combat {
				at := i + 1 + mode
				if at >= len(tokens) || tokens[at].kind != 2 {
					break
				}
				value := int(tokens[at].value)
				switch token.text {
				case "[equipment physical attack]":
					out.Combat[mode].PhysicalAttack += value
				case "[equipment physical defense]":
					out.Combat[mode].PhysicalDefense += value
				case "[equipment magical attack]":
					out.Combat[mode].MagicalAttack += value
				case "[equipment magical defense]":
					out.Combat[mode].MagicalDefense += value
				}
			}
			switch token.text {
			case "[physical attack]":
				out.Strength += int(tokens[i+1].value)
			case "[magical attack]":
				out.Intelligence += int(tokens[i+1].value)
			}
		} else if len(stack) == 1 && setIndex >= 0 {
			var stat shared.ResourceStats
			resourceStat(&stat, token.text, tokens[i+1])
			set := &out.Sets[setIndex]
			set.HP += stat.HP
			set.MP += stat.MP
			set.Vitality += stat.Vitality
			set.Spirit += stat.Spirit
		}
	}
	for _, token := range tokens {
		if token.text == "[no random]" {
			out.NoRandom = true
		}
	}
	out.HP, out.MP, out.Vitality, out.Spirit = base.HP, base.MP, base.Vitality, base.Spirit
	out.HPRate, out.MPRate = base.HPRate, base.MPRate
	return out
}

// Native 0x1310810 reads 34 integers per row: item ID followed by 33 old
// attributes. Nonzero old values select the first randomization pass; the
// current script still supplies the value being randomized.
func equipmentOldStatPrefixes(a *pvfArchive) map[int]uint16 {
	out := make(map[int]uint16)
	file := a.files["equipment/oldequipmentstatinfolist.dat"]
	if file == nil {
		return out
	}
	tokens, valid := a.definitionTokens(file.Data)
	if !valid || len(tokens)%34 != 0 {
		return out
	}
	for at := 0; at < len(tokens); at += 34 {
		var mask uint16
		for index := 0; index < 10; index++ {
			if tokens[at+1+index].value != 0 {
				mask |= 1 << index
			}
		}
		out[int(tokens[at].value)] = mask
	}
	return out
}

func resourceStat(out *shared.ResourceStats, tag string, token pvfDefinitionToken) {
	value := int(token.value)
	switch tag {
	case "[hp max]":
		out.HP += value
	case "[mp max]":
		out.MP += value
	case "[physical defense]":
		out.Vitality += value
	case "[magical defense]":
		out.Spirit += value
	case "[hp max rate]", "[mp max rate]":
		rate, _ := strconv.ParseFloat(token.text, 32)
		if token.kind == 2 {
			rate = float64(token.value)
		}
		if tag == "[hp max rate]" {
			out.HPRate += float32(rate) / 100
		} else {
			out.MPRate += float32(rate) / 100
		}
	}
}
