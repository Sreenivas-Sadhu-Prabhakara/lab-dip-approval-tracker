package labdip

import (
	"encoding/json"
	"testing"
)

func TestParseAmount(t *testing.T) {
	good := map[string]Amount{
		"1.25": 12500, "0.0050": 50, ".5": 5000, "2": 20000, " 0.1234 ": 1234, "+3.0": 30000, "1000": 10000000,
	}
	for in, want := range good {
		got, err := ParseAmount(in)
		if err != nil || got != want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", ".", "-1", "1.23456", "abc", "1,5", "1e3", "1000.0001", "99999999999999999999"} {
		if _, err := ParseAmount(in); err == nil {
			t.Errorf("ParseAmount(%q) accepted", in)
		}
	}
}

func TestAmountExactSum(t *testing.T) {
	a, _ := ParseAmount("0.1")
	b, _ := ParseAmount("0.2")
	if got := (a + b).String(); got != "0.30" {
		t.Fatalf("0.1 + 0.2 = %s, want 0.30", got)
	}
}

func TestAmountString(t *testing.T) {
	cases := map[Amount]string{12500: "1.25", 12345: "1.2345", 10000: "1.00", 50: "0.005", 0: "0.00", 1: "0.0001", -2500: "-0.25"}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("Amount(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestAmountJSON(t *testing.T) {
	var c Component
	if err := json.Unmarshal([]byte(`{"dye":"x","amount":"0.35"}`), &c); err != nil || c.Amount != 3500 {
		t.Fatalf("string amount: %v %v", c.Amount, err)
	}
	if err := json.Unmarshal([]byte(`{"dye":"x","amount":1.1}`), &c); err != nil || c.Amount != 11000 {
		t.Fatalf("number amount: %v %v", c.Amount, err)
	}
	if err := json.Unmarshal([]byte(`{"amount":"1.23456"}`), &c); err == nil {
		t.Fatal("five decimals accepted")
	}
	raw, _ := json.Marshal(Component{Dye: "x", Amount: 3500})
	if want := `{"dye":"x","amount":"0.35","unit":"","complianceRef":""}`; string(raw) != want {
		t.Fatalf("marshal = %s", raw)
	}
}

func TestDates(t *testing.T) {
	d, err := ParseDate(" 2026-03-01 ")
	if err != nil || d != "2026-03-01" {
		t.Fatalf("ParseDate = %q, %v", d, err)
	}
	if d, err := ParseDate(""); err != nil || !d.Zero() {
		t.Fatalf("empty date: %q %v", d, err)
	}
	for _, bad := range []string{"2026-02-30", "01/03/2026", "2026-3-1"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) accepted", bad)
		}
	}
	if n := Date("2026-02-27").DaysUntil("2026-03-02"); n != 3 {
		t.Fatalf("DaysUntil across February = %d, want 3", n)
	}
	if n := Date("2026-03-02").DaysUntil("2026-02-27"); n != -3 {
		t.Fatalf("DaysUntil backwards = %d", n)
	}
	if !Date("2026-01-01").Before("2026-01-02") || Date("2026-01-02").Before("2026-01-02") {
		t.Fatal("Before")
	}
}
