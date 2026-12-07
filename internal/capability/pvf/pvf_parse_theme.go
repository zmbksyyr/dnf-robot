package pvf

// 主题（theme）匹配：把 PVF 条目与主题标签关联，并处理停用词。
import (
	"robot/internal/shared"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

func attachPVFThemeMatches(items []shared.EquipmentCatalogItem, assigned map[int]bool, masterIDs map[int]bool) {
	groupsByKey := make(map[string]*pvfThemeGroup)
	for _, item := range items {
		if !assigned[item.ID] || item.SetKey == "" {
			continue
		}
		group := groupsByKey[item.SetKey]
		if group == nil {
			group = &pvfThemeGroup{key: item.SetKey, jobs: pvfItemJobsKey(item), minID: item.ID, maxID: item.ID, slots: make(map[int]bool), tokenHits: make(map[string]int)}
			groupsByKey[item.SetKey] = group
		}
		if item.ID < group.minID {
			group.minID = item.ID
		}
		if item.ID > group.maxID {
			group.maxID = item.ID
		}
		group.slots[item.ItemType] = true
		for token := range pvfThemeTokens(item.Name2) {
			group.tokenHits[token]++
		}
	}
	groups := make([]*pvfThemeGroup, 0, len(groupsByKey))
	for _, group := range groupsByKey {
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].key < groups[j].key })

	for i := range items {
		item := &items[i]
		if assigned[item.ID] || item.ItemType < 20 || item.ItemType > 28 || masterIDs[item.ID] {
			continue
		}
		tokens := pvfThemeTokens(item.Name2)
		if len(tokens) == 0 {
			continue
		}
		bestDistance := 0
		matches := make([]*pvfThemeGroup, 0)
		for _, group := range groups {
			if group.jobs != pvfItemJobsKey(*item) || group.slots[item.ItemType] {
				continue
			}
			score := 0
			for token := range tokens {
				if group.tokenHits[token] > score {
					score = group.tokenHits[token]
				}
			}
			if score < 2 {
				continue
			}
			distance := pvfIDRangeDistance(item.ID, group.minID, group.maxID)
			if distance > 10000 {
				continue
			}
			if len(matches) == 0 || distance < bestDistance {
				bestDistance = distance
			}
			matches = append(matches, group)
		}
		if len(matches) == 0 {
			continue
		}
		keys := make([]string, 0, len(matches))
		for _, group := range matches {
			if pvfIDRangeDistance(item.ID, group.minID, group.maxID) <= bestDistance+32 {
				keys = append(keys, group.key)
			}
		}
		if len(keys) > 0 {
			sort.Strings(keys)
			item.SetKey = strings.Join(keys, "|")
			assigned[item.ID] = true
		}
	}
}

func pvfItemJobsKey(item shared.EquipmentCatalogItem) string {
	jobs := append([]int(nil), item.UseJob...)
	sort.Ints(jobs)
	parts := make([]string, 0, len(jobs))
	for _, job := range jobs {
		parts = append(parts, strconv.Itoa(job))
	}
	return strings.Join(parts, ",")
}

func pvfThemeTokens(value string) map[string]bool {
	value = strings.ToLower(value)
	fields := strings.FieldsFunc(value, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := make(map[string]bool)
	for _, field := range fields {
		if len(field) < 4 || pvfThemeStopWord(field) || strings.HasPrefix(field, "name") {
			continue
		}
		out[field] = true
	}
	return out
}

func pvfThemeStopWord(value string) bool {
	switch value {
	case "black", "white", "blue", "green", "yellow", "gold", "golden", "silver", "gray", "grey", "brown", "purple", "violet", "pink", "orange", "apricot", "cream", "creamy", "dark", "light", "deep", "red",
		"avatar", "official", "special", "clone", "rare", "event", "package", "equipment", "priest", "gunner", "fighter", "swordman", "slayer", "mage", "thief",
		"coat", "shirt", "shirts", "pants", "shoes", "boots", "belt", "waist", "hair", "face", "skin", "body", "hat", "cap", "neck", "necklace", "earring", "gloves":
		return true
	default:
		return false
	}
}

func pvfIDRangeDistance(id, minID, maxID int) int {
	if id < minID {
		return minID - id
	}
	if id > maxID {
		return id - maxID
	}
	return 0
}
