// SPDX-License-Identifier: Apache-2.0
package library

import (
	"math"
	"testing"
)

func TestPortableRegions(t *testing.T) {
	const quote = "−1\nok"
	for name, mutate := range map[string]func(*Locator){
		"no region":          func(l *Locator) { l.Box = nil },
		"off page":           func(l *Locator) { l.Page = 201 },
		"empty":              func(l *Locator) { l.Bytes[1] = l.Bytes[0] },
		"wrong text length":  func(l *Locator) { l.Bytes[1]++ },
		"no paragraph":       func(l *Locator) { l.Paragraph = 0 },
		"reversed":           func(l *Locator) { l.Boxes[0][2] = .05 },
		"missing glyph":      func(l *Locator) { l.Glyphs[1]-- },
		"outside raster":     func(l *Locator) { l.Box[2] = 1.1 },
		"not finite":         func(l *Locator) { l.Boxes[0][2] = math.NaN() },
		"different envelope": func(l *Locator) { l.Boxes[1][3] -= .01 },
		"singleton":          func(l *Locator) { l.Boxes = l.Boxes[1:] },
		"many boxes":         func(l *Locator) { l.Boxes = make([][4]float64, 129) },
		"glyph offset":       func(l *Locator) { l.Glyphs = []int{249999, 250004} },
	} {
		t.Run(name, func(t *testing.T) {
			l := Locator{Page: 1, Paragraph: 1, Bytes: [2]int{3, 3 + len(quote)}, Glyphs: []int{0, 5}, Box: []float64{.1, .1, .6, .7},
				Boxes: [][4]float64{{.1, .1, .3, .2}, {.2, .6, .6, .7}}}
			if !coherentLocator(&l, quote) || !coherentLocator(&l, "") {
				t.Fatal("fixture")
			}
			mutate(&l)
			if coherentLocator(&l, quote) {
				t.Fatal("invalid portable region")
			}
		})
	}
}
