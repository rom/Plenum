package export

// Rich Text Format report from the flowing elements of docflow.go. RTF is
// plain 7-bit text: control characters ({ } \) are escaped, everything
// outside ASCII is written as \uN? (UTF-16 code units, signed), control
// characters are dropped, and pictures are hex encoded PNG (\pngblip). No
// fields, objects or links are written.

import (
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
)

// rtfText escapes text for RTF.
func rtfText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\' || r == '{' || r == '}':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			// dropped
		case r < 0x80:
			b.WriteRune(r)
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, "\\u%d?", int16(u))
			}
		}
	}
	return b.String()
}

// rtfColors is the colour table: 1 text, 2 muted, 3 primary, 4 border.
func rtfColors(rep *Report) (string, [4]string) {
	cols := [4]string{rep.Colors.Text, rep.Colors.Muted, rep.Colors.Primary, "#BFBFBF"}
	if luminance(rep.Colors.BG) < 0.4 {
		cols = [4]string{"#1F1F1F", "#555555", "#1F1F1F", "#BFBFBF"}
	}
	var b strings.Builder
	b.WriteString(`{\colortbl;`)
	for _, c := range cols {
		k := hexColor(c)
		fmt.Fprintf(&b, `\red%d\green%d\blue%d;`, k.R, k.G, k.B)
	}
	b.WriteString("}")
	return b.String(), cols
}

func rtfTable(b *strings.Builder, head []string, rows [][]string) {
	n := max(1, len(head))
	cw := docxTextTwips / n
	row := func(cells []string, bold, header bool) {
		b.WriteString(`\trowd\trgaph80\trleft0`)
		if header {
			b.WriteString(`\trhdr`)
		}
		for i := 1; i <= n; i++ {
			b.WriteString(`\clbrdrb\brdrs\brdrw10\brdrcf4`)
			if header {
				b.WriteString(`\clbrdrt\brdrs\brdrw10\brdrcf4`)
			}
			fmt.Fprintf(b, `\cellx%d`, cw*i)
		}
		b.WriteString("\n")
		for i := 0; i < n; i++ {
			v := ""
			if i < len(cells) {
				v = cells[i]
			}
			al := `\ql`
			if i > 0 {
				al = `\qr`
			}
			b.WriteString(`\pard\intbl` + al + `\cf1 `)
			if bold {
				b.WriteString(`\b `)
			}
			b.WriteString(rtfText(v))
			if bold {
				b.WriteString(`\b0`)
			}
			b.WriteString(`\cell` + "\n")
		}
		b.WriteString(`\row` + "\n")
	}
	row(head, true, true)
	for _, r := range rows {
		row(r, false, false)
	}
	b.WriteString(`\pard\sa120\par` + "\n")
}

// WriteRTF renders the report as a Rich Text Format document (A4
// portrait).
func WriteRTF(w io.Writer, rep *Report) error {
	flow, err := buildFlow(rep)
	if err != nil {
		return err
	}
	var b strings.Builder
	ctbl, _ := rtfColors(rep)
	b.WriteString(`{\rtf1\ansi\ansicpg1252\deff0\uc1{\fonttbl{\f0\fswiss\fcharset0 Arial;}}` + ctbl + "\n")
	fmt.Fprintf(&b, `{\info{\title %s}{\author Plenum}}`+"\n", rtfText(rep.Title+" – "+rep.subtitle()))
	b.WriteString(`\paperw11906\paperh16838\margl1134\margr1134\margt1134\margb1134\deflang1033` + "\n")
	if id, ok := rtfLangs[rep.Lang]; ok {
		fmt.Fprintf(&b, `\plain\lang%d`+"\n", id)
	}
	for i := range flow {
		e := &flow[i]
		switch e.kind {
		case flowHeading:
			size := []int{44, 32, 24}[min(e.level, 2)]
			cf := 3
			if e.level == 2 {
				cf = 1
			}
			fmt.Fprintf(&b, `\pard\keepn\sb%d\sa120\outlinelevel%d\cf%d\b\fs%d %s\b0\fs21\par`+"\n", []int{0, 360, 200}[min(e.level, 2)], min(e.level, 1), cf, size, rtfText(e.text))
		case flowPara:
			cf := 1
			if e.muted {
				cf = 2
			}
			fmt.Fprintf(&b, `\pard\sa120\cf%d\fs21 %s\par`+"\n", cf, rtfText(e.text))
		case flowList:
			for _, it := range e.items {
				fmt.Fprintf(&b, `\pard\fi-360\li360\sa60\cf1\fs21 \u8226?\tab %s\par`+"\n", rtfText(it))
			}
		case flowTable:
			rtfTable(&b, e.head, e.rows)
		case flowImage:
			fmt.Fprintf(&b, `\pard\sa120{\*\shppict{\pict\pngblip\picw%d\pich%d\picwgoal%d\pichgoal%d `+"\n",
				e.pxW, e.pxH, int(e.ptW*20), int(e.ptH*20))
			h := hex.EncodeToString(e.png)
			for len(h) > 128 {
				b.WriteString(h[:128] + "\n")
				h = h[128:]
			}
			b.WriteString(h + "}}\\par\n")
		}
	}
	b.WriteString("}\n")
	_, err = io.WriteString(w, b.String())
	return err
}

// rtfLangs maps report languages to Windows language ids.
var rtfLangs = map[string]int{"en": 2057, "sv": 1053, "nb": 1044, "da": 1030, "fi": 1035}
