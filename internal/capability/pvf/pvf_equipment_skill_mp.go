package pvf

import (
	"strings"

	"robot/internal/shared"
)

// Keep only unconditional MP entries for the dungeon payment route. The native
// option matcher uses index zero, exact skill/job (or job 11), and a game-mode
// predicate. Other indices and contexts cannot be folded into this payment.
func equipmentSkillMP(tokens []pvfDefinitionToken) ([]shared.EquipmentSkillMP, bool) {
	paired := make(map[string]bool)
	for _, token := range tokens {
		if len(token.text) > 2 && token.kind == 5 && token.text[:2] == "[/" {
			paired["["+token.text[2:]] = true
		}
	}
	var out []shared.EquipmentSkillMP
	var stack []string
	nestingUnknown := false
	unknown := false
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if token.kind != 5 {
			continue
		}
		if token.text == "[skill data up]" {
			end := i + 1
			for end < len(tokens) && tokens[end].kind != 5 {
				end++
			}
			section := tokens[i+1 : end]
			closed := end < len(tokens) && tokens[end].text == "[/skill data up]"
			if !closed || len(section)%7 != 0 {
				// A truncated tuple can hide an MP entry; preserve uncertainty.
				unknown = true
			} else {
				for at := 0; at < len(section); at += 7 {
					entry := section[at : at+7]
					if entry[3].text != "[mp]" {
						continue
					}
					job := jobID(strings.Trim(entry[0].text, "[]"))
					if job == 100 {
						job = 11 // Native skill options use 11 as the all-job value.
					}
					if len(stack) != 0 || nestingUnknown || job < 0 || job > 11 ||
						!strings.HasPrefix(entry[0].text, "[") || !strings.HasSuffix(entry[0].text, "]") ||
						entry[0].kind != 7 || entry[1].kind != 2 || entry[1].value < 0 ||
						entry[2].kind != 7 || entry[3].kind != 7 || entry[4].kind != 2 || entry[4].value != 0 ||
						entry[5].kind != 7 || entry[6].kind != 2 ||
						(entry[5].text != "+" && entry[5].text != "%") ||
						(entry[2].text != "[all]" && entry[2].text != "[dungeon type]") {
						unknown = true
						continue
					}
					out = append(out, shared.EquipmentSkillMP{Job: job, Skill: int(entry[1].value), Percent: entry[5].text == "%", Value: int(entry[6].value)})
				}
			}
			i = end
			if !closed {
				i--
			}
			continue
		}
		if len(token.text) > 2 && token.text[:2] == "[/" {
			if len(stack) > 0 && stack[len(stack)-1] == "["+token.text[2:] {
				stack = stack[:len(stack)-1]
			} else {
				// An unrelated close cannot make a conditional rule top-level.
				nestingUnknown = true
			}
		} else if paired[token.text] || token.text == "[if]" || token.text == "[then]" || token.text == "[set ability]" || token.text == "[piece set ability]" {
			stack = append(stack, token.text)
		}
	}
	return out, unknown
}
