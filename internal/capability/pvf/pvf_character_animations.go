package pvf

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"robot/internal/shared"
)

const pvfCharacterAnimationExportName = "character_animation_catalog.json"

var characterJobPaths = []string{
	"swordman/swordman", "fighter/fighter", "gunner/gunner", "mage/mage", "priest/priest",
	"gunner/atgunner", "thief/thief", "fighter/atfighter", "mage/atmage", "swordman/demonicswordman", "mage/creatormage",
}

type characterAnimationCatalog struct {
	Version    int                          `json:"version"`
	Characters []shared.CharacterAnimations `json:"characters"`
}

func loadCharacterAnimationCatalog(filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	var catalog characterAnimationCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		return err
	}
	if catalog.Version != 1 {
		return fmt.Errorf("unsupported character animation catalog version %d", catalog.Version)
	}
	shared.SetCharacterAnimations(catalog.Characters)
	return nil
}

func extractCharacterAnimations(archive *pvfArchive) []shared.CharacterAnimations {
	var definitions []shared.CharacterAnimations
	for job, name := range characterJobPaths {
		filename := "character/" + name + ".chr"
		file := archive.files[filename]
		if file == nil {
			continue
		}
		tokens, valid := archive.definitionTokens(file.Data)
		if !valid {
			continue
		}
		definition := shared.CharacterAnimations{Job: job}
		for i, token := range tokens {
			if token.kind != 5 || i+1 >= len(tokens) || tokens[i+1].kind != 7 {
				continue
			}
			var motion *shared.MonsterMotion
			switch token.text {
			case "[waiting motion]":
				motion = &definition.Waiting
			default:
				continue
			}
			motion.Animation = normalizePVFPath(path.Join(path.Dir(filename), strings.ReplaceAll(tokens[i+1].text, "\\", "/")))
			if animation := archive.files[motion.Animation]; animation != nil {
				motion.Frames, motion.Loop, motion.Known = parseAnimation(animation.Data)
			}
		}
		definitions = append(definitions, definition)
	}
	return definitions
}
