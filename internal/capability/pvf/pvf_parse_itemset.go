package pvf

// 套装键的推导与解析：PVF 的套装信息按 [set item] 段与道具路径/名称推导。
import (
	"path/filepath"
	"robot/internal/shared"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func deriveItemSetKey(path, body string, item shared.EquipmentCatalogItem) string {
	if item.ItemType <= 0 {
		return ""
	}
	if key := explicitPVFSetKey(body); key != "" {
		return "pvf_" + shortHash(key)
	}
	if key := nameSetKey(body, item.ItemType); key != "" {
		return "name_" + shortHash(key)
	}
	if key := pathSetKey(path, item.ItemType); key != "" {
		return "path_" + shortHash(key)
	}
	return ""
}

func parsePVFItemSetInfo(body string) pvfItemSetInfo {
	return pvfItemSetInfo{
		masterID:    pvfSetMasterID(body),
		memberIDs:   pvfSetItemIDs(body),
		descriptors: pvfSetDescriptors(body),
	}
}

func resolvePVFItemSetKeys(items []shared.EquipmentCatalogItem, setInfo map[int]pvfItemSetInfo) {
	if len(items) == 0 || len(setInfo) == 0 {
		return
	}
	masterFor := make(map[int]int)
	masterDescriptors := make(map[string]int)
	masterIDs := make(map[int]bool)
	for i := range items {
		item := &items[i]
		info := setInfo[item.ID]
		if info.masterID > 0 {
			masterFor[item.ID] = info.masterID
		}
		if !slices.Contains(info.memberIDs, item.ID) {
			continue
		}
		masterIDs[item.ID] = true
		masterFor[item.ID] = item.ID
		for _, memberID := range info.memberIDs {
			masterFor[memberID] = item.ID
		}
		for _, descriptor := range info.descriptors {
			key := pvfDescriptorLookupKey(*item, descriptor)
			if key == "" {
				continue
			}
			if previous, exists := masterDescriptors[key]; !exists {
				masterDescriptors[key] = item.ID
			} else if previous != item.ID {
				masterDescriptors[key] = 0
			}
		}
	}

	assigned := make(map[int]bool)
	for i := range items {
		item := &items[i]
		if masterID := masterFor[item.ID]; masterID > 0 {
			item.SetKey = pvfMasterSetKey(masterID)
			assigned[item.ID] = true
			continue
		}
		for _, descriptor := range setInfo[item.ID].descriptors {
			masterID := masterDescriptors[pvfDescriptorLookupKey(*item, descriptor)]
			if masterID <= 0 {
				continue
			}
			item.SetKey = pvfMasterSetKey(masterID)
			assigned[item.ID] = true
			break
		}
	}

	attachPVFThemeMatches(items, assigned, masterIDs)
}

func pvfSetMasterID(body string) int {
	return atoi(pvfTagValue(body, "set item master"))
}

func pvfSetItemIDs(body string) []int {
	return pvfSectionInts(body, "set item")
}

func pvfMasterSetKey(masterID int) string {
	return "pvf_" + shortHash("set item master:"+strconv.Itoa(masterID))
}

func pvfSetDescriptors(body string) []string {
	values := []string{pvfTagValue(body, "set name"), pvfTagValue(body, "explain")}
	out := make([]string, 0, len(values))
	seen := make(map[string]bool)
	for _, value := range values {
		value = normalizePVFSetDescriptor(value)
		if value == "" || strings.EqualFold(value, "errorstring") || !pvfSetDescriptorReliable(value) || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func pvfSetDescriptorReliable(value string) bool {
	return strings.Contains(value, "套裝") || strings.Contains(value, "套装") || strings.Contains(value, "禮包") || strings.Contains(value, "礼包")
}

func normalizePVFSetDescriptor(value string) string {
	value = strings.ToLower(cleanPVFString(value))
	value = strings.NewReplacer("禮包", "套裝", "礼包", "套裝", "套装", "套裝").Replace(value)
	return strings.Join(strings.Fields(value), "")
}

func pvfDescriptorLookupKey(item shared.EquipmentCatalogItem, descriptor string) string {
	if descriptor == "" {
		return ""
	}
	jobs := append([]int(nil), item.UseJob...)
	sort.Ints(jobs)
	parts := make([]string, 0, len(jobs))
	for _, job := range jobs {
		parts = append(parts, strconv.Itoa(job))
	}
	return strings.Join(parts, ",") + ":" + descriptor
}

func explicitPVFSetKey(body string) string {
	lines := splitPVFLines(body)
	for i, line := range lines {
		lower := strings.ToLower(cleanPVFString(line))
		switch lower {
		case "set item master", "set", "set name", "equipment set":
			if value := cleanPVFString(nextLine(lines, i)); value != "" && !strings.EqualFold(value, "ErrorString") {
				return lower + ":" + value
			}
		}
	}
	return ""
}

func pathSetKey(path string, itemType int) string {
	p := strings.TrimSuffix(normalizePVFPath(path), filepath.Ext(path))
	parts := strings.Split(p, "/")
	if len(parts) <= 2 {
		return ""
	}
	parts = parts[:len(parts)-1]
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || itemTypePathSegment(part) {
			continue
		}
		out = append(out, part)
	}
	if len(out) < 2 {
		return ""
	}
	return strings.Join(out, "/")
}

func nameSetKey(body string, itemType int) string {
	lines := splitPVFLines(body)
	for i, line := range lines {
		if line != "[name]" {
			continue
		}
		name := cleanPVFString(nextLine(lines, i))
		if name == "" || strings.EqualFold(name, "ErrorString") {
			return ""
		}
		name = strings.ToLower(name)
		for _, word := range itemTypeWords(itemType) {
			name = strings.ReplaceAll(name, word, "")
		}
		name = strings.Join(strings.Fields(name), "")
		if len([]rune(name)) < 2 {
			return ""
		}
		return name
	}
	return ""
}
