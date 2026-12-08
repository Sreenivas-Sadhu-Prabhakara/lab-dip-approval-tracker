package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/lab-dip-approval-tracker/internal/labdip"
)

type harness struct {
	t      *testing.T
	server *Server
	path   string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "labdips.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<title>Lab-Dip Approval Tracker</title>")}}
	s := NewServer(store, ui)
	s.today = func() labdip.Date { return "2026-03-21" }
	return &harness{t: t, server: s, path: path}
}

// do sends a request and decodes a JSON reply into out (if given), failing the
// test when the status is not want.
func (h *harness) do(method, path string, body any, want int, out any) string {
	h.t.Helper()
	var reader *bytes.Reader
	switch b := body.(type) {
	case nil:
		reader = bytes.NewReader(nil)
	case string:
		reader = bytes.NewReader([]byte(b))
	default:
		raw, _ := json.Marshal(b)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	h.server.ServeHTTP(rec, req)
	if rec.Code != want {
		h.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			h.t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Body.String()
}

func TestTheWholeCycleOverHTTP(t *testing.T) {
	h := newHarness(t)

	var std labdip.Standard
	h.do("PUT", "/api/standard", map[string]any{
		"buyer": "Brand A", "reference": "Pantone 19-4052 TCX", "article": "single jersey",
		"receivedOn": "2026-03-02", "requiredBy": "2026-03-25",
		"targets": []map[string]any{{"illuminant": "D65/10", "l": 30.2, "a": 2.1, "b": -32.5}},
	}, 200, &std)
	if std.ID != "STD-0001" || std.Formula != labdip.CMC21 {
		t.Fatalf("standard = %+v", std)
	}

	var t1 labdip.Recipe
	h.do("PUT", "/api/recipe", map[string]any{"standardId": std.ID, "code": "T1",
		"components": []map[string]any{{"dye": "Reactive Navy", "amount": "2.10", "unit": "%owf"}, {"dye": "Salt", "amount": "60", "unit": "g/L"}},
	}, 200, &t1)

	var dip labdip.Submission
	h.do("POST", "/api/submission", map[string]any{"standardId": std.ID, "recipeId": t1.ID, "sentOn": "2026-03-05", "courier": "DHL 1"}, 200, &dip)
	if dip.Status != labdip.Sent || dip.Round != 1 || dip.Option != "A" {
		t.Fatalf("dip = %+v", dip)
	}

	// The buyer rejects with comments; the sent recipe is now locked.
	h.do("POST", "/api/submission/action", map[string]any{"id": dip.ID, "action": "reject", "on": "2026-03-09", "note": "Too red, slightly dull"}, 200, nil)
	t1.Notes = "edit after sending"
	h.do("PUT", "/api/recipe", t1, 400, nil)

	var t2 labdip.Recipe
	h.do("PUT", "/api/recipe", map[string]any{"standardId": std.ID, "code": "T2", "parentId": t1.ID,
		"components": []map[string]any{{"dye": "Reactive Navy", "amount": "2.05"}, {"dye": "Salt", "amount": "60", "unit": "g/L"}},
	}, 200, &t2)

	var dip2 labdip.Submission
	h.do("POST", "/api/submission", map[string]any{"standardId": std.ID, "recipeId": t2.ID}, 200, &dip2)
	if dip2.Round != 2 || dip2.Status != labdip.Draft {
		t.Fatalf("dip2 = %+v", dip2)
	}
	h.do("PUT", "/api/submission/readings", map[string]any{"id": dip2.ID,
		"readings": []map[string]any{{"illuminant": "d65/10", "l": 30.4, "a": 2.0, "b": -32.3}}}, 200, nil)
	h.do("POST", "/api/submission/action", map[string]any{"id": dip2.ID, "action": "send", "on": "2026-03-12", "note": "DHL 2"}, 200, nil)

	var mid stateResponse
	h.do("GET", "/api/state", nil, 200, &mid)
	if mid.Counts.Awaiting != 1 || mid.Board[0].Chase != true || mid.Board[0].DaysWaiting != 9 {
		t.Fatalf("mid board = %+v", mid.Board[0])
	}

	h.do("POST", "/api/submission/action", map[string]any{"id": dip2.ID, "action": "approve", "on": "2026-03-16", "note": "OK"}, 200, nil)

	var st stateResponse
	h.do("GET", "/api/state", nil, 200, &st)
	if st.Today != "2026-03-21" || st.AsOf != "2026-03-21" || st.DataFile != h.path {
		t.Fatalf("state header = %+v", st)
	}
	if len(st.Board) != 1 || st.Board[0].Stage != labdip.StageApproved || st.Board[0].ApprovedCode != "T2" || st.Board[0].DaysToApproval != 14 {
		t.Fatalf("board = %+v", st.Board)
	}
	if st.Counts.Approved != 1 || st.Counts.AvgRoundsX100 != 200 {
		t.Fatalf("counts = %+v", st.Counts)
	}
	if len(st.Approved) != 1 || st.Approved[0].RecipeCode != "T2" || st.Approved[0].Evaluation.Verdict != "pass" {
		t.Fatalf("approved = %+v", st.Approved)
	}
	var t2view recipeView
	for _, r := range st.Recipes {
		if r.ID == t2.ID {
			t2view = r
		}
	}
	if t2view.ParentCode != "T1" || len(t2view.Changes) != 1 || t2view.Changes[0].To.String() != "2.05" || !t2view.Locked {
		t.Fatalf("recipe view = %+v", t2view)
	}
	if st.Submissions[1].RecipeCode != "T2" || len(st.Submissions[1].Evaluation.Results) != 1 {
		t.Fatalf("submission view = %+v", st.Submissions[1])
	}

	// Look back: on the 10th the standard was waiting on a correction.
	var back stateResponse
	h.do("GET", "/api/state?asOf=2026-03-10", nil, 200, &back)
	if back.AsOf != "2026-03-10" {
		t.Fatalf("asOf = %s", back.AsOf)
	}
	h.do("GET", "/api/state?asOf=10-03-2026", nil, 400, nil)

	approved := h.do("GET", "/api/approved.csv", nil, 200, nil)
	if !strings.Contains(approved, "Reactive Navy,2.05,%owf") || !strings.Contains(approved, "Brand A") {
		t.Fatalf("approved csv = %s", approved)
	}
	board := h.do("GET", "/api/board.csv", nil, 200, nil)
	if !strings.Contains(board, "approved") || !strings.HasPrefix(board, "standard,buyer") {
		t.Fatalf("board csv = %s", board)
	}

	// The standard has dips on record and cannot be deleted.
	h.do("DELETE", "/api/standard?id="+std.ID, nil, 400, nil)

	// Everything survives a restart.
	reopened, err := OpenStore(h.path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *labdip.Register) {
		if len(r.Submissions) != 2 || r.Submissions[1].Status != labdip.Approved || len(r.Submissions[1].History) != 2 {
			t.Fatalf("after reopen: %+v", r.Submissions)
		}
	})
}

func TestRequestsAreValidated(t *testing.T) {
	h := newHarness(t)
	h.do("PUT", "/api/standard", map[string]any{"buyer": "B"}, 400, nil)
	h.do("PUT", "/api/standard", map[string]any{"buyer": "B", "reference": "R", "colour": "typo"}, 400, nil)
	h.do("PUT", "/api/standard", "{not json", 400, nil)
	h.do("PUT", "/api/recipe", map[string]any{"standardId": "STD-0001", "code": "x"}, 400, nil)
	h.do("POST", "/api/submission", map[string]any{"standardId": "STD-0001", "recipeId": "RCP-0001"}, 400, nil)
	h.do("POST", "/api/submission/action", map[string]any{"id": "LD-0001", "action": "approve", "on": "2026-03-01"}, 400, nil)
	h.do("PUT", "/api/submission/readings", map[string]any{"id": "LD-0001"}, 400, nil)
	h.do("DELETE", "/api/recipe?id=RCP-0001", nil, 400, nil)
	h.do("PUT", "/api/settings", map[string]any{"defaultFormula": "cmc21", "defaultTolerance": 0, "responseDays": 7}, 400, nil)
	h.do("POST", "/api/delta-e", map[string]any{"standard": map[string]any{"l": 120}, "sample": map[string]any{"l": 50}}, 400, nil)

	// Nothing was written by any refused request.
	if _, err := os.Stat(h.path); err == nil {
		t.Fatal("a refused request created the data file")
	}
	// A recipe amount with a fifth decimal is refused at the JSON boundary.
	h.do("PUT", "/api/standard", map[string]any{"buyer": "B", "reference": "R"}, 200, nil)
	h.do("PUT", "/api/recipe", map[string]any{"standardId": "STD-0001", "code": "x",
		"components": []map[string]any{{"dye": "d", "amount": "0.12345"}}}, 400, nil)
}

func TestDeltaEEndpoint(t *testing.T) {
	h := newHarness(t)
	var out deltaEResponse
	h.do("POST", "/api/delta-e", map[string]any{
		"standard": map[string]any{"l": 50, "a": 2.5, "b": 0},
		"sample":   map[string]any{"l": 58, "a": 24, "b": 15},
	}, 200, &out)
	if len(out.Values) != 4 {
		t.Fatalf("values = %+v", out.Values)
	}
	for _, v := range out.Values {
		if v.Code == labdip.DE2000 && (v.DeltaE < 19.453 || v.DeltaE > 19.454) {
			t.Fatalf("ΔE00 = %v, want 19.4535", v.DeltaE)
		}
	}
	if out.Components.DL != 8 || len(out.Words) == 0 {
		t.Fatalf("components = %+v words %v", out.Components, out.Words)
	}
}

func TestSettingsAndDeletes(t *testing.T) {
	h := newHarness(t)
	h.do("PUT", "/api/settings", map[string]any{"company": " Sri Dyes ", "defaultFormula": "de2000", "defaultTolerance": 0.8, "responseDays": 5}, 200, nil)
	var std labdip.Standard
	h.do("PUT", "/api/standard", map[string]any{"buyer": "B", "reference": "R"}, 200, &std)
	if std.Formula != labdip.DE2000 || std.Tolerance != 0.8 {
		t.Fatalf("new standard ignored the settings: %+v", std)
	}
	var rc labdip.Recipe
	h.do("PUT", "/api/recipe", map[string]any{"standardId": std.ID, "code": "x", "components": []map[string]any{{"dye": "d", "amount": 1}}}, 200, &rc)
	h.do("DELETE", "/api/recipe?id="+rc.ID, nil, 200, nil)
	h.do("DELETE", "/api/standard?id="+std.ID, nil, 200, nil)
	var st stateResponse
	h.do("GET", "/api/state", nil, 200, &st)
	if st.Settings.Company != "Sri Dyes" || len(st.Standards) != 0 || len(st.Recipes) != 0 {
		t.Fatalf("state = %+v", st)
	}
}

func TestServesTheInterfaceWithSafeHeaders(t *testing.T) {
	h := newHarness(t)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	h.server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Lab-Dip Approval Tracker") {
		t.Fatalf("index = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers = %v", rec.Header())
	}
}

func TestEmbeddedInterfaceIsComplete(t *testing.T) {
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "assets/app.js", "assets/app.css", "assets/style.css", "assets/ui.js",
		"assets/theme-init.js", "assets/accent.css", "assets/favicon.svg"} {
		if _, err := fs.Stat(ui, name); err != nil {
			t.Errorf("embedded interface is missing %s", name)
		}
	}
}
