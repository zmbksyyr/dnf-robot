package shared

// DamageFormulaConstants preserves the 27 float32 values from the native
// [damage fomula constant] section, including that section's original spelling.
type DamageFormulaConstants [27]float32

// PhysicalDamageInput supplies the resolved inputs of the ordinary, non-elemental
// physical branch (native 0x27d5374). Authority, collision, actor effects and mode
// tables must be resolved before using this arithmetic; it does not establish a hit.
type PhysicalDamageInput struct {
	Base, Attack, AttackPercent, AttackBonusPercent   float32
	Strength, StrengthRate                            float32
	Level                                             int8
	Seed                                              uint32
	Defense, DefensePercent, FlatDefense              int32
	DefenseEffectRate, DefenseReductionPercent        float32
	DamageReductionRate                               float32
	FlatAttack, ExtraAttackRate                       float32
	ExtraAttack                                       int32
	CriticalChance, CriticalBonus, CriticalResistance float32
	CriticalMultiplier                                float32
	AttackDamagePercent, DamagePercent, FinalRate     float32
	HitPercent                                        int32
	Multipliers, CriticalMultipliers                  [13][2]float32
	AfterMultipliersRate, FinalPercent, FinalFlat     float32
}

type PhysicalDamageResult struct {
	Damage   int32
	Critical bool
	Seed     uint32
}

// OrdinaryPhysicalDamage follows the native float32 stores and x87 interpolation.
// It covers the ordinary physical branch without additional mode-table or actor
// effect processing. Multipliers are explicit inputs, including native's separate
// critical table and runtime critical multiplier; zero is not replaced by one.
func (c DamageFormulaConstants) OrdinaryPhysicalDamage(in PhysicalDamageInput) PhysicalDamageResult {
	const percent = float32(.01)
	attackRate := float32(1 + float32(in.AttackPercent*percent))
	bonusRate := float32(1 + float32(in.AttackBonusPercent*percent))
	damage := float32(in.Base + in.Attack)
	damage = float32(damage * attackRate)
	damage = float32(damage * bonusRate)
	damage = float32(damage * float32(1+float32(in.Strength/c[0])))
	damage = float32(float64(damage) * (float64(in.StrengthRate) + 1))
	radius := float32(float32(float32(in.Level)*c[5]) + c[4])
	seed := in.Seed
	roll := equipmentRandom(&seed)
	// 0x125a7a0 interpolates with x87 precision before storing float32.
	damage = float32(float64(damage) - float64(radius) + float64(radius)*2*float64(roll%1000)/999)
	defense := float32(float32(in.Defense) * float32(1+float32(float32(in.DefensePercent)*percent)))
	positive := max(defense, 0)
	denominator := max(float32(1), float32(float32(float32(in.Level)*c[2])+positive))
	reduction := float32(positive / denominator)
	factor := max(float32(float32(1-reduction)-float32(in.DefenseEffectRate*float32(in.DefenseReductionPercent*percent))), 0)
	damage = float32(damage * factor)
	flat := float32(in.FlatAttack + float32(float32(in.ExtraAttack)*in.ExtraAttackRate))
	flat = float32(flat * attackRate)
	flat = float32(flat * bonusRate)
	damage = float32(float64(damage) + float64(flat))
	damage = float32(float64(damage) - float64(in.FlatDefense)*float64(in.DefenseEffectRate))
	damage = max(float32(damage-float32(in.DamageReductionRate*damage)), 0)
	critRoll := equipmentRandom(&seed)
	// 3 is the original read-only base critical chance at 0x156218c.
	critRate := float32(float32(float32(in.CriticalChance+3)+in.CriticalBonus) - in.CriticalResistance)
	critical := float32(critRate*100) > float32(critRoll%10000)
	table := in.Multipliers
	if critical {
		damage = float32(damage * in.CriticalMultiplier)
		table = in.CriticalMultipliers
	}
	damage = float32(float32(in.AttackDamagePercent*damage) * percent)
	damage = float32(float32(float32(in.HitPercent)*damage) * percent)
	damage = float32(float32(in.DamagePercent*percent) * damage)
	damage = max(float32(in.FinalRate*damage), 1)
	for _, pair := range table {
		damage = float32(float32(pair[0]*damage) * pair[1])
	}
	damage = float32(in.AfterMultipliersRate * damage)
	damage = float32(float32(float32(in.FinalPercent*damage)*percent) + damage)
	damage = float32(damage + in.FinalFlat)
	return PhysicalDamageResult{Damage: int32(damage), Critical: critical, Seed: seed}
}
