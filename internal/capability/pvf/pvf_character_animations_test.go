package pvf

import (
	"encoding/hex"
	"path/filepath"
	"testing"

	"robot/internal/shared"
)

// Original job0 Stay.ani; native six-frame capture has these same two boxes.
const capturedSwordmanStayAnimation = "06000100380000004368617261637465722f53776f72646d616e2f45717569706d656e742f4176617461722f736b696e2f736d5f626f6479253034642e696d67010000000102000e00effffffffbffffff000000001e0000000a000000610000000e000d000000fdffffff000000000d000000070000004900000000005a0018ffffffb3feffff01000c007800000002000e00effffffffbffffff000000001e0000000a000000610000000e000d000000fdffffff000000000d000000070000004900000000005b0018ffffffb3feffff01000c007800000002000e00effffffffbffffff000000001e0000000a000000610000000e000d000000fdffffff000000000d000000070000004900000000005c0018ffffffb3feffff01000c007800000002000e00effffffffbffffff000000001e0000000a000000610000000e000d000000fdffffff000000000d000000070000004900000000005d0018ffffffb3feffff01000c007800000002000e00effffffffbffffff000000001e0000000a000000610000000e000d000000fdffffff000000000d000000070000004900000000005e0018ffffffb3feffff01000c007800000002000e00effffffffbffffff000000001e0000000a000000610000000e000d000000fdffffff000000000d000000070000004900000000005f0018ffffffb3feffff01000c0078000000000000"

func TestCharacterWaitingAnimationLoadsTypedLoopPropertyAndNativeBoxes(t *testing.T) {
	data, err := hex.DecodeString(capturedSwordmanStayAnimation)
	if err != nil {
		t.Fatal(err)
	}
	frames, loop, known := parseAnimation(data)
	if !known || loop != 1 || len(frames) != 6 {
		t.Fatalf("loop=%d known=%t frames=%d", loop, known, len(frames))
	}
	for _, frame := range frames {
		if frame.DelayMS != 120 || len(frame.Boxes) != 2 || frame.Boxes[0] != (shared.AnimationBox{Kind: 14, X: -17, Y: -5, W: 30, H: 10, D: 97}) || frame.Boxes[1] != (shared.AnimationBox{Kind: 14, X: 13, Y: -3, W: 13, H: 7, D: 73}) {
			t.Fatalf("native waiting geometry differs: %+v", frame)
		}
	}
	archive := &pvfArchive{files: map[string]*pvfFile{
		"character/swordman/swordman.chr":       {Data: []byte("[waiting motion] `Animation/Stay.ani`")},
		"character/swordman/animation/stay.ani": {Data: data},
	}}
	definitions := extractCharacterAnimations(archive)
	dir := t.TempDir()
	if err := WriteJSON(filepath.Join(dir, pvfCharacterAnimationExportName), characterAnimationCatalog{Version: 1, Characters: definitions}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shared.SetCharacterAnimations(nil) })
	if err := EnsureExports("", dir); err != nil {
		t.Fatal(err)
	}
	if boxes, known := shared.CharacterStandingDamageBoxes(0); !known || len(boxes) != 2 || boxes[0] != frames[0].Boxes[0] {
		t.Fatalf("exported standing geometry differs: %+v known=%t", boxes, known)
	}
	// A phase-dependent waiting animation must not borrow frame zero's boxes.
	definitions[0].Waiting.Frames[1].Boxes[0].Z++
	shared.SetCharacterAnimations(definitions)
	if _, known := shared.CharacterStandingDamageBoxes(0); known {
		t.Fatal("phase-dependent geometry published as invariant")
	}
}
