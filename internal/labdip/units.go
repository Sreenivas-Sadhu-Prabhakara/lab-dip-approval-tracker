package labdip

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ---------- amounts ----------

// Amount is a recipe quantity held exactly, in ten-thousandths: 1.2500 % owf
// is 12500. Dye recipes are weighed to four decimal places at most, and a
// binary float would turn 0.1 + 0.2 into a third decimal nobody weighed.
type Amount int64

// amountScale is the number of ten-thousandths in one unit.
const amountScale = 10000

// maxAmount keeps a typo such as 1500 for 1.500 from becoming a recipe.
const maxAmount = Amount(1000 * amountScale)

// ParseAmount reads a non-negative decimal with up to four places. It refuses
// a fifth place rather than rounding: a recipe is what the lab weighed.
func ParseAmount(raw string) (Amount, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("an amount is required")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q: an amount cannot be negative", raw)
	}
	s = strings.TrimPrefix(s, "+")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 4 {
		return 0, fmt.Errorf("%q has more than four decimal places", raw)
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > int64(maxAmount/amountScale) {
		return 0, fmt.Errorf("%q is too large for a recipe amount", raw)
	}
	frac += strings.Repeat("0", 4-len(frac))
	f, _ := strconv.ParseInt(frac, 10, 64)
	a := Amount(w*amountScale + f)
	if a > maxAmount {
		return 0, fmt.Errorf("%q is too large for a recipe amount", raw)
	}
	return a, nil
}

// String writes the amount with four decimals, trimmed to at least two:
// 12500 is "1.25", 12345 is "1.2345", 10000 is "1.00".
func (a Amount) String() string {
	sign := ""
	v := int64(a)
	if v < 0 {
		sign, v = "-", -v
	}
	s := fmt.Sprintf("%s%d.%04d", sign, v/amountScale, v%amountScale)
	for strings.HasSuffix(s, "0") && len(s)-strings.Index(s, ".") > 3 {
		s = s[:len(s)-1]
	}
	return s
}

// MarshalJSON writes the amount as a string so no reader turns it into a
// float on the way.
func (a Amount) MarshalJSON() ([]byte, error) { return json.Marshal(a.String()) }

// UnmarshalJSON accepts "1.25" or a bare 1.25, reading the digits as written.
func (a *Amount) UnmarshalJSON(raw []byte) error {
	text := strings.TrimSpace(string(raw))
	if text == "null" {
		*a = 0
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
	}
	parsed, err := ParseAmount(text)
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// ---------- dates ----------

// Date is a calendar day written YYYY-MM-DD. The empty string means "not
// recorded". Dates carry no time and no zone: a courier left on the 3rd.
type Date string

const dateLayout = "2006-01-02"

// ParseDate checks and normalises a day. Empty input is a valid empty date.
func ParseDate(raw string) (Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return "", fmt.Errorf("%q is not a date written YYYY-MM-DD", raw)
	}
	return Date(t.Format(dateLayout)), nil
}

// DateOf is the calendar day of t in t's own location.
func DateOf(t time.Time) Date { return Date(t.Format(dateLayout)) }

// Zero reports whether the date is unrecorded.
func (d Date) Zero() bool { return d == "" }

func (d Date) time() time.Time {
	t, err := time.Parse(dateLayout, string(d))
	if err != nil {
		return time.Time{}
	}
	return t
}

// DaysUntil is the number of whole days from d to other; negative if other is
// earlier. Both must be set.
func (d Date) DaysUntil(other Date) int {
	return int(other.time().Sub(d.time()).Hours() / 24)
}

// Before reports whether d is strictly earlier than other.
func (d Date) Before(other Date) bool { return d.time().Before(other.time()) }
