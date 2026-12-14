// SPDX-License-Identifier: Apache-2.0
package validation

import (
	"slices"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// This authored diagnostic is separate from the frozen ranking judgments.
// Two field reports disagree. Classroom and tunnel measurements are out
// of scope. No label below is an independent relevance assessment.
func TestFieldVocabulary(t *testing.T) {
	for _, tc := range []struct {
		lang, question string
		concepts       [][]string
		reports        []string
	}{
		{"en", "Do acoustic barriers reduce noise beside urban commuter lines?", [][]string{{"railway", "suburban train"}, {"barrier", "screen"}, {"noise", "sound level"}}, []string{
			"Railway noise and barrier height. Matched outdoor sites showed a 3 dB decrease at street level.",
			"Suburban train pass-bys. A transparent screen left the median sound level unchanged on upper floors.",
			"Noise in a railway tunnel. Wheel maintenance reduced vibration without a change to the track.",
			"A portable barrier in the classroom. The sound level fell only at the nearest desk."}},
		{"tr", "Kent içindeki banliyö hatlarında gürültü engelleri işe yarıyor mu?", [][]string{{"demiryolu", "banliyö treni"}, {"bariyer", "perde"}, {"gürültü", "ses düzeyi"}}, []string{
			"DEMİRYOLU çevresinde gürültü ve bariyer yüksekliği. Eşleştirilen açık alanlarda sokak düzeyinde 3 dB azalma gözlendi.",
			"Banliyö treni geçişlerinde saydam perde kullanımı. Üst katlarda ortanca ses düzeyi değişmedi.",
			"Demiryolu tünelinde gürültü ölçümü. Tekerlek bakımı sonrasında titreşim azaldı.",
			"Sınıfta taşınabilir bariyer deneyi. Ses düzeyi yalnızca en yakın sırada azaldı."}},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			st := db(t)
			var inputs []library.Input
			for i, title := range tc.reports {
				id := []string{"street", "floor", "tunnel", "school"}[i]
				inputs = append(inputs, library.Input{Meta: library.Edition{ID: id, Native: id, Work: id, Source: "fixture", Kind: "article", Version: "1", Language: tc.lang, Title: title, Rights: library.ExampleRights()}})
			}
			if _, err := st.Import(inputs); err != nil {
				t.Fatal(err)
			}
			q := library.Question{Original: tc.question, Language: tc.lang, Mode: "ranked", Variants: []library.Variant{{Language: tc.lang, Concepts: tc.concepts}}}
			hits, err := st.Search(q, 10)
			if err != nil || len(hits) != 2 {
				t.Fatal(err, len(hits))
			}
			got := []string{hits[0].Native, hits[1].Native}
			slices.Sort(got)
			if !slices.Equal(got, []string{"floor", "street"}) {
				t.Fatal(got)
			}
		})
	}
}
