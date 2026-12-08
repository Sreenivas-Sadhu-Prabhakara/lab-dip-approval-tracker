package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/lab-dip-approval-tracker/internal/labdip"
)

// maxBodyBytes caps every request body. Nothing the interface sends comes
// near it.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and nothing is fetched from anywhere else.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	today func() labdip.Date
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(),
		today: func() labdip.Date { return labdip.DateOf(time.Now()) }}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board.csv", s.handleBoardCSV)
	s.mux.HandleFunc("GET /api/approved.csv", s.handleApprovedCSV)
	s.mux.HandleFunc("POST /api/delta-e", s.handleDeltaE)

	s.mux.HandleFunc("PUT /api/standard", s.handlePutStandard)
	s.mux.HandleFunc("DELETE /api/standard", s.handleDeleteStandard)
	s.mux.HandleFunc("PUT /api/recipe", s.handlePutRecipe)
	s.mux.HandleFunc("DELETE /api/recipe", s.handleDeleteRecipe)
	s.mux.HandleFunc("POST /api/submission", s.handleAddSubmission)
	s.mux.HandleFunc("PUT /api/submission/readings", s.handleReadings)
	s.mux.HandleFunc("POST /api/submission/action", s.handleAction)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type recipeView struct {
	labdip.Recipe
	TotalDye   labdip.Amount   `json:"totalDye"`
	ParentCode string          `json:"parentCode"`
	Changes    []labdip.Change `json:"changes"`
	Locked     bool            `json:"locked"`
	Gaps       []string        `json:"gaps"`
}

type submissionView struct {
	labdip.Submission
	RecipeCode string            `json:"recipeCode"`
	Evaluation labdip.Evaluation `json:"evaluation"`
}

type formulaInfo struct {
	Code  labdip.Formula `json:"code"`
	Label string         `json:"label"`
}

type stateResponse struct {
	Today       labdip.Date            `json:"today"`
	AsOf        labdip.Date            `json:"asOf"`
	DataFile    string                 `json:"dataFile"`
	Settings    labdip.Settings        `json:"settings"`
	Formulas    []formulaInfo          `json:"formulas"`
	Standards   []labdip.Standard      `json:"standards"`
	Recipes     []recipeView           `json:"recipes"`
	Submissions []submissionView       `json:"submissions"`
	Board       []labdip.Row           `json:"board"`
	Counts      labdip.Counts          `json:"counts"`
	Approved    []labdip.ApprovedShade `json:"approved"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{Today: s.today(), AsOf: asOf, DataFile: s.store.Path(),
		Standards: []labdip.Standard{}, Recipes: []recipeView{}, Submissions: []submissionView{}}
	for _, f := range labdip.Formulas() {
		out.Formulas = append(out.Formulas, formulaInfo{Code: f, Label: f.Label()})
	}
	s.store.Read(func(reg *labdip.Register) {
		out.Settings = reg.Settings
		out.Standards = append(out.Standards, reg.Standards...)
		locked := map[string]bool{}
		for _, sub := range reg.Submissions {
			if sub.Status != labdip.Draft && sub.Status != labdip.Cancelled {
				locked[sub.RecipeID] = true
			}
		}
		for _, rc := range reg.Recipes {
			view := recipeView{Recipe: rc, TotalDye: labdip.TotalDye(rc), Changes: []labdip.Change{},
				Locked: locked[rc.ID], Gaps: labdip.ComplianceGaps(rc)}
			if parent, ok := reg.Recipe(rc.ParentID); ok {
				view.ParentCode = parent.Code
				view.Changes = labdip.Diff(*parent, rc)
			}
			out.Recipes = append(out.Recipes, view)
		}
		for _, sub := range reg.Submissions {
			view := submissionView{Submission: sub}
			if rc, ok := reg.Recipe(sub.RecipeID); ok {
				view.RecipeCode = rc.Code
			}
			if std, ok := reg.Standard(sub.StandardID); ok {
				view.Evaluation = labdip.Evaluate(*std, sub)
			}
			out.Submissions = append(out.Submissions, view)
		}
		out.Board = reg.Board(asOf)
		out.Approved = reg.Approved()
	})
	out.Counts = labdip.Summarise(out.Board)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBoardCSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var rows []labdip.Row
	s.store.Read(func(reg *labdip.Register) { rows = reg.Board(asOf) })
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="lab-dip-board.csv"`)
	_ = labdip.WriteBoardCSV(w, rows) // headers are gone once writing starts; the owner downloads again
}

func (s *Server) handleApprovedCSV(w http.ResponseWriter, r *http.Request) {
	var shades []labdip.ApprovedShade
	s.store.Read(func(reg *labdip.Register) { shades = reg.Approved() })
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="approved-shades.csv"`)
	_ = labdip.WriteApprovedCSV(w, shades)
}

type deltaERequest struct {
	Standard labdip.Lab `json:"standard"`
	Sample   labdip.Lab `json:"sample"`
}

type deltaEValue struct {
	Code   labdip.Formula `json:"code"`
	Label  string         `json:"label"`
	DeltaE float64        `json:"deltaE"`
}

type deltaEResponse struct {
	Values     []deltaEValue     `json:"values"`
	Components labdip.Components `json:"components"`
	Words      []string          `json:"words"`
}

// handleDeltaE is the stand-alone calculator: two readings in, every formula
// out. Nothing is stored.
func (s *Server) handleDeltaE(w http.ResponseWriter, r *http.Request) {
	var in deltaERequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	for name, c := range map[string]labdip.Lab{"standard": in.Standard, "sample": in.Sample} {
		if err := c.Validate(); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %w", name, err))
			return
		}
	}
	out := deltaEResponse{}
	for _, f := range labdip.Formulas() {
		out.Values = append(out.Values, deltaEValue{Code: f, Label: f.Label(), DeltaE: f.Difference(in.Standard, in.Sample)})
	}
	out.Components = labdip.Decompose(in.Standard, in.Sample)
	out.Words = out.Components.Describe()
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handlePutStandard(w http.ResponseWriter, r *http.Request) {
	var in labdip.Standard
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved labdip.Standard
	if err := s.store.Write(func(reg *labdip.Register) error {
		var err error
		saved, err = reg.PutStandard(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteStandard(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(reg *labdip.Register) error { return reg.DeleteStandard(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutRecipe(w http.ResponseWriter, r *http.Request) {
	var in labdip.Recipe
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved labdip.Recipe
	if err := s.store.Write(func(reg *labdip.Register) error {
		var err error
		saved, err = reg.PutRecipe(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteRecipe(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(reg *labdip.Register) error { return reg.DeleteRecipe(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handleAddSubmission(w http.ResponseWriter, r *http.Request) {
	var in labdip.Submission
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved labdip.Submission
	if err := s.store.Write(func(reg *labdip.Register) error {
		var err error
		saved, err = reg.AddSubmission(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type readingsRequest struct {
	ID       string           `json:"id"`
	Readings []labdip.Reading `json:"readings"`
}

func (s *Server) handleReadings(w http.ResponseWriter, r *http.Request) {
	var in readingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved labdip.Submission
	if err := s.store.Write(func(reg *labdip.Register) error {
		var err error
		saved, err = reg.SetReadings(in.ID, in.Readings)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type actionRequest struct {
	ID     string        `json:"id"`
	Action labdip.Action `json:"action"`
	On     labdip.Date   `json:"on"`
	Note   string        `json:"note"`
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	var in actionRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved labdip.Submission
	if err := s.store.Write(func(reg *labdip.Register) error {
		var err error
		saved, err = reg.Transition(in.ID, in.Action, in.On, in.Note)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in labdip.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Company = strings.TrimSpace(in.Company)
	if err := labdip.ValidateSettings(in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *labdip.Register) error {
		reg.Settings = in
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// ---------- plumbing ----------

func (s *Server) asOf(r *http.Request) (labdip.Date, error) {
	d, err := labdip.ParseDate(r.URL.Query().Get("asOf"))
	if err != nil {
		return "", err
	}
	if d.Zero() {
		return s.today(), nil
	}
	return d, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
