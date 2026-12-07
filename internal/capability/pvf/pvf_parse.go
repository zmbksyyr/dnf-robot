package pvf

import (
	"crypto/md5"
	"encoding/hex"
	"robot/internal/shared"
	"strconv"
	"strings"
)

type pvfItemSetInfo struct {
	masterID    int
	memberIDs   []int
	descriptors []string
}

type pvfThemeGroup struct {
	key       string
	jobs      string
	minID     int
	maxID     int
	slots     map[int]bool
	tokenHits map[string]int
}

func pvfTagValue(body, tag string) string {
	lines := splitPVFLines(body)
	want := strings.ToLower(strings.TrimSpace(tag))
	for i, line := range lines {
		if strings.ToLower(cleanPVFString(line)) == want {
			return cleanPVFString(nextLine(lines, i))
		}
	}
	return ""
}

func pvfSectionInts(body, tag string) []int {
	lines := splitPVFLines(body)
	want := strings.ToLower(strings.TrimSpace(tag))
	for i, line := range lines {
		if strings.ToLower(cleanPVFString(line)) != want {
			continue
		}
		var out []int
		for _, valueLine := range lines[i+1:] {
			trimmed := strings.TrimSpace(valueLine)
			if strings.HasPrefix(trimmed, "[") {
				break
			}
			for _, field := range strings.Fields(cleanPVFString(trimmed)) {
				if value, err := strconv.Atoi(field); err == nil && value > 0 {
					out = append(out, value)
				}
			}
		}
		return out
	}
	return nil
}

func shortHash(value string) string {
	sum := md5.Sum([]byte(strings.ToLower(strings.TrimSpace(value))))
	return hex.EncodeToString(sum[:])[:10]
}

func appendUniqueInt(values []int, value int) []int {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

type pvfListEntry struct {
	ID   int
	Path string
}

func parsePVFList(text string) []pvfListEntry {
	// List paths are PVF literals and may contain whitespace. Removing the
	// quotes before splitting shifts every following ID/path pair until a
	// second whitespace-containing path happens to restore alignment.
	fields, valid := textDefinitionTokens(text)
	if !valid {
		return nil
	}
	var out []pvfListEntry
	for i := 0; i+1 < len(fields); i += 2 {
		id, name := fields[i], fields[i+1]
		path := normalizePVFPath(name.spelling)
		if id.kind == 2 && id.value >= 0 && (name.kind == 7 || name.kind == 0) && path != "" {
			out = append(out, pvfListEntry{ID: int(id.value), Path: path})
		}
	}
	return out
}

type townArea struct {
	ID              int
	MapPath         string
	Gate            bool
	Kind            string
	UsePrivateStore bool
}

func pvfDirectTagInts(body, tag string) []int {
	lines := splitPVFLines(body)
	want := strings.ToLower(strings.TrimSpace(tag))
	inside := false
	depth := 0
	var out []int
	for _, line := range lines {
		trimmed := strings.Trim(strings.TrimSpace(line), "`")
		name, closing, isTag := pvfTagLine(trimmed)
		if !inside {
			if isTag && !closing && name == want {
				inside = true
			}
			continue
		}
		if isTag {
			if closing && depth == 0 && name == want {
				return out
			}
			if closing {
				if depth > 0 {
					depth--
				}
			} else {
				depth++
			}
			continue
		}
		if depth > 0 {
			continue
		}
		for _, field := range strings.Fields(trimmed) {
			value, err := strconv.Atoi(field)
			if err == nil {
				out = append(out, value)
			}
		}
	}
	return out
}

func pvfTagLine(line string) (name string, closing, ok bool) {
	line = strings.TrimSpace(line)
	if len(line) < 2 || (!strings.HasPrefix(line, "[") && !strings.HasSuffix(line, "]")) {
		return "", false, false
	}
	name = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
	if strings.HasPrefix(name, "/") {
		closing = true
		name = strings.TrimSpace(strings.TrimPrefix(name, "/"))
	}
	if name == "" {
		return "", false, false
	}
	return strings.ToLower(name), closing, true
}

func pvfTagInts(body, tag string) []int {
	lines := splitPVFLines(body)
	want := strings.ToLower(strings.TrimSpace(tag))
	for i, line := range lines {
		if strings.ToLower(cleanPVFString(line)) != want {
			continue
		}
		var out []int
		for _, valueLine := range lines[i+1:] {
			trimmed := strings.Trim(strings.TrimSpace(valueLine), "`")
			if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
				break
			}
			for _, field := range strings.Fields(trimmed) {
				value, err := strconv.Atoi(field)
				if err == nil {
					out = append(out, value)
				}
			}
		}
		return out
	}
	return nil
}

func parseStackableTradeBlock(body string, item *shared.EquipmentCatalogItem) {
	if item == nil {
		return
	}
	block := section(body, "[trade]", "[/trade]")
	if strings.TrimSpace(block) == "" {
		return
	}
	item.TradeBlock = true
	if value, ok := parsePVFBoolFlag(block, "available trade"); ok {
		item.CanTrade = &value
		if value {
			item.Trade = true
		} else {
			item.NoTrade = true
		}
	}
	if value, ok := parsePVFBoolFlag(block, "available auction"); ok {
		item.CanAuction = &value
		item.Auction = value
	}
	if value, ok := parsePVFBoolFlag(block, "available shop"); ok {
		item.CanShop = &value
		item.Shop = value
	}
	if value, ok := parsePVFBoolFlag(block, "available drop"); ok {
		item.CanDrop = &value
	}
}

func parsePVFBoolFlag(block, name string) (bool, bool) {
	lines := splitPVFLines(block)
	name = strings.ToLower(strings.TrimSpace(name))
	for i, line := range lines {
		cleaned := strings.ToLower(cleanPVFString(line))
		if !strings.Contains(cleaned, name) {
			continue
		}
		fields := strings.Fields(cleaned)
		for idx, field := range fields {
			if field == "0" {
				return false, true
			}
			if field == "1" {
				return true, true
			}
			if strings.Contains(field, name) && idx+1 < len(fields) {
				return atoi(fields[idx+1]) != 0, true
			}
		}
		if i+1 < len(lines) {
			return atoi(lines[i+1]) != 0, true
		}
		return false, true
	}
	return false, false
}

func section(text, startTag, endTag string) string {
	start := strings.Index(text, startTag)
	if start < 0 {
		return ""
	}
	start += len(startTag)
	end := strings.Index(text[start:], endTag)
	if end < 0 {
		return ""
	}
	return text[start : start+end]
}
