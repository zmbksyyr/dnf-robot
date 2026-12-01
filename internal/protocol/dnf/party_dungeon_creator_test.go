package dnf

import (
	"bytes"
	"testing"
)

func TestCreatorMicroAttackMatchesOriginalMouseCaptures(t *testing.T) {
	// V-61_win_creator_original_real_decode_20261202 and original_repeat_decode:
	// original job10, no selected element, an enemy hover and a ground click.
	for _, tc := range []struct {
		unique uint16
		target partyDungeonPosition
		right  bool
		want   string
	}{
		{0xf3d7, partyDungeonPosition{x: 600, y: 320, z: 55, known: 7}, true,
			"000011010100ffff00000100215f00000000000000f0d7f300015802000040010000370000000200000000000000000100"},
		{0x0fed, partyDungeonPosition{x: 700, y: 280, known: 7}, false,
			"000011010100ffff00000100215f00000000000000f0ed0f0000bc02000018010000000000000200000000000000000100"},
	} {
		body, ref := buildPartyCreatorMicroAttack(1, tc.unique, tc.target, tc.right, 0x39d42d2e)
		got, sender, ok := decodePartyPassiveObjectBody(body)
		if !ok || sender != 1 || ref != [4]byte{0, 0xf0, byte(tc.unique), byte(tc.unique >> 8)} || !bytes.Equal(got, mustPartyHex(t, tc.want)) {
			t.Fatalf("create=%x sender=%d ref=%x want=%s", got, sender, ref, tc.want)
		}
	}
}
