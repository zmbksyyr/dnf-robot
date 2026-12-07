package charset

import "testing"

// Windows-1252 only differs from Latin-1 in 0x80..0x9F; the five undefined
// positions must stay identity so that every byte round-trips.
func TestWindows1252ByteToRune(t *testing.T) {
	cases := map[byte]rune{
		0x41: 'A', 0x80: 0x20AC, 0x92: 0x2019, 0x9F: 0x0178,
		0x81: 0x81, 0x8D: 0x8D, 0x8F: 0x8F, 0x90: 0x90, 0x9D: 0x9D,
		0xFF: 0xFF,
	}
	for b, want := range cases {
		if got := windows1252ByteToRune(b); got != want {
			t.Errorf("windows1252ByteToRune(%#02x) = %#x, want %#x", b, got, want)
		}
	}
}

func TestWindows1252RuneToByte(t *testing.T) {
	ok := map[rune]byte{'A': 0x41, 0x20AC: 0x80, 0x2019: 0x92, 0x81: 0x81, 0x9D: 0x9D}
	for r, want := range ok {
		got, valid := windows1252RuneToByte(r)
		if !valid || got != want {
			t.Errorf("windows1252RuneToByte(%#x) = %#02x,%v, want %#02x,true", r, got, valid, want)
		}
	}
	for _, r := range []rune{0x4E00, 0x1F600} {
		if _, valid := windows1252RuneToByte(r); valid {
			t.Errorf("windows1252RuneToByte(%#x) accepted a non-Windows-1252 rune", r)
		}
	}
}

func TestWindows1252RoundTripsEveryByte(t *testing.T) {
	for i := 0; i < 256; i++ {
		b := byte(i)
		back, valid := windows1252RuneToByte(windows1252ByteToRune(b))
		if !valid || back != b {
			t.Fatalf("byte %#02x round-trips to %#02x (valid=%v)", b, back, valid)
		}
	}
}
