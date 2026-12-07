package marketapp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	marketConfigMaxActions       = 1_000_000
	marketConfigMaxConcurrent    = 256
	marketConfigMaxQuantity      = 10_000
	marketConfigMaxLevel         = 999
	marketConfigMaxUpgrade       = 31
	marketConfigMaxRate          = 10
	marketConfigMaxRand          = 100
	marketConfigMaxDelayMS       = 60_000
	marketConfigMaxScheduleMS    = 24 * 60 * 60 * 1000
	marketConfigMinIntervalMS    = 60 * 1000
	marketConfigMaxResultActions = 100_000
)

// validateMarketConfig 只负责顺序：每个配置段一个校验器，先报第一个错误。
// 顺序与拆分前逐行一致，报错文本不变。
func validateMarketConfig(cfg Config) error {
	for _, validate := range []func(Config) error{
		validateMarketDatabases,
		validateMarketItemInfo,
		validateMarketSystemOwner,
		validateMarketCollector,
		validateMarketRestock,
		validateMarketCera,
		validateMarketAuto,
	} {
		if err := validate(cfg); err != nil {
			return err
		}
	}
	return nil
}

func validateMarketDatabases(cfg Config) error {
	for key, value := range map[string]string{
		"database.game_db":    cfg.GameDB,
		"database.auction_db": cfg.AuctionDB,
		"database.cera_db":    cfg.CeraDB,
	} {
		if !mysqlIdentifierPattern.MatchString(value) {
			return fmt.Errorf("%s must be a non-empty SQL identifier", key)
		}
	}
	return nil
}

func validateMarketItemInfo(cfg Config) error {
	if len(cfg.ItemInfoTargets) == 0 {
		return fmt.Errorf("iteminfo.targets must contain at least one path")
	}
	targets := make(map[string]struct{}, len(cfg.ItemInfoTargets))
	for _, target := range cfg.ItemInfoTargets {
		target = strings.TrimSpace(target)
		if target == "" {
			return fmt.Errorf("iteminfo.targets must not contain empty paths")
		}
		if _, exists := targets[target]; exists {
			return fmt.Errorf("iteminfo.targets contains duplicate path %q", target)
		}
		targets[target] = struct{}{}
	}
	return nil
}

func validateMarketSystemOwner(cfg Config) error {
	if cfg.SystemOwner.IDBase == 0 || cfg.SystemOwner.BuyerBase == 0 {
		return fmt.Errorf("system_owner id_base and buyer_base must be positive")
	}
	if strings.TrimSpace(cfg.SystemOwner.OwnerName) == "" || strings.TrimSpace(cfg.SystemOwner.CeraName) == "" {
		return fmt.Errorf("system_owner names must not be empty")
	}
	if cfg.SystemOwner.RotateEvery <= 0 {
		return fmt.Errorf("system_owner.rotate_every must be positive")
	}
	return nil
}

func validateMarketCollector(cfg Config) error {
	if err := validateMarketLimits("auction_collect", cfg.Collector.MaxActions, cfg.Collector.MaxConcurrent); err != nil {
		return err
	}
	if err := validateProbability("auction_collect.in_range_probability", cfg.Collector.InRangeProbability); err != nil {
		return err
	}
	if err := validateProbability("auction_collect.out_of_range_probability", cfg.Collector.OutRangeProbability); err != nil {
		return err
	}
	return nil
}

func validateMarketRestock(cfg Config) error {
	r := cfg.Restock
	equipmentRarities, err := normalizeAllowedRarities(r.EquipmentAllowedRarities)
	if err != nil {
		return err
	}
	if equipmentRarities != r.EquipmentAllowedRarities {
		return fmt.Errorf("auction_price.equipment_allowed_rarities must be sorted and contain no duplicates")
	}
	otherRarities, err := normalizeAllowedRarities(r.OtherAllowedRarities)
	if err != nil {
		return err
	}
	if otherRarities != r.OtherAllowedRarities {
		return fmt.Errorf("auction_price.other_allowed_rarities must be sorted and contain no duplicates")
	}
	if r.EquipmentTradePolicy != tradePolicyPermissive && r.EquipmentTradePolicy != tradePolicyStrict {
		return fmt.Errorf("auction_price.equipment_trade_policy must be permissive or strict")
	}
	if r.OtherTradePolicy != tradePolicyPermissive && r.OtherTradePolicy != tradePolicyStrict {
		return fmt.Errorf("auction_price.other_trade_policy must be permissive or strict")
	}
	if err := validateConfiguredItemIDs("blocked_item_ids", r.BlockedItemIDs); err != nil {
		return err
	}
	if err := validateConfiguredItemIDs("allowed_item_ids", r.AllowedItemIDs); err != nil {
		return err
	}
	if len(r.StackSizes) == 0 {
		return fmt.Errorf("auction_price.stack_sizes must contain at least one value")
	}
	seenStack := make(map[int]struct{}, len(r.StackSizes))
	for _, size := range r.StackSizes {
		if size <= 0 || int64(size) > int64(maxInt32) {
			return fmt.Errorf("auction_price.stack_sizes values must be in 1..%d", maxInt32)
		}
		if _, exists := seenStack[size]; exists {
			return fmt.Errorf("auction_price.stack_sizes contains duplicate value %d", size)
		}
		seenStack[size] = struct{}{}
	}
	if r.EquipmentQtyMin <= 0 || r.EquipmentQtyMin > marketConfigMaxQuantity || r.EquipmentQtyMax < r.EquipmentQtyMin || r.EquipmentQtyMax > marketConfigMaxQuantity {
		return fmt.Errorf("auction_price equipment quantity must satisfy 1 <= min <= max <= %d", marketConfigMaxQuantity)
	}
	if r.EquipmentLevelMin < 0 || r.EquipmentLevelMin > marketConfigMaxLevel || r.EquipmentLevelMax < 0 || r.EquipmentLevelMax > marketConfigMaxLevel || r.EquipmentLevelMax > 0 && r.EquipmentLevelMax < r.EquipmentLevelMin {
		return fmt.Errorf("auction_price equipment levels must satisfy 0 <= min <= max (0 max means unlimited)")
	}
	if r.UpgradeMin < 0 || r.UpgradeMin > marketConfigMaxUpgrade || r.UpgradeMax < r.UpgradeMin || r.UpgradeMax > marketConfigMaxUpgrade {
		return fmt.Errorf("auction_price upgrades must satisfy 0 <= min <= max <= %d", marketConfigMaxUpgrade)
	}
	if !finiteInRange(r.UpgradePriceRate, 0, marketConfigMaxRate) {
		return fmt.Errorf("auction_price.upgrade_price_rate must be finite and in 0..%d", marketConfigMaxRate)
	}
	if !finiteInRange(r.RandLow, 0, marketConfigMaxRand) || r.RandLow <= 0 || !finiteInRange(r.RandHigh, 0, marketConfigMaxRand) || r.RandHigh < r.RandLow {
		return fmt.Errorf("auction_price random multipliers must be finite, positive, and satisfy low <= high")
	}
	if !finiteInRange(r.EquipmentMultiplierMin, 0, marketConfigMaxRand) || r.EquipmentMultiplierMin <= 0 || !finiteInRange(r.EquipmentMultiplierMax, 0, marketConfigMaxRand) || r.EquipmentMultiplierMax < r.EquipmentMultiplierMin {
		return fmt.Errorf("auction_price equipment multipliers must be finite, positive, and satisfy min <= max")
	}
	if len(r.CategoryPriceRules) != len(categoryPriceRuleKeys()) {
		return fmt.Errorf("auction_price.category_price_rules must define every category")
	}
	for _, category := range categoryPriceRuleKeys() {
		rule, ok := r.CategoryPriceRules[category]
		if !ok {
			return fmt.Errorf("auction_price.category_price_rules is missing %q", category)
		}
		if err := validatePriceRule("category_price_rules."+category, rule); err != nil {
			return err
		}
		if err := validateRarityScoreCurve("category_price_rules."+category+".rarity_score_curve", rule.RarityScoreCurve); err != nil {
			return err
		}
	}
	for category := range r.CategoryPriceRules {
		if !validCategoryPriceRule(category) {
			return fmt.Errorf("auction_price.category_price_rules contains unknown category %q", category)
		}
	}
	if r.EquipmentFinalMaxPrice < r.CategoryPriceRules[valueCategoryEquipment].MaxPrice {
		return fmt.Errorf("auction_price.equipment_final_max_price must be at least the equipment base maximum")
	}
	if err := validateMarketLimits("auction_price", r.MaxActions, r.MaxConcurrent); err != nil {
		return err
	}
	if r.MaxResultActions <= 0 || r.MaxResultActions > marketConfigMaxResultActions {
		return fmt.Errorf("auction_price.max_result_actions must be in 1..%d", marketConfigMaxResultActions)
	}
	if r.PerItemDelayMS < 0 || r.PerItemDelayMS > marketConfigMaxDelayMS {
		return fmt.Errorf("auction_price.per_item_delay_ms must be in 0..%d", marketConfigMaxDelayMS)
	}
	return nil
}

func validateMarketCera(cfg Config) error {
	if err := validateCeraItems(cfg.Cera.Items); err != nil {
		return err
	}
	return nil
}

func validateMarketAuto(cfg Config) error {
	if len(cfg.Auto.Markets) == 0 {
		return fmt.Errorf("auto.markets must contain at least one market")
	}
	seenMarkets := make(map[string]struct{}, len(cfg.Auto.Markets))
	for _, market := range cfg.Auto.Markets {
		if market != marketNameAuction && market != marketNameCera {
			return fmt.Errorf("auto.markets contains unsupported market %q", market)
		}
		if _, exists := seenMarkets[market]; exists {
			return fmt.Errorf("auto.markets contains duplicate market %q", market)
		}
		seenMarkets[market] = struct{}{}
	}
	if cfg.Auto.InitialDelayMS < 0 || cfg.Auto.InitialDelayMS > marketConfigMaxScheduleMS {
		return fmt.Errorf("auto.initial_delay_ms must be in 0..%d", marketConfigMaxScheduleMS)
	}
	if cfg.Auto.IntervalMS < marketConfigMinIntervalMS || cfg.Auto.IntervalMS > marketConfigMaxScheduleMS {
		return fmt.Errorf("auto.interval_ms must be in %d..%d", marketConfigMinIntervalMS, marketConfigMaxScheduleMS)
	}
	if err := validateMarketLimits("auto", cfg.Auto.MaxActions, cfg.Auto.MaxConcurrent); err != nil {
		return err
	}
	return nil
	return nil
}

func validateRarityScoreCurve(name, curve string) error {
	curve = strings.TrimSpace(curve)
	if curve == "" {
		return nil
	}
	seen := make(map[int]struct{})
	lastRarity := -1
	last := -1.0
	for _, part := range strings.Split(curve, ";") {
		part = strings.TrimSpace(part)
		if len(part) < 5 || part[0] != '(' || part[len(part)-1] != ')' {
			return fmt.Errorf("%s must use (rarity,score%%) entries separated by semicolons", name)
		}
		fields := strings.Split(part[1:len(part)-1], ",")
		if len(fields) != 2 {
			return fmt.Errorf("%s has invalid entry %q", name, part)
		}
		rarity, err := strconv.Atoi(strings.TrimSpace(fields[0]))
		if err != nil || rarity < 0 || rarity > 9 {
			return fmt.Errorf("%s rarity must be an integer in 0..9", name)
		}
		if _, ok := seen[rarity]; ok {
			return fmt.Errorf("%s contains duplicate rarity %d", name, rarity)
		}
		if rarity <= lastRarity {
			return fmt.Errorf("%s entries must be ordered by rarity", name)
		}
		seen[rarity] = struct{}{}
		lastRarity = rarity
		raw := strings.TrimSpace(fields[1])
		if !strings.HasSuffix(raw, "%") {
			return fmt.Errorf("%s entry %q must use a percentage score", name, part)
		}
		score, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(raw, "%")), 64)
		if err != nil || !finiteInRange(score, 0, 100) {
			return fmt.Errorf("%s scores must be finite percentages in 0..100", name)
		}
		if score < last {
			return fmt.Errorf("%s scores must be non-decreasing by rarity", name)
		}
		last = score
	}
	return nil
}

func validatePriceRule(name string, rule PriceRule) error {
	if rule.MinPrice <= 0 || rule.MaxPrice < rule.MinPrice {
		return fmt.Errorf("auction_price.%s prices must satisfy 1 <= min_price <= max_price", name)
	}
	weights := []float64{rule.RarityWeight, rule.LevelWeight, rule.PVFWeight}
	total := 0.0
	for _, weight := range weights {
		if !finiteInRange(weight, 0, 100) {
			return fmt.Errorf("auction_price.%s weights must be finite and non-negative", name)
		}
		total += weight
	}
	if total <= 0 {
		return fmt.Errorf("auction_price.%s must have at least one positive weight", name)
	}
	return nil
}

func validateConfiguredItemIDs(setting string, itemIDs []uint32) error {
	seen := make(map[uint32]struct{}, len(itemIDs))
	for index, itemID := range itemIDs {
		if itemID == 0 {
			return fmt.Errorf("auction_price.%s values must be positive", setting)
		}
		if _, exists := seen[itemID]; exists {
			return fmt.Errorf("auction_price.%s contains duplicate item ID %d", setting, itemID)
		}
		if index > 0 && itemIDs[index-1] > itemID {
			return fmt.Errorf("auction_price.%s must be sorted", setting)
		}
		seen[itemID] = struct{}{}
	}
	return nil
}

func normalizeAllowedRarities(value string) (string, error) {
	value = strings.TrimSpace(value)
	var seen [10]bool
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return "", fmt.Errorf("auction_price rarity settings must contain only digits 0..9")
		}
		seen[digit-'0'] = true
	}
	var normalized strings.Builder
	for digit, blocked := range seen {
		if blocked {
			normalized.WriteByte(byte('0' + digit))
		}
	}
	return normalized.String(), nil
}

func validateMarketLimits(section string, maxActions, maxConcurrent int) error {
	if maxActions < 0 || maxActions > marketConfigMaxActions {
		return fmt.Errorf("%s.max_actions must be in 0..%d", section, marketConfigMaxActions)
	}
	if maxConcurrent <= 0 || maxConcurrent > marketConfigMaxConcurrent {
		return fmt.Errorf("%s.max_concurrent must be in 1..%d", section, marketConfigMaxConcurrent)
	}
	return nil
}

func validateProbability(key string, value float64) error {
	if !finiteInRange(value, 0, 1) {
		return fmt.Errorf("%s must be finite and in 0..1", key)
	}
	return nil
}

func finiteInRange(value, min, max float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= min && value <= max
}

func validateCeraItems(items []ceraRow) error {
	if len(items) == 0 {
		return fmt.Errorf("cera.items must contain at least one entry")
	}
	seen := make(map[uint32]struct{}, len(items))
	for index, row := range items {
		prefix := fmt.Sprintf("cera.items[%d]", index)
		if row.ItemID == 0 {
			return fmt.Errorf("%s.item_id must be positive", prefix)
		}
		if strings.TrimSpace(row.Label) == "" {
			return fmt.Errorf("%s.name must not be empty", prefix)
		}
		if row.RestockPrice <= 0 || int64(row.RestockPrice) > int64(maxInt32) {
			return fmt.Errorf("%s.restock_price must be in 1..%d", prefix, maxInt32)
		}
		if row.RestockQty <= 0 || row.RestockQty > marketConfigMaxQuantity {
			return fmt.Errorf("%s.restock_qty must be in 1..%d even when disabled", prefix, marketConfigMaxQuantity)
		}
		if _, exists := seen[row.ItemID]; exists {
			return fmt.Errorf("cera.items contains duplicate item_id %d", row.ItemID)
		}
		seen[row.ItemID] = struct{}{}
	}
	return nil
}
