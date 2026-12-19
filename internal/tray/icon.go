package tray

import (
	"bytes"
	"encoding/binary"
)

// icon builds a 16×16 32-bit .ico (a filled orange circle) so the binary
// needs no image asset.
func icon() []byte {
	const n = 16
	pixels := make([]byte, 0, n*n*4)
	for y := n - 1; y >= 0; y-- { // BMP rows are bottom-up
		for x := 0; x < n; x++ {
			dx, dy := float64(x)-7.5, float64(y)-7.5
			if dx*dx+dy*dy <= 7.5*7.5 {
				pixels = append(pixels, 0x2B, 0x7A, 0xF2, 0xFF) // BGRA orange
			} else {
				pixels = append(pixels, 0, 0, 0, 0)
			}
		}
	}
	mask := make([]byte, n*4) // 1-bit AND mask, rows padded to 4 bytes; all zero

	var bmp bytes.Buffer
	binary.Write(&bmp, binary.LittleEndian, struct {
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, ImageSize       uint32
		XPPM, YPPM, ClrUsed, ClrImpt uint32
	}{40, n, n * 2, 1, 32, 0, uint32(len(pixels) + len(mask)), 0, 0, 0, 0})
	bmp.Write(pixels)
	bmp.Write(mask)

	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, struct{ Reserved, Type, Count uint16 }{0, 1, 1})
	binary.Write(&ico, binary.LittleEndian, struct {
		W, H, Colors, Reserved byte
		Planes, BitCount       uint16
		Size, Offset           uint32
	}{n, n, 0, 0, 1, 32, uint32(bmp.Len()), 6 + 16})
	ico.Write(bmp.Bytes())
	return ico.Bytes()
}
