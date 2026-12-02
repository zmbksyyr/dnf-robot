package shared

// EquipmentInstanceStats is the ordinary equipment prefix before reinforcement,
// enchants and runtime effects. Added old-item fields belong to a later pass;
// resource and combat completeness are independent.
type EquipmentInstanceStats struct {
	Resources     ResourceStats
	Combat        EquipmentCombatStats
	ResourceKnown bool
	CombatKnown   bool
}

// InstanceStats follows native 0x79a780: HP, MP, strength, vitality,
// intelligence, spirit, physical attack/defense, magical attack/defense.
// Quality selection uses a copy of the original instance seed.
func (item EquipmentCatalogItem) InstanceStats(seed uint32) EquipmentInstanceStats {
	r := item.Resources
	out := EquipmentInstanceStats{
		Resources: ResourceStats{HP: r.HP, MP: r.MP, Vitality: r.Vitality, Spirit: r.Spirit, HPRate: r.HPRate, MPRate: r.MPRate},
		Combat:    r.Combat[0], ResourceKnown: true, CombatKnown: true,
	}
	if item.ItemType < 1 || item.ItemType > 12 || r.NoRandom {
		return out
	}
	qualitySeed := seed
	quality := int(equipmentRandom(&qualitySeed) % 100 / 20)
	if item.ItemType == 2 {
		quality = 5
	}
	// These six titles retain the ordinary 10% primary-stat interval even
	// when their title quality selects the uniform distribution.
	smallTitleStats := item.ID < 26817 || item.ID > 26822
	combat := r.Combat[0]
	values := [10]int{r.HP, r.MP, r.Strength, r.Vitality, r.Intelligence, r.Spirit,
		combat.PhysicalAttack, combat.PhysicalDefense, combat.MagicalAttack, combat.MagicalDefense}
	for index, value := range values {
		if r.OldStats && r.OldRandomMask&(1<<index) == 0 {
			// Native postpones added stats until after the complete old bank,
			// including attack, defense and upgrade-derived values.
			if value != 0 {
				if index >= 6 {
					out.CombatKnown = false
				} else if index != 2 && index != 4 {
					out.ResourceKnown = false
				}
				values[index] = 0
			}
			continue
		}
		values[index] = equipmentResourceRoll(value, &seed, quality, index >= 2 && index < 6 && smallTitleStats)
	}
	out.Resources.HP, out.Resources.MP, out.Resources.Vitality, out.Resources.Spirit = values[0], values[1], values[3], values[5]
	out.Combat = EquipmentCombatStats{values[6], values[7], values[8], values[9]}
	return out
}

func (item EquipmentCatalogItem) InstanceResourceStats(seed uint32) (ResourceStats, bool) {
	stats := item.InstanceStats(seed)
	if !stats.ResourceKnown {
		return ResourceStats{}, false
	}
	return stats.Resources, true
}

// Native 0xe50e60 advances three times and combines disjoint parts of each
// intermediate result. uint32 overflow is part of the persisted item format.
func equipmentRandom(seed *uint32) uint32 {
	a := *seed*0x41c64e6d + 0x3039
	b := a*0x41c64e6d + 0x3039
	c := b*0x41c64e6d + 0x3039
	*seed = c
	return ((a >> 16 & 0x7ff) << 20) ^ ((b >> 16 & 0x3ff) << 10) ^ (c >> 16 & 0x3ff)
}

func equipmentRound(value float32) int {
	// Native 0x767630 adds/subtracts float32(0.5), then truncates.
	if value < 0 {
		return int(float32(value - .5))
	}
	return int(float32(value + .5))
}

// Native 0x78cfb0 with the resource prefix's 10% / 999 limits.
func equipmentResourceRoll(base int, seed *uint32, quality int, primary bool) int {
	if base == 0 {
		return 0
	}
	small := quality == 5 && primary && base < 50
	percent, limit := float32(10), 999
	if small {
		percent, limit = 20, 4
	}
	delta := min(equipmentRound(float32(float32(base)*percent)/100), limit)
	if quality == 5 {
		random := equipmentRandom(seed) % 1000
		// 0x125a7a0 interpolates in x87 precision, then stores float32.
		interpolate := func(d int) int {
			return equipmentRound(float32(-float64(d) + float64(2*d)*float64(random)/999))
		}
		value := base + interpolate(delta)
		if small && value < base {
			delta = min(equipmentRound(float32(float32(base)*10)/100), 999)
			value = base + interpolate(delta)
		}
		return value
	}
	n := max(2*delta+1, 1)
	a := max(int(float32(n)*float32(.2)), 1)
	b := max(-a-int(float32(n)*float32(-.4)), 1)
	c := max(n-2*(a+b), 1)
	if quality == 4 && *seed == 999999998 {
		return base + delta
	}
	random := int(equipmentRandom(seed))
	switch quality {
	case 4:
		return base + delta - random%a
	case 3:
		return base + max(delta-a, 0) - random%b
	case 2:
		return base + min(b-delta+a, 0) + random%c
	case 1:
		return base + min(a-delta, 0) + random%b
	default:
		return base - delta + random%a
	}
}
