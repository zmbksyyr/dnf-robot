package pvf

import (
	"strings"
	"testing"

	"robot/internal/shared"
)

func TestTitlebookOlderCategoriesAndNonResourceRewards(t *testing.T) {
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil) })
	var source strings.Builder
	for _, name := range []string{"general", "specific"} {
		source.WriteString("[title collection info]\n`" + name + "` 10\n")
		for slot := 0; slot < 10; slot++ {
			source.WriteString(string(rune('0'+slot)) + " -1\n")
		}
		source.WriteString("[/title collection info]\n[section]\n`" + name + "`\n[section name] `chapter`\n[reward type]\n[physical critical hit rate] `+` 5\n[equipment magical attack] `+` 10\n[jump power] `+` 100\n[hp regen rate] `+` 1200\n[hp max] `+` 80\n[/reward type]\n[/section]\n")
	}
	tokens, _ := textDefinitionTokens(source.String())
	categories, known := parseTitlebookCollectionResources(tokens)
	if !known || len(categories) != 4 || len(categories[2].Elements) != 0 || len(categories[3].Sections) != 0 {
		t.Fatalf("older categories: known=%t categories=%+v", known, categories)
	}
	if err := shared.SetCharacterResourceDefinitions(&shared.CharacterResourceDefinitions{Version: 1, TitlebookDefaultKnown: true, TitlebookCollectionKnown: true, TitlebookCollection: categories}); err != nil {
		t.Fatal(err)
	}
	effects, defaultKnown, collectionKnown := shared.TitlebookResourceEffects([4][]bool{make([]bool, 10), make([]bool, 10)}, 0)
	if !defaultKnown || !collectionKnown || len(effects) != 2 || effects[0].Stat != 13 || effects[0].Value != 80 {
		t.Fatalf("older resource effects: %v %t %t", effects, defaultKnown, collectionKnown)
	}
	// A category that is present but lacks its closing section is still unknown.
	tokens, _ = textDefinitionTokens(strings.TrimSuffix(source.String(), "[/section]\n"))
	if _, known := parseTitlebookCollectionResources(tokens); known {
		t.Fatal("accepted a truncated declared category")
	}
}
