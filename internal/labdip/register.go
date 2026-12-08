package labdip

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Reading is one CIELAB measurement under a named illuminant/observer, such
// as "D65/10" or "TL84/10". The tool does not convert between illuminants: a
// target and a sample are compared only when they were read under the same
// one.
type Reading struct {
	Illuminant string `json:"illuminant"`
	Lab
}

// Settings are the owner's own defaults.
type Settings struct {
	Company string `json:"company"`
	// DefaultFormula and DefaultTolerance seed a new colour standard. They are
	// a starting point; the buyer's colour manual decides.
	DefaultFormula   Formula `json:"defaultFormula"`
	DefaultTolerance float64 `json:"defaultTolerance"`
	// ResponseDays is how long a dip may sit with the buyer before the board
	// flags it for a chase. The tool's own convention.
	ResponseDays int `json:"responseDays"`
}

// Defaults. Every one is editable in the interface.
const (
	DefaultFormula      = CMC21
	DefaultTolerance    = 1.0
	DefaultResponseDays = 7
	maxTolerance        = 20.0
)

// DefaultSettings are used for a new register.
func DefaultSettings() Settings {
	return Settings{DefaultFormula: DefaultFormula, DefaultTolerance: DefaultTolerance, ResponseDays: DefaultResponseDays}
}

// Standard is one buyer colour reference: a Pantone number, the buyer's own
// swatch code, or a physical standard, with the target readings and the pass
// tolerance the buyer works to.
type Standard struct {
	ID         string    `json:"id"`
	Buyer      string    `json:"buyer"`
	Reference  string    `json:"reference"`
	ColourName string    `json:"colourName"`
	Article    string    `json:"article"`
	ReceivedOn Date      `json:"receivedOn"`
	RequiredBy Date      `json:"requiredBy"`
	Targets    []Reading `json:"targets"`
	Formula    Formula   `json:"formula"`
	Tolerance  float64   `json:"tolerance"`
	// RequireChemDecl marks a buyer who wants a chemical-compliance reference
	// (an OEKO-TEX or ZDHC MRSL document the owner holds) against every dye.
	RequireChemDecl bool   `json:"requireChemDecl"`
	Notes           string `json:"notes"`
}

// Unit is the basis a recipe quantity is weighed on.
type Unit string

const (
	PercentOWF Unit = "%owf" // per cent on weight of fabric — dyes
	GramsPerL  Unit = "g/L"  // grams per litre of liquor — auxiliaries, salt, alkali
)

// Component is one line of a dye recipe.
type Component struct {
	Dye    string `json:"dye"`
	Amount Amount `json:"amount"`
	Unit   Unit   `json:"unit"`
	// ComplianceRef is where the owner keeps the supplier's compliance
	// document for this product — free text; the tool checks nothing.
	ComplianceRef string `json:"complianceRef"`
}

// Recipe is a trial dye recipe made against one standard. A correction is a
// new recipe whose ParentID is the one it corrects, so the whole path from
// first trial to approved shade stays on record.
type Recipe struct {
	ID          string      `json:"id"`
	StandardID  string      `json:"standardId"`
	Code        string      `json:"code"`
	ParentID    string      `json:"parentId"`
	DyeClass    string      `json:"dyeClass"`
	LiquorRatio string      `json:"liquorRatio"`
	Process     string      `json:"process"`
	MadeOn      Date        `json:"madeOn"`
	Components  []Component `json:"components"`
	Notes       string      `json:"notes"`
}

// Status is where a lab dip stands.
type Status string

const (
	Draft     Status = "draft"     // dyed, not yet sent
	Sent      Status = "sent"      // with the buyer
	Approved  Status = "approved"  // the buyer accepted this shade
	Rejected  Status = "rejected"  // the buyer turned it down, with comments
	Cancelled Status = "cancelled" // withdrawn before a decision
)

// Event is one line of a lab dip's history.
type Event struct {
	On     Date   `json:"on"`
	Action string `json:"action"`
	Note   string `json:"note"`
}

// Submission is one lab dip: a recipe dyed on the buyer's quality, labelled
// with a round and an option letter, sent to the buyer and decided on.
type Submission struct {
	ID         string    `json:"id"`
	StandardID string    `json:"standardId"`
	RecipeID   string    `json:"recipeId"`
	Round      int       `json:"round"`
	Option     string    `json:"option"`
	Status     Status    `json:"status"`
	SentOn     Date      `json:"sentOn"`
	Courier    string    `json:"courier"`
	DecidedOn  Date      `json:"decidedOn"`
	Comments   string    `json:"comments"`
	Readings   []Reading `json:"readings"`
	History    []Event   `json:"history"`
}

// Register is everything the tool stores.
type Register struct {
	Settings    Settings       `json:"settings"`
	Standards   []Standard     `json:"standards"`
	Recipes     []Recipe       `json:"recipes"`
	Submissions []Submission   `json:"submissions"`
	Counters    map[string]int `json:"counters"`
}

// New is an empty register.
func New() *Register {
	r := &Register{Settings: DefaultSettings()}
	r.Normalise()
	return r
}

// Normalise fills anything a hand-edited or older file left out.
func (r *Register) Normalise() {
	if r.Standards == nil {
		r.Standards = []Standard{}
	}
	if r.Recipes == nil {
		r.Recipes = []Recipe{}
	}
	if r.Submissions == nil {
		r.Submissions = []Submission{}
	}
	if r.Counters == nil {
		r.Counters = map[string]int{}
	}
	if _, err := ParseFormula(string(r.Settings.DefaultFormula)); err != nil {
		r.Settings.DefaultFormula = DefaultFormula
	}
	if r.Settings.DefaultTolerance <= 0 || r.Settings.DefaultTolerance > maxTolerance {
		r.Settings.DefaultTolerance = DefaultTolerance
	}
	if r.Settings.ResponseDays <= 0 {
		r.Settings.ResponseDays = DefaultResponseDays
	}
}

func (r *Register) newID(prefix string) string {
	r.Counters[prefix]++
	return fmt.Sprintf("%s-%04d", prefix, r.Counters[prefix])
}

// ValidateSettings checks settings before they are saved.
func ValidateSettings(s Settings) error {
	if _, err := ParseFormula(string(s.DefaultFormula)); err != nil {
		return err
	}
	if err := checkTolerance(s.DefaultTolerance); err != nil {
		return err
	}
	if s.ResponseDays < 1 || s.ResponseDays > 365 {
		return fmt.Errorf("the buyer response window must be 1 to 365 days")
	}
	return nil
}

func checkTolerance(t float64) error {
	if math.IsNaN(t) || t <= 0 || t > maxTolerance {
		return fmt.Errorf("a tolerance must be above 0 and at most %.0f ΔE", maxTolerance)
	}
	return nil
}

// ---------- lookups ----------

// Standard finds a standard by id.
func (r *Register) Standard(id string) (*Standard, bool) {
	for i := range r.Standards {
		if r.Standards[i].ID == id {
			return &r.Standards[i], true
		}
	}
	return nil, false
}

// Recipe finds a recipe by id.
func (r *Register) Recipe(id string) (*Recipe, bool) {
	for i := range r.Recipes {
		if r.Recipes[i].ID == id {
			return &r.Recipes[i], true
		}
	}
	return nil, false
}

// Submission finds a lab dip by id.
func (r *Register) Submission(id string) (*Submission, bool) {
	for i := range r.Submissions {
		if r.Submissions[i].ID == id {
			return &r.Submissions[i], true
		}
	}
	return nil, false
}

// SubmissionsFor lists a standard's lab dips in the order they were logged.
func (r *Register) SubmissionsFor(standardID string) []Submission {
	var out []Submission
	for _, s := range r.Submissions {
		if s.StandardID == standardID {
			out = append(out, s)
		}
	}
	return out
}

// ---------- standards ----------

func cleanReadings(in []Reading, what string) ([]Reading, error) {
	out := make([]Reading, 0, len(in))
	seen := map[string]bool{}
	for _, rd := range in {
		rd.Illuminant = strings.TrimSpace(rd.Illuminant)
		if rd.Illuminant == "" {
			return nil, fmt.Errorf("every %s reading needs an illuminant, such as D65/10", what)
		}
		key := strings.ToUpper(rd.Illuminant)
		if seen[key] {
			return nil, fmt.Errorf("%s has two readings under %s", what, rd.Illuminant)
		}
		seen[key] = true
		if err := rd.Lab.Validate(); err != nil {
			return nil, fmt.Errorf("%s reading under %s: %w", what, rd.Illuminant, err)
		}
		out = append(out, rd)
	}
	return out, nil
}

// PutStandard adds a standard (empty ID) or replaces the one with that ID.
func (r *Register) PutStandard(in Standard) (Standard, error) {
	in.Buyer = strings.TrimSpace(in.Buyer)
	in.Reference = strings.TrimSpace(in.Reference)
	in.ColourName = strings.TrimSpace(in.ColourName)
	in.Article = strings.TrimSpace(in.Article)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Buyer == "" {
		return Standard{}, errors.New("a colour standard needs the buyer's name")
	}
	if in.Reference == "" {
		return Standard{}, errors.New("a colour standard needs its reference — the Pantone number or the buyer's swatch code")
	}
	var err error
	if in.ReceivedOn, err = ParseDate(string(in.ReceivedOn)); err != nil {
		return Standard{}, err
	}
	if in.RequiredBy, err = ParseDate(string(in.RequiredBy)); err != nil {
		return Standard{}, err
	}
	if !in.ReceivedOn.Zero() && !in.RequiredBy.Zero() && in.RequiredBy.Before(in.ReceivedOn) {
		return Standard{}, fmt.Errorf("required by %s is before the standard was received on %s", in.RequiredBy, in.ReceivedOn)
	}
	if in.Formula == "" {
		in.Formula = r.Settings.DefaultFormula
	}
	if in.Formula, err = ParseFormula(string(in.Formula)); err != nil {
		return Standard{}, err
	}
	if in.Tolerance == 0 {
		in.Tolerance = r.Settings.DefaultTolerance
	}
	if err := checkTolerance(in.Tolerance); err != nil {
		return Standard{}, err
	}
	if in.Targets, err = cleanReadings(in.Targets, "the standard"); err != nil {
		return Standard{}, err
	}
	for _, other := range r.Standards {
		if other.ID != in.ID && strings.EqualFold(other.Buyer, in.Buyer) &&
			strings.EqualFold(other.Reference, in.Reference) && strings.EqualFold(other.Article, in.Article) {
			return Standard{}, fmt.Errorf("%s already has %s on %q as %s", in.Buyer, in.Reference, in.Article, other.ID)
		}
	}

	if in.ID == "" {
		in.ID = r.newID("STD")
		r.Standards = append(r.Standards, in)
		return in, nil
	}
	existing, ok := r.Standard(in.ID)
	if !ok {
		return Standard{}, fmt.Errorf("there is no standard %s", in.ID)
	}
	*existing = in
	return in, nil
}

// DeleteStandard removes a standard and its recipes. A standard that has had
// a lab dip logged against it is part of the record and cannot be deleted.
func (r *Register) DeleteStandard(id string) error {
	if _, ok := r.Standard(id); !ok {
		return fmt.Errorf("there is no standard %s", id)
	}
	if subs := r.SubmissionsFor(id); len(subs) > 0 {
		return fmt.Errorf("%s has %d lab dip(s) on record and cannot be deleted", id, len(subs))
	}
	r.Standards = removeWhere(r.Standards, func(s Standard) bool { return s.ID == id })
	r.Recipes = removeWhere(r.Recipes, func(rc Recipe) bool { return rc.StandardID == id })
	return nil
}

func removeWhere[T any](in []T, drop func(T) bool) []T {
	out := in[:0]
	for _, v := range in {
		if !drop(v) {
			out = append(out, v)
		}
	}
	return out
}

// ---------- recipes ----------

// recipeLockedBy names the first lab dip that took this recipe to the buyer.
// What the buyer saw must stay what is on record.
func (r *Register) recipeLockedBy(recipeID string) (Submission, bool) {
	for _, s := range r.Submissions {
		if s.RecipeID == recipeID && s.Status != Draft && s.Status != Cancelled {
			return s, true
		}
	}
	return Submission{}, false
}

// PutRecipe adds a recipe (empty ID) or edits one that has not yet gone to
// the buyer.
func (r *Register) PutRecipe(in Recipe) (Recipe, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.DyeClass = strings.TrimSpace(in.DyeClass)
	in.LiquorRatio = strings.TrimSpace(in.LiquorRatio)
	in.Process = strings.TrimSpace(in.Process)
	in.Notes = strings.TrimSpace(in.Notes)
	in.ParentID = strings.TrimSpace(in.ParentID)
	if _, ok := r.Standard(in.StandardID); !ok {
		return Recipe{}, fmt.Errorf("there is no standard %q to make this recipe against", in.StandardID)
	}
	if in.Code == "" {
		return Recipe{}, errors.New("a recipe needs a code, such as the lab's batch or trial number")
	}
	var err error
	if in.MadeOn, err = ParseDate(string(in.MadeOn)); err != nil {
		return Recipe{}, err
	}
	if in.ParentID != "" {
		parent, ok := r.Recipe(in.ParentID)
		if !ok {
			return Recipe{}, fmt.Errorf("there is no recipe %s to correct", in.ParentID)
		}
		if parent.StandardID != in.StandardID {
			return Recipe{}, fmt.Errorf("%s was made for a different standard", in.ParentID)
		}
		if in.ID != "" && r.descendsFrom(in.ParentID, in.ID) {
			return Recipe{}, fmt.Errorf("%s cannot correct %s: that would make a loop", in.ID, in.ParentID)
		}
	}
	if len(in.Components) == 0 {
		return Recipe{}, errors.New("a recipe needs at least one dye or chemical")
	}
	seen := map[string]bool{}
	for i := range in.Components {
		c := &in.Components[i]
		c.Dye = strings.TrimSpace(c.Dye)
		c.ComplianceRef = strings.TrimSpace(c.ComplianceRef)
		if c.Dye == "" {
			return Recipe{}, fmt.Errorf("line %d of the recipe has no product name", i+1)
		}
		if c.Unit == "" {
			c.Unit = PercentOWF
		}
		if c.Unit != PercentOWF && c.Unit != GramsPerL {
			return Recipe{}, fmt.Errorf("%s: unit %q is not %%owf or g/L", c.Dye, c.Unit)
		}
		if c.Amount <= 0 {
			return Recipe{}, fmt.Errorf("%s needs an amount above nought", c.Dye)
		}
		key := strings.ToLower(c.Dye) + "|" + string(c.Unit)
		if seen[key] {
			return Recipe{}, fmt.Errorf("%s appears twice in %s", c.Dye, c.Unit)
		}
		seen[key] = true
	}
	for _, other := range r.Recipes {
		if other.ID != in.ID && other.StandardID == in.StandardID && strings.EqualFold(other.Code, in.Code) {
			return Recipe{}, fmt.Errorf("recipe code %s is already used for this standard (%s)", in.Code, other.ID)
		}
	}

	if in.ID == "" {
		in.ID = r.newID("RCP")
		r.Recipes = append(r.Recipes, in)
		return in, nil
	}
	existing, ok := r.Recipe(in.ID)
	if !ok {
		return Recipe{}, fmt.Errorf("there is no recipe %s", in.ID)
	}
	if existing.StandardID != in.StandardID {
		return Recipe{}, errors.New("a recipe cannot move to a different standard")
	}
	if sub, locked := r.recipeLockedBy(in.ID); locked {
		return Recipe{}, fmt.Errorf("%s went to the buyer on lab dip %s and is now on record — log the change as a correction (a new recipe from this one)", in.ID, sub.ID)
	}
	*existing = in
	return in, nil
}

// descendsFrom reports whether recipe id has ancestor among its parents.
func (r *Register) descendsFrom(id, ancestor string) bool {
	for steps := 0; id != "" && steps <= len(r.Recipes); steps++ {
		if id == ancestor {
			return true
		}
		rc, ok := r.Recipe(id)
		if !ok {
			return false
		}
		id = rc.ParentID
	}
	return false
}

// DeleteRecipe removes a recipe nothing depends on.
func (r *Register) DeleteRecipe(id string) error {
	if _, ok := r.Recipe(id); !ok {
		return fmt.Errorf("there is no recipe %s", id)
	}
	for _, s := range r.Submissions {
		if s.RecipeID == id {
			return fmt.Errorf("%s was dyed as lab dip %s and cannot be deleted", id, s.ID)
		}
	}
	for _, rc := range r.Recipes {
		if rc.ParentID == id {
			return fmt.Errorf("%s is corrected by %s and cannot be deleted", id, rc.ID)
		}
	}
	r.Recipes = removeWhere(r.Recipes, func(rc Recipe) bool { return rc.ID == id })
	return nil
}

// Lineage is the chain of recipes from the first trial to id, oldest first.
func (r *Register) Lineage(id string) []Recipe {
	var chain []Recipe
	for steps := 0; id != "" && steps <= len(r.Recipes); steps++ {
		rc, ok := r.Recipe(id)
		if !ok {
			break
		}
		chain = append([]Recipe{*rc}, chain...)
		id = rc.ParentID
	}
	return chain
}

// ---------- lab dips ----------

// nextRound is the round a new dip for the standard belongs to: the current
// round while any dip in it is still undecided, the next one once every dip
// in it has been rejected or withdrawn.
func (r *Register) nextRound(standardID string) int {
	maxRound, open := 0, false
	for _, s := range r.SubmissionsFor(standardID) {
		if s.Round > maxRound {
			maxRound, open = s.Round, false
		}
		if s.Round == maxRound && (s.Status == Draft || s.Status == Sent) {
			open = true
		}
	}
	if maxRound == 0 {
		return 1
	}
	if open {
		return maxRound
	}
	return maxRound + 1
}

// nextOption is the first option letter not yet used in the round: A, B, C…
func (r *Register) nextOption(standardID string, round int) string {
	used := map[string]bool{}
	for _, s := range r.SubmissionsFor(standardID) {
		if s.Round == round {
			used[strings.ToUpper(s.Option)] = true
		}
	}
	for c := 'A'; c <= 'Z'; c++ {
		if !used[string(c)] {
			return string(c)
		}
	}
	return fmt.Sprintf("X%d", len(used)+1)
}

// AddSubmission logs a new lab dip as a draft. If SentOn is given it is
// recorded as sent on that day in the same step.
func (r *Register) AddSubmission(in Submission) (Submission, error) {
	std, ok := r.Standard(in.StandardID)
	if !ok {
		return Submission{}, fmt.Errorf("there is no standard %q", in.StandardID)
	}
	rc, ok := r.Recipe(in.RecipeID)
	if !ok || rc.StandardID != std.ID {
		return Submission{}, fmt.Errorf("recipe %q is not one of %s's recipes", in.RecipeID, std.ID)
	}
	if in.Round < 0 || in.Round > 99 {
		return Submission{}, errors.New("a round must be between 1 and 99")
	}
	if in.Round == 0 {
		in.Round = r.nextRound(std.ID)
	}
	in.Option = strings.ToUpper(strings.TrimSpace(in.Option))
	if in.Option == "" {
		in.Option = r.nextOption(std.ID, in.Round)
	}
	if len(in.Option) > 4 {
		return Submission{}, errors.New("an option label is a letter or two, such as A or B2")
	}
	for _, s := range r.SubmissionsFor(std.ID) {
		if s.Round == in.Round && s.Option == in.Option {
			return Submission{}, fmt.Errorf("round %d option %s is already %s", in.Round, in.Option, s.ID)
		}
	}
	var err error
	if in.Readings, err = cleanReadings(in.Readings, "the lab dip"); err != nil {
		return Submission{}, err
	}
	sentOn, err := ParseDate(string(in.SentOn))
	if err != nil {
		return Submission{}, err
	}
	courier := strings.TrimSpace(in.Courier)

	sub := Submission{
		StandardID: std.ID, RecipeID: rc.ID, Round: in.Round, Option: in.Option,
		Status: Draft, Readings: in.Readings, Comments: strings.TrimSpace(in.Comments), History: []Event{},
	}
	if !sentOn.Zero() {
		if err := r.checkSend(&sub, sentOn); err != nil {
			return Submission{}, err
		}
		sub.Status, sub.SentOn, sub.Courier = Sent, sentOn, courier
		sub.History = append(sub.History, Event{On: sentOn, Action: "sent", Note: courier})
	}
	sub.ID = r.newID("LD")
	r.Submissions = append(r.Submissions, sub)
	return sub, nil
}

// SetReadings records the spectrophotometer readings of a dip. They can be
// added at any stage: the lab often measures after the dip has gone.
func (r *Register) SetReadings(id string, readings []Reading) (Submission, error) {
	sub, ok := r.Submission(id)
	if !ok {
		return Submission{}, fmt.Errorf("there is no lab dip %s", id)
	}
	cleaned, err := cleanReadings(readings, "the lab dip")
	if err != nil {
		return Submission{}, err
	}
	sub.Readings = cleaned
	return *sub, nil
}

func (r *Register) checkSend(sub *Submission, on Date) error {
	std, _ := r.Standard(sub.StandardID)
	if std != nil && !std.ReceivedOn.Zero() && on.Before(std.ReceivedOn) {
		return fmt.Errorf("sent on %s is before the standard was received on %s", on, std.ReceivedOn)
	}
	return nil
}

// Action is a move in a lab dip's life.
type Action string

const (
	ActSend    Action = "send"
	ActApprove Action = "approve"
	ActReject  Action = "reject"
	ActCancel  Action = "cancel"
	ActReopen  Action = "reopen"
)

// Transition moves a lab dip on. The rules:
//   - send: a draft goes to the buyer on a date, with an optional courier note.
//   - approve: a sent dip is accepted, on or after the day it was sent. A
//     standard can have one approved dip at a time.
//   - reject: a sent dip is turned down; the buyer's comments are required,
//     because they are what the next correction is made against.
//   - cancel: a draft or sent dip is withdrawn.
//   - reopen: an approval or rejection recorded in error goes back to "sent";
//     the reason is required and the old decision stays in the history.
func (r *Register) Transition(id string, act Action, on Date, note string) (Submission, error) {
	sub, ok := r.Submission(id)
	if !ok {
		return Submission{}, fmt.Errorf("there is no lab dip %s", id)
	}
	on, err := ParseDate(string(on))
	if err != nil {
		return Submission{}, err
	}
	if on.Zero() {
		return Submission{}, errors.New("give the date this happened")
	}
	note = strings.TrimSpace(note)
	wrong := func() error {
		return fmt.Errorf("%s is %s and cannot be %s", sub.ID, sub.Status, pastTense(act))
	}
	notBeforeSent := func() error {
		if on.Before(sub.SentOn) {
			return fmt.Errorf("%s was sent on %s; a decision cannot be dated %s", sub.ID, sub.SentOn, on)
		}
		return nil
	}

	switch act {
	case ActSend:
		if sub.Status != Draft {
			return Submission{}, wrong()
		}
		if err := r.checkSend(sub, on); err != nil {
			return Submission{}, err
		}
		sub.Status, sub.SentOn, sub.Courier = Sent, on, note
	case ActApprove:
		if sub.Status != Sent {
			return Submission{}, wrong()
		}
		if err := notBeforeSent(); err != nil {
			return Submission{}, err
		}
		for _, other := range r.SubmissionsFor(sub.StandardID) {
			if other.ID != sub.ID && other.Status == Approved {
				return Submission{}, fmt.Errorf("%s is already approved for this standard — reopen it first if the buyer changed their mind", other.ID)
			}
		}
		sub.Status, sub.DecidedOn = Approved, on
		if note != "" {
			sub.Comments = note
		}
	case ActReject:
		if sub.Status != Sent {
			return Submission{}, wrong()
		}
		if err := notBeforeSent(); err != nil {
			return Submission{}, err
		}
		if note == "" {
			return Submission{}, errors.New("record the buyer's comments — the next correction is made against them")
		}
		sub.Status, sub.DecidedOn, sub.Comments = Rejected, on, note
	case ActCancel:
		if sub.Status != Draft && sub.Status != Sent {
			return Submission{}, wrong()
		}
		sub.Status = Cancelled
	case ActReopen:
		if sub.Status != Approved && sub.Status != Rejected {
			return Submission{}, wrong()
		}
		if note == "" {
			return Submission{}, errors.New("say why the decision is being reopened")
		}
		if err := notBeforeSent(); err != nil {
			return Submission{}, err
		}
		sub.Status, sub.DecidedOn = Sent, ""
	default:
		return Submission{}, fmt.Errorf("%q is not an action: use send, approve, reject, cancel or reopen", act)
	}
	sub.History = append(sub.History, Event{On: on, Action: pastTense(act), Note: note})
	return *sub, nil
}

func pastTense(a Action) string {
	switch a {
	case ActSend:
		return "sent"
	case ActApprove:
		return "approved"
	case ActReject:
		return "rejected"
	case ActCancel:
		return "cancelled"
	case ActReopen:
		return "reopened"
	}
	return string(a)
}
