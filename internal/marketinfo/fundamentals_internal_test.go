package marketinfo

import (
	"testing"

	"tradecraft/internal/providers"
)

func fact(start, end string, v float64, fy int, fp, filed, accn string) providers.Fact {
	return providers.Fact{Start: start, End: end, Value: v, FY: fy, FP: fp, Filed: filed, Accn: accn, Form: "10-Q"}
}

// A year recast in a later filing (a business sold) isn't less its quarters as first reported: the fourth quarter
// is the year as first reported less the quarters as first reported, from the day after the third ends.
func TestAFourthQuarterAfterARecast(t *testing.T) {
	facts := []providers.Fact{
		fact("2023-01-01", "2023-03-31", 100, 2023, "Q1", "2023-05-01", "q1"),
		fact("2023-04-01", "2023-06-30", 100, 2023, "Q2", "2023-08-01", "q2"),
		fact("2023-07-01", "2023-09-30", 100, 2023, "Q3", "2023-11-01", "q3"),
		fact("2023-01-01", "2023-12-31", 400, 2023, "FY", "2024-02-20", "k23"),
		fact("2023-01-01", "2023-12-31", 320, 2025, "FY", "2025-02-20", "k25"), // recast
		fact("2024-01-01", "2024-12-31", 330, 2025, "FY", "2025-02-20", "k25"),
		fact("2025-01-01", "2025-12-31", 340, 2025, "FY", "2025-02-20", "k25"),
	}
	fq, fy := secSeries(facts, false)
	var q4 *secPoint
	for i := range fq {
		if fq[i].Label == "Q4 FY2023" {
			q4 = &fq[i]
		}
	}
	if q4 == nil || q4.Value != 100 || q4.Start != "2023-10-01" || !q4.Derived {
		t.Errorf("Q4: %+v in %+v", q4, fq)
	}
	if fy[0].Value != 320 {
		t.Errorf("the year's own figure is its latest: %+v", fy[0])
	}
}

// A sixteen-week first quarter (Kroger's 16, 12, 12, 12) is a quarter.
func TestALongFirstQuarter(t *testing.T) {
	facts := []providers.Fact{
		fact("2024-02-04", "2024-05-25", 160, 2024, "Q1", "2024-06-20", "q1"),
		fact("2024-05-26", "2024-08-17", 120, 2024, "Q2", "2024-09-12", "q2"),
		fact("2024-08-18", "2024-11-09", 120, 2024, "Q3", "2024-12-05", "q3"),
		fact("2024-02-04", "2025-02-01", 520, 2024, "FY", "2025-04-01", "k"),
	}
	fq, _ := secSeries(facts, false)
	if len(fq) != 4 || fq[0].Label != "Q1 FY2024" || fq[3].Value != 120 {
		t.Errorf("%+v", fq)
	}
}

// A company's first 10-K (after its listing) has the year before as a comparative, under the 10-K's own fiscal
// year: that year is labelled its own, not the 10-K's.
func TestAComparativeInAFirstReportKeepsItsOwnYear(t *testing.T) {
	facts := []providers.Fact{
		fact("2023-01-01", "2023-12-31", 90, 2024, "FY", "2025-03-01", "k24"),
		fact("2024-01-01", "2024-12-31", 100, 2024, "FY", "2025-03-01", "k24"),
	}
	_, fy := secSeries(facts, false)
	if len(fy) != 2 || fy[0].Label != "FY2023" || fy[1].Label != "FY2024" {
		t.Errorf("%+v", fy)
	}
}
