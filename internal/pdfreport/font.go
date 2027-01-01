// Package pdfreport implements a pure-Go PDF 1.7 writer with embedded
// NotoSansTC-Regular TrueType CJK font support and full layout parity with the
// Wails sales-report-pdf.ts report generator.
package pdfreport

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
)

//go:embed NotoSansTC-Regular.ttf
var embeddedNotoSansTC []byte

type sfntTable struct {
	offset uint32
	length uint32
}

// parsedFont holds the parsed metrics and glyph mappings for a TrueType font.
type parsedFont struct {
	raw        []byte
	compressed []byte

	unitsPerEm  uint16
	numGlyphs   uint16
	numHMetrics uint16
	xMin, yMin  int16
	xMax, yMax  int16
	ascent      int16
	descent     int16
	capHeight   int16
	italicAngle float64
	stemV       int
	flags       int
	psName      string

	advWidths []uint16 // length == numGlyphs
	cmap4     *cmapFormat4
	cmap12    *cmapFormat12
}

type cmapFormat4Seg struct {
	startCode     uint16
	endCode       uint16
	idDelta       int16
	idRangeOffset uint16
	tableOffset   int // byte offset within cmap4.subtable of this segment's idRangeOffset word
}

type cmapFormat4 struct {
	subtable []byte
	segs     []cmapFormat4Seg
}

func (c *cmapFormat4) lookup(r rune) uint16 {
	if r < 0 || r > 0xFFFF {
		return 0
	}
	u := uint16(r)
	lo, hi := 0, len(c.segs)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		s := c.segs[mid]
		if u < s.startCode {
			hi = mid - 1
		} else if u > s.endCode {
			lo = mid + 1
		} else {
			if s.idRangeOffset == 0 {
				return uint16(int32(u) + int32(s.idDelta))
			}
			pos := s.tableOffset + int(s.idRangeOffset) + int(u-s.startCode)*2
			if pos < 0 || pos+2 > len(c.subtable) {
				return 0
			}
			gid := binary.BigEndian.Uint16(c.subtable[pos : pos+2])
			if gid == 0 {
				return 0
			}
			return uint16(int32(gid) + int32(s.idDelta))
		}
	}
	return 0
}

type cmapFormat12Group struct {
	startCharCode uint32
	endCharCode   uint32
	startGlyphID  uint32
}

type cmapFormat12 struct {
	groups []cmapFormat12Group
}

func (c *cmapFormat12) lookup(r rune) uint16 {
	if r < 0 {
		return 0
	}
	u := uint32(r)
	lo, hi := 0, len(c.groups)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		g := c.groups[mid]
		if u < g.startCharCode {
			hi = mid - 1
		} else if u > g.endCharCode {
			lo = mid + 1
		} else {
			gid := g.startGlyphID + (u - g.startCharCode)
			if gid > 0xFFFF {
				return 0
			}
			return uint16(gid)
		}
	}
	return 0
}

var (
	notoOnce sync.Once
	notoFont *parsedFont
	notoErr  error
)

func loadDefaultFont() (*parsedFont, error) {
	notoOnce.Do(func() {
		notoFont, notoErr = parseTTF(embeddedNotoSansTC)
	})
	return notoFont, notoErr
}

func parseTTF(data []byte) (*parsedFont, error) {
	if len(data) < 12 {
		return nil, errors.New("pdfreport: TTF data too short")
	}
	sfntVer := binary.BigEndian.Uint32(data[0:4])
	if sfntVer != 0x00010000 && string(data[0:4]) != "true" {
		return nil, fmt.Errorf("pdfreport: unsupported SFNT version 0x%08x (expected TrueType outlines)", sfntVer)
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	if 12+numTables*16 > len(data) {
		return nil, errors.New("pdfreport: truncated TTF table directory")
	}
	tables := make(map[string]sfntTable, numTables)
	for i := range numTables {
		base := 12 + i*16
		tag := string(data[base : base+4])
		offset := binary.BigEndian.Uint32(data[base+8 : base+12])
		length := binary.BigEndian.Uint32(data[base+12 : base+16])
		if uint64(offset)+uint64(length) > uint64(len(data)) {
			return nil, fmt.Errorf("pdfreport: table %q out of bounds", tag)
		}
		tables[tag] = sfntTable{offset: offset, length: length}
	}
	tbl := func(tag string) ([]byte, bool) {
		t, ok := tables[tag]
		if !ok {
			return nil, false
		}
		return data[t.offset : t.offset+t.length], true
	}

	f := &parsedFont{
		raw:         data,
		psName:      "NotoSansTC-Regular",
		stemV:       80,
		flags:       4, // Symbolic (required for Identity-H CID fonts)
		italicAngle: 0,
	}

	// head
	head, ok := tbl("head")
	if !ok || len(head) < 54 {
		return nil, errors.New("pdfreport: missing or invalid head table")
	}
	f.unitsPerEm = binary.BigEndian.Uint16(head[18:20])
	if f.unitsPerEm == 0 {
		return nil, errors.New("pdfreport: unitsPerEm is zero")
	}
	f.xMin = int16(binary.BigEndian.Uint16(head[36:38]))
	f.yMin = int16(binary.BigEndian.Uint16(head[38:40]))
	f.xMax = int16(binary.BigEndian.Uint16(head[40:42]))
	f.yMax = int16(binary.BigEndian.Uint16(head[42:44]))

	// hhea
	hhea, ok := tbl("hhea")
	if !ok || len(hhea) < 36 {
		return nil, errors.New("pdfreport: missing or invalid hhea table")
	}
	f.ascent = int16(binary.BigEndian.Uint16(hhea[4:6]))
	f.descent = int16(binary.BigEndian.Uint16(hhea[6:8]))
	f.numHMetrics = binary.BigEndian.Uint16(hhea[34:36])

	// maxp
	maxp, ok := tbl("maxp")
	if !ok || len(maxp) < 6 {
		return nil, errors.New("pdfreport: missing or invalid maxp table")
	}
	f.numGlyphs = binary.BigEndian.Uint16(maxp[4:6])
	if f.numGlyphs == 0 {
		return nil, errors.New("pdfreport: numGlyphs is zero")
	}

	// hmtx
	hmtx, ok := tbl("hmtx")
	if !ok || int(f.numHMetrics)*4 > len(hmtx) {
		return nil, errors.New("pdfreport: missing or invalid hmtx table")
	}
	f.advWidths = make([]uint16, f.numGlyphs)
	var lastAdv uint16
	for i := range int(f.numGlyphs) {
		if i < int(f.numHMetrics) {
			lastAdv = binary.BigEndian.Uint16(hmtx[i*4 : i*4+2])
		}
		f.advWidths[i] = lastAdv
	}

	// OS/2 (optional: better capHeight / ascent / descent)
	if os2, ok := tbl("OS/2"); ok && len(os2) >= 78 {
		ver := binary.BigEndian.Uint16(os2[0:2])
		sTypoAsc := int16(binary.BigEndian.Uint16(os2[68:70]))
		sTypoDesc := int16(binary.BigEndian.Uint16(os2[70:72]))
		if sTypoAsc > 0 {
			f.ascent = sTypoAsc
		}
		if sTypoDesc < 0 {
			f.descent = sTypoDesc
		}
		if ver >= 2 && len(os2) >= 90 {
			ch := int16(binary.BigEndian.Uint16(os2[88:90]))
			if ch > 0 {
				f.capHeight = ch
			}
		}
	}
	if f.capHeight == 0 {
		f.capHeight = int16(float64(f.ascent) * 0.72)
	}

	// post (optional: italicAngle)
	if post, ok := tbl("post"); ok && len(post) >= 8 {
		fixed := int32(binary.BigEndian.Uint32(post[4:8]))
		f.italicAngle = float64(fixed) / 65536.0
	}

	// name (optional: PostScript name, nameID == 6)
	if nameTbl, ok := tbl("name"); ok && len(nameTbl) >= 6 {
		count := int(binary.BigEndian.Uint16(nameTbl[2:4]))
		strOff := int(binary.BigEndian.Uint16(nameTbl[4:6]))
		for i := range count {
			recOff := 6 + i*12
			if recOff+12 > len(nameTbl) {
				break
			}
			platID := binary.BigEndian.Uint16(nameTbl[recOff : recOff+2])
			encID := binary.BigEndian.Uint16(nameTbl[recOff+2 : recOff+4])
			nameID := binary.BigEndian.Uint16(nameTbl[recOff+6 : recOff+8])
			length := int(binary.BigEndian.Uint16(nameTbl[recOff+8 : recOff+10]))
			off := int(binary.BigEndian.Uint16(nameTbl[recOff+10 : recOff+12]))
			if nameID != 6 || strOff+off+length > len(nameTbl) {
				continue
			}
			raw := nameTbl[strOff+off : strOff+off+length]
			if platID == 3 && (encID == 1 || encID == 10) && len(raw)%2 == 0 {
				u16 := make([]uint16, len(raw)/2)
				for j := range u16 {
					u16[j] = binary.BigEndian.Uint16(raw[j*2 : j*2+2])
				}
				if s := sanitizePSName(string(utf16.Decode(u16))); s != "" {
					f.psName = s
					break
				}
			} else if platID == 1 && encID == 0 {
				if s := sanitizePSName(string(raw)); s != "" {
					f.psName = s
				}
			}
		}
	}

	// cmap (prefer format 12 Unicode full repertoire, fallback format 4 BMP)
	cmapTbl, ok := tbl("cmap")
	if !ok || len(cmapTbl) < 4 {
		return nil, errors.New("pdfreport: missing or invalid cmap table")
	}
	numEnc := int(binary.BigEndian.Uint16(cmapTbl[2:4]))
	var fmt12Off, fmt4Off uint32
	for i := range numEnc {
		rec := 4 + i*8
		if rec+8 > len(cmapTbl) {
			break
		}
		platID := binary.BigEndian.Uint16(cmapTbl[rec : rec+2])
		encID := binary.BigEndian.Uint16(cmapTbl[rec+2 : rec+4])
		subOff := binary.BigEndian.Uint32(cmapTbl[rec+4 : rec+8])
		if int(subOff)+2 > len(cmapTbl) {
			continue
		}
		format := binary.BigEndian.Uint16(cmapTbl[subOff : subOff+2])
		isUnicode := (platID == 0) || (platID == 3 && (encID == 1 || encID == 10))
		if !isUnicode {
			continue
		}
		if format == 12 && (platID == 3 && encID == 10 || fmt12Off == 0) {
			fmt12Off = subOff
		} else if format == 4 && (platID == 3 && encID == 1 || fmt4Off == 0) {
			fmt4Off = subOff
		}
	}
	if fmt12Off > 0 {
		c12, err := parseCmapFormat12(cmapTbl[fmt12Off:])
		if err == nil {
			f.cmap12 = c12
		}
	}
	if fmt4Off > 0 {
		c4, err := parseCmapFormat4(cmapTbl[fmt4Off:])
		if err == nil {
			f.cmap4 = c4
		}
	}
	if f.cmap12 == nil && f.cmap4 == nil {
		return nil, errors.New("pdfreport: no supported Unicode cmap (format 4 or 12)")
	}

	// Pre-compress TTF once with FlateDecode (BestSpeed gives great ratio & fast startup).
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(data); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	f.compressed = buf.Bytes()
	return f, nil
}

func parseCmapFormat4(sub []byte) (*cmapFormat4, error) {
	if len(sub) < 16 {
		return nil, errors.New("pdfreport: cmap format 4 too short")
	}
	length := int(binary.BigEndian.Uint16(sub[2:4]))
	if length > len(sub) {
		length = len(sub)
	}
	sub = sub[:length]
	segCountX2 := int(binary.BigEndian.Uint16(sub[6:8]))
	segCount := segCountX2 / 2
	endBase := 14
	startBase := endBase + segCountX2 + 2
	deltaBase := startBase + segCountX2
	rangeBase := deltaBase + segCountX2
	if rangeBase+segCountX2 > len(sub) {
		return nil, errors.New("pdfreport: cmap format 4 truncated")
	}
	segs := make([]cmapFormat4Seg, segCount)
	for i := range segCount {
		segs[i] = cmapFormat4Seg{
			endCode:       binary.BigEndian.Uint16(sub[endBase+i*2 : endBase+i*2+2]),
			startCode:     binary.BigEndian.Uint16(sub[startBase+i*2 : startBase+i*2+2]),
			idDelta:       int16(binary.BigEndian.Uint16(sub[deltaBase+i*2 : deltaBase+i*2+2])),
			idRangeOffset: binary.BigEndian.Uint16(sub[rangeBase+i*2 : rangeBase+i*2+2]),
			tableOffset:   rangeBase + i*2,
		}
	}
	return &cmapFormat4{subtable: sub, segs: segs}, nil
}

func parseCmapFormat12(sub []byte) (*cmapFormat12, error) {
	if len(sub) < 16 {
		return nil, errors.New("pdfreport: cmap format 12 too short")
	}
	numGroups := int(binary.BigEndian.Uint32(sub[12:16]))
	if 16+numGroups*12 > len(sub) {
		return nil, errors.New("pdfreport: cmap format 12 truncated")
	}
	groups := make([]cmapFormat12Group, numGroups)
	for i := range numGroups {
		base := 16 + i*12
		groups[i] = cmapFormat12Group{
			startCharCode: binary.BigEndian.Uint32(sub[base : base+4]),
			endCharCode:   binary.BigEndian.Uint32(sub[base+4 : base+8]),
			startGlyphID:  binary.BigEndian.Uint32(sub[base+8 : base+12]),
		}
	}
	return &cmapFormat12{groups: groups}, nil
}

func sanitizePSName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (f *parsedFont) glyphID(r rune) uint16 {
	if f.cmap12 != nil {
		if gid := f.cmap12.lookup(r); gid != 0 {
			return gid
		}
	}
	if f.cmap4 != nil {
		return f.cmap4.lookup(r)
	}
	return 0
}

func (f *parsedFont) pdfUnit(v int) int {
	return int(math.Round(float64(v) * 1000.0 / float64(f.unitsPerEm)))
}

func (f *parsedFont) glyphWidthPDF(gid uint16) int {
	if int(gid) >= len(f.advWidths) {
		return 1000
	}
	return f.pdfUnit(int(f.advWidths[gid]))
}

// textWidthMM computes the rendered advance width of s at fontSizePt in millimetres.
func (f *parsedFont) textWidthMM(s string, fontSizePt float64) float64 {
	var totalUnits float64
	upm := float64(f.unitsPerEm)
	for _, r := range s {
		gid := f.glyphID(r)
		if int(gid) < len(f.advWidths) {
			totalUnits += float64(f.advWidths[gid])
		} else {
			totalUnits += upm
		}
	}
	widthPt := totalUnits / upm * fontSizePt
	return widthPt / mmToPt
}

// buildWidthsArray constructs a compact CIDFontType2 /W array covering only
// the used glyph IDs, grouped into contiguous runs.
func (f *parsedFont) buildWidthsArray(usedGIDs map[uint16]rune) string {
	if len(usedGIDs) == 0 {
		return "[]"
	}
	gids := make([]int, 0, len(usedGIDs))
	for gid := range usedGIDs {
		gids = append(gids, int(gid))
	}
	sort.Ints(gids)
	var b strings.Builder
	b.WriteByte('[')
	i := 0
	for i < len(gids) {
		start := gids[i]
		j := i + 1
		for j < len(gids) && gids[j] == gids[j-1]+1 {
			j++
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%d [", start)
		for k := i; k < j; k++ {
			if k > i {
				b.WriteByte(' ')
			}
			fmt.Fprintf(&b, "%d", f.glyphWidthPDF(uint16(gids[k])))
		}
		b.WriteByte(']')
		i = j
	}
	b.WriteByte(']')
	return b.String()
}

// buildToUnicodeCMap produces a valid PDF ToUnicode CMap mapping 2-byte big-endian
// glyph IDs back to UTF-16BE Unicode scalars (including surrogate pairs).
func buildToUnicodeCMap(usedGIDs map[uint16]rune) []byte {
	gids := make([]int, 0, len(usedGIDs))
	for gid := range usedGIDs {
		gids = append(gids, int(gid))
	}
	sort.Ints(gids)

	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n")
	b.WriteString("12 dict begin\n")
	b.WriteString("begincmap\n")
	b.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	b.WriteString("/CMapName /Adobe-Identity-UCS def\n")
	b.WriteString("/CMapType 2 def\n")
	b.WriteString("1 begincodespacerange\n")
	b.WriteString("<0000> <FFFF>\n")
	b.WriteString("endcodespacerange\n")

	// PDF spec caps each bfchar block at 100 entries.
	const chunk = 100
	for i := 0; i < len(gids); i += chunk {
		end := min(i+chunk, len(gids))
		fmt.Fprintf(&b, "%d beginbfchar\n", end-i)
		for _, gid := range gids[i:end] {
			r := usedGIDs[uint16(gid)]
			u16 := utf16.Encode([]rune{r})
			fmt.Fprintf(&b, "<%04X> <", uint16(gid))
			for _, unit := range u16 {
				fmt.Fprintf(&b, "%04X", unit)
			}
			b.WriteString(">\n")
		}
		b.WriteString("endbfchar\n")
	}

	b.WriteString("endcmap\n")
	b.WriteString("CMapName currentdict /CMap defineresource pop\n")
	b.WriteString("end\n")
	b.WriteString("end\n")
	return []byte(b.String())
}

// isCJKRune reports whether r is a CJK/fullwidth rune eligible for breaking
// between adjacent characters without requiring whitespace.
func isCJKRune(r rune) bool {
	switch {
	case r >= 0x2E80 && r <= 0x9FFF,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFFEF,
		r >= 0x20000 && r <= 0x2FFFF:
		return true
	}
	return false
}
