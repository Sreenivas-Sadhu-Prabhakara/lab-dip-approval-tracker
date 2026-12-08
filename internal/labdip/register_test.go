package labdip

import (
	"encoding/json"
	"strings"
	"testing"
)

func amt(s string) Amount {
	a, err := ParseAmount(s)
	if err != nil {
		panic(err)
	}
	return a
}

// fixture is a register with one standard (navy, read under D65 and TL84) and
// a first trial recipe.
func fixture(t *testing.T) (*Register, Standard, Recipe) {
	t.Helper()
	r := New()
	std, err := r.PutStandard(Standard{
		Buyer: "Brand A", Reference: "Pantone 19-4052 TCX", ColourName: "Classic Blue", Article: "30s cotton single jersey",
		ReceivedOn: "2026-03-02", RequiredBy: "2026-03-20",
		Targets: []Reading{{"D65/10", Lab{30.2, 2.1, -32.5}}, {"TL84/10", Lab{30.0, -0.4, -30.9}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rc, err := r.PutRecipe(Recipe{StandardID: std.ID, Code: "T1", DyeClass: "reactive", LiquorRatio: "1:10",
		Components: []Component{
			{Dye: "Reactive Navy", Amount: amt("2.10"), Unit: PercentOWF},
			{Dye: "Reactive Red", Amount: amt("0.15"), Unit: PercentOWF},
			{Dye: "Glauber's salt", Amount: amt("60"), Unit: GramsPerL},
		}})
	if err != nil {
		t.Fatal(err)
	}
	return r, std, rc
}

func wantErr(t *testing.T, err error, fragment string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error mentioning %q", fragment)
	}
	if !strings.Contains(err.Error(), fragment) {
		t.Fatalf("error %q does not mention %q", err, fragment)
	}
}

func TestPutStandardDefaultsAndValidation(t *testing.T) {
	r, std, _ := fixture(t)
	if std.ID != "STD-0001" || std.Formula != CMC21 || std.Tolerance != 1.0 {
		t.Fatalf("defaults not applied: %+v", std)
	}
	_, err := r.PutStandard(Standard{Reference: "x"})
	wantErr(t, err, "buyer")
	_, err = r.PutStandard(Standard{Buyer: "B"})
	wantErr(t, err, "reference")
	_, err = r.PutStandard(Standard{Buyer: "B", Reference: "x", ReceivedOn: "2026-03-05", RequiredBy: "2026-03-01"})
	wantErr(t, err, "before")
	_, err = r.PutStandard(Standard{Buyer: "B", Reference: "x", Tolerance: 25})
	wantErr(t, err, "tolerance")
	_, err = r.PutStandard(Standard{Buyer: "B", Reference: "x", Formula: "lab"})
	wantErr(t, err, "formula")
	_, err = r.PutStandard(Standard{Buyer: "B", Reference: "x", Targets: []Reading{{"D65", Lab{50, 0, 0}}, {"d65", Lab{51, 0, 0}}}})
	wantErr(t, err, "two readings")
	_, err = r.PutStandard(Standard{Buyer: "B", Reference: "x", Targets: []Reading{{"", Lab{50, 0, 0}}}})
	wantErr(t, err, "illuminant")
	_, err = r.PutStandard(Standard{Buyer: "brand a", Reference: "pantone 19-4052 tcx", Article: "30S COTTON SINGLE JERSEY"})
	wantErr(t, err, "already has")
	// Same reference on a different quality is a different standard.
	if _, err := r.PutStandard(Standard{Buyer: "Brand A", Reference: "Pantone 19-4052 TCX", Article: "polyester pique"}); err != nil {
		t.Fatal(err)
	}
	// Editing keeps the id.
	std.Notes = "  physical standard in drawer 3 "
	edited, err := r.PutStandard(std)
	if err != nil || edited.ID != std.ID || edited.Notes != "physical standard in drawer 3" {
		t.Fatalf("edit: %+v %v", edited, err)
	}
	if len(r.Standards) != 2 {
		t.Fatalf("standards = %d", len(r.Standards))
	}
}

func TestRecipeValidation(t *testing.T) {
	r, std, rc := fixture(t)
	_, err := r.PutRecipe(Recipe{StandardID: "STD-9", Code: "x", Components: rc.Components})
	wantErr(t, err, "no standard")
	_, err = r.PutRecipe(Recipe{StandardID: std.ID, Code: "t1", Components: rc.Components})
	wantErr(t, err, "already used")
	_, err = r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2"})
	wantErr(t, err, "at least one")
	_, err = r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", Components: []Component{{Dye: "x", Amount: 0}}})
	wantErr(t, err, "above nought")
	_, err = r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", Components: []Component{{Dye: "x", Amount: 1, Unit: "kg"}}})
	wantErr(t, err, "unit")
	_, err = r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", Components: []Component{{Dye: "X", Amount: 1}, {Dye: "x", Amount: 2}}})
	wantErr(t, err, "twice")
	_, err = r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", ParentID: "RCP-0099", Components: rc.Components})
	wantErr(t, err, "no recipe")

	// A missing unit defaults to %owf.
	got, err := r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", ParentID: rc.ID, Components: []Component{{Dye: "Navy", Amount: 1}}})
	if err != nil || got.Components[0].Unit != PercentOWF {
		t.Fatalf("default unit: %+v %v", got, err)
	}
	// A parent cannot become a child of its own correction.
	parent := rc
	parent.ParentID = got.ID
	_, err = r.PutRecipe(parent)
	wantErr(t, err, "loop")

	other, _ := r.PutStandard(Standard{Buyer: "B", Reference: "Y"})
	_, err = r.PutRecipe(Recipe{StandardID: other.ID, Code: "Z", ParentID: rc.ID, Components: rc.Components})
	wantErr(t, err, "different standard")
}

func TestRecipeLocksOnceSent(t *testing.T) {
	r, std, rc := fixture(t)
	sub, err := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID})
	if err != nil {
		t.Fatal(err)
	}
	// While the dip is a draft the recipe can still be changed.
	rc.Notes = "raised salt"
	if _, err := r.PutRecipe(rc); err != nil {
		t.Fatalf("draft edit refused: %v", err)
	}
	if _, err := r.Transition(sub.ID, ActSend, "2026-03-05", "DHL 123"); err != nil {
		t.Fatal(err)
	}
	rc.Components[0].Amount = amt("2.2")
	_, err = r.PutRecipe(rc)
	wantErr(t, err, "correction")
	wantErr(t, r.DeleteRecipe(rc.ID), "lab dip")
	wantErr(t, r.DeleteStandard(std.ID), "cannot be deleted")
}

func TestDeleteRecipeAndStandard(t *testing.T) {
	r, std, rc := fixture(t)
	child, _ := r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", ParentID: rc.ID, Components: rc.Components})
	wantErr(t, r.DeleteRecipe(rc.ID), "corrected by")
	if err := r.DeleteRecipe(child.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteStandard(std.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.Recipes) != 0 || len(r.Standards) != 0 {
		t.Fatalf("delete left %d recipes, %d standards", len(r.Recipes), len(r.Standards))
	}
	wantErr(t, r.DeleteStandard(std.ID), "no standard")
}

func TestRoundsAndOptions(t *testing.T) {
	r, std, rc := fixture(t)
	a, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-05"})
	b, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-05"})
	if a.Round != 1 || a.Option != "A" || b.Round != 1 || b.Option != "B" {
		t.Fatalf("round 1 = %d%s, %d%s", a.Round, a.Option, b.Round, b.Option)
	}
	_, err := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, Round: 1, Option: "a"})
	wantErr(t, err, "already")

	// Both rejected: the next dip opens round 2 at option A.
	if _, err := r.Transition(a.ID, ActReject, "2026-03-08", "too red"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Transition(b.ID, ActReject, "2026-03-08", "too dark"); err != nil {
		t.Fatal(err)
	}
	c, err := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID})
	if err != nil || c.Round != 2 || c.Option != "A" {
		t.Fatalf("round 2: %+v %v", c, err)
	}
	if c.ID != "LD-0003" {
		t.Fatalf("id = %s", c.ID)
	}
}

func TestAddSubmissionValidation(t *testing.T) {
	r, std, rc := fixture(t)
	_, err := r.AddSubmission(Submission{StandardID: "nope", RecipeID: rc.ID})
	wantErr(t, err, "no standard")
	other, _ := r.PutStandard(Standard{Buyer: "B", Reference: "Y"})
	_, err = r.AddSubmission(Submission{StandardID: other.ID, RecipeID: rc.ID})
	wantErr(t, err, "not one of")
	_, err = r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-01"})
	wantErr(t, err, "before the standard was received")
	if r.Counters["LD"] != 0 || len(r.Submissions) != 0 {
		t.Fatal("a refused dip used up a number")
	}
	_, err = r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, Readings: []Reading{{"D65/10", Lab{120, 0, 0}}}})
	wantErr(t, err, "outside")
}

func TestTransitions(t *testing.T) {
	r, std, rc := fixture(t)
	sub, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID})

	_, err := r.Transition(sub.ID, ActApprove, "2026-03-06", "")
	wantErr(t, err, "draft")
	_, err = r.Transition(sub.ID, ActSend, "", "")
	wantErr(t, err, "date")
	_, err = r.Transition(sub.ID, "dance", "2026-03-06", "")
	wantErr(t, err, "not an action")
	_, err = r.Transition("LD-9", ActSend, "2026-03-06", "")
	wantErr(t, err, "no lab dip")

	sent, err := r.Transition(sub.ID, ActSend, "2026-03-05", "Blue Dart 4471")
	if err != nil || sent.Status != Sent || sent.Courier != "Blue Dart 4471" {
		t.Fatalf("send: %+v %v", sent, err)
	}
	_, err = r.Transition(sub.ID, ActReject, "2026-03-04", "early")
	wantErr(t, err, "was sent on")
	_, err = r.Transition(sub.ID, ActReject, "2026-03-07", "  ")
	wantErr(t, err, "comments")

	rej, err := r.Transition(sub.ID, ActReject, "2026-03-07", "Too red under TL84")
	if err != nil || rej.Status != Rejected || rej.DecidedOn != "2026-03-07" || rej.Comments != "Too red under TL84" {
		t.Fatalf("reject: %+v %v", rej, err)
	}
	_, err = r.Transition(sub.ID, ActReopen, "2026-03-08", "")
	wantErr(t, err, "why")
	reo, err := r.Transition(sub.ID, ActReopen, "2026-03-08", "Buyer emailed: rejection was for another style")
	if err != nil || reo.Status != Sent || reo.DecidedOn != "" {
		t.Fatalf("reopen: %+v %v", reo, err)
	}
	ok, err := r.Transition(sub.ID, ActApprove, "2026-03-09", "OK under D65 and TL84")
	if err != nil || ok.Status != Approved {
		t.Fatalf("approve: %+v %v", ok, err)
	}
	if len(ok.History) != 4 || ok.History[1].Action != "rejected" || ok.History[3].Action != "approved" {
		t.Fatalf("history = %+v", ok.History)
	}
	_, err = r.Transition(sub.ID, ActCancel, "2026-03-10", "")
	wantErr(t, err, "approved")

	// A second dip for the same standard cannot also be approved.
	second, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID, SentOn: "2026-03-06"})
	_, err = r.Transition(second.ID, ActApprove, "2026-03-09", "")
	wantErr(t, err, "already approved")
	if c, err := r.Transition(second.ID, ActCancel, "2026-03-09", ""); err != nil || c.Status != Cancelled {
		t.Fatalf("cancel: %+v %v", c, err)
	}
}

func TestSetReadings(t *testing.T) {
	r, std, rc := fixture(t)
	sub, _ := r.AddSubmission(Submission{StandardID: std.ID, RecipeID: rc.ID})
	got, err := r.SetReadings(sub.ID, []Reading{{" D65/10 ", Lab{30, 2, -32}}})
	if err != nil || got.Readings[0].Illuminant != "D65/10" {
		t.Fatalf("SetReadings: %+v %v", got, err)
	}
	_, err = r.SetReadings("LD-9", nil)
	wantErr(t, err, "no lab dip")
}

func TestLineage(t *testing.T) {
	r, std, rc := fixture(t)
	t2, _ := r.PutRecipe(Recipe{StandardID: std.ID, Code: "T2", ParentID: rc.ID, Components: rc.Components})
	t3, _ := r.PutRecipe(Recipe{StandardID: std.ID, Code: "T3", ParentID: t2.ID, Components: rc.Components})
	chain := r.Lineage(t3.ID)
	if len(chain) != 3 || chain[0].ID != rc.ID || chain[2].ID != t3.ID {
		t.Fatalf("lineage = %v", chain)
	}
}

func TestNormaliseRepairsAHandEditedFile(t *testing.T) {
	var r Register
	if err := json.Unmarshal([]byte(`{"settings":{"defaultFormula":"bogus","defaultTolerance":-1}}`), &r); err != nil {
		t.Fatal(err)
	}
	r.Normalise()
	if r.Settings.DefaultFormula != CMC21 || r.Settings.DefaultTolerance != 1 || r.Settings.ResponseDays != 7 ||
		r.Standards == nil || r.Counters == nil {
		t.Fatalf("normalise: %+v", r)
	}
	if err := ValidateSettings(Settings{DefaultFormula: DE2000, DefaultTolerance: 0.8, ResponseDays: 10}); err != nil {
		t.Fatal(err)
	}
	wantErr(t, ValidateSettings(Settings{DefaultFormula: DE2000, DefaultTolerance: 0.8}), "response")
}
