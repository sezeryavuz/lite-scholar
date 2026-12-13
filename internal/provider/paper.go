// SPDX-License-Identifier: CC0-1.0
// Original synthetic PDF for a separately confirmed, offline Cloud example.
package provider

import (
	"bytes"
	"fmt"
)

func examplePDF(changed bool) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /PageLabels << /Nums [0 << /P (Cover) >> 1 << /S /D /St 1 >>] >> >>",
		"<< /Type /Pages /Count 4 /Kids [5 0 R 7 0 R 9 0 R 11 0 R] >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Symbol >>",
	}
	for page := 1; page <= 4; page++ {
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /Font << /F 3 0 R /S 4 0 R >> >> >>", (page-1)*2+6))
		var c bytes.Buffer
		show := func(x, y, size int, font, txt string) {
			fmt.Fprintf(&c, "BT /%s %d Tf %d %d Td (%s) Tj ET\n", font, size, x, y, txt)
		}
		show(52, 740, 12, "F", "OUTDOOR PLOTS     /     SYNTHETIC     /     EDITION 2")
		if page == 4 {
			show(52, 670, 30, "F", "Results")
			show(52, 620, 16, "F", "Shade reduced noon canopy temperature by 2 C in plot A.")
			show(52, 548, 16, "F", "Table 1. Noon measurements, shade minus control")
			c.WriteString("52 518 m 555 518 l S 52 474 m 555 474 l S 52 416 m 555 416 l S\n")
			show(64, 490, 14, "F", "Site")
			show(313, 490, 14, "F", "Noon difference (C)")
			show(64, 438, 18, "F", "Plot A")
			if !changed {
				show(350, 438, 20, "S", "-")
			}
			show(361, 438, 20, "F", "2")
			show(52, 376, 13, "F", "Negative values indicate cooling. No yield measurements were taken.")
		} else {
			show(52, 650, 18, "F", "Shade and canopy temperature in plot A")
		}
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", c.Len(), c.String()))
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, pos := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", pos)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return out.Bytes()
}
