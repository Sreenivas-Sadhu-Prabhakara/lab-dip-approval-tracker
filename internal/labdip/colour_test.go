package labdip

import (
	"math"
	"reflect"
	"testing"
)

// Test pairs from Sharma, Wu and Dalal, "The CIEDE2000 color-difference
// formula: implementation notes, supplementary test data, and mathematical
// observations" (Color Research & Application, 2005), table 1.
func TestDeltaE2000SharmaPairs(t *testing.T) {
	cases := []struct {
		a, b Lab
		want float64
	}{
		{Lab{50, 2.6772, -79.7751}, Lab{50, 0, -82.7485}, 2.0425},
		{Lab{50, 3.1571, -77.2803}, Lab{50, 0, -82.7485}, 2.8615},
		{Lab{50, 2.8361, -74.0200}, Lab{50, 0, -82.7485}, 3.4412},
		{Lab{50, -1.3802, -84.2814}, Lab{50, 0, -82.7485}, 1.0000},
		{Lab{50, -1.1848, -84.8006}, Lab{50, 0, -82.7485}, 1.0000},
		{Lab{50, -0.9009, -85.5211}, Lab{50, 0, -82.7485}, 1.0000},
		{Lab{50, 0, 0}, Lab{50, -1, 2}, 2.3669},
		{Lab{50, -1, 2}, Lab{50, 0, 0}, 2.3669},
		{Lab{50, 2.49, -0.001}, Lab{50, -2.49, 0.0009}, 7.1792},
		{Lab{50, 2.49, -0.001}, Lab{50, -2.49, 0.0010}, 7.1792},
		{Lab{50, 2.49, -0.001}, Lab{50, -2.49, 0.0011}, 7.2195},
		{Lab{50, 2.49, -0.001}, Lab{50, -2.49, 0.0012}, 7.2195},
		{Lab{50, 2.5, 0}, Lab{73, 25, -18}, 27.1492},
		{Lab{50, 2.5, 0}, Lab{61, -5, 29}, 22.8977},
		{Lab{50, 2.5, 0}, Lab{56, -27, -3}, 31.9030},
		{Lab{50, 2.5, 0}, Lab{58, 24, 15}, 19.4535},
		{Lab{50, 2.5, 0}, Lab{50, 3.1736, 0.5854}, 1.0000},
		{Lab{50, 2.5, 0}, Lab{50, 3.2972, 0}, 1.0000},
		{Lab{50, 2.5, 0}, Lab{50, 1.8634, 0.5757}, 1.0000},
		{Lab{50, 2.5, 0}, Lab{50, 3.2592, 0.3350}, 1.0000},
		{Lab{60.2574, -34.0099, 36.2677}, Lab{60.4626, -34.1751, 39.4387}, 1.2644},
		{Lab{63.0109, -31.0961, -5.8663}, Lab{62.8187, -29.7946, -4.0864}, 1.2630},
		{Lab{61.2901, 3.7196, -5.3901}, Lab{61.4292, 2.2480, -4.9620}, 1.8731},
		{Lab{35.0831, -44.1164, 3.7933}, Lab{35.0232, -40.0716, 1.5901}, 1.8645},
		{Lab{22.7233, 20.0904, -46.6940}, Lab{23.0331, 14.9730, -42.5619}, 2.0373},
		{Lab{36.4612, 47.8580, 18.3852}, Lab{36.2715, 50.5065, 21.2231}, 1.4146},
	}
	for i, tc := range cases {
		got := DeltaE2000(tc.a, tc.b)
		if math.Abs(got-tc.want) > 0.0001 {
			t.Errorf("pair %d: ΔE00 = %.4f, want %.4f", i+1, got, tc.want)
		}
		if back := DeltaE2000(tc.b, tc.a); math.Abs(back-got) > 1e-9 {
			t.Errorf("pair %d: ΔE00 not symmetric: %.6f vs %.6f", i+1, got, back)
		}
	}
}

func TestDeltaE76(t *testing.T) {
	if got := DeltaE76(Lab{50, 0, 0}, Lab{53, 4, 0}); got != 5 {
		t.Fatalf("ΔE76 = %v, want 5", got)
	}
	if got := DeltaE76(Lab{40, 10, -10}, Lab{40, 10, -10}); got != 0 {
		t.Fatalf("identical colours ΔE76 = %v", got)
	}
}

func TestDeltaECMCLightnessOnly(t *testing.T) {
	// With chroma and hue unchanged only the lightness term remains, so the
	// answer is ΔL / (l·SL) with SL = 0.040975·L / (1 + 0.01765·L).
	std := Lab{50, 20, 10}
	sample := Lab{51, 20, 10}
	sl := 0.040975 * 50 / (1 + 0.01765*50)
	if got, want := DeltaECMC(std, sample, 2, 1), 1/(2*sl); math.Abs(got-want) > 1e-9 {
		t.Fatalf("CMC(2:1) = %.6f, want %.6f", got, want)
	}
	if got, want := DeltaECMC(std, sample, 1, 1), 1/sl; math.Abs(got-want) > 1e-9 {
		t.Fatalf("CMC(1:1) = %.6f, want %.6f", got, want)
	}
}

func TestDeltaECMCDarkStandardUsesFixedSL(t *testing.T) {
	// Below L* 16 the formula fixes SL at 0.511.
	got := DeltaECMC(Lab{10, 0, 0}, Lab{11, 0, 0}, 1, 1)
	if want := 1 / 0.511; math.Abs(got-want) > 1e-9 {
		t.Fatalf("dark standard CMC = %.6f, want %.6f", got, want)
	}
}

func TestDeltaECMCChromaOnly(t *testing.T) {
	// A pure chroma shift along +a* (hue 0) leaves ΔH = 0, so the answer is
	// ΔC / (c·SC).
	std := Lab{50, 30, 0}
	sample := Lab{50, 32, 0}
	sc := 0.0638*30/(1+0.0131*30) + 0.638
	if got, want := DeltaECMC(std, sample, 2, 1), 2/sc; math.Abs(got-want) > 1e-9 {
		t.Fatalf("CMC chroma-only = %.6f, want %.6f", got, want)
	}
}

func TestDeltaECMCIsNotSymmetric(t *testing.T) {
	a := Lab{50, 30, 0}
	b := Lab{50, 10, 0}
	if DeltaECMC(a, b, 2, 1) == DeltaECMC(b, a, 2, 1) {
		t.Fatal("CMC should depend on which colour is the standard")
	}
}

func TestFormulaDispatchAndParse(t *testing.T) {
	std, sample := Lab{50, 2.5, 0}, Lab{58, 24, 15}
	if got := DE2000.Difference(std, sample); math.Abs(got-19.4535) > 1e-4 {
		t.Fatalf("de2000 dispatch = %v", got)
	}
	if DE76.Difference(std, sample) != DeltaE76(std, sample) {
		t.Fatal("de76 dispatch")
	}
	if CMC21.Difference(std, sample) != DeltaECMC(std, sample, 2, 1) {
		t.Fatal("cmc21 dispatch")
	}
	if CMC11.Difference(std, sample) != DeltaECMC(std, sample, 1, 1) {
		t.Fatal("cmc11 dispatch")
	}
	if f, err := ParseFormula(" CMC21 "); err != nil || f != CMC21 {
		t.Fatalf("ParseFormula = %v, %v", f, err)
	}
	if _, err := ParseFormula("cmc"); err == nil {
		t.Fatal("unknown formula accepted")
	}
}

func TestDecomposeAndDescribe(t *testing.T) {
	std := Lab{40, 20, 10}
	sample := Lab{38.5, 22, 9.95}
	c := Decompose(std, sample)
	if math.Abs(c.DL+1.5) > 1e-9 || math.Abs(c.DA-2) > 1e-9 {
		t.Fatalf("components = %+v", c)
	}
	if c.DC <= 0 {
		t.Fatalf("sample is more saturated, ΔC = %v", c.DC)
	}
	// ΔE76² = ΔL² + ΔC² + ΔH²
	sum := c.DL*c.DL + c.DC*c.DC + c.DH*c.DH
	if de := DeltaE76(std, sample); math.Abs(sum-de*de) > 1e-9 {
		t.Fatalf("components do not add up: %v vs %v", sum, de*de)
	}
	got := c.Describe()
	want := []string{"redder", "brighter", "darker"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Describe = %v, want %v", got, want)
	}
	if words := Decompose(std, std).Describe(); len(words) != 0 {
		t.Fatalf("an exact match should need no words: %v", words)
	}
}

func TestDecomposeHueSign(t *testing.T) {
	// Rotating anticlockwise from +a* towards +b* is a positive hue change.
	if c := Decompose(Lab{50, 20, 0}, Lab{50, 20, 2}); c.DH <= 0 {
		t.Fatalf("anticlockwise ΔH = %v, want > 0", c.DH)
	}
	if c := Decompose(Lab{50, 20, 0}, Lab{50, 20, -2}); c.DH >= 0 {
		t.Fatalf("clockwise ΔH = %v, want < 0", c.DH)
	}
}

func TestLabValidation(t *testing.T) {
	if err := (Lab{101, 0, 0}).Validate(); err == nil {
		t.Fatal("L* above 100 accepted")
	}
	if err := (Lab{50, math.NaN(), 0}).Validate(); err == nil {
		t.Fatal("NaN accepted")
	}
	if err := (Lab{50, 0, 250}).Validate(); err == nil {
		t.Fatal("b* 250 accepted")
	}
	if err := (Lab{50, -80, 80}).Validate(); err != nil {
		t.Fatalf("a plausible colour refused: %v", err)
	}
}
