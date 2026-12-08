// Package labdip holds the rules of the lab-dip approval cycle: the buyer's
// colour standards, the trial dye recipes made against them, the lab dips sent
// to the buyer, and the instrumental colour difference that tells a dye house
// how far a dip is from the standard before the buyer says so.
//
// Everything here is pure: no files, no clock, no network. The caller passes
// the date it wants answers for.
package labdip

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Lab is a CIELAB colour, L* a* b*, as a spectrophotometer reports it for one
// illuminant and observer (ISO/CIE 11664-4).
type Lab struct {
	L float64 `json:"l"`
	A float64 `json:"a"`
	B float64 `json:"b"`
}

// Chroma is C*ab, the distance from the neutral axis.
func (c Lab) Chroma() float64 { return math.Hypot(c.A, c.B) }

// Hue is h_ab in degrees, 0 to 360. A neutral colour has hue 0.
func (c Lab) Hue() float64 { return hueDegrees(c.A, c.B) }

func (c Lab) Validate() error {
	if math.IsNaN(c.L) || math.IsNaN(c.A) || math.IsNaN(c.B) ||
		math.IsInf(c.L, 0) || math.IsInf(c.A, 0) || math.IsInf(c.B, 0) {
		return fmt.Errorf("L*a*b* values must be numbers")
	}
	if c.L < 0 || c.L > 100 {
		return fmt.Errorf("L* %.2f is outside 0 to 100", c.L)
	}
	if math.Abs(c.A) > 200 || math.Abs(c.B) > 200 {
		return fmt.Errorf("a* %.2f, b* %.2f is outside ±200 — check the reading", c.A, c.B)
	}
	return nil
}

// Formula names a colour-difference formula.
type Formula string

const (
	CMC21  Formula = "cmc21"  // CMC(2:1), the textile acceptability setting
	CMC11  Formula = "cmc11"  // CMC(1:1), perceptibility
	DE2000 Formula = "de2000" // CIEDE2000, kL=kC=kH=1
	DE76   Formula = "de76"   // CIE 1976 ΔE*ab, plain Euclidean distance
)

// Formulas lists the formulas the tool offers, most used in textiles first.
func Formulas() []Formula { return []Formula{CMC21, CMC11, DE2000, DE76} }

// Label is how the formula is written on a report.
func (f Formula) Label() string {
	switch f {
	case CMC21:
		return "ΔE CMC(2:1)"
	case CMC11:
		return "ΔE CMC(1:1)"
	case DE2000:
		return "ΔE00 (CIEDE2000)"
	case DE76:
		return "ΔE*ab (CIE76)"
	}
	return string(f)
}

// ParseFormula accepts the formula codes, case-insensitively.
func ParseFormula(raw string) (Formula, error) {
	f := Formula(strings.ToLower(strings.TrimSpace(raw)))
	for _, known := range Formulas() {
		if f == known {
			return f, nil
		}
	}
	return "", fmt.Errorf("%q is not a colour-difference formula: use cmc21, cmc11, de2000 or de76", raw)
}

// Difference is the colour difference of a sample from a standard.
func (f Formula) Difference(standard, sample Lab) float64 {
	switch f {
	case CMC21:
		return DeltaECMC(standard, sample, 2, 1)
	case CMC11:
		return DeltaECMC(standard, sample, 1, 1)
	case DE2000:
		return DeltaE2000(standard, sample)
	default:
		return DeltaE76(standard, sample)
	}
}

// DeltaE76 is the CIE 1976 colour difference: straight-line distance in
// CIELAB.
func DeltaE76(standard, sample Lab) float64 {
	return math.Sqrt(sq(sample.L-standard.L) + sq(sample.A-standard.A) + sq(sample.B-standard.B))
}

// DeltaECMC is the CMC(l:c) colour difference as standardised for textiles in
// ISO 105-J03. It is not symmetric: the standard sets the shape of the
// tolerance ellipsoid, so the buyer's reference must be passed first.
func DeltaECMC(standard, sample Lab, l, c float64) float64 {
	c1 := standard.Chroma()
	c2 := sample.Chroma()
	h1 := standard.Hue()

	sl := 0.511
	if standard.L >= 16 {
		sl = 0.040975 * standard.L / (1 + 0.01765*standard.L)
	}
	sc := 0.0638*c1/(1+0.0131*c1) + 0.638
	f := math.Sqrt(math.Pow(c1, 4) / (math.Pow(c1, 4) + 1900))
	var t float64
	if h1 >= 164 && h1 <= 345 {
		t = 0.56 + math.Abs(0.2*cosDeg(h1+168))
	} else {
		t = 0.36 + math.Abs(0.4*cosDeg(h1+35))
	}
	sh := sc * (f*t + 1 - f)

	dL := sample.L - standard.L
	dC := c2 - c1
	dH2 := sq(sample.A-standard.A) + sq(sample.B-standard.B) - sq(dC)
	if dH2 < 0 { // rounding can push a pure chroma shift a hair below zero
		dH2 = 0
	}
	return math.Sqrt(sq(dL/(l*sl)) + sq(dC/(c*sc)) + dH2/sq(sh))
}

// DeltaE2000 is the CIEDE2000 colour difference (ISO/CIE 11664-6) with the
// parametric factors kL, kC and kH all 1. The implementation follows Sharma,
// Wu and Dalal (2005), whose published test pairs the tests check.
func DeltaE2000(standard, sample Lab) float64 {
	const pow25to7 = 6103515625.0 // 25^7

	cBar := (standard.Chroma() + sample.Chroma()) / 2
	cBar7 := math.Pow(cBar, 7)
	g := 0.5 * (1 - math.Sqrt(cBar7/(cBar7+pow25to7)))

	a1 := (1 + g) * standard.A
	a2 := (1 + g) * sample.A
	c1 := math.Hypot(a1, standard.B)
	c2 := math.Hypot(a2, sample.B)
	h1 := hueDegrees(a1, standard.B)
	h2 := hueDegrees(a2, sample.B)

	dL := sample.L - standard.L
	dC := c2 - c1
	var dh float64
	if c1*c2 != 0 {
		dh = h2 - h1
		switch {
		case dh > 180:
			dh -= 360
		case dh < -180:
			dh += 360
		}
	}
	dH := 2 * math.Sqrt(c1*c2) * sinDeg(dh/2)

	lBar := (standard.L + sample.L) / 2
	cBarP := (c1 + c2) / 2
	var hBar float64
	switch {
	case c1*c2 == 0:
		hBar = h1 + h2
	case math.Abs(h1-h2) <= 180:
		hBar = (h1 + h2) / 2
	case h1+h2 < 360:
		hBar = (h1 + h2 + 360) / 2
	default:
		hBar = (h1 + h2 - 360) / 2
	}

	t := 1 - 0.17*cosDeg(hBar-30) + 0.24*cosDeg(2*hBar) + 0.32*cosDeg(3*hBar+6) - 0.20*cosDeg(4*hBar-63)
	dTheta := 30 * math.Exp(-sq((hBar-275)/25))
	cBarP7 := math.Pow(cBarP, 7)
	rc := 2 * math.Sqrt(cBarP7/(cBarP7+pow25to7))
	sl := 1 + 0.015*sq(lBar-50)/math.Sqrt(20+sq(lBar-50))
	sc := 1 + 0.045*cBarP
	sh := 1 + 0.015*cBarP*t
	rt := -sinDeg(2*dTheta) * rc

	return math.Sqrt(sq(dL/sl) + sq(dC/sc) + sq(dH/sh) + rt*(dC/sc)*(dH/sh))
}

// Components breaks a sample's difference from the standard into the parts a
// colourist corrects against: lightness, the two opponent axes, chroma and
// hue, all in CIELAB units (sample minus standard).
type Components struct {
	DL float64 `json:"dL"`
	DA float64 `json:"da"`
	DB float64 `json:"db"`
	DC float64 `json:"dC"`
	DH float64 `json:"dH"`
}

// Decompose returns ΔL*, Δa*, Δb*, ΔC*ab and ΔH*ab. ΔH*ab carries the sign of
// the hue-angle change: positive when the sample sits anticlockwise of the
// standard.
func Decompose(standard, sample Lab) Components {
	out := Components{
		DL: sample.L - standard.L,
		DA: sample.A - standard.A,
		DB: sample.B - standard.B,
		DC: sample.Chroma() - standard.Chroma(),
	}
	dh2 := sq(out.DA) + sq(out.DB) - sq(out.DC)
	if dh2 < 0 {
		dh2 = 0
	}
	out.DH = math.Sqrt(dh2)
	if standard.A*sample.B-sample.A*standard.B < 0 {
		out.DH = -out.DH
	}
	return out
}

// describeFloor is the smallest component worth putting into words. Below it
// a reading is inside the repeatability of most bench instruments.
const describeFloor = 0.1

// Describe puts the components into the words a colourist uses — "darker,
// redder, duller" — largest first. Parts smaller than 0.1 CIELAB units are
// left out; an empty answer means the sample is on shade in every direction.
func (c Components) Describe() []string {
	type part struct {
		size float64
		word string
	}
	var parts []part
	add := func(v float64, plus, minus string) {
		if math.Abs(v) < describeFloor {
			return
		}
		word := plus
		if v < 0 {
			word = minus
		}
		parts = append(parts, part{math.Abs(v), word})
	}
	add(c.DL, "lighter", "darker")
	add(c.DA, "redder", "greener")
	add(c.DB, "yellower", "bluer")
	add(c.DC, "brighter", "duller")
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].size > parts[j].size })
	words := make([]string, 0, len(parts))
	for _, p := range parts {
		words = append(words, p.word)
	}
	return words
}

func sq(v float64) float64     { return v * v }
func cosDeg(d float64) float64 { return math.Cos(d * math.Pi / 180) }
func sinDeg(d float64) float64 { return math.Sin(d * math.Pi / 180) }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func hueDegrees(a, b float64) float64 {
	if a == 0 && b == 0 {
		return 0
	}
	h := math.Atan2(b, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return h
}
