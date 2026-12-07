package charset

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

func EncodeBig5String(s string) ([]byte, error) {
	encoded, _, err := transform.Bytes(traditionalchinese.Big5.NewEncoder(), []byte(s))
	if err != nil {
		return nil, fmt.Errorf("encode Big5: %w", err)
	}
	return encoded, nil
}

type textCodec struct {
	name     string
	encoding encoding.Encoding
}

var pvfCodecs = []textCodec{
	{name: "big5", encoding: traditionalchinese.Big5},
	{name: "gbk", encoding: simplifiedchinese.GBK},
}

// DetectPVFEncoding scores complete text, never archive indexes. Callers with a
// string table sample across its entries and keep this choice for short names.
func DetectPVFEncoding(raw []byte) string {
	if utf8.Valid(raw) {
		return "utf8"
	}
	best, bestScore := "gbk", -int(^uint(0)>>1)
	for _, codec := range pvfCodecs {
		s, _, err := transform.Bytes(codec.encoding.NewDecoder(), raw)
		if err != nil {
			continue
		}
		score := readableScore(string(s))
		if score > bestScore {
			best, bestScore = codec.name, score
		}
	}
	return best
}

func DecodePVFEncoding(raw []byte, encodingName string) string {
	if encodingName == "utf8" {
		return string(raw)
	}
	for _, codec := range pvfCodecs {
		if codec.name == encodingName {
			s, _, _ := transform.Bytes(codec.encoding.NewDecoder(), raw)
			return string(s)
		}
	}
	return string(raw)
}

func DecodePVFBytes(raw []byte) string {
	return DecodePVFEncoding(raw, DetectPVFEncoding(raw))
}

func UTF8AsWindows1252String(s string) string {
	b := []byte(s)
	runes := make([]rune, len(b))
	for i, v := range b {
		runes[i] = windows1252ByteToRune(v)
	}
	return string(runes)
}

func Windows1252StringBytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if b, ok := windows1252RuneToByte(r); ok {
			out = append(out, b)
			continue
		}
		out = append(out, []byte(string(r))...)
	}
	return out
}

// DecodeGameText reverses original-game UTF-8 bytes stored through MySQL latin1.
// Ordinary Unicode and Western text stay unchanged; decode only a complete,
// representable byte sequence that itself forms valid UTF-8.
func DecodeGameText(s string) string {
	raw := make([]byte, 0, len(s))
	for _, r := range s {
		b, ok := windows1252RuneToByte(r)
		if !ok {
			return s
		}
		raw = append(raw, b)
	}
	if !utf8.Valid(raw) {
		return s
	}
	return string(raw)
}

// Windows-1252 differs from Latin-1 only in 0x80..0x9F. The table lives in
// x/text; the fallback keeps the historical behaviour of this package, where
// the five undefined positions (0x81/0x8D/0x8F/0x90/0x9D) stay identity so a
// byte always round-trips.
func windows1252ByteToRune(b byte) rune {
	if r := charmap.Windows1252.DecodeByte(b); r != utf8.RuneError {
		return r
	}
	return rune(b)
}

func windows1252RuneToByte(r rune) (byte, bool) {
	if b, ok := charmap.Windows1252.EncodeRune(r); ok {
		return b, true
	}
	if r >= 0 && r <= 0xff {
		return byte(r), true
	}
	return 0, false
}

func readableScore(s string) int {
	score := 0
	for _, r := range s {
		switch {
		case r == utf8.RuneError || unicode.Is(unicode.Co, r):
			score -= 20
		case unicode.Is(unicode.Han, r):
			score += 6
			if strings.ContainsRune("的一是在不了有人這这个們们說说國国時时會会後后對对過过發发無无經经當当與与學学進进種种將将還还見见沒没從从給给兩两點点萬万龍龙劍剑鬥斗復复幣币師师裝装备級级護护體体靈灵聖圣", r) {
				score += 4
			}
		case r >= 32 && r < 127:
			score += 1
		case unicode.IsLetter(r), unicode.IsNumber(r):
			score += 2
		case unicode.IsControl(r):
			score -= 2
		}
	}
	return score
}
