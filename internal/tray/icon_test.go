package tray

import (
	"encoding/binary"
	"testing"
)

func TestIcon_IsAWellFormed16x16Ico(t *testing.T) {
	b := icon()
	// 6 B header + 16 B directory + 40 B BITMAPINFOHEADER + 16×16×4 B pixels + 16×4 B mask.
	if want := 6 + 16 + 40 + 1024 + 64; len(b) != want {
		t.Fatalf("icon is %d B, want %d", len(b), want)
	}
	if binary.LittleEndian.Uint16(b[2:]) != 1 || binary.LittleEndian.Uint16(b[4:]) != 1 {
		t.Fatal("not a single-image .ico")
	}
	if off := binary.LittleEndian.Uint32(b[18:]); off != 22 {
		t.Fatalf("image offset = %d, want 22", off)
	}
}
