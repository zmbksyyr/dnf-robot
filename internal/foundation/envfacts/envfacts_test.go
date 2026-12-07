package envfacts

import (
	"strings"
	"testing"
)

// These are contracts the rest of the tree relies on: the game binary lives
// under the game root, and the control scripts stay directly under /root.
func TestGameBinaryStaysUnderGameRoot(t *testing.T) {
	if !strings.HasPrefix(GameBinary, GameRoot+"/") {
		t.Fatalf("GameBinary %q is not under GameRoot %q", GameBinary, GameRoot)
	}
}

func TestRootScriptsAreDirectChildren(t *testing.T) {
	for _, path := range []string{RootRun, RootStop} {
		if !strings.HasPrefix(path, "/root/") || strings.Count(path, "/") != 2 {
			t.Fatalf("%q is not a direct child of /root", path)
		}
	}
}
