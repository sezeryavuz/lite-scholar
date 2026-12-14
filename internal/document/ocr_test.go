package document

import (
	"context"
	"testing"
)

func TestScanBounds(t *testing.T) {
	for _, tc := range []struct {
		lang       string
		page, w, h int
	}{
		{"eng", 0, 1, 1}, {"eng", 201, 1, 1}, {"eng", 1, -1, 1}, {"tur", 1, 4097, 1},
		{"tur", 1, 1, 0}, {"eng", 1, 2, 2}, {"../eng", 1, 1, 1}, {"eng+tur", 1, 1, 1},
	} {
		if _, e := OCR(context.Background(), tc.lang, tc.page, tc.w, tc.h, []byte{255}); e == nil {
			t.Fatal(tc)
		}
	}
}
