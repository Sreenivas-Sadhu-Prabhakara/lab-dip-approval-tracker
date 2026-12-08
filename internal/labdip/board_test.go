package labdip

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestEvaluatePassFailAndMetamerism(t *testing.T) {
	std := Standard{Formula: CMC21, Tolerance: 1.0, Targets: []Reading{
		{"D65/10", Lab{50, 20, 10}}, {"TL84/10", Lab{50, 18, 12}}, {"A/10", Lab{52, 25, 15}},
	}}
	sub := Submission{Readings: []Reading{
		{"d65/10", Lab{50.3, 20.1, 10}}, // close under daylight
		{"TL84/10", Lab{50, 24, 12}},    // far off under store light
		{"CWF/10", Lab{50, 0, 0}},       // no target to compare with
	}}
	ev := Evaluate(std, sub)
	if len(ev.Results) != 2 {
		t.Fatalf("results = %+v", ev.Results)
	}
	if !ev.Results[0].Pass || ev.Results[1].Pass {
		t.Fatalf("pass flags = %v, %v", ev.Results[0].Pass, ev.Results[1].Pass)
	}
	if ev.Verdict != "fail" || !ev.Metamerism {
		t.Fatalf("verdict %q metamerism %v", ev.Verdict, ev.Metamerism)
	}
	if len(ev.Unmatched) != 1 || ev.Unmatched[0] != "CWF/10" {
		t.Fatalf("unmatched = %v", ev.Unmatched)
	}
	if ev.Results[1].Words[0] != "redder" {
		t.Fatalf("words = %v", ev.Results[1].Words)
	}
	if ev.Label != "ΔE CMC(2:1)" {
		t.Fatalf("label = %q", ev.Label)
	}

	// Tolerance is inclusive and compared after rounding to two places.
	exact := Standard{Formula: DE76, Tolerance: 1.0, Targets: []Reading{{"D65", Lab{50, 0, 0}}}}
	if ev := Evaluate(exact, Submission{Readings: []Reading{{"D65", Lab{51, 0, 0}}}}); ev.Verdict != "pass" || ev.Metamerism {
		t.Fatalf("on-tolerance dip: %+v", ev)
	}
	if ev := Evaluate(exact, Submission{}); ev.Verdict != "no data" {
		t.Fatalf("no readings: %q", ev.Verdict)
	}
}

func TestDiffAndTotals(t *testing.T) {
	parent := Recipe{Components: []Component{
		{Dye: "Navy", Amount: amt("2.10"), Unit: PercentOWF},
		{Dye: "Red", Amount: amt("0.15"), Unit: PercentOWF},
		{Dye: "Salt", Amount: amt("60"), Unit: GramsPerL, ComplianceRef: "SDS-12"},
	}}
	child := Recipe{Components: []Component{
		{Dye: "navy", Amount: amt("2.10"), Unit: PercentOWF},
		{Dye: "Yellow", Amount: amt("0.02"), Unit: PercentOWF},
		{Dye: "Salt", Amount: amt("70"), Unit: GramsPerL},
	}}
	got := Diff(parent, child)
	if len(got) != 3 {
		t.Fatalf("diff = %+v", got)
	}
	if got[0].Kind != "added" || got[0].Dye != "Yellow" || got[0].To != amt("0.02") {
		t.Fatalf("added: %+v", got[0])
	}
	if got[1].Kind != "changed" || got[1].From != amt("60") || got[1].To != amt("70") {
		t.Fatalf("changed: %+v", got[1])
	}
	if got[2].Kind != "removed" || got[2].Dye != "Red" {
		t.Fatalf("removed: %+v", got[2])
	}
	if TotalDye(parent).String() != "2.25" {
		t.Fatalf("total dye = %s", TotalDye(parent))
	}
	if gaps := ComplianceGaps(parent); len(gaps) != 2 || gaps[0] != "Navy" {
		t.Fatalf("gaps = %v", gaps)
	}
}

// boardFixture builds four standards in four different stages.
func boardFixture(t *testing.T) *Register {
	t.Helper()
	r, std, rc := fixture(t) // STD-0001, required by 2026-03-20
	a, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-05"})
	if _, err := r.Transition(a.ID, ActReject, "2026-03-08", "first"); err != nil {
		t.Fatal(err)
	}
	b, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-05"})
	if _, err := r.Transition(b.ID, ActReject, "2026-03-09", "Slightly green, dull"); err != nil {
		t.Fatal(err)
	}

	std2, _ := r.PutStandard(Standard{Buyer: "Brand B", Reference: "BB-RED-07", ReceivedOn: "2026-03-01", RequireChemDecl: true})
	rc2, _ := r.PutRecipe(Recipe{StandardID: std2.ID, Code: "R1", Components: []Component{
		{Dye: "Red", Amount: amt("1"), ComplianceRef: "ZDHC gateway cert 2026"}, {Dye: "Soda ash", Amount: amt("20"), Unit: GramsPerL},
	}})
	c, _ := r.AddSubmission(Submission{StandardID: std2.ID, RecipeID: rc2.ID, SentOn: "2026-03-02"})
	if _, err := r.Transition(c.ID, ActApprove, "2026-03-12", "OK"); err != nil {
		t.Fatal(err)
	}

	std3, _ := r.PutStandard(Standard{Buyer: "Brand C", Reference: "C-01", RequiredBy: "2026-04-30"})
	rc3, _ := r.PutRecipe(Recipe{StandardID: std3.ID, Code: "C1", Components: []Component{{Dye: "Black", Amount: amt("4")}}})
	if _, err := r.AddSubmission(Submission{StandardID: std3.ID, RecipeID: rc3.ID, SentOn: "2026-03-10"}); err != nil {
		t.Fatal(err)
	}

	if _, err := r.PutStandard(Standard{Buyer: "Brand D", Reference: "D-01"}); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBoard(t *testing.T) {
	r := boardFixture(t)
	rows := r.Board("2026-03-21")
	if len(rows) != 4 {
		t.Fatalf("rows = %d", len(rows))
	}
	byID := map[string]Row{}
	for _, row := range rows {
		byID[row.Standard.ID] = row
	}

	one := byID["STD-0001"]
	if one.Stage != StageCorrection || !one.Late || one.DaysLeft != -1 || one.Rounds != 2 || one.Dips != 2 {
		t.Fatalf("STD-0001 = %+v", one)
	}
	if one.LastComment != "Slightly green, dull" {
		t.Fatalf("last comment = %q", one.LastComment)
	}

	two := byID["STD-0002"]
	if two.Stage != StageApproved || two.ApprovedDip != "LD-0003" || two.ApprovedCode != "R1" ||
		two.DaysToApproval != 11 || !two.HasDaysToApproval || two.HasDeadline || two.ChemGaps != 1 {
		t.Fatalf("STD-0002 = %+v", two)
	}

	three := byID["STD-0003"]
	if three.Stage != StageAwaiting || three.DaysWaiting != 11 || !three.Chase || three.Late || three.DaysLeft != 40 {
		t.Fatalf("STD-0003 = %+v", three)
	}

	if byID["STD-0004"].Stage != StageNotStarted {
		t.Fatalf("STD-0004 = %+v", byID["STD-0004"])
	}

	// Most urgent first: late, then chase, then not started, approved last.
	order := []string{rows[0].Standard.ID, rows[1].Standard.ID, rows[2].Standard.ID, rows[3].Standard.ID}
	if strings.Join(order, ",") != "STD-0001,STD-0003,STD-0004,STD-0002" {
		t.Fatalf("order = %v", order)
	}

	c := Summarise(rows)
	if c.Total != 4 || c.Late != 1 || c.Correction != 1 || c.Awaiting != 1 || c.Chase != 1 ||
		c.NotStarted != 1 || c.Approved != 1 || c.AvgRoundsX100 != 100 || c.AvgDaysX100 != 1100 {
		t.Fatalf("counts = %+v", c)
	}

	// Earlier, the same dip was inside the response window.
	if early := r.Board("2026-03-12"); early[0].Standard.ID == "STD-0003" && early[0].Chase {
		t.Fatalf("chased too early: %+v", early[0])
	}
}

func TestBoardInLabStage(t *testing.T) {
	r, std, rc := fixture(t)
	if _, err := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID}); err != nil {
		t.Fatal(err)
	}
	if row := r.Board("2026-03-03")[0]; row.Stage != StageInLab || row.Late || row.DaysLeft != 17 {
		t.Fatalf("row = %+v", row)
	}
}

func TestApprovedRegisterAndCSV(t *testing.T) {
	r := boardFixture(t)
	approved := r.Approved()
	if len(approved) != 1 {
		t.Fatalf("approved = %+v", approved)
	}
	a := approved[0]
	if a.Buyer != "Brand B" || a.RecipeCode != "R1" || a.ApprovedOn != "2026-03-12" || a.TotalDye.String() != "1.00" || len(a.Components) != 2 {
		t.Fatalf("approved shade = %+v", a)
	}

	var buf bytes.Buffer
	if err := WriteApprovedCSV(&buf, approved); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 || records[1][13] != "Red" || records[2][14] != "20.00" || records[2][15] != "g/L" {
		t.Fatalf("approved csv = %v", records)
	}

	buf.Reset()
	if err := WriteBoardCSV(&buf, r.Board("2026-03-21")); err != nil {
		t.Fatal(err)
	}
	records, _ = csv.NewReader(&buf).ReadAll()
	if len(records) != 5 || records[1][0] != "STD-0001" || records[1][12] != "yes" || records[1][13] != "-1" {
		t.Fatalf("board csv = %v", records)
	}
}

func TestCSVDefusesFormulas(t *testing.T) {
	r, std, rc := fixture(t)
	sub, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-05"})
	if _, err := r.Transition(sub.ID, ActReject, "2026-03-06", "=HYPERLINK(\"x\")"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteBoardCSV(&buf, r.Board("2026-03-06")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `'=HYPERLINK`) {
		t.Fatalf("formula not defused: %s", buf.String())
	}
}
