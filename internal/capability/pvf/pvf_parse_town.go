package pvf

// 城镇地图：解析城镇区域、可移动矩形与连通关系。
import (
	"robot/internal/shared"
	"strings"
)

func parseTownAreas(body string) []townArea {
	var out []townArea
	start := 0
	for {
		i := strings.Index(body[start:], "[area]")
		if i < 0 {
			break
		}
		i += start
		j := strings.Index(body[i:], "[/area]")
		if j < 0 {
			break
		}
		j += i
		block := body[i+len("[area]") : j]
		fields := strings.Fields(strings.ReplaceAll(block, "`", ""))
		if len(fields) >= 2 {
			id := atoi(fields[0])
			mapPath := normalizePVFPath(fields[1])
			if id >= 0 && mapPath != "" {
				lowerBlock := strings.ToLower(block)
				usePrivateStore := true
				if _, rest, found := strings.Cut(strings.ReplaceAll(lowerBlock, "`", ""), "[use private store]"); found {
					if values := strings.Fields(rest); len(values) > 0 {
						usePrivateStore = atoi(values[0]) != 0
					}
				}
				kind := "other"
				switch {
				case strings.Contains(lowerBlock, "[pvp]"):
					kind = "pvp"
				case strings.Contains(lowerBlock, "[gate]"):
					kind = "gate"
				case strings.Contains(lowerBlock, "[dungeon gate]"):
					kind = "dungeon_gate"
				case strings.Contains(lowerBlock, "[normal]"):
					kind = "normal"
				}
				out = append(out, townArea{ID: id, MapPath: mapPath, Gate: kind == "gate", Kind: kind, UsePrivateStore: usePrivateStore})
			}
		}
		start = j + len("[/area]")
	}
	return out
}

func townMapArchivePath(path string) string {
	path = normalizePVFPath(path)
	if path == "" || strings.HasPrefix(path, "map/") {
		return path
	}
	return "map/" + path
}

// Town exits contain x, y, width, height, destination village and area.
// A street may also open the dungeon selector. Distinct town destinations
// distinguish a through street from the dead end in front of a dungeon.

// Town exits contain x, y, width, height, destination village and area.
// A street may also open the dungeon selector. Distinct town destinations
// distinguish a through street from the dead end in front of a dungeon.
func connectsTownAreas(body string) bool {
	exits := pvfDirectTagInts(body, "town movable area")
	var first [2]int
	found := false
	for i := 0; i+5 < len(exits); i += 6 {
		destination := [2]int{exits[i+4], exits[i+5]}
		if exits[i+2] <= 0 || exits[i+3] <= 0 || destination[0] <= 0 || destination[1] < 0 {
			continue
		}
		if found && destination != first {
			return true
		}
		first, found = destination, true
	}
	return false
}

func townMapMovableBounds(body string) (xMin, xMax, yMin, yMax int, ok bool) {
	rectangles := townMapMovableRectangles(body)
	if len(rectangles) == 0 {
		return 0, 0, 0, 0, false
	}
	xMin, xMax = rectangles[0].XMin, rectangles[0].XMax
	yMin, yMax = rectangles[0].YMin, rectangles[0].YMax
	for _, rectangle := range rectangles[1:] {
		if rectangle.XMin < xMin {
			xMin = rectangle.XMin
		}
		if rectangle.XMax > xMax {
			xMax = rectangle.XMax
		}
		if rectangle.YMin < yMin {
			yMin = rectangle.YMin
		}
		if rectangle.YMax > yMax {
			yMax = rectangle.YMax
		}
	}
	return xMin, xMax, yMin, yMax, true
}

func townMapMovableRectangles(body string) []shared.MapRectangle {
	values := pvfDirectTagInts(body, "virtual movable area")
	if len(values)%4 != 0 {
		return nil
	}
	rectangles := make([]shared.MapRectangle, 0, len(values)/4)
	for i := 0; i+3 < len(values); i += 4 {
		x, y, width, height := values[i], values[i+1], values[i+2], values[i+3]
		if width <= 0 || height <= 0 || width > 10000 || height > 10000 {
			continue
		}
		right, bottom := x+width, y+height
		if right < 0 || bottom < 0 || x > 65535 || y > 65535 {
			continue
		}
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		if right > 65535 {
			right = 65535
		}
		if bottom > 65535 {
			bottom = 65535
		}
		rectangles = append(rectangles, shared.MapRectangle{XMin: x, XMax: right, YMin: y, YMax: bottom})
	}
	return rectangles
}
