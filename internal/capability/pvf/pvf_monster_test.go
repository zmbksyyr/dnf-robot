package pvf

import (
	"encoding/binary"
	"encoding/hex"
	"path/filepath"
	"reflect"
	"testing"

	"robot/internal/shared"
)

// Exact PVF bytes of monster/Goblin/Animation_Goblin2/Attack1.ani.
const capturedGoblinAttackAnimation = "050001001f0000004d6f6e737465722f476f626c696e2f4576656e742f476f626c696e2e696d67000001000e00f7fffffffbffffffffffffff1f0000000a0000003b00000000000000a5ffffff68ffffff01000c005000000002000e00f7fffffffbffffffffffffff1f0000000a0000003b0000000e0014000000feffffff1800000013000000060000001300000000000100a5ffffff68ffffff01000c005000000002000e00f7fffffffbffffffffffffff1f0000000a000000420000000e00ebfffffffeffffff350000000f000000050000001d00000000000200a5ffffff68ffffff01000c005000000003000f0017000000f6ffffff070000001f00000014000000200000000e00f7fffffffbffffffffffffff1f0000000a0000003b0000000e0016000000fcffffff0800000014000000060000002200000000000300a5ffffff68ffffff01000c005000000001000e00f7fffffffbffffffffffffff270000000a0000003b00000000000400a5ffffff68ffffff01000c00c8000000"

func TestMonsterAnimationReadsCapturedFramesAndBoxes(t *testing.T) {
	data, err := hex.DecodeString(capturedGoblinAttackAnimation)
	if err != nil {
		t.Fatal(err)
	}
	frames, loop, known := parseMonsterAnimation(data)
	if !known || loop != 0 || len(frames) != 5 {
		t.Fatalf("captured animation unresolved: loop=%d known=%t frames=%d", loop, known, len(frames))
	}
	for i, frame := range frames {
		want := 80
		if i == 4 {
			want = 200
		}
		if frame.DelayMS != want {
			t.Fatalf("frame %d delay=%d, want %d", i, frame.DelayMS, want)
		}
	}
	want := shared.AnimationBox{Kind: 15, X: 23, Y: -10, Z: 7, W: 31, H: 20, D: 32}
	if frames[3].Boxes[0] != want || frames[0].Boxes[0].X != -9 || len(frames[3].Boxes) != 3 {
		t.Fatalf("captured collision records changed: %+v", frames)
	}
	// An unresolved property must not publish the already decoded prefix.
	unsupported := append([]byte(nil), data...)
	unsupported[len(unsupported)-6] = 99
	for _, invalid := range [][]byte{data[:len(data)-1], unsupported} {
		if frames, _, known := parseMonsterAnimation(invalid); known || frames != nil {
			t.Fatal("incomplete animation published as known")
		}
	}
}

func TestMonsterCatalogKeepsIndependentIndicesAndLoadsWithoutPVF(t *testing.T) {
	t.Cleanup(func() { shared.SetMonsterDefinitions(nil) })
	data, _ := hex.DecodeString(capturedGoblinAttackAnimation)
	archive := &pvfArchive{files: map[string]*pvfFile{
		"monster/monster.lst":                   {Data: []byte("70001 `goblin/goblin.mob`")},
		"monster/goblin/goblin.mob":             {Data: []byte("[level] 1 6 [attack speed] 400 400 [attack motion] `Animation/Attack1.ani` `missing.ani` [/attack motion] [attack info] `AttackInfo/Attack1.atk` `` `other.atk` [/attack info]")},
		"monster/goblin/animation/attack1.ani":  {Data: data},
		"monster/goblin/attackinfo/attack1.atk": {Data: []byte("[attack type]\n[physic]\n[weapon damage apply]\n1\n")},
	}}
	definitions := extractMonsters(archive)
	if len(definitions) != 1 {
		t.Fatalf("definitions: %+v", definitions)
	}
	want := definitions[0]
	if want.ID != 70001 || !reflect.DeepEqual(want.Level, []int{1, 6}) || len(want.Motions) != 2 || !want.Motions[0].Known || want.Motions[1].Known || len(want.Attacks) != 3 || want.Attacks[1].Path != "" || want.Attacks[0].Info == "" {
		t.Fatalf("indices, empty slots or animation resolution changed: %+v", want)
	}
	dir := t.TempDir()
	if err := WriteJSON(filepath.Join(dir, pvfMonsterExportName), monsterCatalog{Version: 1, Monsters: definitions}); err != nil {
		t.Fatal(err)
	}
	for _, game := range []string{"", filepath.Join(dir, "missing", "df_game_r")} {
		shared.SetMonsterDefinitions(nil)
		if err := EnsureExports(game, dir); err != nil {
			t.Fatal(err)
		}
		got, known := shared.MonsterDefinitionForID(70001)
		if !known || !reflect.DeepEqual(got, want) {
			t.Fatalf("loaded definition differs: %+v known=%t", got, known)
		}
	}
}

func TestMonsterBinaryEmptyAttackInfoSlot(t *testing.T) {
	archive := &pvfArchive{stringList: []string{"[attack info]", "AttackInfo/Attack1.atk", "", "[/attack info]"}}
	data := []byte{0xb0, 0xd0}
	for _, cell := range []struct {
		kind  byte
		index uint32
	}{{5, 0}, {7, 1}, {7, 2}, {5, 3}} {
		data = append(data, cell.kind)
		data = binary.LittleEndian.AppendUint32(data, cell.index)
	}
	archive.files = map[string]*pvfFile{
		"monster/monster.lst":       {Data: []byte("1 `goblin/goblin.mob`")},
		"monster/goblin/goblin.mob": {Data: data},
	}
	got := extractMonsters(archive)
	if len(got) != 1 || len(got[0].Attacks) != 2 || got[0].Attacks[1].Path != "" {
		t.Fatalf("binary empty literal was interpreted as a filename: %+v", got)
	}
}
