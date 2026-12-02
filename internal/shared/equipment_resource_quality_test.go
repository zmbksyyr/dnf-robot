package shared

import "testing"

// Original 0x78cfb0 returns and seed writes captured during natural login.
func TestEquipmentResourceRollMatchesNativeCaptures(t *testing.T) {
	cases := []struct {
		base    int
		seed    uint32
		quality int
		primary bool
		result  int
		next    uint32
	}{
		{29, 0, 4, true, 32, 2802067423},
		{189, 2802067423, 4, false, 203, 3256818826},
		{163, 3256818826, 4, false, 177, 2941955441},
		{89, 2941955441, 4, false, 96, 1772930244},
		{56, 1772930244, 4, false, 61, 1381971571},
		{29, 397320, 3, true, 31, 4076559751},
		{189, 4076559751, 3, false, 194, 911699026},
		{163, 911699026, 3, false, 173, 711587289},
		{89, 711587289, 3, false, 92, 4285486668},
		{56, 4285486668, 3, false, 58, 657980315},
		{15, 0, 5, true, 15, 2802067423},
		{15, 2802067423, 5, true, 16, 3256818826},
		{15, 253918, 5, true, 15, 3515774933},
		{15, 3515774933, 5, true, 14, 1941982584},
		{10, 0, 4, true, 11, 2802067423},
		{11, 2802067423, 4, true, 12, 3256818826},
		{600, 3256818826, 4, false, 658, 2941955441},
		{10, 2941955441, 4, false, 11, 1772930244},
		{10, 107285, 2, true, 10, 4247839160},
		{11, 4247839160, 2, true, 11, 3341737719},
		{600, 3341737719, 2, false, 591, 1166028930},
		{10, 1166028930, 2, false, 10, 2646600649},
		{8, 0, 4, true, 9, 2802067423},
		{9, 2802067423, 4, true, 10, 3256818826},
		{400, 3256818826, 4, false, 430, 2941955441},
		{8, 2941955441, 4, false, 9, 1772930244},
		{8, 328718, 1, true, 8, 1415597509},
		{9, 1415597509, 1, true, 9, 2171129896},
		{400, 2171129896, 1, false, 380, 3263476775},
		{8, 3263476775, 1, false, 8, 439298930},
		{100, 0, 4, false, 110, 2802067423},
		{10, 2802067423, 4, true, 11, 3256818826},
		{11, 3256818826, 4, true, 12, 2941955441},
		{500, 2941955441, 4, false, 546, 1772930244},
		{10, 1772930244, 4, false, 11, 1381971571},
		{100, 239423, 1, false, 96, 2184096618},
		{10, 2184096618, 1, true, 10, 2863083985},
		{11, 2863083985, 1, true, 11, 3940342948},
		{500, 3940342948, 1, false, 474, 2739443667},
		{10, 2739443667, 1, false, 10, 182285326},
		{6, 0, 4, true, 7, 2802067423},
		{6, 2802067423, 4, true, 7, 3256818826},
		{300, 3256818826, 4, false, 328, 2941955441},
		{6, 2941955441, 4, false, 7, 1772930244},
		{6, 235824, 4, true, 7, 444511951},
		{6, 444511951, 4, true, 7, 871263290},
		{300, 871263290, 4, false, 327, 1315128545},
		{6, 1315128545, 4, false, 7, 463869684},
		{6, 0, 4, true, 7, 2802067423},
		{6, 2802067423, 4, true, 7, 3256818826},
		{200, 3256818826, 4, false, 218, 2941955441},
		{6, 2941955441, 4, false, 7, 1772930244},
		{6, 265952, 3, true, 6, 3895405631},
		{6, 3895405631, 3, true, 6, 2409608298},
		{200, 2409608298, 3, false, 206, 2469301969},
		{6, 2469301969, 3, false, 6, 601726372},
		{15, 0, 4, true, 17, 2802067423},
		{1200, 2802067423, 4, false, 1273, 3256818826},
		{6, 3256818826, 4, false, 7, 2941955441},
		{15, 273328, 1, true, 14, 251415375},
		{1200, 251415375, 1, false, 1150, 3427166906},
		{6, 3427166906, 1, false, 6, 3892327777},
		{11, 0, 4, true, 12, 2802067423},
		{528, 2802067423, 4, false, 576, 3256818826},
		{5, 3256818826, 4, false, 6, 2941955441},
		{11, 331653, 0, true, 10, 1978584296},
		{528, 1978584296, 0, false, 488, 1956472807},
		{5, 1956472807, 0, false, 4, 3999744562},
		{912, 0, 4, false, 983, 2802067423},
		{912, 128188, 1, false, 861, 2548842699},
	}
	for _, c := range cases {
		seed := c.seed
		if result := equipmentResourceRoll(c.base, &seed, c.quality, c.primary); result != c.result || seed != c.next {
			t.Fatalf("base=%d seed=%d quality=%d: result/next=%d/%d want=%d/%d", c.base, c.seed, c.quality, result, seed, c.result, c.next)
		}
	}
}

func TestInstanceResourceStatsMatchNaturalEquipmentBanks(t *testing.T) {
	cases := []struct {
		id, typ int
		seed    uint32
		base    [6]int
		old     bool
		mask    uint16
		want    [4]int
	}{
		{27982, 1, 397320, [6]int{0, 0, 29, 0, 0, 0}, true, 4, [4]int{0, 0, 0, 0}},
		{26032, 2, 253918, [6]int{0, 0, 0, 15, 0, 15}, true, 40, [4]int{0, 0, 15, 14}},
		{10472, 3, 107285, [6]int{0, 0, 10, 0, 10, 11}, true, 48, [4]int{0, 0, 0, 11}},
		{14471, 4, 328718, [6]int{0, 0, 8, 0, 8, 9}, true, 48, [4]int{0, 0, 0, 9}},
		{12472, 5, 239423, [6]int{100, 0, 10, 0, 10, 11}, true, 49, [4]int{96, 0, 0, 11}},
		{18471, 6, 235824, [6]int{0, 0, 6, 0, 6, 6}, true, 48, [4]int{0, 0, 0, 7}},
		{16470, 7, 265952, [6]int{0, 0, 6, 0, 6, 6}, true, 48, [4]int{0, 0, 0, 6}},
		{20059, 8, 273328, [6]int{0, 0, 0, 0, 6, 15}, true, 32, [4]int{0, 0, 0, 14}},
		{22008, 9, 331653, [6]int{0, 0, 5, 11, 0, 0}, true, 8, [4]int{0, 0, 10, 0}},
		{100320078, 10, 128188, [6]int{0, 0, 0, 0, 0, 0}, false, 0, [4]int{0, 0, 0, 0}},
	}
	for _, c := range cases {
		r := &EquipmentResources{HP: c.base[0], MP: c.base[1], Strength: c.base[2], Vitality: c.base[3], Intelligence: c.base[4], Spirit: c.base[5], OldStats: c.old, OldRandomMask: c.mask}
		item := EquipmentCatalogItem{ID: c.id, ItemType: c.typ, Resources: r}
		got, known := item.InstanceResourceStats(c.seed)
		if !known || [4]int{got.HP, got.MP, got.Vitality, got.Spirit} != c.want {
			t.Fatalf("item=%d seed=%d: got=%+v known=%t want=%v", c.id, c.seed, got, known, c.want)
		}
	}
}

// Original 0x79a780/0x78cfb0 arguments and returns from the same client session.
// These cover weapons, armor and jewelry, including the old-stat RNG ordering.
func TestInstanceCombatStatsMatchNaturalEquipmentBanks(t *testing.T) {
	cases := []struct {
		id, typ   int
		seed      uint32
		resources EquipmentResources
		want      EquipmentCombatStats
	}{
		{27982, 1, 397320, EquipmentResources{Strength: 29, OldStats: true, OldRandomMask: 324,
			Combat: [2]EquipmentCombatStats{{PhysicalAttack: 189, MagicalAttack: 163}, {PhysicalAttack: 172, MagicalAttack: 148}}}, EquipmentCombatStats{PhysicalAttack: 194, MagicalAttack: 173}},
		{10472, 3, 107285, EquipmentResources{Strength: 10, Intelligence: 10, Spirit: 11, OldStats: true, OldRandomMask: 176,
			Combat: [2]EquipmentCombatStats{{PhysicalDefense: 600}, {PhysicalDefense: 552}}}, EquipmentCombatStats{PhysicalDefense: 591}},
		{20059, 8, 273328, EquipmentResources{Intelligence: 6, Spirit: 15, OldStats: true, OldRandomMask: 544,
			Combat: [2]EquipmentCombatStats{{MagicalDefense: 1200}, {MagicalDefense: 1200}}}, EquipmentCombatStats{MagicalDefense: 1150}},
		{2220103, 1, 147476, EquipmentResources{Intelligence: 12,
			Combat: [2]EquipmentCombatStats{{PhysicalAttack: 163, MagicalAttack: 198}, {PhysicalAttack: 148, MagicalAttack: 179}}}, EquipmentCombatStats{PhysicalAttack: 177, MagicalAttack: 217}},
		{14086, 4, 54642, EquipmentResources{HP: 50, Intelligence: 9, Spirit: 9, OldStats: true, OldRandomMask: 177,
			Combat: [2]EquipmentCombatStats{{PhysicalDefense: 200}, {PhysicalDefense: 184}}}, EquipmentCombatStats{PhysicalDefense: 188}},
		{22058, 9, 243691, EquipmentResources{MP: 60, Strength: 8, Vitality: 19, OldStats: true, OldRandomMask: 522,
			Combat: [2]EquipmentCombatStats{{MagicalDefense: 960}, {MagicalDefense: 864}}}, EquipmentCombatStats{MagicalDefense: 899}},
		{24118, 10, 392286, EquipmentResources{Strength: 13, Intelligence: 13, OldStats: true, OldRandomMask: 528,
			Combat: [2]EquipmentCombatStats{{MagicalDefense: 736}, {MagicalDefense: 672}}}, EquipmentCombatStats{MagicalDefense: 770}},
	}
	for _, c := range cases {
		item := EquipmentCatalogItem{ID: c.id, ItemType: c.typ, Resources: &c.resources}
		got := item.InstanceStats(c.seed)
		if !got.ResourceKnown || !got.CombatKnown || got.Combat != c.want {
			t.Fatalf("item=%d seed=%d: got=%+v want=%+v", c.id, c.seed, got, c.want)
		}
	}
}

func TestLateCombatRollDoesNotInvalidateKnownResources(t *testing.T) {
	item := EquipmentCatalogItem{ItemType: 1, Resources: &EquipmentResources{HP: 100, OldStats: true, OldRandomMask: 1,
		Combat: [2]EquipmentCombatStats{{PhysicalAttack: 189}}}}
	got := item.InstanceStats(0)
	if !got.ResourceKnown || got.Resources.HP != 110 || got.CombatKnown || got.Combat.PhysicalAttack != 0 {
		t.Fatalf("late combat roll must remain unresolved independently: %+v", got)
	}
	item.Resources.NoRandom = true
	got = item.InstanceStats(0)
	if !got.ResourceKnown || !got.CombatKnown || got.Resources.HP != 100 || got.Combat.PhysicalAttack != 189 {
		t.Fatalf("no-random equipment must retain its script bank: %+v", got)
	}
}
