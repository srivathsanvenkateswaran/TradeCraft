package sessions

import (
	"strings"
	"time"
)

// The tables below are read from each exchange's own published list. Beside each: the address, the day it
// was read, and what could not be read. A maintainer adds the next year from the same address (see
// docs/data-sources.md, "Holidays: how to update them each year") and adds the year to Calendar.Years only
// when the exchange has published the whole of it.

var (
	us     = newUS()
	nse    = newNSE()
	bse    = newBSE()
	cme    = newCME()
	lse    = newLSE()
	xetra  = newXetra()
	tokyo  = newTokyo()
	forex  = newForex()
	crypto = &spec{id: "CRYPTO", always: true}
)

// loc loads a zone from the embedded database; a name that is not in it is a bug in this file.
func loc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic("sessions: " + err.Error())
	}
	return l
}

// lines turns "2026-12-25 Christmas Day" lines into a map.
func lines(s string) map[string]string {
	m := map[string]string{}
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		d, name, _ := strings.Cut(ln, " ")
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			panic("sessions: bad date " + d)
		}
		m[d] = name
	}
	return m
}

// weekdays sets the same segments for Monday to Friday.
func weekdays(g ...seg) (w [7][]seg) {
	for d := time.Monday; d <= time.Friday; d++ {
		w[d] = g
	}
	return w
}

// specialDays gives each date of lines the same segments, with the date's own name.
func specialDays(m map[string][]seg, names map[string]string, ls string, g ...seg) {
	for d, n := range lines(ls) {
		m[d] = g
		names[d] = n
	}
}

// ---- New York: NYSE and Nasdaq ----------------------------------------------------------------------

// Holidays and early closes, 2025 to 2027:
//
//	2025: https://ir.theice.com/press/news-details/2022/NYSE-Group-Announces-2023-2024-and-2025-Holiday-and-Early-Closings-Calendar/default.aspx
//	      (NYSE Group's announcement, read 2026-12-15). The closure of 2025-01-09 (the national day of
//	      mourning for President Carter) is not on that page: it is from a search result that cites the
//	      NYSE's own notice, which was not read in full.
//	2026 and 2027: https://www.nyse.com/trade/hours-calendars (read 2026-12-15; the page lists 2026 to 2028).
//
// Nasdaq's own page (nasdaq.com/market-activity/stock-market-holiday-schedule) did not answer when read;
// Nasdaq follows the NYSE's days. Hours: 04:00 to 09:30, 09:30 to 16:00 and 16:00 to 20:00 New York are
// Nasdaq's and the plan's. NYSE's own page names 07:00 for its early session and 20:00 for its late one.
// On an early close day the late session ends at 17:00 (the ICE announcement's "5:00 p.m.").
func newUS() *spec {
	pre, reg, post := seg{hm(4, 0), hm(9, 30), PreMarket}, seg{hm(9, 30), hm(16, 0), Open}, seg{hm(16, 0), hm(20, 0), PostMarket}
	s := &spec{id: "US", tz: "America/New_York", loc: loc("America/New_York"), extended: true,
		week:    weekdays(pre, reg, post),
		special: map[string][]seg{}, names: map[string]string{},
		holidays: lines(`
2025-01-01 New Year's Day
2025-01-09 National Day of Mourning
2025-01-20 Martin Luther King, Jr. Day
2025-02-17 Washington's Birthday
2025-04-18 Good Friday
2025-05-26 Memorial Day
2025-06-19 Juneteenth
2025-07-04 Independence Day
2025-09-01 Labor Day
2025-11-27 Thanksgiving Day
2025-12-25 Christmas Day
2026-01-01 New Year's Day
2026-01-19 Martin Luther King, Jr. Day
2026-02-16 Washington's Birthday
2026-04-03 Good Friday
2026-05-25 Memorial Day
2026-06-19 Juneteenth
2026-07-03 Independence Day (observed)
2026-09-07 Labor Day
2026-11-26 Thanksgiving Day
2026-12-25 Christmas Day
2027-01-01 New Year's Day
2027-01-18 Martin Luther King, Jr. Day
2027-02-15 Washington's Birthday
2027-03-26 Good Friday
2027-05-31 Memorial Day
2027-06-18 Juneteenth (observed)
2027-07-05 Independence Day (observed)
2027-09-06 Labor Day
2027-11-25 Thanksgiving Day
2027-12-24 Christmas Day (observed)`),
		cal: Calendar{Years: []int{2025, 2026, 2027},
			Source: "https://www.nyse.com/trade/hours-calendars; 2025: https://ir.theice.com/press/news-details/2022/NYSE-Group-Announces-2023-2024-and-2025-Holiday-and-Early-Closings-Calendar/default.aspx",
			Read:   "2026-12-15"},
	}
	specialDays(s.special, s.names, `
2025-07-03 Early close
2025-11-28 Early close
2025-12-24 Early close
2026-11-27 Early close
2026-12-24 Early close
2027-11-26 Early close`,
		pre, seg{hm(9, 30), hm(13, 0), Open}, seg{hm(13, 0), hm(17, 0), PostMarket})
	return s
}

// ---- India: NSE and BSE -----------------------------------------------------------------------------

// NSE's circulars, read 2026-12-15:
//
//	2025: https://nsearchives.nseindia.com/content/circulars/CMTR65587.pdf (NSE/CMTR/65587, 13 Dec 2024)
//	2026: https://nsearchives.nseindia.com/content/circulars/CMTR71775.pdf (NSE/CMTR/71775, 12 Dec 2025), and
//	      https://nsearchives.nseindia.com/content/circulars/CMTR72260.pdf (12 Jan 2026) adds 2026-01-15, the
//	      Maharashtra municipal election.
//	Muhurat 2026-11-08 (a Sunday): https://nsearchives.nseindia.com/content/circulars/CMTR76941.pdf: pre-open
//	      14:05 to 14:20, normal market from 14:20 to 15:30 (securities in the closing auction close at 15:15,
//	      the rest at 15:30; 15:30 is used).
//	Muhurat 2025-10-21: normal market 13:45 to 14:45 (NSE's F&O circular FAOP70320, read through a search
//	      result, not opened in full).
//	Hours: pre-open 09:00, normal market 09:15 to 15:30 (the mock-session schedule of
//	      https://nsearchives.nseindia.com/content/circulars/CMTR73057.pdf). Its closing session of 15:40 to
//	      16:00 is not modelled: it is not a trading session a chart shows.
//
// 2027 is not published as of the day read: NSE issues the next year's list in December (the 2026 one is
// dated 12 December 2025), and a search on 2026-12-15 found none. 2027 is therefore not in Years.
func newNSE() *spec {
	s := &spec{id: "NSE", tz: "Asia/Kolkata", loc: loc("Asia/Kolkata"),
		week:    weekdays(seg{hm(9, 0), hm(9, 15), PreMarket}, seg{hm(9, 15), hm(15, 30), Open}),
		special: map[string][]seg{}, names: map[string]string{},
		holidays: lines(`
2025-02-26 Mahashivratri
2025-03-14 Holi
2025-03-31 Id-Ul-Fitr (Ramadan Eid)
2025-04-10 Shri Mahavir Jayanti
2025-04-14 Dr. Baba Saheb Ambedkar Jayanti
2025-04-18 Good Friday
2025-05-01 Maharashtra Day
2025-08-15 Independence Day
2025-08-27 Ganesh Chaturthi
2025-10-02 Mahatma Gandhi Jayanti/Dussehra
2025-10-21 Diwali Laxmi Pujan
2025-10-22 Diwali-Balipratipada
2025-11-05 Prakash Gurpurb Sri Guru Nanak Dev
2025-12-25 Christmas
2026-01-15 Municipal Corporation Election in Maharashtra
2026-01-26 Republic Day
2026-03-03 Holi
2026-03-26 Shri Ram Navami
2026-03-31 Shri Mahavir Jayanti
2026-04-03 Good Friday
2026-04-14 Dr. Baba Saheb Ambedkar Jayanti
2026-05-01 Maharashtra Day
2026-05-28 Bakri Id
2026-06-26 Muharram
2026-09-14 Ganesh Chaturthi
2026-10-02 Mahatma Gandhi Jayanti
2026-10-20 Dussehra
2026-11-10 Diwali-Balipratipada
2026-11-24 Prakash Gurpurb Sri Guru Nanak Dev
2026-12-25 Christmas`),
		cal: Calendar{Years: []int{2025, 2026},
			Source: "https://nsearchives.nseindia.com/content/circulars/CMTR65587.pdf; https://nsearchives.nseindia.com/content/circulars/CMTR71775.pdf; https://nsearchives.nseindia.com/content/circulars/CMTR72260.pdf",
			Read:   "2026-12-15"},
	}
	s.special["2025-10-21"] = []seg{{hm(13, 45), hm(14, 45), Open}}
	s.names["2025-10-21"] = "Diwali Muhurat trading"
	s.special["2026-11-08"] = []seg{{hm(14, 5), hm(14, 20), PreMarket}, {hm(14, 20), hm(15, 30), Open}}
	s.names["2026-11-08"] = "Diwali Muhurat trading"
	return s
}

// BSE: its hours are NSE's (09:15 to 15:30, pre-open from 09:00), but that is not read from BSE: its
// notices (bseindia.com/static/markets/marketinfo/listholi) answered 403 to an automated read, and the
// circular's text was not available elsewhere. It has no holiday table, so it answers from the regular
// week with Known false. Its days are usually NSE's, which is not a reason to copy them.
func newBSE() *spec {
	return &spec{id: "BSE", tz: "Asia/Kolkata", loc: loc("Asia/Kolkata"),
		week: weekdays(seg{hm(9, 0), hm(9, 15), PreMarket}, seg{hm(9, 15), hm(15, 30), Open})}
}

// ---- CME Globex -------------------------------------------------------------------------------------

// CME: Sunday 17:00 to Friday 16:00 Central, with a break from 16:00 to 17:00 each day (equity index
// futures, 18:00 to 17:00 New York with the break at 17:00). CME's own pages (cmegroup.com/trading-hours,
// the holiday calendar and the contract specifications) did not answer when read, so the week is from
// search results that quote them (read 2026-12-15) and the holiday days are not in the package at all: the
// answer is Known false. CME's holidays differ by product, and its early closes are announced about two
// weeks ahead.
func newCME() *spec {
	s := &spec{id: "CME", tz: "America/Chicago", loc: loc("America/Chicago")}
	day := []seg{{0, hm(16, 0), Open}, {hm(17, 0), hm(24, 0), Open}}
	for d := time.Monday; d <= time.Thursday; d++ {
		s.week[d] = day
	}
	s.week[time.Friday] = []seg{{0, hm(16, 0), Open}}
	s.week[time.Sunday] = []seg{{hm(17, 0), hm(24, 0), Open}}
	return s
}

// ---- London, Frankfurt, Tokyo ------------------------------------------------------------------------

// LSE: https://www.londonstockexchange.com/equities-trading/business-days, read 2026-12-15. The page lists
// the days from today on (to 2028), so 2025 and the rest of 2026 are not on it: only the dates it gives for
// December 2026 are here, and 2026 is not in Years. 2027 is complete. Early closing days: "Markets closing
// process commences from 12:30 London time". The page has no hours (it points to a business parameters
// spreadsheet); 08:00 to 16:30 is the continuous session as the exchange's trading guides give it (found
// through search), and the auctions around it (07:50 and 16:30 to 16:35) are not modelled.
func newLSE() *spec {
	s := &spec{id: "LSE", tz: "Europe/London", loc: loc("Europe/London"),
		week:    weekdays(seg{hm(8, 0), hm(16, 30), Open}),
		special: map[string][]seg{}, names: map[string]string{},
		holidays: lines(`
2026-12-25 Christmas Day
2026-12-28 Boxing Day (substitute)
2027-01-01 New Year's Day
2027-03-26 Good Friday
2027-03-29 Easter Monday
2027-05-03 Early May Bank Holiday
2027-05-31 Spring Bank Holiday
2027-08-30 Summer Bank Holiday
2027-12-27 Christmas Day (substitute)
2027-12-28 Boxing Day (substitute)`),
		cal: Calendar{Years: []int{2027},
			Source: "https://www.londonstockexchange.com/equities-trading/business-days", Read: "2026-12-15"},
	}
	specialDays(s.special, s.names, `
2026-12-24 Christmas half day
2026-12-31 New Year's half day
2027-12-24 Christmas half day
2027-12-31 New Year's half day`, seg{hm(8, 0), hm(12, 30), Open})
	return s
}

// Xetra: https://www.cashmarket.deutsche-boerse.com/cash-en/trading/trading-calendar-and-trading-hours, read
// 2026-12-15. It lists 2027 (Christmas Eve and New Year's Eve have no trading; Saturday and Sunday holidays are
// left out) and says "Trading on Xetra takes place from Mondays to Fridays from 9 until 17:30 CET". The 2026
// and 2025 lists are not on the page (it links a PDF that was not read), so only 2027 is in Years. Of 2026
// the page says that the last trading day is Wednesday 30 December with an early close, with no hour: not
// used.
func newXetra() *spec {
	return &spec{id: "XETRA", tz: "Europe/Berlin", loc: loc("Europe/Berlin"),
		week: weekdays(seg{hm(9, 0), hm(17, 30), Open}),
		holidays: lines(`
2027-01-01 New Year's Day
2027-03-26 Good Friday
2027-03-29 Easter Monday
2027-12-24 Christmas Eve
2027-12-31 New Year's Eve`),
		cal: Calendar{Years: []int{2027},
			Source: "https://www.cashmarket.deutsche-boerse.com/cash-en/trading/trading-calendar-and-trading-hours", Read: "2026-12-15"},
	}
}

// Tokyo: hours 09:00 to 11:30 and 12:30 to 15:30 are from a search result quoting
// https://www.jpx.co.jp/english/equities/trading/domestic/01.html (read 2026-12-15); the pages answered 403 to a
// direct read, so no holiday list was read and Known is false.
func newTokyo() *spec {
	return &spec{id: "TSE", tz: "Asia/Tokyo", loc: loc("Asia/Tokyo"),
		week: weekdays(seg{hm(9, 0), hm(11, 30), Open}, seg{hm(12, 30), hm(15, 30), Open})}
}

// ---- Forex ------------------------------------------------------------------------------------------

// Forex is open from Sunday 17:00 to Friday 17:00 New York time, as the project's brief gives it; there is no
// exchange to read it from, and brokers differ on the holidays.
func newForex() *spec {
	s := &spec{id: "FX", tz: "America/New_York", loc: loc("America/New_York"), free: true}
	for d := time.Monday; d <= time.Thursday; d++ {
		s.week[d] = []seg{{0, hm(24, 0), Open}}
	}
	s.week[time.Friday] = []seg{{0, hm(17, 0), Open}}
	s.week[time.Sunday] = []seg{{hm(17, 0), hm(24, 0), Open}}
	return s
}
