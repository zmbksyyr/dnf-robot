package shared

import "testing"

func TestArmorMasteryCapturedLeatherBank(t *testing.T) {
	data := []int32{10, 5, 0, 0, 0, 0, 0, 0, 0, 50, 100, 50, 0, 20, 200, 100}
	if err := SetCharacterResourceDefinitions(&CharacterResourceDefinitions{Version: 1, ArmorMasteries: []CharacterArmorMastery{{Job: 0, Skill: 185, Static: data}}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetCharacterResourceDefinitions(nil) })
	var weights ArmorMasteryWeights
	for i, upgrade := range []int{15, 15, 12, 12, 12} {
		if !weights.Add(12+i, 1, 20, 2, upgrade) {
			t.Fatal("captured armor rejected")
		}
	}
	if weights.Weight[1] != 1 || weights.Level[1] != 27.5 {
		t.Fatalf("weights=%+v", weights)
	}
	learned := make([]byte, 256)
	learned[185] = 1
	got, known := ArmorMasteryResourceBonus(0, learned, weights)
	if !known || got != (ResourceBonus{HP: 137, MP: 237}) {
		t.Fatalf("native leather bank=%+v known=%t", got, known)
	}
	// Captured pre-mastery banks 556/140, vitality 42, spirit 86, MP rate 1.05.
	hp := int32(float32(556+got.HP) * float32(1+float32(42)/250))
	mp := int32(float32(140+got.MP) * float32(float32(1.05)+float32(86)/250))
	if hp != 809 || mp != 525 {
		t.Fatalf("native resources=%d/%d", hp, mp)
	}
	data[9] = 0 // Published definitions must own their vector.
	if again, _ := ArmorMasteryResourceBonus(0, learned, weights); again != got {
		t.Fatal("mutable mastery snapshot")
	}
}

func TestArmorMasteryMixedTypesTruncateBeforeSummingAndUseLearnedPriority(t *testing.T) {
	ordinary := make([]int32, 14)
	ordinary[8] = 3
	special := make([]int32, 22)
	special[8] = 9
	special[20] = 20
	special[21] = 5
	definitions := &CharacterResourceDefinitions{Version: 1, ArmorMasteries: []CharacterArmorMastery{
		{Job: 3, Skill: 185, Static: ordinary}, {Job: 3, Skill: 187, Static: ordinary}, {Job: 3, Skill: 67, Static: special},
	}}
	if err := SetCharacterResourceDefinitions(definitions); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetCharacterResourceDefinitions(nil) })
	var weights ArmorMasteryWeights
	weights.Add(12, 0, 20, 0, 0)
	weights.Add(13, 1, 20, 0, 0)
	learned := make([]byte, 256)
	learned[185] = 1
	learned[187] = 1
	got, known := ArmorMasteryResourceBonus(3, learned, weights)
	if !known || got.HP != 0 {
		t.Fatalf("mixed truncation=%+v known=%t", got, known)
	}
	learned[67] = 1
	got, known = ArmorMasteryResourceBonus(3, learned, weights)
	if !known || got.HP != 1 || got.Spirit != 6 {
		t.Fatalf("special priority and extra spirit=%+v known=%t", got, known)
	}
	learned[67] = 0
	learned[185] = 0
	got, known = ArmorMasteryResourceBonus(3, learned, weights)
	if !known || got != (ResourceBonus{}) {
		t.Fatalf("unlearned mastery=%+v known=%t", got, known)
	}
	learned[102] = 1
	if _, known = ArmorMasteryResourceBonus(3, learned, weights); known {
		t.Fatal("missing selected definition became zero bonus")
	}
}

func TestArmorMasteryRarityAndInstanceUpgrade(t *testing.T) {
	for rarity, adjustment := range []int{0, 0, 3, 6, 7, 4} {
		var weights ArmorMasteryWeights
		weights.Add(12, 1, 20, rarity, 0xe0|17)
		if want := float32(float32(.3) * float32(20+adjustment+5)); weights.Level[1] != want {
			t.Fatalf("rarity=%d weight=%+v want=%g", rarity, weights, want)
		}
	}
}

func TestGunnerLeatherMasteryReplacesOrdinarySpirit(t *testing.T) {
	data := []int32{0, 0, 4, 10, 0, 0, 4, 10, 0, 100, 100, 100, 0, 20, 200, 100, 0, 0, 24, 12, 24, 12, 50}
	for _, job := range []int{2, 5} {
		if err := SetCharacterResourceDefinitions(&CharacterResourceDefinitions{Version: 1, ArmorMasteries: []CharacterArmorMastery{{Job: job, Skill: 61, Static: data}}}); err != nil {
			t.Fatal(err)
		}
		var weights ArmorMasteryWeights
		weights.Weight[1], weights.Level[1] = .7, 27.5
		learned := make([]byte, 256)
		learned[61] = 1
		got, known := ArmorMasteryResourceBonus(job, learned, weights)
		if !known || got.Spirit != 49 || got.Vitality != 30 {
			t.Fatalf("native gunner job%d bonus=%+v known=%t", job, got, known)
		}
	}
	_ = SetCharacterResourceDefinitions(nil)
}
