package shared

type EquipmentCatalogItem struct {
	ID             int                 `json:"id"`
	Name           string              `json:"name,omitempty"`
	Name2          string              `json:"name2,omitempty"`
	Path           string              `json:"path,omitempty"`
	Level          int                 `json:"level"`
	Grade          int                 `json:"grade"`
	ItemType       int                 `json:"item_type"`
	Slot           string              `json:"slot,omitempty"`
	SetKey         string              `json:"set_key,omitempty"`
	Rarity         int                 `json:"rarity,omitempty"`
	Price          int                 `json:"price,omitempty"`
	Value          int                 `json:"value,omitempty"`
	Durability     int                 `json:"durability,omitempty"`
	Attach         string              `json:"attach,omitempty"`
	Trade          bool                `json:"trade,omitempty"`
	NoTrade        bool                `json:"no_trade,omitempty"`
	TradeBlock     bool                `json:"trade_block,omitempty"`
	CanTrade       *bool               `json:"available_trade,omitempty"`
	CanAuction     *bool               `json:"available_auction,omitempty"`
	CanShop        *bool               `json:"available_shop,omitempty"`
	CanDrop        *bool               `json:"available_drop,omitempty"`
	Auction        bool                `json:"auction,omitempty"`
	Shop           bool                `json:"shop,omitempty"`
	BadName        bool                `json:"bad_name,omitempty"`
	NeedMaterial   bool                `json:"need_material,omitempty"`
	BasicMaterial  bool                `json:"basic_material,omitempty"`
	Icon           string              `json:"icon,omitempty"`
	FieldImage     string              `json:"field_image,omitempty"`
	SubType        int                 `json:"sub_type,omitempty"`
	Expire         bool                `json:"expire,omitempty"`
	StackLimit     int                 `json:"stack_limit,omitempty"`
	UseJob         []int               `json:"use_job,omitempty"`
	RequiredSkill  int                 `json:"required_skill,omitempty"`
	RecipeTargetID int                 `json:"recipe_target_id,omitempty"`
	Resources      *EquipmentResources `json:"resources,omitempty"`

	// Clear avatars have no appearance until the player binds a look.
	ClearAvatar bool `json:"clear_avatar,omitempty"`
	FullAvatar  bool `json:"full_avatar,omitempty"`

	// Native eligibility also requires a resolved character-item replacement.
	// The script declaration alone does not supply the active replacement list.
	CharacterItemCheck bool `json:"character_item_check,omitempty"`

	// Preserve the typed top-level [part set index] declarations in order,
	// including repeats. Known empty differs from an older/unknown catalog;
	// these definitions alone do not establish native runtime eligibility.
	PartSetIndices      []int `json:"part_set_indices,omitempty"`
	PartSetIndicesKnown bool  `json:"part_set_indices_known,omitempty"`

	// ClientIncompatible marks an item whose script uses fields that this DP2
	// client cannot parse safely. Every generated-item consumer must reject it.
	ClientIncompatible bool `json:"client_incompatible,omitempty"`
}

// ClientCompatibleEquipment reports whether generated equipment may be sent
// to this DP2 client. Keep compatibility policy separate from consumer-specific
// eligibility rules so every equipment path honors the same PVF marker.
func ClientCompatibleEquipment(item EquipmentCatalogItem) bool {
	return !item.ClientIncompatible
}

// Creature eggs are excluded when selecting a new active pet. Already equipped
// records still contribute their own script attributes, as native 63031 does.
func (item EquipmentCatalogItem) IsCreatureEgg() bool {
	return item.ItemType == 30 && item.SubType == 1
}

type MapCatalogItem struct {
	Village        int            `json:"village"`
	VillageName    string         `json:"village_name,omitempty"`
	Area           int            `json:"area"`
	Level          int            `json:"level"`
	XMin           int            `json:"x_min"`
	XMax           int            `json:"x_max"`
	YMin           int            `json:"y_min"`
	YMax           int            `json:"y_max"`
	Rectangles     []MapRectangle `json:"rectangles,omitempty"`
	Use            bool           `json:"use"`
	Gate           bool           `json:"gate,omitempty"`
	NormalEligible *bool          `json:"normal_eligible,omitempty"`
	StoreEligible  *bool          `json:"store_eligible,omitempty"`
	StoreProbe     *bool          `json:"store_probe_eligible,omitempty"`
}

type MapRectangle struct {
	XMin int `json:"x_min"`
	XMax int `json:"x_max"`
	YMin int `json:"y_min"`
	YMax int `json:"y_max"`
}

type MapAreaKey struct {
	Village int
	Area    int
}

type MapLocation struct {
	Village int
	Area    int
	X       int
	Y       int
}
