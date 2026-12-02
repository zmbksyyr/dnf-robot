package pvf

import (
	"testing"

	"robot/internal/shared"
)

func TestLearningCatalogPreservesUnpromotedGrowZero(t *testing.T) {
	a := &pvfArchive{files: map[string]*pvfFile{
		"skill/atmageskill.lst":        {Data: []byte("1\t`atmage/windstrike.skl`\n26\t`atmage/watercannon.skl`")},
		"skill/atmage/windstrike.skl":  {Data: []byte("[maximum level]\n50\n[growtype maximum level]\n10 10 10\n[skill fitness growtype]\n0 1 2\n[/skill fitness growtype]")},
		"skill/atmage/watercannon.skl": {Data: []byte("[maximum level]\n70\n[growtype maximum level]\n50 50 50\n[skill fitness growtype]\n0 1 2\n[/skill fitness growtype]")},
	}}
	shared.SetSkillLearningDefinitions(extractSkillLearningDefinitions(a))
	t.Cleanup(func() { shared.SetSkillLearningDefinitions(nil) })
	got := shared.MaxLearnedSkillsForJob(8, 0)
	if len(got) != 2 || got[0].Level != 10 || got[1].Level != 50 {
		t.Fatalf("base-class maximum skills = %v", got)
	}
}

func TestLearningCatalogDoesNotGrantGuildSkillsToNewCharacters(t *testing.T) {
	a := &pvfArchive{files: map[string]*pvfFile{
		"skill/swordmanskill.lst":       {Data: []byte("5\t`swordman/attack.skl`\n195\t`swordman/hp.skl`\n200\t`swordman/guildstats.skl`\n201\t`swordman/guildexp.skl`")},
		"skill/swordman/attack.skl":     {Data: []byte("[maximum level]\n50\n[purchase gold]\n100")},
		"skill/swordman/hp.skl":         {Data: []byte("[maximum level]\n30\n[growtype maximum level]\n20 20")},
		"skill/swordman/guildstats.skl": {Data: []byte("[maximum level]\n20\n[growtype maximum level]\n8 8\n[purchase gsp]\n1\n[/purchase gsp]")},
		"skill/swordman/guildexp.skl":   {Data: []byte("[maximum level]\n20\n[growtype maximum level]\n8 8\n[purchase gsp]\n0\n[/purchase gsp]")},
	}}
	shared.SetSkillLearningDefinitions(extractSkillLearningDefinitions(a))
	t.Cleanup(func() { shared.SetSkillLearningDefinitions(nil) })
	got := shared.MaxLearnedSkillsForJob(0, 0)
	if len(got) != 2 || got[0] != (shared.LearnedSkill{Index: 5, Level: 50}) || got[1] != (shared.LearnedSkill{Index: 195, Level: 20}) {
		t.Fatalf("new character skills = %v, want ordinary skills 5/195 without guild skills", got)
	}
}
