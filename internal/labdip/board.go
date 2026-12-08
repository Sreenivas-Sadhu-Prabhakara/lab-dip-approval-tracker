package labdip

import (
	"sort"
	"strings"
)

// ---------- instrumental evaluation ----------

// ReadingResult compares one sample reading with the target under the same
// illuminant.
type ReadingResult struct {
	Illuminant string     `json:"illuminant"`
	Target     Lab        `json:"target"`
	Sample     Lab        `json:"sample"`
	DeltaE     float64    `json:"deltaE"`
	Pass       bool       `json:"pass"`
	Components Components `json:"components"`
	Words      []string   `json:"words"`
}

// Evaluation is the instrumental verdict on a lab dip. It is advice to the
// colourist, never the buyer's decision: buyers also judge visually in a
// light booth.
type Evaluation struct {
	Formula   Formula         `json:"formula"`
	Label     string          `json:"label"`
	Tolerance float64         `json:"tolerance"`
	Results   []ReadingResult `json:"results"`
	// Verdict is "pass" (every compared reading within tolerance), "fail"
	// (at least one outside) or "no data" (nothing to compare).
	Verdict string `json:"verdict"`
	// Metamerism is set when the dip passes under the standard's first
	// (primary) illuminant but fails under another — the classic sign of a
	// shade that will match in one light and not in the buyer's store.
	Metamerism bool `json:"metamerism"`
	// Unmatched lists sample readings with no target under that illuminant.
	Unmatched []string `json:"unmatched"`
}

// Evaluate compares a dip's readings with its standard's targets.
func Evaluate(std Standard, sub Submission) Evaluation {
	ev := Evaluation{Formula: std.Formula, Label: std.Formula.Label(), Tolerance: std.Tolerance,
		Results: []ReadingResult{}, Unmatched: []string{}, Verdict: "no data"}
	samples := map[string]Reading{}
	for _, rd := range sub.Readings {
		samples[strings.ToUpper(rd.Illuminant)] = rd
	}
	matched := map[string]bool{}
	primaryPass, otherFail := false, false
	for i, target := range std.Targets {
		key := strings.ToUpper(target.Illuminant)
		sample, ok := samples[key]
		if !ok {
			continue
		}
		matched[key] = true
		de := round2(std.Formula.Difference(target.Lab, sample.Lab))
		comp := Decompose(target.Lab, sample.Lab)
		res := ReadingResult{Illuminant: target.Illuminant, Target: target.Lab, Sample: sample.Lab,
			DeltaE: de, Pass: de <= std.Tolerance, Components: comp, Words: comp.Describe()}
		ev.Results = append(ev.Results, res)
		if i == 0 && res.Pass {
			primaryPass = true
		}
		if i > 0 && !res.Pass {
			otherFail = true
		}
	}
	for _, rd := range sub.Readings {
		if !matched[strings.ToUpper(rd.Illuminant)] {
			ev.Unmatched = append(ev.Unmatched, rd.Illuminant)
		}
	}
	if len(ev.Results) > 0 {
		ev.Verdict = "pass"
		for _, res := range ev.Results {
			if !res.Pass {
				ev.Verdict = "fail"
			}
		}
	}
	ev.Metamerism = primaryPass && otherFail
	return ev
}

// ---------- recipe corrections ----------

// Change is one line of the difference between a recipe and the one it
// corrects.
type Change struct {
	Dye  string `json:"dye"`
	Unit Unit   `json:"unit"`
	From Amount `json:"from"`
	To   Amount `json:"to"`
	// Kind is "added", "removed" or "changed".
	Kind string `json:"kind"`
}

// Diff lists what a correction changed from its parent, in the child's line
// order with removed lines last. Lines with the same amount are left out.
func Diff(parent, child Recipe) []Change {
	key := func(c Component) string { return strings.ToLower(c.Dye) + "|" + string(c.Unit) }
	before := map[string]Component{}
	for _, c := range parent.Components {
		before[key(c)] = c
	}
	out := []Change{}
	seen := map[string]bool{}
	for _, c := range child.Components {
		k := key(c)
		seen[k] = true
		old, ok := before[k]
		switch {
		case !ok:
			out = append(out, Change{Dye: c.Dye, Unit: c.Unit, To: c.Amount, Kind: "added"})
		case old.Amount != c.Amount:
			out = append(out, Change{Dye: c.Dye, Unit: c.Unit, From: old.Amount, To: c.Amount, Kind: "changed"})
		}
	}
	for _, c := range parent.Components {
		if !seen[key(c)] {
			out = append(out, Change{Dye: c.Dye, Unit: c.Unit, From: c.Amount, Kind: "removed"})
		}
	}
	return out
}

// TotalDye is the sum of the %owf lines — the depth of shade.
func TotalDye(rc Recipe) Amount {
	var total Amount
	for _, c := range rc.Components {
		if c.Unit == PercentOWF {
			total += c.Amount
		}
	}
	return total
}

// ComplianceGaps lists the recipe lines with no compliance reference recorded.
func ComplianceGaps(rc Recipe) []string {
	gaps := []string{}
	for _, c := range rc.Components {
		if c.ComplianceRef == "" {
			gaps = append(gaps, c.Dye)
		}
	}
	return gaps
}

// ---------- the board ----------

// Stage is where a colour standard stands overall.
type Stage string

const (
	StageNotStarted Stage = "not started"    // no dip logged
	StageInLab      Stage = "in lab"         // dips dyed, none sent
	StageAwaiting   Stage = "awaiting buyer" // at least one dip with the buyer
	StageCorrection Stage = "correction due" // every sent dip rejected
	StageApproved   Stage = "approved"       // one dip approved
)

// Row is one colour standard on the board.
type Row struct {
	Standard Standard `json:"standard"`
	Stage    Stage    `json:"stage"`
	Rounds   int      `json:"rounds"`
	Dips     int      `json:"dips"`
	// Pending are the dips with the buyer; DaysWaiting is the longest of
	// them, and Chase is set once it passes the response window.
	Pending     []string `json:"pending"`
	DaysWaiting int      `json:"daysWaiting"`
	Chase       bool     `json:"chase"`
	// LastComment is the buyer's most recent rejection comment.
	LastComment string `json:"lastComment"`
	// Approved* describe the accepted dip and the recipe it was dyed with.
	ApprovedDip       string `json:"approvedDip"`
	ApprovedRecipe    string `json:"approvedRecipe"`
	ApprovedCode      string `json:"approvedCode"`
	ApprovedOn        Date   `json:"approvedOn"`
	DaysToApproval    int    `json:"daysToApproval"`
	HasDaysToApproval bool   `json:"hasDaysToApproval"`
	// DaysLeft counts to RequiredBy; Late is set when an unapproved
	// standard has passed it.
	DaysLeft    int  `json:"daysLeft"`
	HasDeadline bool `json:"hasDeadline"`
	Late        bool `json:"late"`
	// ChemGaps counts recipe lines without a compliance reference on the
	// approved (or latest) recipe, for a buyer who requires them.
	ChemGaps int `json:"chemGaps"`
}

// Board builds a row per standard as of a day, most urgent first.
func (r *Register) Board(asOf Date) []Row {
	rows := make([]Row, 0, len(r.Standards))
	for _, std := range r.Standards {
		rows = append(rows, r.row(std, asOf))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if urgency(a) != urgency(b) {
			return urgency(a) < urgency(b)
		}
		if a.HasDeadline != b.HasDeadline {
			return a.HasDeadline
		}
		if a.DaysLeft != b.DaysLeft {
			return a.DaysLeft < b.DaysLeft
		}
		return a.Standard.ID < b.Standard.ID
	})
	return rows
}

func urgency(row Row) int {
	switch {
	case row.Late:
		return 0
	case row.Stage == StageCorrection:
		return 1
	case row.Chase:
		return 2
	case row.Stage == StageAwaiting:
		return 3
	case row.Stage == StageInLab:
		return 4
	case row.Stage == StageNotStarted:
		return 5
	}
	return 6
}

func (r *Register) row(std Standard, asOf Date) Row {
	row := Row{Standard: std, Stage: StageNotStarted, Pending: []string{}}
	var latestRecipe string
	var anyDraft, anySent bool
	var lastRejected Date
	for _, sub := range r.SubmissionsFor(std.ID) {
		if sub.Status == Cancelled {
			continue
		}
		row.Dips++
		if sub.Round > row.Rounds {
			row.Rounds = sub.Round
		}
		latestRecipe = sub.RecipeID
		switch sub.Status {
		case Draft:
			anyDraft = true
		case Sent:
			anySent = true
			row.Pending = append(row.Pending, sub.ID)
			if !sub.SentOn.Zero() {
				if d := sub.SentOn.DaysUntil(asOf); d > row.DaysWaiting {
					row.DaysWaiting = d
				}
			}
		case Rejected:
			if lastRejected.Zero() || !sub.DecidedOn.Before(lastRejected) {
				lastRejected, row.LastComment = sub.DecidedOn, sub.Comments
			}
		case Approved:
			row.ApprovedDip, row.ApprovedRecipe, row.ApprovedOn = sub.ID, sub.RecipeID, sub.DecidedOn
		}
	}

	switch {
	case row.ApprovedDip != "":
		row.Stage = StageApproved
		if rc, ok := r.Recipe(row.ApprovedRecipe); ok {
			row.ApprovedCode = rc.Code
		}
		if !std.ReceivedOn.Zero() {
			row.DaysToApproval, row.HasDaysToApproval = std.ReceivedOn.DaysUntil(row.ApprovedOn), true
		}
	case anySent:
		row.Stage = StageAwaiting
		row.Chase = row.DaysWaiting > r.Settings.ResponseDays
	case !lastRejected.Zero():
		row.Stage = StageCorrection
	case anyDraft:
		row.Stage = StageInLab
	}

	if !std.RequiredBy.Zero() && row.Stage != StageApproved {
		row.HasDeadline = true
		row.DaysLeft = asOf.DaysUntil(std.RequiredBy)
		row.Late = row.DaysLeft < 0
	}
	if std.RequireChemDecl {
		recipeID := row.ApprovedRecipe
		if recipeID == "" {
			recipeID = latestRecipe
		}
		if rc, ok := r.Recipe(recipeID); ok {
			row.ChemGaps = len(ComplianceGaps(*rc))
		}
	}
	return row
}

// Counts summarises the board.
type Counts struct {
	Total      int `json:"total"`
	Late       int `json:"late"`
	Correction int `json:"correction"`
	Awaiting   int `json:"awaiting"`
	Chase      int `json:"chase"`
	InLab      int `json:"inLab"`
	NotStarted int `json:"notStarted"`
	Approved   int `json:"approved"`
	// AvgRounds and AvgDays are over approved standards only, in hundredths
	// so the JSON carries an exact figure.
	AvgRoundsX100 int `json:"avgRoundsX100"`
	AvgDaysX100   int `json:"avgDaysX100"`
}

// Summarise counts a board.
func Summarise(rows []Row) Counts {
	c := Counts{Total: len(rows)}
	var rounds, days, withDays int
	for _, row := range rows {
		if row.Late {
			c.Late++
		}
		if row.Chase {
			c.Chase++
		}
		switch row.Stage {
		case StageCorrection:
			c.Correction++
		case StageAwaiting:
			c.Awaiting++
		case StageInLab:
			c.InLab++
		case StageNotStarted:
			c.NotStarted++
		case StageApproved:
			c.Approved++
			rounds += row.Rounds
			if row.HasDaysToApproval {
				days += row.DaysToApproval
				withDays++
			}
		}
	}
	if c.Approved > 0 {
		c.AvgRoundsX100 = (rounds*100 + c.Approved/2) / c.Approved
	}
	if withDays > 0 {
		c.AvgDaysX100 = (days*100 + withDays/2) / withDays
	}
	return c
}

// ---------- the approved-shade register ----------

// ApprovedShade is one line of the record the problem is about: which
// recipe the buyer approved, for which reference, when.
type ApprovedShade struct {
	StandardID  string      `json:"standardId"`
	Buyer       string      `json:"buyer"`
	Reference   string      `json:"reference"`
	ColourName  string      `json:"colourName"`
	Article     string      `json:"article"`
	DipID       string      `json:"dipId"`
	Round       int         `json:"round"`
	Option      string      `json:"option"`
	ApprovedOn  Date        `json:"approvedOn"`
	Comments    string      `json:"comments"`
	RecipeID    string      `json:"recipeId"`
	RecipeCode  string      `json:"recipeCode"`
	DyeClass    string      `json:"dyeClass"`
	LiquorRatio string      `json:"liquorRatio"`
	Process     string      `json:"process"`
	Components  []Component `json:"components"`
	TotalDye    Amount      `json:"totalDye"`
	Evaluation  Evaluation  `json:"evaluation"`
}

// Approved lists every approved shade, newest approval first.
func (r *Register) Approved() []ApprovedShade {
	out := []ApprovedShade{}
	for _, sub := range r.Submissions {
		if sub.Status != Approved {
			continue
		}
		std, ok := r.Standard(sub.StandardID)
		if !ok {
			continue
		}
		line := ApprovedShade{StandardID: std.ID, Buyer: std.Buyer, Reference: std.Reference,
			ColourName: std.ColourName, Article: std.Article, DipID: sub.ID, Round: sub.Round,
			Option: sub.Option, ApprovedOn: sub.DecidedOn, Comments: sub.Comments, RecipeID: sub.RecipeID,
			Components: []Component{}, Evaluation: Evaluate(*std, sub)}
		if rc, ok := r.Recipe(sub.RecipeID); ok {
			line.RecipeCode, line.DyeClass, line.LiquorRatio, line.Process = rc.Code, rc.DyeClass, rc.LiquorRatio, rc.Process
			line.Components = append(line.Components, rc.Components...)
			line.TotalDye = TotalDye(*rc)
		}
		out = append(out, line)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[j].ApprovedOn.Before(out[i].ApprovedOn) })
	return out
}
