package pdfreport

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
)

const (
	mmToPt     = 72.0 / 25.4
	bezierK    = 0.5522847498
	pageWidth  = 297.0 // Landscape A4 width in mm
	pageHeight = 210.0 // Landscape A4 height in mm
)

type rgb [3]uint8

type textAlign int

const (
	alignLeft textAlign = iota
	alignCenter
	alignRight
)

type docInfo struct {
	title   string
	subject string
	author  string
	creator string
}

// pdfDoc is a minimal pure-Go PDF 1.7 document builder with a top-down mm
// coordinate system (matching jsPDF) and embedded NotoSansTC-Regular font.
type pdfDoc struct {
	font       *parsedFont
	widthMM    float64
	heightMM   float64
	pages      []*bytes.Buffer
	curPage    int // 0-indexed
	fontSizePt float64
	lineWidth  float64
	info       docInfo
	usedGIDs   map[uint16]rune
}

func newPDFDoc(widthMM, heightMM float64) (*pdfDoc, error) {
	f, err := loadDefaultFont()
	if err != nil {
		return nil, err
	}
	d := &pdfDoc{
		font:       f,
		widthMM:    widthMM,
		heightMM:   heightMM,
		fontSizePt: 10,
		lineWidth:  0.25,
		usedGIDs:   make(map[uint16]rune, 256),
	}
	d.addPage()
	return d, nil
}

func (d *pdfDoc) setProperties(info docInfo) {
	d.info = info
}

func (d *pdfDoc) addPage() {
	d.pages = append(d.pages, &bytes.Buffer{})
	d.curPage = len(d.pages) - 1
}

func (d *pdfDoc) pageCount() int {
	return len(d.pages)
}

func (d *pdfDoc) setPage(pageNum1Based int) {
	if pageNum1Based < 1 {
		pageNum1Based = 1
	}
	if pageNum1Based > len(d.pages) {
		pageNum1Based = len(d.pages)
	}
	d.curPage = pageNum1Based - 1
}

func (d *pdfDoc) buf() *bytes.Buffer {
	return d.pages[d.curPage]
}

func (d *pdfDoc) ptX(mm float64) float64 {
	return mm * mmToPt
}

func (d *pdfDoc) ptY(mm float64) float64 {
	return (d.heightMM - mm) * mmToPt
}

func (d *pdfDoc) setFillColor(c rgb) {
	fmt.Fprintf(d.buf(), "%.4f %.4f %.4f rg\n", float64(c[0])/255.0, float64(c[1])/255.0, float64(c[2])/255.0)
}

func (d *pdfDoc) setDrawColor(c rgb) {
	fmt.Fprintf(d.buf(), "%.4f %.4f %.4f RG\n", float64(c[0])/255.0, float64(c[1])/255.0, float64(c[2])/255.0)
}

func (d *pdfDoc) setTextColor(c rgb) {
	fmt.Fprintf(d.buf(), "%.4f %.4f %.4f rg\n", float64(c[0])/255.0, float64(c[1])/255.0, float64(c[2])/255.0)
}

func (d *pdfDoc) setLineWidth(mm float64) {
	d.lineWidth = mm
	fmt.Fprintf(d.buf(), "%.3f w\n", mm*mmToPt)
}

func (d *pdfDoc) setFontSize(pt float64) {
	d.fontSizePt = pt
}

func (d *pdfDoc) saveState() {
	d.buf().WriteString("q\n")
}

func (d *pdfDoc) restoreState() {
	d.buf().WriteString("Q\n")
}

func (d *pdfDoc) clipRect(x, y, w, h float64) {
	fmt.Fprintf(d.buf(), "%.3f %.3f %.3f %.3f re W n\n",
		d.ptX(x), d.ptY(y+h), w*mmToPt, h*mmToPt)
}

func (d *pdfDoc) rect(x, y, w, h float64, style string) {
	fmt.Fprintf(d.buf(), "%.3f %.3f %.3f %.3f re %s\n",
		d.ptX(x), d.ptY(y+h), w*mmToPt, h*mmToPt, pdfPathOp(style))
}

func (d *pdfDoc) roundedRect(x, y, w, h, rx, ry float64, style string) {
	if rx <= 0 || ry <= 0 {
		d.rect(x, y, w, h, style)
		return
	}
	if rx > w/2 {
		rx = w / 2
	}
	if ry > h/2 {
		ry = h / 2
	}
	px := d.ptX(x)
	py := d.ptY(y + h) // bottom-left in PDF points
	pw := w * mmToPt
	ph := h * mmToPt
	prx := rx * mmToPt
	pry := ry * mmToPt
	kx := prx * bezierK
	ky := pry * bezierK

	b := d.buf()
	// Start bottom-left after corner arc, trace counter-clockwise in PDF coords.
	fmt.Fprintf(b, "%.3f %.3f m\n", px+prx, py)
	fmt.Fprintf(b, "%.3f %.3f l\n", px+pw-prx, py)
	fmt.Fprintf(b, "%.3f %.3f %.3f %.3f %.3f %.3f c\n", px+pw-prx+kx, py, px+pw, py+pry-ky, px+pw, py+pry)
	fmt.Fprintf(b, "%.3f %.3f l\n", px+pw, py+ph-pry)
	fmt.Fprintf(b, "%.3f %.3f %.3f %.3f %.3f %.3f c\n", px+pw, py+ph-pry+ky, px+pw-prx+kx, py+ph, px+pw-prx, py+ph)
	fmt.Fprintf(b, "%.3f %.3f l\n", px+prx, py+ph)
	fmt.Fprintf(b, "%.3f %.3f %.3f %.3f %.3f %.3f c\n", px+prx-kx, py+ph, px, py+ph-pry+ky, px, py+ph-pry)
	fmt.Fprintf(b, "%.3f %.3f l\n", px, py+pry)
	fmt.Fprintf(b, "%.3f %.3f %.3f %.3f %.3f %.3f c\n", px, py+pry-ky, px+prx-kx, py, px+prx, py)
	fmt.Fprintf(b, "h %s\n", pdfPathOp(style))
}

func (d *pdfDoc) line(x1, y1, x2, y2 float64) {
	fmt.Fprintf(d.buf(), "%.3f %.3f m %.3f %.3f l S\n",
		d.ptX(x1), d.ptY(y1), d.ptX(x2), d.ptY(y2))
}

func pdfPathOp(style string) string {
	switch style {
	case "F":
		return "f"
	case "FD", "DF":
		return "B"
	default:
		return "S"
	}
}

func (d *pdfDoc) textWidth(s string) float64 {
	return d.font.textWidthMM(s, d.fontSizePt)
}

func (d *pdfDoc) fitText(value string, maxWidthMM float64) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return "-"
	}
	if d.textWidth(text) <= maxWidthMM {
		return text
	}
	runes := []rune(text)
	for len(runes) > 1 && d.textWidth(string(runes)+"…") > maxWidthMM {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

// wrapText splits mixed CJK/Latin text into lines fitting within maxWidthMM.
func (d *pdfDoc) wrapText(value string, maxWidthMM float64) []string {
	text := strings.TrimSpace(value)
	if text == "" {
		return nil
	}
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		if para == "" {
			lines = append(lines, "")
			continue
		}
		if d.textWidth(para) <= maxWidthMM {
			lines = append(lines, para)
			continue
		}
		runes := []rune(para)
		start := 0
		for start < len(runes) {
			end := start
			lastBreak := -1
			for end < len(runes) {
				candidate := string(runes[start : end+1])
				if d.textWidth(candidate) > maxWidthMM && end > start {
					break
				}
				r := runes[end]
				if r == ' ' || r == '\t' || r == '-' || r == '/' || isCJKRune(r) {
					lastBreak = end + 1
				}
				end++
			}
			if end < len(runes) && lastBreak > start {
				end = lastBreak
			}
			lines = append(lines, strings.TrimSpace(string(runes[start:end])))
			start = end
			for start < len(runes) && runes[start] == ' ' {
				start++
			}
		}
	}
	return lines
}

func (d *pdfDoc) text(s string, xMM, yMM float64, align textAlign) {
	if s == "" {
		return
	}
	tx := xMM
	if align == alignRight {
		tx -= d.textWidth(s)
	} else if align == alignCenter {
		tx -= d.textWidth(s) / 2
	}
	var hex strings.Builder
	hex.WriteByte('<')
	for _, r := range s {
		gid := d.font.glyphID(r)
		if gid != 0 {
			if _, ok := d.usedGIDs[gid]; !ok {
				d.usedGIDs[gid] = r
			}
		}
		fmt.Fprintf(&hex, "%04X", gid)
	}
	hex.WriteByte('>')
	fmt.Fprintf(d.buf(), "BT /F1 %.2f Tf 1 0 0 1 %.3f %.3f Tm %s Tj ET\n",
		d.fontSizePt, d.ptX(tx), d.ptY(yMM), hex.String())
}

func deflateBytes(src []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(src); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pdfUTF16Hex encodes a string as a UTF-16BE BOM PDF hex string for Info dict fields.
func pdfUTF16Hex(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, r := range s {
		if r <= 0xFFFF {
			fmt.Fprintf(&b, "%04X", uint16(r))
		} else {
			r -= 0x10000
			hi := uint16(0xD800 + (r >> 10))
			lo := uint16(0xDC00 + (r & 0x3FF))
			fmt.Fprintf(&b, "%04X%04X", hi, lo)
		}
	}
	b.WriteByte('>')
	return b.String()
}

// build serializes the complete PDF 1.7 document bytes deterministically.
func (d *pdfDoc) build() ([]byte, error) {
	f := d.font
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")

	offsets := make([]int, 1) // index 0 is unused (free object 0)
	addObj := func(write func(b *bytes.Buffer)) int {
		id := len(offsets)
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n", id)
		write(&out)
		out.WriteString("\nendobj\n")
		return id
	}

	// Reserve object IDs in clean predictable order:
	// 1: Catalog, 2: Pages, 3: Type0 Font, 4: CIDFontType2, 5: FontDescriptor,
	// 6: FontFile2, 7: ToUnicode CMap, 8: Info, 9..: Page + Content pairs.
	const (
		catalogID = 1
		pagesID   = 2
		fontID    = 3
		cidFontID = 4
		descID    = 5
		file2ID   = 6
		toUniID   = 7
		infoID    = 8
	)

	pageIDs := make([]int, len(d.pages))
	for i := range d.pages {
		pageIDs[i] = 9 + i*2
	}

	// 1. Catalog
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Type /Catalog /Pages %d 0 R >>", pagesID)
	})

	// 2. Pages
	addObj(func(b *bytes.Buffer) {
		b.WriteString("<< /Type /Pages /Kids [")
		for i, pid := range pageIDs {
			if i > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(b, "%d 0 R", pid)
		}
		fmt.Fprintf(b, "] /Count %d >>", len(pageIDs))
	})

	// 3. Type0 Font
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>",
			f.psName, cidFontID, toUniID)
	})

	// 4. CIDFontType2
	widths := f.buildWidthsArray(d.usedGIDs)
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /DW 1000 /W %s /CIDToGIDMap /Identity >>",
			f.psName, descID, widths)
	})

	// 5. FontDescriptor
	bbox := fmt.Sprintf("[%d %d %d %d]",
		f.pdfUnit(int(f.xMin)), f.pdfUnit(int(f.yMin)),
		f.pdfUnit(int(f.xMax)), f.pdfUnit(int(f.yMax)))
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Type /FontDescriptor /FontName /%s /Flags %d /FontBBox %s /ItalicAngle %.1f /Ascent %d /Descent %d /CapHeight %d /StemV %d /FontFile2 %d 0 R >>",
			f.psName, f.flags, bbox, f.italicAngle,
			f.pdfUnit(int(f.ascent)), f.pdfUnit(int(f.descent)),
			f.pdfUnit(int(f.capHeight)), f.stemV, file2ID)
	})

	// 6. FontFile2 (pre-compressed embedded NotoSansTC-Regular.ttf)
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Length %d /Length1 %d /Filter /FlateDecode >>\nstream\n",
			len(f.compressed), len(f.raw))
		b.Write(f.compressed)
		b.WriteString("\nendstream")
	})

	// 7. ToUnicode CMap
	toUniRaw := buildToUnicodeCMap(d.usedGIDs)
	toUniZip, err := deflateBytes(toUniRaw)
	if err != nil {
		return nil, err
	}
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Length %d /Filter /FlateDecode >>\nstream\n", len(toUniZip))
		b.Write(toUniZip)
		b.WriteString("\nendstream")
	})

	// 8. Info dictionary (no timestamps so output is deterministic)
	addObj(func(b *bytes.Buffer) {
		fmt.Fprintf(b, "<< /Title %s /Subject %s /Author %s /Creator %s /Producer %s >>",
			pdfUTF16Hex(d.info.title),
			pdfUTF16Hex(d.info.subject),
			pdfUTF16Hex(d.info.author),
			pdfUTF16Hex(d.info.creator),
			pdfUTF16Hex("rta-sales-client-go/pdfreport"))
	})

	// 9.. Page & content stream pairs
	wPt := d.widthMM * mmToPt
	hPt := d.heightMM * mmToPt
	for i, pageBuf := range d.pages {
		contentID := 10 + i*2
		addObj(func(b *bytes.Buffer) {
			fmt.Fprintf(b, "<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
				pagesID, wPt, hPt, fontID, contentID)
		})
		compressed, err := deflateBytes(pageBuf.Bytes())
		if err != nil {
			return nil, err
		}
		addObj(func(b *bytes.Buffer) {
			fmt.Fprintf(b, "<< /Length %d /Filter /FlateDecode >>\nstream\n", len(compressed))
			b.Write(compressed)
			b.WriteString("\nendstream")
		})
	}

	// Cross-reference table
	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets))
	out.WriteString("0000000000 65535 f \n")
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(offsets), catalogID, infoID, xrefOffset)
	return out.Bytes(), nil
}
