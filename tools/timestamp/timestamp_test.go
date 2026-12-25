package timestamp

import (
	"strings"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	// 2026-12-24 08:05:06 UTC, 15:05:06 in Jakarta.
	const sec, ms = "2026-12-24T08:05:06Z", "2026-12-24T08:05:06.123Z"
	for _, tc := range []struct{ in, want, how string }{
		{"1798099506", sec, "Seconds"},
		{"1798099506123", ms, "Milliseconds"},
		{"1798099506.123", ms, "Seconds"},
		{"1798099506123.5", "2026-12-24T08:05:06.1235Z", "Milliseconds"},
		{"1798099506123456", "2026-12-24T08:05:06.123456Z", "Microseconds"},
		{"1798099506123456789", "2026-12-24T08:05:06.123456789Z", "Nanoseconds"},
		{"2026122408050612", "2034-03-16T11:46:48.050612Z", "Microseconds"},
		{"0", "1970-01-01T00:00:00Z", "Seconds"},
		{"-1.5", "1969-12-31T23:59:58.5Z", "Seconds"},
		{`"1798099506",`, sec, "Seconds"},
		// Zones that are given win over the default.
		{"2026-12-24T08:05:06Z", sec, "Date in UTC"},
		{"2026-12-24T08:05:06.123Z", ms, "Date in UTC"},
		{"2026-12-24T15:05:06+07:00", sec, "Date in UTC+07:00"},
		{"2026-12-24T15:05:06+07", sec, "Date in UTC+07:00"},
		{"2026-12-24T15:05:06.123+0700", ms, "Date in"},
		{"2026-12-24T15:05:06+07:00[Asia/Jakarta]", sec, "Date in"},
		{"2026-12-24T13:35:06+05:30", sec, "Date in UTC+05:30"},
		{"2026-12-24 03:05:06 -05:00", sec, "Date in UTC-05:00"},
		{"2026-12-24 15:05:06 WIB", sec, "Date in WIB"},
		{"2026-12-24 16:05:06 WITA", sec, "Date in WITA"},
		{"2026-12-24 08:05:06 UTC", sec, "Date in UTC"},
		{"2026-12-24 00:05:06 PST", sec, "Date in PST"},
		{"2026-12-24 15:05:06.123 +0700 WIB m=+0.004", ms, "Date in"},
		{"2026-12-24 08:05:06 +0000 UTC", sec, "Date in"},
		{"Thu, 24 Dec 2026 08:05:06 GMT", sec, "Date in GMT"},
		{"Thu Dec 24 08:05:06 UTC 2026", sec, "Date in UTC"},
		{"Thu Dec 24 15:05:06 WIB 2026", sec, "Date in WIB"},
		{"Thu Dec 24 2026 15:05:06 GMT+0700 (Western Indonesia Time)", sec, "Date in UTC+07:00"},
		{"24/Dec/2026:08:05:06 +0000", sec, "Date in"},
		{"20261224T080506Z", sec, "Date in UTC"},
		// No zone: Jakarta by default.
		{"2026-12-24 15:05:06", sec, "No zone given, read as Jakarta"},
		{"2026-12-24 15:05:06,123", ms, "No zone"},
		{"2026/12/24 15:05:06", sec, "No zone"},
		{"20261224150506", sec, "No zone"},
		{"Dec 24, 2026, 3:05:06 PM", sec, "No zone"},
		{"24 December 2026 3:05:06 pm", sec, "No zone"},
		{"24/12/2026 15:05:06", sec, "day before month"},
		{"2026-12-24 15:05", "2026-12-24T08:05:00Z", "No zone"},
		{"2026-12-24", "2026-12-23T17:00:00Z", "No zone"},
		{"20261224", "2026-12-23T17:00:00Z", "No zone"},
		{"24 Dec 2026", "2026-12-23T17:00:00Z", "No zone"},
		// Java, MongoDB, Kafka and Loki.
		{"2026-12-24T15:05:06.123456789", "2026-12-24T08:05:06.123456789Z", "No zone"},
		{"2026-12-24T15:05:06.123+07:00[Asia/Jakarta]", ms, "UTC+07:00"},
		{"1798099506.123000000", ms, "Seconds"},
		{"[2026,12,24,15,5,6,123000000]", ms, "No zone"},
		{"[2026, 12, 24, 15, 5]", "2026-12-24T08:05:00Z", "No zone"},
		{"2026-12-24T15:05:06.123+07:00  INFO 1 --- [main] c.e.App : up", ms, "Found"},
		{`ISODate("2026-12-24T08:05:06.123Z")`, ms, "Date in UTC"},
		{`{"$date":{"$numberLong":"1798099506123"}}`, ms, "Milliseconds"},
		{"6b2cd2326f1e4c0012ab34cd", sec, "ObjectId creation time"},
		{`ObjectId("6b2cd2326f1e4c0012ab34cd")`, sec, "ObjectId creation time"},
		{`{_id: ObjectId("6b2cd2326f1e4c0012ab34cd"), at: ISODate("2026-12-24T08:05:06.123Z")}`, ms, "Date in UTC"},
		{"CreateTime:1798099506123\tkey\tvalue", ms, "Milliseconds"},
		// Inside other text.
		{"2026-12-24T08:05:06.123Z ERROR booking 8841234567 failed", ms, "Found 2026-12-24T08:05:06.123Z"},
		{"2026-12-24 15:05:06 ERROR failed", sec, "No zone"},
		{`{"id":7,"created_at":1798099506123}`, ms, "Found 1798099506123"},
		{`10.0.0.1 - - [24/Dec/2026:08:05:06 +0000] "GET /"`, sec, "Found 24/Dec"},
		{"level=info ts=1798099506.123 msg=ok", ms, "Found 1798099506.123"},
	} {
		r := read(tc.in, jakarta)
		if got := r.t.UTC().Format(time.RFC3339Nano); r.err != "" || got != tc.want || !strings.Contains(r.how, tc.how) {
			t.Errorf("read(%q) = %s %q err=%q, want %s %q", tc.in, got, r.how, r.err, tc.want, tc.how)
		}
	}
	if r := read("2026-12-24 08:05:06", time.UTC); r.t.UTC().Format(time.RFC3339) != sec || !strings.Contains(r.how, "UTC") {
		t.Errorf("UTC default ignored: %v %q", r.t, r.how)
	}
}

func TestReadRejects(t *testing.T) {
	for _, in := range []string{
		"hello", "2026-13-45", "2026-02-30", "2026-12-24 25:00", "99999999999999999999",
		"2026-12-24T15:05:06+99:00", "+", "12:30", "order 1234", "[2026,13,1]", "[2026,12,24,99,0]", strings.Repeat("x ", 2000),
	} {
		if r := read(in, jakarta); r.err != errUnknown {
			t.Errorf("read(%.40q) = %v %q %q, want an error", in, r.t, r.how, r.err)
		}
	}
	// A zone with several meanings is never guessed, also in a log line.
	for _, in := range []string{"2026-12-24 15:05:06 IST", "2026-12-24 15:05:06 CST failed"} {
		if r := read(in, jakarta); !strings.Contains(r.err, "several zones") {
			t.Errorf("read(%q) = %v %q %q", in, r.t, r.how, r.err)
		}
	}
}

func TestZoneNamesMatchTables(t *testing.T) {
	names := map[string]bool{"Z": true}
	for _, n := range strings.Split(zoneNames, "|") {
		names[n] = true
		_, a := zones[n]
		_, b := unclear[n]
		if a == b {
			t.Errorf("%s must be in exactly one of zones and unclear", n)
		}
	}
	if len(names) != len(zones)+len(unclear) {
		t.Errorf("zoneNames has %d names, tables have %d", len(names), len(zones)+len(unclear))
	}
}

func TestRelative(t *testing.T) {
	now := time.Unix(1798099506, 0)
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "Now"},
		{-time.Second, "1 second ago"},
		{-59 * time.Second, "59 seconds ago"},
		{-time.Minute, "1 minute ago"},
		{-90 * time.Minute, "90 minutes ago"},
		{3 * time.Hour, "In 3 hours"},
		{-47 * time.Hour, "47 hours ago"},
		{-48 * time.Hour, "2 days ago"},
		{-70 * 24 * time.Hour, "2 months ago"},
		{-365 * 24 * time.Hour, "1 year ago"},
		{731 * 24 * time.Hour, "In 2 years"},
	} {
		if got := relative(now.Add(tc.d), now); got != tc.want {
			t.Errorf("relative(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}
