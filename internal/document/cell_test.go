// SPDX-License-Identifier: Apache-2.0
package document

import "testing"

func TestPartialNumber(t *testing.T) {
	for _, v := range []struct {
		left, value, right string
		clipped            bool
	}{
		{"Cool by ", "2", " C.", false}, {"Plot A ", "−2", "", false},
		{"∆ ", "−2,34", "\n", false}, {"rate ", "4", ". End.", false},
		{"Plot B − ", "2", " C", true}, {"Plot B +", "2", " C", true},
		{"1", "22", " C", true}, {"1,", "2", " C", true}, {"value 1", ".2", " C", true},
		{"[", "2", "8.5]", true}, {"x ", "2", ".5", true}, {"x ", "2", ",5", true},
		{"x ", "2", "−", true}, {"x ", "2", " +", true}, {"x ４", "４", " °C", true},
	} {
		if PartialNumber(v.left, v.value, v.right) != v.clipped {
			t.Errorf("number boundary %+v", v)
		}
	}
}

func TestUnitBoundary(t *testing.T) {
	for _, v := range []struct {
		header, unit string
		ok           bool
	}{
		{"Sıcaklık (°C)", "°C", true}, {"Yıllık artış [mm]", "mm", true},
		{"Change (C)", "C", true}, {"Change (K)", "C", false},
		{"Length (mm)", "m", false}, {"Area (cm²)", "cm", false},
		{"Rate (m s⁻¹)", "m s⁻¹", true}, {"Foot (ft)", "", false},
		{"Mass (kg)", "g", false}, {"Label", "Label", false},
	} {
		if unitIn(v.header, v.unit) != v.ok {
			t.Errorf("unit boundary %+v", v)
		}
	}
}
