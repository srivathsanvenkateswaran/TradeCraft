package sessions

import (
	"slices"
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
	asx    = newASX()
	forex  = newForex()
	crypto = &spec{id: "CRYPTO", tz: "UTC", loc: time.UTC, always: true}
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

// Holidays and early closes, 2025 to 2028:
//
//	2025: https://ir.theice.com/press/news-details/2022/NYSE-Group-Announces-2023-2024-and-2025-Holiday-and-Early-Closings-Calendar/default.aspx
//	      (NYSE Group's announcement, read 2026-12-15). The closure of 2025-01-09 (the national day of
//	      mourning for President Carter) is from ICE's release of the closure,
//	      https://ir.theice.com/press/news-details/2024/The-New-York-Stock-Exchange-Will-Close-Markets-on-January-9-to-Honor-the-Passing-of-Former-President-Jimmy-Carter-on-National-Day-of-Mourning/default.aspx
//	      (opened by the re-review).
//	2026 to 2028: https://www.nyse.com/trade/hours-calendars (read 2026-12-15 and 2026-12-16; the page lists 2026 to 2028).
//
// Nasdaq's own page (nasdaq.com/market-activity/stock-market-holiday-schedule) did not answer when read;
// Nasdaq follows the NYSE's days. Hours: 04:00 to 09:30, 09:30 to 16:00 and 16:00 to 20:00 New York are
// Nasdaq's and the plan's. NYSE's own page names 07:00 for its early session and 20:00 for its late one.
// On an early close day the late session ends at 17:00 (the ICE announcement's "5:00 p.m.").
// The overnight session is left out: Nasdaq and NYSE Arca began trading 21:00 to 04:00 New York on Sunday
// 2026-12-06 (NYSE's hours page lists it for Arca; Nasdaq's is defined in SEC release 34-104563), and this table
// says Closed from 20:00 to 04:00. When it is added: no overnight session the evening before a holiday; it
// resumes at 21:00 on the holiday, or on the Sunday when the holiday is a Friday; and the trade date starts at
// 21:00 the evening before.
//
// Final price: the closing auctions are at the close itself, 16:00 for the NYSE and Arca
// (https://www.nyse.com/trade/hours-calendars, read 2026-12-15) and for Nasdaq's closing cross, 13:00 on an early close
// (https://www.nasdaqtrader.com/TraderNews.aspx?id=ETA2026-69, read 2026-12-15). NYSE's page doesn't give its
// auction's time on an early close.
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
2027-12-24 Christmas Day (observed)
2028-01-17 Martin Luther King, Jr. Day
2028-02-21 Washington's Birthday
2028-04-14 Good Friday
2028-05-29 Memorial Day
2028-06-19 Juneteenth
2028-07-04 Independence Day
2028-09-04 Labor Day
2028-11-23 Thanksgiving Day
2028-12-25 Christmas Day`),
		cal: Calendar{Years: []int{2025, 2026, 2027, 2028},
			Source: "https://www.nyse.com/trade/hours-calendars; 2025: https://ir.theice.com/press/news-details/2022/NYSE-Group-Announces-2023-2024-and-2025-Holiday-and-Early-Closings-Calendar/default.aspx",
			Read:   "2026-12-15"},
	}
	specialDays(s.special, s.names, `
2025-07-03 Early close
2025-11-28 Early close
2025-12-24 Early close
2026-11-27 Early close
2026-12-24 Early close
2027-11-26 Early close
2028-07-03 Early close
2028-11-24 Early close`,
		pre, seg{hm(9, 30), hm(13, 0), Open}, seg{hm(13, 0), hm(17, 0), PostMarket})
	return s
}

// ---- India: NSE and BSE -----------------------------------------------------------------------------

// indiaFinal is when NSE's and BSE's closing auctions have made their price, after the 15:30 of the tables.
//
//	From 2026-08-03, 15:35: SEBI's circular of 2026-01-16 for all stock exchanges, para. 4.2 and 6.1, has the session from
//	      15:15 to 15:35 with the matching from 15:30 (https://www.sebi.gov.in/sebi_data/attachdocs/jan-2026/1768576287344.pdf,
//	      read 2026-12-15). Only stocks with derivatives were in it; the others' last price was at 15:30.
//	From 2026-12-07, 15:40: NSE's FAQ updated 2026-11-06
//	      (https://nsearchives.nseindia.com/web/mediaattachment/2026-11/FAQs_for_CM_and_FO_FOR_CAS_2.0_20261109152618.pdf),
//	      seen through a search index only on 2026-12-15, as the site didn't answer. BSE's notice wasn't found, so that
//	      BSE moved on the same day to the same time is unconfirmed.
//	Muhurat, 2026-11-08: the five minutes of that season are taken for it; the auction's end that day is unconfirmed.
var indiaFinal = []finalPrice{{"2026-08-03", 5}, {"2026-12-07", 10}}

// NSE's circulars, read 2026-12-15:
//
//	2025: https://nsearchives.nseindia.com/content/circulars/CMTR65587.pdf (NSE/CMTR/65587, 13 Dec 2024)
//	2026: https://nsearchives.nseindia.com/content/circulars/CMTR71775.pdf (NSE/CMTR/71775, 12 Dec 2025), and
//	      https://nsearchives.nseindia.com/content/circulars/CMTR72260.pdf (12 Jan 2026) adds 2026-01-15, the
//	      Maharashtra municipal election.
//	Muhurat 2026-11-08 (a Sunday): https://nsearchives.nseindia.com/content/circulars/CMTR76941.pdf: pre-open
//	      14:05 to 14:20, normal market from 14:20 to 15:30 (securities in the closing auction close at 15:15,
//	      the rest at 15:30; 15:30 is used).
//	Muhurat 2025-10-21: https://nsearchives.nseindia.com/content/circulars/CMTR70319.pdf (NSE/CMTR/70319): pre-open 13:30
//	      to 13:45, normal market 13:45 to 14:45. The Budget sessions of 2025-02-01 and 2026-02-01 are set below.
//	Hours: pre-open 09:00, normal market 09:15 to 15:30 (the mock-session schedule of
//	      https://nsearchives.nseindia.com/content/circulars/CMTR73057.pdf). The closing auction and the
//	      post-close session are not modelled. From 2026-08-03 F&O stocks stopped continuous trading at 15:15, with the
//	      auction to 15:35; from 2026-12-07 all stocks trade to 15:30, the auction runs 15:30 to 15:40 and the post-close
//	      session 15:50 to 16:00 (NSE's FAQ updated 2026-11-06, BSE notice 20261117-35 and SEBI's circular of
//	      2026-10-15, all seen through a search index only). 15:30 is the end of continuous trading today.
//
// 2027 is not published as of the day read: NSE issues the next year's list in December (the 2026 one is
// dated 12 December 2025), and a search on 2026-12-15 found none. 2027 is therefore not in Years.
//
// Final price: indiaFinal.
func newNSE() *spec {
	s := &spec{id: "NSE", tz: "Asia/Kolkata", loc: loc("Asia/Kolkata"), final: indiaFinal,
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
	// 2025-10-21: https://nsearchives.nseindia.com/content/circulars/CMTR70319.pdf (NSE/CMTR/70319): pre-open 13:30
	// to 13:45, normal market 13:45 to 14:45.
	s.special["2025-10-21"] = []seg{{hm(13, 30), hm(13, 45), PreMarket}, {hm(13, 45), hm(14, 45), Open}}
	s.names["2025-10-21"] = "Diwali Muhurat trading"
	// The Union Budget is presented on a Saturday or a Sunday and the market sits for it, "as per the standard
	// market timings": pre-open 09:00, normal market 09:15 to 15:30.
	//   2025-02-01 (Saturday): https://nsearchives.nseindia.com/content/circulars/CMTR65729.pdf (NSE/CMTR/65729)
	//   2026-02-01 (Sunday):   https://nsearchives.nseindia.com/content/circulars/CMTR72349.pdf (NSE/CMTR/72349)
	for _, d := range []string{"2025-02-01", "2026-02-01"} {
		s.special[d] = []seg{{hm(9, 0), hm(9, 15), PreMarket}, {hm(9, 15), hm(15, 30), Open}}
		s.names[d] = "Union Budget session"
	}
	s.special["2026-11-08"] = []seg{{hm(14, 5), hm(14, 20), PreMarket}, {hm(14, 20), hm(15, 30), Open}}
	s.names["2026-11-08"] = "Diwali Muhurat trading"
	return s
}

// BSE: its hours, 09:00 pre-open and 09:15 to 15:30, are from its Equity Master Circular, seen through a search
// index only. BSE's own pages (bseindia.com/static/markets/marketinfo/listholi) answered 403 to an automated
// read and were not read. Through a search index three things were seen: BSE's 16 holidays of 2026 (the same days
// as NSE's), a Budget Sunday notice for 2026-02-01 (notice 20260116-33), and the date of the Diwali Muhurat
// session, 2026-11-08. Nobody saw BSE's hours for Muhurat (its notice 20261019-9 is where to look), so the Muhurat
// rows are NSE's and that day is marked unsure. The rows are NSE's 2026 list, on the footing that BSE's two
// lists are the same; 2026 counts as covered on that footing. 2025 is not covered: only six of its dates were
// seen. Someone should open BSE's page once in a browser and compare it with NSE's 2026 rows.
func newBSE() *spec {
	n := newNSE()
	s := &spec{id: "BSE", tz: "Asia/Kolkata", loc: loc("Asia/Kolkata"), final: indiaFinal,
		week:    weekdays(seg{hm(9, 0), hm(9, 15), PreMarket}, seg{hm(9, 15), hm(15, 30), Open}),
		special: map[string][]seg{}, names: map[string]string{}, holidays: map[string]string{},
		unsure: map[string]bool{"2026-11-08": true}, // Muhurat: BSE's hours were not seen
		cal: Calendar{Years: []int{2026},
			Source: "BSE's list of 2026, seen only through a search index; the rows are NSE's (see NSE's source)", Read: "2026-12-15"},
	}
	for d, name := range n.holidays {
		if strings.HasPrefix(d, "2026-") {
			s.holidays[d] = name
		}
	}
	for _, d := range []string{"2026-02-01", "2026-11-08"} { // the Budget Sunday and Muhurat
		s.special[d] = n.special[d]
		s.names[d] = n.names[d]
	}
	return s
}

// ---- CME Globex -------------------------------------------------------------------------------------

// CME: Sunday 17:00 to Friday 16:00 Central, with a break from 16:00 to 17:00 each day (equity index futures,
// 18:00 to 17:00 New York; gold and silver have the same week). CME's own pages (cmegroup.com/trading-hours, the
// holiday calendar and the contract specifications) did not answer when read, so the week is from search
// results that quote them (read 2026-12-15 and 2026-12-16).
//
// CME has no holiday table here. CME decides the hours of a holiday by product and announces them about two
// weeks ahead, and the only page found that lists them by product is a broker's, which this package doesn't
// take dates from. So CME is Unknown (Known false) on its likely holidays: every day within one of a US market
// holiday or early close of the NYSE table, and 24 December to 2 January, and on every day of a year the NYSE
// table does not cover. Elsewhere it answers from the regular week. To fill it in, a person copies from
// https://www.cmegroup.com/trading-hours (see docs/data-sources.md): for each holiday its halt and reopening
// times in Central, as `special` days, and adds the year to Years.
func newCME() *spec {
	s := &spec{id: "CME", tz: "America/Chicago", loc: loc("America/Chicago"), anchor: hm(17, 0)}
	day := []seg{{0, hm(16, 0), Open}, {hm(17, 0), hm(24, 0), Open}}
	for d := time.Monday; d <= time.Thursday; d++ {
		s.week[d] = day
	}
	s.week[time.Friday] = []seg{{0, hm(16, 0), Open}}
	s.week[time.Sunday] = []seg{{hm(17, 0), hm(24, 0), Open}}
	s.knownFn = func(l time.Time) bool {
		if !slices.Contains(us.cal.Years, l.Year()) {
			return false
		}
		if (l.Month() == time.December && l.Day() >= 24) || (l.Month() == time.January && l.Day() <= 2) {
			return false
		}
		for off := -1; off <= 1; off++ {
			k := l.AddDate(0, 0, off).Format(time.DateOnly)
			if _, hol := us.holidays[k]; hol {
				return false
			}
			if _, early := us.special[k]; early {
				return false
			}
		}
		return true
	}
	return s
}

// ---- London, Frankfurt, Tokyo, Sydney -------------------------------------------------------------

// LSE, read 2026-12-16. 2027 and 2028 and the days of December 2026 are from
// https://www.londonstockexchange.com/equities-trading/business-days (it lists the days from today on).
// 2025: https://docs.londonstockexchange.com/sites/default/files/documents/lse-turquoise-calendar-2025.pdf and
// 2026: https://www.lseg.com/content/dam/lseg/en_us/documents/londonstockexchange-backup/turquoise-trading-calendar-2026.pdf,
// the London Stock Exchange column (the second; 1 is closed, 2 is early). Early closing days: "Markets closing
// process commences from 12:30 London time". The pages have no hours; 08:00 to 16:30 is the continuous
// session as LSEG's LSE 24 release gives it, and the auctions around it (07:50 and 16:30 to 16:35) are
// left out.
//
// Final price: 16:36. The exchange's guide MIT201, issue 15.9
// (https://www.lseg.com/content/dam/lseg/en_us/documents/londonstockexchange-backup/mit201-guide-to-the-trading-system.pdf,
// read 2026-12-15), names 16:35 for the closing auction of SETSqx and says that a random period comes before every
// uncrossing (7.2.1). That SETS's is at 16:35 too and the period at most 30 seconds were seen through a search index
// only. A price monitoring extension can make it later. 12:36 on a half day is by analogy, and unconfirmed.
func newLSE() *spec {
	s := &spec{id: "LSE", tz: "Europe/London", loc: loc("Europe/London"), final: []finalPrice{{"", 6}},
		week:    weekdays(seg{hm(8, 0), hm(16, 30), Open}),
		special: map[string][]seg{}, names: map[string]string{},
		holidays: lines(`
2025-01-01 New Year's Day
2025-04-18 Good Friday
2025-04-21 Easter Monday
2025-05-05 Early May Bank Holiday
2025-05-26 Spring Bank Holiday
2025-08-25 Summer Bank Holiday
2025-12-25 Christmas Day
2025-12-26 Boxing Day
2026-01-01 New Year's Day
2026-04-03 Good Friday
2026-04-06 Easter Monday
2026-05-04 Early May Bank Holiday
2026-05-25 Spring Bank Holiday
2026-08-31 Summer Bank Holiday
2026-12-25 Christmas Day
2026-12-28 Boxing Day (substitute)
2027-01-01 New Year's Day
2027-03-26 Good Friday
2027-03-29 Easter Monday
2027-05-03 Early May Bank Holiday
2027-05-31 Spring Bank Holiday
2027-08-30 Summer Bank Holiday
2027-12-27 Christmas Day (substitute)
2027-12-28 Boxing Day (substitute)
2028-01-03 New Year's Day (substitute)
2028-04-14 Good Friday
2028-04-17 Easter Monday
2028-05-01 Early May Bank Holiday
2028-05-29 Spring Bank Holiday
2028-08-28 Summer Bank Holiday
2028-12-25 Christmas Day
2028-12-26 Boxing Day
2029-01-01 New Year's Day`),
		cal: Calendar{Years: []int{2025, 2026, 2027, 2028},
			Source: "https://www.londonstockexchange.com/equities-trading/business-days; 2025: https://docs.londonstockexchange.com/sites/default/files/documents/lse-turquoise-calendar-2025.pdf; 2026: https://www.lseg.com/content/dam/lseg/en_us/documents/londonstockexchange-backup/turquoise-trading-calendar-2026.pdf",
			Read:   "2026-12-16"},
	}
	specialDays(s.special, s.names, `
2025-12-24 Christmas half day
2025-12-31 New Year's half day
2026-12-24 Christmas half day
2026-12-31 New Year's half day
2027-12-24 Christmas half day
2027-12-31 New Year's half day
2028-12-22 Christmas half day
2028-12-29 New Year's half day`, seg{hm(8, 0), hm(12, 30), Open})
	return s
}

// Xetra, read 2026-12-16: "Trading on Xetra takes place from Mondays to Fridays from 9 until 17:30 CET"
// (https://www.cashmarket.deutsche-boerse.com/cash-en/trading/trading-calendar-and-trading-hours, which lists 2027:
// Christmas Eve and New Year's Eve have no trading; Saturday and Sunday holidays are left out). 2025 and 2026 are
// the trading calendars of the exchange (xetra-trading-calendar-2025.pdf, deutsche-boerse-trading-calendar-2026.pdf
// under https://www.cashmarket.deutsche-boerse.com/resource/blob/). The last trading day of the year is short:
// 30 December 2025 and 2026 (the "Final trading session" notices) run to a closing auction call at 14:00, so
// continuous trading is 09:00 to 14:00. For 2027-12-30 the page says that the hours may differ and a circular
// will follow, so that day is not confirmed.
//
// Final price: 17:36. The closing auction's call begins at 17:30 and its price is at 17:35
// (https://cashmarket.deutsche-boerse.com/resource/blob/250890/43c50e657b0ff5fb58132fbf6e063517/data/trading-parameters-xetra.pdf,
// read 2026-12-15), which is the earliest, as the end is random
// (https://cashmarket.deutsche-boerse.com/cash-en/trading/Xetra/continuous-trading-with-auctions/auctionschedule, read
// 2026-12-15). On the last trading day it is "no earlier than 2.05 p.m." (the notice for 2026). The pages don't say how
// long the random end is: the minute for it is unconfirmed, and a volatility interruption can make it later.
func newXetra() *spec {
	s := &spec{id: "XETRA", tz: "Europe/Berlin", loc: loc("Europe/Berlin"), final: []finalPrice{{"", 6}},
		week:    weekdays(seg{hm(9, 0), hm(17, 30), Open}),
		special: map[string][]seg{}, names: map[string]string{},
		holidays: lines(`
2025-01-01 New Year's Day
2025-04-18 Good Friday
2025-04-21 Easter Monday
2025-05-01 Labour Day
2025-12-24 Christmas Eve
2025-12-25 Christmas Day
2025-12-26 Boxing Day
2025-12-31 New Year's Eve
2026-01-01 New Year's Day
2026-04-03 Good Friday
2026-04-06 Easter Monday
2026-05-01 Labour Day
2026-12-24 Christmas Eve
2026-12-25 Christmas Day
2026-12-31 New Year's Eve
2027-01-01 New Year's Day
2027-03-26 Good Friday
2027-03-29 Easter Monday
2027-12-24 Christmas Eve
2027-12-31 New Year's Eve`),
		unsure: map[string]bool{"2027-12-30": true},
		cal: Calendar{Years: []int{2025, 2026, 2027},
			Source: "https://www.cashmarket.deutsche-boerse.com/cash-en/trading/trading-calendar-and-trading-hours; https://www.cashmarket.deutsche-boerse.com/resource/blob/4302124/bc43304f7bdce4d4fe4f38eb2bd79d00/data/xetra-trading-calendar-2025.pdf; https://www.cashmarket.deutsche-boerse.com/resource/blob/4481276/1b643791fcb4d60bdd7f25efad3f4626/data/deutsche-boerse-trading-calendar-2026.pdf; final days: https://www.cashmarket.deutsche-boerse.com/resource/blob/5673886/22764993c4b1617c5f465186066344e6/data/Final%20trading%20session%202026.pdf",
			Read:   "2026-12-16"},
	}
	specialDays(s.special, s.names, `
2025-12-30 Final trading session
2026-12-30 Final trading session`, seg{hm(9, 0), hm(14, 0), Open})
	return s
}

// Tokyo: the hours, 09:00 to 11:30 and 12:30 to 15:30, are from JPX's release of 2024-11-05 on the 15:30 close and
// its 2023 release, and the rule that the Exchange is shut on Saturdays, Sundays, national holidays, 1 to 3
// January and 31 December is from JPX's calendar page: all of these seen through a search index only, not
// read from JPX's own pages. Those were opened once, on 2026-12-15, with a browser's user agent after the site had
// refused an automated read, and none of the dates rests on that. The national holidays of 2025 to 2027 are the Cabinet Office's, opened:
// https://www8.cao.go.jp/chosei/shukujitsu/syukujitsu.csv (2025 to 2027) and
// https://www8.cao.go.jp/chosei/shukujitsu/gaiyou.html (2026 and 2027). The rule applied to those dates gives
// the rows below; weekends are left out.
//
// Final price: with the session's end, 15:30. Orders are collected from 15:25 and the closing auction is at 15:30, by
// JPX's releases seen through a search index only (2026-12-15: its site refuses an automated read), so it is
// unconfirmed.
func newTokyo() *spec {
	return &spec{id: "TSE", tz: "Asia/Tokyo", loc: loc("Asia/Tokyo"),
		week: weekdays(seg{hm(9, 0), hm(11, 30), Open}, seg{hm(12, 30), hm(15, 30), Open}),
		holidays: lines(`
2025-01-01 New Year's Day
2025-01-02 Market Holiday
2025-01-03 Market Holiday
2025-01-13 Coming of Age Day
2025-02-11 National Foundation Day
2025-02-24 Emperor's Birthday (substitute)
2025-03-20 Vernal Equinox Day
2025-04-29 Showa Day
2025-05-05 Children's Day
2025-05-06 Greenery Day (substitute)
2025-07-21 Marine Day
2025-08-11 Mountain Day
2025-09-15 Respect for the Aged Day
2025-09-23 Autumnal Equinox Day
2025-10-13 Sports Day
2025-11-03 Culture Day
2025-11-24 Labor Thanksgiving Day (substitute)
2025-12-31 Market Holiday
2026-01-01 New Year's Day
2026-01-02 Market Holiday
2026-01-12 Coming of Age Day
2026-02-11 National Foundation Day
2026-02-23 Emperor's Birthday
2026-03-20 Vernal Equinox Day
2026-04-29 Showa Day
2026-05-04 Greenery Day
2026-05-05 Children's Day
2026-05-06 Constitution Memorial Day (substitute)
2026-07-20 Marine Day
2026-08-11 Mountain Day
2026-09-21 Respect for the Aged Day
2026-09-22 National Holiday
2026-09-23 Autumnal Equinox Day
2026-10-12 Sports Day
2026-11-03 Culture Day
2026-11-23 Labor Thanksgiving Day
2026-12-31 Market Holiday
2027-01-01 New Year's Day
2027-01-11 Coming of Age Day
2027-02-11 National Foundation Day
2027-02-23 Emperor's Birthday
2027-03-22 Vernal Equinox Day (substitute)
2027-04-29 Showa Day
2027-05-03 Constitution Memorial Day
2027-05-04 Greenery Day
2027-05-05 Children's Day
2027-07-19 Marine Day
2027-08-11 Mountain Day
2027-09-20 Respect for the Aged Day
2027-09-23 Autumnal Equinox Day
2027-10-11 Sports Day
2027-11-03 Culture Day
2027-11-23 Labor Thanksgiving Day
2027-12-31 Market Holiday`),
		cal: Calendar{Years: []int{2025, 2026, 2027},
			Source: "https://www8.cao.go.jp/chosei/shukujitsu/syukujitsu.csv and https://www8.cao.go.jp/chosei/shukujitsu/gaiyou.html (national holidays); JPX's rule and hours seen through a search index only",
			Read:   "2026-12-16"},
	}
}

// Final price on ASX: the closing auction is "between 16:10:00 (randomised 30 seconds) to 16:11:00", on the page named
// below, and 14:10 to 14:11 on the early closes, in the schedule named below (both read 2026-12-15).
//
// ASX, read 2026-12-16: normal trading 10:00 to 16:00 Sydney ("from 09:59:45 (randomised 15 seconds) to
// 16:00:00"; the pre-open from 07:00 and the closing auction from 16:10 are not modelled), at
// https://www.asx.com.au/markets/market-resources/trading-hours-calendar/cash-market-trading-hours. Closed days
// of 2026 and 2027 from its /trading-calendar page, those of 2025 from ASX's settlement calendar
// (https://www.asx.com.au/content/dam/asx/markets/market-resources/t2-settlement-calendar-2025.pdf). The last
// business days before Christmas and of the year are early closes. For 2025 the notice
// https://asxonline.com/content/asxonline/public/notices/2025/november/1402.25.11.html says "trading hours on
// Wednesday 24 December and Wednesday 31 December will be shortened", and its attachment
// https://asxonline.com/content/dam/asxonline/public/notices/2025/november/asx-trade-xmas.pdf (the schedule for
// "Christmas Eve and New Year's Eve (2025/2026)") has equities open from 09:59:45, Pre_CSPA at 14:00:00 and the
// closing auction at 14:10:00, so continuous trading ends at 14:00. The calendar page's "normal trading ceases at
// 14:10" is the auction. 2026-12-24 and 2026-12-31 use the same schedule. ANZAC Day 2027-04-26 is a trading day.
func newASX() *spec {
	s := &spec{id: "ASX", tz: "Australia/Sydney", loc: loc("Australia/Sydney"), final: []finalPrice{{"", 11}},
		week:    weekdays(seg{hm(10, 0), hm(16, 0), Open}),
		special: map[string][]seg{}, names: map[string]string{},
		holidays: lines(`
2025-01-01 New Year's Day
2025-01-27 Australia Day
2025-04-18 Good Friday
2025-04-21 Easter Monday
2025-04-25 ANZAC Day
2025-06-09 King's Birthday
2025-12-25 Christmas Day
2025-12-26 Boxing Day
2026-01-01 New Year's Day
2026-01-26 Australia Day
2026-04-03 Good Friday
2026-04-06 Easter Monday
2026-06-08 King's Birthday
2026-12-25 Christmas Day
2026-12-28 Boxing Day (substitute)
2027-01-01 New Year's Day
2027-01-26 Australia Day
2027-03-26 Good Friday
2027-03-29 Easter Monday
2027-06-14 King's Birthday
2027-12-27 Christmas Day (substitute)
2027-12-28 Boxing Day (substitute)`),
		cal: Calendar{Years: []int{2025, 2026, 2027},
			Source: "https://www.asx.com.au/markets/market-resources/trading-hours-calendar/cash-market-trading-hours/trading-calendar; 2025: https://www.asx.com.au/content/dam/asx/markets/market-resources/t2-settlement-calendar-2025.pdf and https://asxonline.com/content/asxonline/public/notices/2025/november/1402.25.11.html",
			Read:   "2026-12-16"},
	}
	specialDays(s.special, s.names, `
2025-12-24 Early close
2025-12-31 Early close
2026-12-24 Early close
2026-12-31 Early close
2027-12-24 Early close
2027-12-31 Early close`, seg{hm(10, 0), hm(14, 0), Open})
	return s
}

// ---- Forex ------------------------------------------------------------------------------------------

// Forex is open from Sunday 17:00 to Friday 17:00 New York time, as the project's brief gives it; there is no
// exchange to read it from. Brokers differ on the holidays. OANDA's page
// (https://www.oanda.com/us-en/trading/holiday-trading-hours, read 2026-12-16) has forex close at 16:59 on 24
// and 31 December and open late at 17:05 on 25 December and 1 January (Eastern Time), and the same in 2026 with
// 25 December and 1 January 2027 "Closed"; that rule is applied in every year, and those two days are not
// Known: the answer there is Unknown, and the regular hours are the week's.
func newForex() *spec {
	s := &spec{id: "FX", tz: "America/New_York", loc: loc("America/New_York"), anchor: hm(17, 0)}
	for d := time.Monday; d <= time.Thursday; d++ {
		s.week[d] = []seg{{0, hm(24, 0), Open}}
	}
	s.week[time.Friday] = []seg{{0, hm(17, 0), Open}}
	s.week[time.Sunday] = []seg{{hm(17, 0), hm(24, 0), Open}}
	s.knownFn = func(l time.Time) bool {
		return !((l.Month() == time.December || l.Month() == time.January) && l.Day() == map[time.Month]int{time.December: 25, time.January: 1}[l.Month()])
	}
	s.dayFn = func(d time.Time, base []seg) []seg {
		isHoliday := func(x time.Time) bool { // 25 December or 1 January
			return (x.Month() == time.December && x.Day() == 25) || (x.Month() == time.January && x.Day() == 1)
		}
		var out []seg
		switch {
		case isHoliday(d.AddDate(0, 0, 1)): // the evening before: closes at 17:00, a Sunday's opening included
			for _, g := range base {
				if g.from < hm(17, 0) {
					out = append(out, seg{g.from, min(g.to, hm(17, 0)), g.st})
				}
			}
			return out
		case isHoliday(d) && d.Weekday() != time.Saturday && d.Weekday() != time.Sunday: // shut until 17:00
			for _, g := range base {
				if g.to > hm(17, 0) {
					out = append(out, seg{max(g.from, hm(17, 0)), g.to, g.st})
				}
			}
			return out
		}
		return base
	}
	return s
}
