package labdip

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// safeCell stops a spreadsheet from running a cell as a formula: a buyer
// comment that begins "=" or "+" is text, not an instruction. A plain
// number such as -1 is left alone.
func safeCell(s string) string {
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return s
	}
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeAll(w io.Writer, header []string, rows [][]string) error {
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		for i := range row {
			row[i] = safeCell(row[i])
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WriteBoardCSV writes the board, one standard per line.
func WriteBoardCSV(w io.Writer, rows []Row) error {
	header := []string{"standard", "buyer", "reference", "colour", "article", "received", "required_by",
		"stage", "rounds", "dips", "days_with_buyer", "chase", "late", "days_left", "last_comment",
		"approved_dip", "approved_recipe", "approved_on", "days_to_approval"}
	var lines [][]string
	for _, row := range rows {
		s := row.Standard
		daysLeft, daysTo := "", ""
		if row.HasDeadline {
			daysLeft = strconv.Itoa(row.DaysLeft)
		}
		if row.HasDaysToApproval {
			daysTo = strconv.Itoa(row.DaysToApproval)
		}
		waiting := ""
		if len(row.Pending) > 0 {
			waiting = strconv.Itoa(row.DaysWaiting)
		}
		lines = append(lines, []string{s.ID, s.Buyer, s.Reference, s.ColourName, s.Article,
			string(s.ReceivedOn), string(s.RequiredBy), string(row.Stage), strconv.Itoa(row.Rounds),
			strconv.Itoa(row.Dips), waiting, yesNo(row.Chase), yesNo(row.Late), daysLeft, row.LastComment,
			row.ApprovedDip, row.ApprovedCode, string(row.ApprovedOn), daysTo})
	}
	return writeAll(w, header, lines)
}

// WriteApprovedCSV writes the approved-shade register, one recipe line per
// row so a spreadsheet can filter by dye.
func WriteApprovedCSV(w io.Writer, shades []ApprovedShade) error {
	header := []string{"standard", "buyer", "reference", "colour", "article", "lab_dip", "round", "option",
		"approved_on", "recipe", "recipe_code", "dye_class", "liquor_ratio", "product", "amount", "unit",
		"compliance_ref", "delta_e", "formula", "buyer_comments"}
	var lines [][]string
	for _, a := range shades {
		de := ""
		if len(a.Evaluation.Results) > 0 {
			de = fmt.Sprintf("%.2f", a.Evaluation.Results[0].DeltaE)
		}
		base := []string{a.StandardID, a.Buyer, a.Reference, a.ColourName, a.Article, a.DipID,
			strconv.Itoa(a.Round), a.Option, string(a.ApprovedOn), a.RecipeID, a.RecipeCode, a.DyeClass, a.LiquorRatio}
		if len(a.Components) == 0 {
			lines = append(lines, append(append([]string{}, base...), "", "", "", "", de, string(a.Evaluation.Formula), a.Comments))
			continue
		}
		for _, c := range a.Components {
			lines = append(lines, append(append([]string{}, base...), c.Dye, c.Amount.String(), string(c.Unit),
				c.ComplianceRef, de, string(a.Evaluation.Formula), a.Comments))
		}
	}
	return writeAll(w, header, lines)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
