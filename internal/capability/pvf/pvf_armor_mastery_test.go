package pvf

import (
	"reflect"
	"testing"
)

func TestArmorMasterySelectsOrdinaryTypedVectorBeforePVP(t *testing.T) {
	tokens, _ := textDefinitionTokens("[static data]\n10 5 0 0 0 0 0 0 0 50 100 50 0 20 200 100\n[/static data]\n[pvp]\n[static data]\n999\n[/static data]\n[/pvp]")
	got, known := parseArmorMasteryStatic(tokens)
	want := []int32{10, 5, 0, 0, 0, 0, 0, 0, 0, 50, 100, 50, 0, 20, 200, 100}
	if !known || !reflect.DeepEqual(got, want) {
		t.Fatalf("ordinary vector=%v known=%t", got, known)
	}
}
