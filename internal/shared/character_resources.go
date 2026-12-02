package shared

import (
	"slices"
	"sync/atomic"
)

// EquipmentResources retains the equipment bank inputs used by character login,
// skill payment and combat. Values use the equipment script's units.
type EquipmentResources struct {
	HP       int `json:"hp,omitempty"`
	MP       int `json:"mp,omitempty"`
	Vitality int `json:"vitality,omitempty"`
	Spirit   int `json:"spirit,omitempty"`
	// Primary stats and equipment attack/defense share one instance RNG stream.
	Strength      int    `json:"strength,omitempty"`
	Intelligence  int    `json:"intelligence,omitempty"`
	NoRandom      bool   `json:"no_random,omitempty"`
	OldStats      bool   `json:"old_stats,omitempty"`
	OldRandomMask uint16 `json:"old_random_mask,omitempty"`
	// Script pair: ordinary dungeon first, alternate mode second. InstanceStats
	// currently evaluates the ordinary branch (native explicitly selects zero).
	Combat  [2]EquipmentCombatStats `json:"combat"`
	HPRate  float32                 `json:"hp_rate,omitempty"`
	MPRate  float32                 `json:"mp_rate,omitempty"`
	Options []ResourceStats         `json:"options,omitempty"`
	Sets    []EquipmentResourceSet  `json:"sets,omitempty"`
	SkillMP []EquipmentSkillMP      `json:"skill_mp,omitempty"`
	// Conditional/set skill-data entries need inputs not carried by USERINFO.
	// Do not silently treat an unresolved MP entry as zero.
	SkillMPUnknown bool `json:"skill_mp_unknown,omitempty"`
}

type EquipmentCombatStats struct {
	PhysicalAttack  int `json:"physical_attack,omitempty"`
	PhysicalDefense int `json:"physical_defense,omitempty"`
	MagicalAttack   int `json:"magical_attack,omitempty"`
	MagicalDefense  int `json:"magical_defense,omitempty"`
}

// EquipmentSkillMP is an unconditional [skill data up] MP entry. The native
// payment passes flat entries before the weapon rate and percentages after it.
type EquipmentSkillMP struct {
	Job     int  `json:"job"`
	Skill   int  `json:"skill"`
	Percent bool `json:"percent,omitempty"`
	Value   int  `json:"value"`
}

type ResourceStats struct {
	HP       int     `json:"hp,omitempty"`
	MP       int     `json:"mp,omitempty"`
	Vitality int     `json:"vitality,omitempty"`
	Spirit   int     `json:"spirit,omitempty"`
	HPRate   float32 `json:"hp_rate,omitempty"`
	MPRate   float32 `json:"mp_rate,omitempty"`
	// Selected avatar abilities share the ordinary resource selection index.
	Combat        EquipmentCombatStats     `json:"combat,omitempty"`
	Reduction     EquipmentDamageReduction `json:"reduction,omitempty"`
	CombatUnknown bool                     `json:"combat_unknown,omitempty"`
}

type EquipmentResourceSet struct {
	Items    []int `json:"items"`
	Pieces   int   `json:"pieces"`
	HP       int   `json:"hp,omitempty"`
	MP       int   `json:"mp,omitempty"`
	Vitality int   `json:"vitality,omitempty"`
	Spirit   int   `json:"spirit,omitempty"`
}

var resourceEquipmentSnapshot atomic.Pointer[map[int]EquipmentCatalogItem]

func cloneResourceEquipment(item EquipmentCatalogItem) EquipmentCatalogItem {
	item.UseJob = slices.Clone(item.UseJob)
	item.PartSetIndices = slices.Clone(item.PartSetIndices)
	for _, field := range []**bool{&item.CanTrade, &item.CanAuction, &item.CanShop, &item.CanDrop} {
		if *field != nil {
			value := **field
			*field = &value
		}
	}
	if item.Resources != nil {
		resources := *item.Resources
		resources.Options = slices.Clone(resources.Options)
		resources.SkillMP = slices.Clone(resources.SkillMP)
		resources.Sets = slices.Clone(resources.Sets)
		for i := range resources.Sets {
			resources.Sets[i].Items = slices.Clone(resources.Sets[i].Items)
		}
		item.Resources = &resources
	}
	return item
}

func SetResourceEquipment(items []EquipmentCatalogItem) {
	index := make(map[int]EquipmentCatalogItem, len(items))
	for _, item := range items {
		index[item.ID] = cloneResourceEquipment(item)
	}
	resourceEquipmentSnapshot.Store(&index)
	characterResourceGeneration.Add(1)
}

func ResourceEquipment(id int) (EquipmentCatalogItem, bool) {
	index := resourceEquipmentSnapshot.Load()
	if index == nil {
		return EquipmentCatalogItem{}, false
	}
	item, ok := (*index)[id]
	return cloneResourceEquipment(item), ok
}
