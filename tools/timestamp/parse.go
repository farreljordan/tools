package timestamp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// jakarta is a fixed zone: Jakarta has been at UTC+7 with no daylight saving
// since 1964, and a fixed zone needs no time zone database on the machine.
var jakarta = time.FixedZone("WIB", 7*3600)

// reading is what a piece of text turned out to mean.
type reading struct {
	t time.Time
	// how says what was assumed, e.g. "Milliseconds".
	how string
	// err is set instead when the text could not be read.
	err string
}

const errUnknown = "Not a timestamp or date"

// read understands an epoch number, a date, or a longer text with one of
// those in it, such as a log line. Dates that name no zone are read in def.
func read(s string, def *time.Location) reading {
	s = strings.TrimSpace(s)
	whole := strings.TrimSpace(strings.Trim(s, "\"'`,;()[]{}<> \t"))
	r := readOne(whole, def)
	if r.err != errUnknown {
		return r
	}
	for _, re := range []*regexp.Regexp{dateInText, epochInText, objectIDInText} {
		for _, m := range re.FindAllString(s, 20) {
			if found := readOne(m, def); found.err != errUnknown {
				if found.err == "" {
					found.how = "Found " + m + " · " + found.how
				}
				return found
			}
		}
	}
	return r
}

func readOne(s string, def *time.Location) reading {
	if t, how, ok := readCompact(s, def); ok {
		return reading{t: t, how: how}
	}
	if t, how, ok := readEpoch(s); ok {
		return reading{t: t, how: how}
	}
	if objectIDRE.MatchString(s) {
		// A MongoDB ObjectId starts with the second it was created in.
		sec, _ := strconv.ParseInt(s[:8], 16, 64)
		return reading{t: time.Unix(sec, 0), how: "ObjectId creation time"}
	}
	if jacksonRE.MatchString(s) {
		return readJackson(s, def)
	}
	return readDate(s, def)
}

var (
	objectIDRE = regexp.MustCompile(`^[0-9a-fA-F]{24}$`)
	jacksonRE  = regexp.MustCompile(`^(?:19|20)\d\d(?:, ?\d{1,9}){2,6}$`)
)

// readJackson reads a LocalDateTime the way Java's Jackson writes it unless
// told otherwise: [2026,12,24,15,5,6,123000000], with trailing zeros left out.
func readJackson(s string, def *time.Location) reading {
	var n [7]int
	for i, f := range strings.Split(s, ",") {
		n[i], _ = strconv.Atoi(strings.TrimSpace(f))
	}
	return readDate(fmt.Sprintf("%d-%d-%d %d:%02d:%02d.%09d", n[0], n[1], n[2], n[3], n[4], n[5], n[6]), def)
}

var epochRE = regexp.MustCompile(`^([+-]?)(\d{1,19})(?:\.(\d+))?$`)

// readEpoch reads a count since 1970. The unit follows from the size: every
// moment from 1973 to 5138 has a distinct number of digits in each unit.
func readEpoch(s string) (time.Time, string, bool) {
	m := epochRE.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, "", false
	}
	n, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return time.Time{}, "", false
	}
	unit, how := int64(time.Second), "Seconds"
	switch {
	case n >= 1e17:
		unit, how = 1, "Nanoseconds"
	case n >= 1e14:
		unit, how = int64(time.Microsecond), "Microseconds"
	case n >= 1e11:
		unit, how = int64(time.Millisecond), "Milliseconds"
	}
	var frac int64 // in nanoseconds
	if m[3] != "" {
		f, _ := strconv.ParseInt((m[3] + "000000000")[:9], 10, 64)
		frac = f / (int64(time.Second) / unit)
	}
	perSec := int64(time.Second) / unit
	sec, nsec := n/perSec, n%perSec*unit+frac
	if m[1] == "-" {
		sec, nsec = -sec, -nsec
	}
	return time.Unix(sec, nsec), how + " since 1970", true
}

var compactRE = regexp.MustCompile(`^((?:19|20)\d\d)(\d\d)(\d\d)(?:[T ]?(\d\d)(\d\d)(\d\d)([.,]\d+)?(.*))?$`)

// readCompact reads 20261224, 20261224080506 and 20261224T080506Z. As epoch
// numbers those would be a day in 1970 and the year 2612, so when they form a
// real date they are one.
func readCompact(s string, def *time.Location) (time.Time, string, bool) {
	m := compactRE.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, "", false
	}
	full := m[1] + "-" + m[2] + "-" + m[3]
	if m[4] != "" {
		// 16 and 19 digits are micro- and nanoseconds, not a date with a tail.
		if m[8] != "" && m[8][0] >= '0' && m[8][0] <= '9' {
			return time.Time{}, "", false
		}
		full += " " + m[4] + ":" + m[5] + ":" + m[6] + m[7] + m[8]
	}
	r := readDate(full, def)
	return r.t, r.how, r.err == ""
}

// zones are the abbreviations with one clear meaning. Go's own parser reads
// any it does not know as UTC, which would be wrong without a warning.
var zones = map[string]int{
	"Z": 0, "UTC": 0, "GMT": 0, "WIB": 7, "WITA": 8, "WIT": 9,
	"SGT": 8, "MYT": 8, "HKT": 8, "ICT": 7, "JST": 9, "KST": 9,
	"WET": 0, "CET": 1, "CEST": 2, "EET": 2, "EEST": 3,
	"EST": -5, "EDT": -4, "CDT": -5, "MST": -7, "MDT": -6, "PST": -8, "PDT": -7,
	"AEST": 10, "AEDT": 11,
}

// unclear abbreviations are used by several countries.
var unclear = map[string]string{
	"IST": "+05:30", "CST": "-06:00", "BST": "+01:00", "AST": "-04:00",
}

const zoneNames = `UTC|GMT|WIB|WITA|WIT|SGT|MYT|HKT|ICT|JST|KST|WET|CEST|CET|EEST|EET|EST|EDT|CDT|MST|MDT|PST|PDT|AEST|AEDT|IST|CST|BST|AST`

var (
	dateInText = regexp.MustCompile(`\b\d{4}[-/]\d{2}[-/]\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:[.,]\d+)?)?(?: ?(?:[+-]\d{2}:?\d{2}|Z|` + zoneNames + `)\b)?)?` +
		`|\b\d{1,2}/[A-Z][a-z]{2}/\d{4}:\d{2}:\d{2}:\d{2}(?: [+-]\d{4})?`)
	epochInText = regexp.MustCompile(`\b(?:\d{10}(?:\.\d+)?|\d{13}|\d{16}|\d{19})\b`)

	objectIDInText = regexp.MustCompile(`\b[0-9a-fA-F]{24}\b`)

	// tailRE is a zone name in words: Java's [Asia/Jakarta], JavaScript's
	// (Western Indonesia Time) and Go's monotonic clock reading. The closing
	// bracket may be gone, trimmed with other punctuation.
	tailRE    = regexp.MustCompile(`\s*(?:\[[^\]]*\]?|\([^)]*\)?|m=[+-][\d.]+)$`)
	weekdayRE = regexp.MustCompile(`(?i)^(?:mon|tue|wed|thu|fri|sat|sun)[a-z]*,?\s+`)
	// yearLastRE is Unix date's "Dec 24 08:05:06 UTC 2026".
	yearLastRE = regexp.MustCompile(`^([A-Za-z]{3,9} \d{1,2}) (\d{1,2}:\d{2}:\d{2}(?:\.\d+)?(?: [A-Z]{1,5}| [+-]\d{4})?) (\d{4})$`)
	dateTRE    = regexp.MustCompile(`(\d)[Tt](\d)`)
	logColonRE = regexp.MustCompile(`(/\d{4}):(\d)`)
	ampmRE     = regexp.MustCompile(`(?i)(\d) ?([ap])\.?m\b\.?`)
	// zoneRE needs a time in front, so the day in 2026-12-24 is not a zone.
	zoneRE = regexp.MustCompile(`^(.*\d:\d{2}(?::\d{2}(?:[.,]\d+)?)?(?: [AP]M)?) ?(?:(?:UTC|GMT)?([+-])(\d{1,2})(?::?(\d{2}))?(?: (?:[A-Z]{2,5}|[+-]\d{2,4}))?|([A-Za-z]{1,5}))$`)
)

var (
	dateLayouts = []string{
		"2006-1-2", "2006/1/2", "2/1/2006", "2-1-2006", "2 Jan 2006", "2 January 2006",
		"2-Jan-2006", "2/Jan/2006", "Jan 2 2006", "January 2 2006",
	}
	timeLayouts = []string{"", " 15:04:05", " 15:04", " 3:04:05 PM", " 3:04 PM"}
)

func readDate(s string, def *time.Location) reading {
	fail := reading{err: errUnknown}
	if len(s) < 6 || len(s) > 100 {
		return fail
	}
	s = tailRE.ReplaceAllString(s, "")
	s = weekdayRE.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ", ", " ")), " ")
	s = yearLastRE.ReplaceAllString(s, "$1 $3 $2")
	s = dateTRE.ReplaceAllString(s, "$1 $2")
	s = logColonRE.ReplaceAllString(s, "$1 $2")
	s = ampmRE.ReplaceAllStringFunc(s, func(m string) string {
		return m[:1] + " " + strings.ToUpper(strings.TrimSpace(m[1:])[:1]) + "M"
	})

	loc, zone, zoneErr := def, "", ""
	if m := zoneRE.FindStringSubmatch(s); m != nil && m[5] != "AM" && m[5] != "PM" {
		s = m[1]
		if m[2] != "" {
			h, _ := strconv.Atoi(m[3])
			min, _ := strconv.Atoi(m[4])
			if h > 14 || min > 59 {
				return fail
			}
			off := h*3600 + min*60
			if m[2] == "-" {
				off = -off
			}
			loc, zone = time.FixedZone("", off), fmt.Sprintf("UTC%s%02d:%02d", m[2], h, min)
		} else {
			name := strings.ToUpper(m[5])
			h, known := zones[name]
			like, ambiguous := unclear[name]
			switch {
			case known:
				loc, zone = time.FixedZone(name, h*3600), name
				if name == "Z" {
					zone = "UTC"
				}
			case ambiguous:
				zoneErr = name + " means several zones · write an offset like " + like
			default:
				return fail
			}
		}
	}
	for _, d := range dateLayouts {
		for _, c := range timeLayouts {
			t, err := time.ParseInLocation(d+c, s, loc)
			if err != nil {
				continue
			}
			if zoneErr != "" {
				return reading{err: zoneErr}
			}
			how := "Date in " + zone
			if zone == "" {
				how = "No zone given, read as " + zoneLabel(def) + " time"
			}
			if strings.HasPrefix(d, "2/1/") || strings.HasPrefix(d, "2-1-") {
				how += " · day before month"
			}
			return reading{t: t, how: how}
		}
	}
	return fail
}

func zoneLabel(l *time.Location) string {
	if l == time.UTC {
		return "UTC"
	}
	return "Jakarta"
}

// relative says how far t is from now in the largest unit that fits.
func relative(t, now time.Time) string {
	// Whole seconds avoid Duration, which overflows after 292 years.
	d := now.Unix() - t.Unix()
	past := d >= 0
	if !past {
		d = -d
	}
	if d == 0 {
		return "Now"
	}
	const day = 86400
	n, unit := d, "second"
	switch {
	case d >= 365*day:
		n, unit = max(d*100/(36525*day), 1), "year"
	case d >= 60*day:
		n, unit = d*100/(3044*day), "month"
	case d >= 2*day:
		n, unit = d/day, "day"
	case d >= 2*3600:
		n, unit = d/3600, "hour"
	case d >= 60:
		n, unit = d/60, "minute"
	}
	if n != 1 {
		unit += "s"
	}
	if past {
		return fmt.Sprintf("%d %s ago", n, unit)
	}
	return fmt.Sprintf("In %d %s", n, unit)
}
