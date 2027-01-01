package links

// Own QR encoder (LAW-BASEPROG-API-08): byte mode, error
// correction level M, versions 1-6. That covers a short link on
// the owner's domain with room to spare; a longer payload is an
// explicit error, never a truncated code. No external QR source
// or dependency is used.

import (
	"fmt"
	"strings"
)

type qrSpec struct {
	dataCodewords int
	eccPerBlock   int
	blocks        int
	alignment     []int
	remainderBits int
}

// Level M, versions 1-6 (equal-sized blocks in this range).
var qrSpecs = []qrSpec{
	{16, 10, 1, nil, 0},
	{28, 16, 1, []int{6, 18}, 7},
	{44, 26, 1, []int{6, 22}, 7},
	{64, 18, 2, []int{6, 26}, 7},
	{86, 24, 2, []int{6, 30}, 7},
	{108, 16, 4, []int{6, 34}, 7},
}

const qrMaxPayload = 106 // version 6-M byte capacity minus mode/length

// --- GF(256) arithmetic for Reed-Solomon ---

var gfExp [512]byte
var gfLog [256]byte

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func rsGenerator(degree int) []byte {
	poly := []byte{1}
	for i := 0; i < degree; i++ {
		next := make([]byte, len(poly)+1)
		for j, c := range poly {
			next[j] ^= gfMul(c, gfExp[i])
			next[j+1] ^= c
		}
		poly = next
	}
	return poly // coefficients, highest degree last
}

func rsECC(data []byte, degree int) []byte {
	gen := rsGenerator(degree)
	rem := make([]byte, degree)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[degree-1] = 0
		if factor != 0 {
			for i := 0; i < degree; i++ {
				rem[i] ^= gfMul(gen[degree-1-i], factor)
			}
		}
	}
	return rem
}

// --- bit stream ---

type bitStream struct{ bits []bool }

func (b *bitStream) push(value, count int) {
	for i := count - 1; i >= 0; i-- {
		b.bits = append(b.bits, value>>i&1 == 1)
	}
}

func qrDataCodewords(payload []byte, spec qrSpec) []byte {
	var bs bitStream
	bs.push(0b0100, 4) // byte mode
	bs.push(len(payload), 8)
	for _, c := range payload {
		bs.push(int(c), 8)
	}
	capacity := spec.dataCodewords * 8
	term := capacity - len(bs.bits)
	if term > 4 {
		term = 4
	}
	bs.push(0, term)
	for len(bs.bits)%8 != 0 {
		bs.push(0, 1)
	}
	pads := []int{0xec, 0x11}
	for i := 0; len(bs.bits) < capacity; i++ {
		bs.push(pads[i%2], 8)
	}
	out := make([]byte, spec.dataCodewords)
	for i, bit := range bs.bits {
		if bit {
			out[i/8] |= 1 << (7 - i%8)
		}
	}
	return out
}

func qrFinalBits(payload []byte, spec qrSpec) []bool {
	data := qrDataCodewords(payload, spec)
	perBlock := spec.dataCodewords / spec.blocks
	var blocks [][]byte
	var eccs [][]byte
	for i := 0; i < spec.blocks; i++ {
		block := data[i*perBlock : (i+1)*perBlock]
		blocks = append(blocks, block)
		eccs = append(eccs, rsECC(block, spec.eccPerBlock))
	}
	var bs bitStream
	for i := 0; i < perBlock; i++ {
		for _, block := range blocks {
			bs.push(int(block[i]), 8)
		}
	}
	for i := 0; i < spec.eccPerBlock; i++ {
		for _, ecc := range eccs {
			bs.push(int(ecc[i]), 8)
		}
	}
	bs.push(0, spec.remainderBits)
	return bs.bits
}

// --- matrix ---

type qrMatrix struct {
	size     int
	modules  [][]bool
	function [][]bool
}

func newQRMatrix(version int) *qrMatrix {
	size := 17 + 4*version
	m := &qrMatrix{size: size}
	m.modules = make([][]bool, size)
	m.function = make([][]bool, size)
	for i := range m.modules {
		m.modules[i] = make([]bool, size)
		m.function[i] = make([]bool, size)
	}
	return m
}

func (m *qrMatrix) set(x, y int, dark bool) {
	if x < 0 || y < 0 || x >= m.size || y >= m.size {
		return
	}
	m.modules[y][x] = dark
	m.function[y][x] = true
}

func (m *qrMatrix) finder(cx, cy int) {
	for dy := -4; dy <= 3; dy++ {
		for dx := -4; dx <= 3; dx++ {
			x, y := cx+dx, cy+dy
			dist := max(max(-dx, dx), max(-dy, dy))
			// Chebyshev ring: dark border (3), light ring (2), dark core (<=1)
			m.set(x, y, dist != 2 && dist != 4)
		}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *qrMatrix) drawFunctionPatterns(spec qrSpec) {
	// Timing first; finders overwrite their areas.
	for i := 0; i < m.size; i++ {
		m.set(i, 6, i%2 == 0)
		m.set(6, i, i%2 == 0)
	}
	m.finder(3, 3)
	m.finder(m.size-4, 3)
	m.finder(3, m.size-4)
	// Alignment patterns, skipping finder corners.
	for _, cy := range spec.alignment {
		for _, cx := range spec.alignment {
			if (cx == 6 && cy == 6) || (cx == 6 && cy == m.size-7) || (cx == m.size-7 && cy == 6) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					dist := max(max(-dx, dx), max(-dy, dy))
					m.set(cx+dx, cy+dy, dist != 1)
				}
			}
		}
	}
	// Reserve format information cells (values drawn per mask).
	for i := 0; i < 9; i++ {
		if i != 6 {
			m.set(8, i, false)
			m.set(i, 8, false)
		}
	}
	for i := 0; i < 8; i++ {
		m.set(m.size-1-i, 8, false)
		m.set(8, m.size-1-i, false)
	}
	m.set(8, m.size-8, true) // dark module
}

func maskBit(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (y/2+x/3)%2 == 0
	case 5:
		return (x*y)%2+(x*y)%3 == 0
	case 6:
		return ((x*y)%2+(x*y)%3)%2 == 0
	default:
		return ((x+y)%2+(x*y)%3)%2 == 0
	}
}

func (m *qrMatrix) placeData(bits []bool, mask int) {
	i := 0
	up := true
	for x := m.size - 1; x >= 1; x -= 2 {
		if x == 6 {
			x = 5
		}
		for vert := 0; vert < m.size; vert++ {
			y := vert
			if up {
				y = m.size - 1 - vert
			}
			for _, xx := range []int{x, x - 1} {
				if m.function[y][xx] {
					continue
				}
				bit := false
				if i < len(bits) {
					bit = bits[i]
					i++
				}
				if maskBit(mask, xx, y) {
					bit = !bit
				}
				m.modules[y][xx] = bit
			}
		}
		up = !up
	}
}

// formatBits computes the 15-bit format information for level M
// (indicator 00) and one mask, BCH(15,5) with the standard mask.
func formatBits(mask int) int {
	data := mask // EC level M = 00 in the top two bits
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	return ((data << 10) | (rem & 0x3ff)) ^ 0x5412
}

func (m *qrMatrix) drawFormat(mask int) {
	bits := formatBits(mask)
	get := func(i int) bool { return bits>>i&1 == 1 }
	// First copy around the top-left finder.
	for i := 0; i <= 5; i++ {
		m.set(8, i, get(i))
	}
	m.set(8, 7, get(6))
	m.set(8, 8, get(7))
	m.set(7, 8, get(8))
	for i := 9; i < 15; i++ {
		m.set(14-i, 8, get(i))
	}
	// Second copy split along the other finders.
	for i := 0; i < 8; i++ {
		m.set(m.size-1-i, 8, get(i))
	}
	for i := 8; i < 15; i++ {
		m.set(8, m.size-15+i, get(i))
	}
	m.set(8, m.size-8, true)
}

// penalty is a simplified mask score: long runs, 2x2 blocks and
// dark proportion. Any mask is decodable when its format bits are
// correct; the score only picks a well-balanced one.
func (m *qrMatrix) penalty() int {
	score := 0
	dark := 0
	for y := 0; y < m.size; y++ {
		run := 1
		for x := 0; x < m.size; x++ {
			if m.modules[y][x] {
				dark++
			}
			if x > 0 && m.modules[y][x] == m.modules[y][x-1] {
				run++
				if run == 5 {
					score += 3
				} else if run > 5 {
					score++
				}
			} else {
				run = 1
			}
			if x > 0 && y > 0 && m.modules[y][x] == m.modules[y][x-1] &&
				m.modules[y][x] == m.modules[y-1][x] && m.modules[y][x] == m.modules[y-1][x-1] {
				score += 3
			}
		}
	}
	percent := dark * 100 / (m.size * m.size)
	dev := percent - 50
	if dev < 0 {
		dev = -dev
	}
	score += dev / 5 * 10
	return score
}

// EncodeQR returns the module matrix (true = dark) for payload.
func EncodeQR(payload string) ([][]bool, int, error) {
	data := []byte(payload)
	if len(data) == 0 || len(data) > qrMaxPayload {
		return nil, 0, fmt.Errorf("qr payload must be 1..%d bytes", qrMaxPayload)
	}
	version := 0
	var spec qrSpec
	for i, s := range qrSpecs {
		if len(data)+2 <= s.dataCodewords {
			version = i + 1
			spec = s
			break
		}
	}
	bits := qrFinalBits(data, spec)
	bestMask, bestScore := 0, -1
	var best *qrMatrix
	for mask := 0; mask < 8; mask++ {
		m := newQRMatrix(version)
		m.drawFunctionPatterns(spec)
		m.placeData(bits, mask)
		m.drawFormat(mask)
		if score := m.penalty(); bestScore < 0 || score < bestScore {
			best, bestMask, bestScore = m, mask, score
		}
	}
	_ = bestMask
	return best.modules, version, nil
}

// QRSVG renders the matrix as a standalone SVG with a quiet zone.
func QRSVG(payload string) (string, int, error) {
	modules, version, err := EncodeQR(payload)
	if err != nil {
		return "", 0, err
	}
	size := len(modules)
	const quiet = 4
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d">`,
		size+2*quiet, size+2*quiet, (size+2*quiet)*8, (size+2*quiet)*8)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/><path fill="#000000" d="`)
	for y, row := range modules {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), version, nil
}
