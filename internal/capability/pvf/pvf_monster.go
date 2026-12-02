package pvf

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"robot/internal/shared"
)

const pvfMonsterExportName = "monster_catalog.json"

type monsterCatalog struct {
	Version  int                        `json:"version"`
	Monsters []shared.MonsterDefinition `json:"monsters"`
	Base     [][24]int32                `json:"base_parameters,omitempty"`
}

func loadMonsterCatalog(filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	var catalog monsterCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		return err
	}
	if catalog.Version != 1 {
		return fmt.Errorf("unsupported monster catalog version %d", catalog.Version)
	}
	shared.SetMonsterCatalog(catalog.Monsters, catalog.Base)
	return nil
}

func extractMonsters(archive *pvfArchive) []shared.MonsterDefinition {
	var definitions []shared.MonsterDefinition
	for _, entry := range parsePVFList(archive.text("monster/monster.lst")) {
		filename := normalizePVFPath(entry.Path)
		if !strings.HasPrefix(filename, "monster/") {
			filename = "monster/" + filename
		}
		file := archive.files[filename]
		if file == nil {
			continue
		}
		tokens, valid := archive.definitionTokens(file.Data)
		if !valid {
			continue
		}
		definition := shared.MonsterDefinition{ID: uint32(entry.ID), Path: filename}
		definition.Combat = monsterCombatDefinition(tokens)
		for i := 0; i < len(tokens); {
			tag := tokens[i]
			i++
			start := i
			for i < len(tokens) && tokens[i].kind != 5 {
				i++
			}
			values := tokens[start:i]
			switch tag.text {
			case "[level]", "[attack speed]":
				var integers []int
				for _, token := range values {
					if token.kind == 2 {
						integers = append(integers, int(token.value))
					}
				}
				if tag.text == "[level]" {
					definition.Level = integers
				} else {
					definition.AttackSpeed = integers
				}
			case "[attack motion]", "[attack info]":
				for _, token := range values {
					if token.kind != 7 {
						continue
					}
					relative := token.text
					if relative != "" {
						relative = normalizePVFPath(path.Join(path.Dir(filename), strings.ReplaceAll(relative, "\\", "/")))
					}
					if tag.text == "[attack info]" {
						definition.Attacks = append(definition.Attacks, shared.MonsterAttack{Path: relative, Info: archive.text(relative)})
						continue
					}
					motion := shared.MonsterMotion{Animation: relative}
					if animation := archive.files[relative]; animation != nil {
						motion.Frames, motion.Loop, motion.Known = parseAnimation(animation.Data)
					}
					definition.Motions = append(definition.Motions, motion)
				}
			}
		}
		definitions = append(definitions, definition)
	}
	return definitions
}

// ANI starts with frame/image counts, length-prefixed image names and typed
// animation properties (property 0 is the loop byte). Each frame has typed
// collision records, an image reference/offset and
// typed properties. Only the delay-only form is resolved here; other properties
// require their native semantics before they can supply collision timing.
func parseAnimation(data []byte) ([]shared.AnimationFrame, int, bool) {
	if len(data) < 6 {
		return nil, 0, false
	}
	count := int(binary.LittleEndian.Uint16(data))
	images := int(binary.LittleEndian.Uint16(data[2:]))
	at := 4
	for i := 0; i < images; i++ {
		if at+4 > len(data) {
			return nil, 0, false
		}
		length := int(binary.LittleEndian.Uint32(data[at:]))
		at += 4
		if length > len(data)-at {
			return nil, 0, false
		}
		at += length
	}
	if at+2 > len(data) || count == 0 {
		return nil, 0, false
	}
	properties := int(binary.LittleEndian.Uint16(data[at:]))
	at += 2
	loop := 0
	for i := 0; i < properties; i++ {
		if at+3 > len(data) || binary.LittleEndian.Uint16(data[at:]) != 0 {
			return nil, 0, false
		}
		loop = int(data[at+2])
		at += 3
	}
	var frames []shared.AnimationFrame
	for i := 0; i < count; i++ {
		if at+2 > len(data) {
			return nil, loop, false
		}
		boxes := int(binary.LittleEndian.Uint16(data[at:]))
		at += 2
		if boxes > (len(data)-at)/26 {
			return nil, loop, false
		}
		var frame shared.AnimationFrame
		for j := 0; j < boxes; j++ {
			box := shared.AnimationBox{Kind: binary.LittleEndian.Uint16(data[at:])}
			if box.Kind != 14 && box.Kind != 15 {
				return nil, loop, false
			}
			for field, value := range []*int32{&box.X, &box.Y, &box.Z, &box.W, &box.H, &box.D} {
				*value = int32(binary.LittleEndian.Uint32(data[at+2+4*field:]))
			}
			frame.Boxes = append(frame.Boxes, box)
			at += 26
		}
		// image index, image frame and two display offsets (12 bytes).
		if at+14 > len(data) {
			return nil, loop, false
		}
		properties := int(binary.LittleEndian.Uint16(data[at+12:]))
		at += 14
		if properties != 1 || at+6 > len(data) || binary.LittleEndian.Uint16(data[at:]) != 12 {
			return nil, loop, false
		}
		frame.DelayMS = int(int32(binary.LittleEndian.Uint32(data[at+2:])))
		if frame.DelayMS < 0 {
			return nil, loop, false
		}
		at += 6
		frames = append(frames, frame)
	}
	// Native 0x109fe29 stops after the declared frames. Some player resources
	// retain padding after the last frame; it is not another frame/property.
	return frames, loop, true
}
