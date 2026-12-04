package usage

import (
	"errors"
	"testing"
	"time"
)

// The payload shape is what Claude Code 2.1.309 builds for a status line:
// used_percentage is utilization*100 (one decimal), resets_at Unix seconds.
func TestFromStatusLine(t *testing.T) {
	now := time.Unix(1761600000, 0)
	payload := `{"model":{"id":"x"},"rate_limits":{"five_hour":{"used_percentage":34.5,"resets_at":1761607200},` +
		`"seven_day":{"used_percentage":120,"resets_at":1761900000}}}`
	u, ok := FromStatusLine([]byte(payload), now)
	if !ok || u.FiveHour == nil || u.FiveHour.Used != 34.5 || !u.FiveHour.ResetsAt.Equal(time.Unix(1761607200, 0)) ||
		u.SevenDay == nil || u.SevenDay.Used != 100 || !u.Updated.Equal(now) {
		t.Fatalf("got %+v %v", u, ok)
	}
	for _, p := range []string{`{}`, `{"rate_limits":{}}`, `{"rate_limits":{"five_hour":{"used_percentage":3}}}`, `not json`} {
		if _, ok := FromStatusLine([]byte(p), now); ok {
			t.Errorf("%s: read as usage", p)
		}
	}
	// A window that has reset since counts as unused.
	cur := u.Current(time.Unix(1761607200+60, 0))
	if cur.FiveHour.Used != 0 || cur.SevenDay.Used != 100 {
		t.Fatalf("current %+v %+v", cur.FiveHour, cur.SevenDay)
	}
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	if _, ok := Load(dir, "work"); ok {
		t.Fatal("usage before any was saved")
	}
	now := time.Now().UTC().Truncate(time.Second)
	u := Usage{FiveHour: &Window{Used: 10, ResetsAt: now.Add(time.Hour)}, Updated: now}
	if err := Save(dir, "work", u); err != nil {
		t.Fatal(err)
	}
	// The same reading a moment later is not written again; a new one is.
	if err := Save(dir, "work", Usage{FiveHour: u.FiveHour, Updated: now.Add(10 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(dir, "work"); !got.Updated.Equal(now) {
		t.Fatalf("an unchanged reading was written again: %v", got.Updated)
	}
	_ = Save(dir, "work", Usage{FiveHour: &Window{Used: 11, ResetsAt: now.Add(time.Hour)}, Updated: now.Add(20 * time.Second)})
	if got, _ := Load(dir, "work"); got.FiveHour.Used != 11 {
		t.Fatalf("a new reading was not written: %+v", got.FiveHour)
	}
	Remove(dir, "work")
	if _, ok := Load(dir, "work"); ok {
		t.Fatal("usage left after Remove")
	}
}

// The answer to get_usage is what Claude Code 2.1.331 sends (trimmed):
// utilization in percent, resets_at RFC 3339 with microseconds, and windows
// and fields baton does not read.
func TestFromReport(t *testing.T) {
	now := time.Unix(1795700000, 0)
	answer := `{"session":{"total_cost_usd":0},"subscription_type":"team","rate_limits_available":true,"rate_limits":{` +
		`"five_hour":{"utilization":15,"resets_at":"2026-11-27T05:39:59.607208+00:00","limit_dollars":null,"locked_reason":null},` +
		`"seven_day":{"utilization":3.5,"resets_at":"2026-12-03T23:59:59.607223+00:00"},"seven_day_opus":null,` +
		`"extra_usage":{"is_enabled":false}},"behaviors":null}`
	u, err := FromReport([]byte(answer), now)
	want5 := time.Date(2026, 11, 27, 5, 39, 59, 607208000, time.UTC)
	if err != nil || u.FiveHour == nil || u.FiveHour.Used != 15 || !u.FiveHour.ResetsAt.Equal(want5) ||
		u.SevenDay == nil || u.SevenDay.Used != 3.5 || !u.Updated.Equal(now) {
		t.Fatalf("got %+v %+v %v", u.FiveHour, u.SevenDay, err)
	}
	// A window not started yet (nothing used, no reset): unused, with no time.
	u, err = FromReport([]byte(`{"rate_limits":{"five_hour":{"utilization":0,"resets_at":null},"seven_day":{"utilization":7,"resets_at":"2026-12-03T23:59:59Z"}}}`), now)
	if err != nil || u.FiveHour == nil || u.FiveHour.Used != 0 || !u.FiveHour.ResetsAt.IsZero() || u.SevenDay.Used != 7 {
		t.Fatalf("not started: %+v %+v %v", u.FiveHour, u.SevenDay, err)
	}
	if cur := u.Current(now); cur.FiveHour.Used != 0 || cur.SevenDay.Used != 7 {
		t.Fatalf("current: %+v %+v", cur.FiveHour, cur.SevenDay)
	}
	// A plan with neither window: a report with none.
	for _, a := range []string{`{"rate_limits":{}}`, `{"rate_limits":{"five_hour":null,"seven_day":null,"extra_usage":null}}`} {
		if u, err := FromReport([]byte(a), now); err != nil || u.FiveHour != nil || u.SevenDay != nil || !u.Reported() {
			t.Errorf("%s: %+v %v", a, u, err)
		}
	}
	// No usage at all: Claude Code did not get it (an organization whose
	// plan has ended answers this way, from Claude Code 2.1.334).
	for _, a := range []string{`{"subscription_type":"team","rate_limits_available":true,"rate_limits":null,"behaviors":null}`,
		`{"rate_limits_available":false,"rate_limits":null}`} {
		if _, err := FromReport([]byte(a), now); !errors.Is(err, ErrUnread) {
			t.Errorf("%s: %v", a, err)
		}
	}
	for _, a := range []string{
		`{"rate_limits":{"five_hour":{"utilization":20,"resets_at":null}}}`,   // used, yet no reset
		`{"rate_limits":{"five_hour":{"utilization":20,"resets_at":"soon"}}}`, // a time baton cannot read
		`not json`,
	} {
		if _, err := FromReport([]byte(a), now); err == nil || errors.Is(err, ErrUnread) {
			t.Errorf("%s: read as usage, or as none got: %v", a, err)
		}
	}
}

// A time Claude Code did not get the usage is kept with the last report, and
// counts until a newer report.
func TestUnread(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	// None got yet, never a report: only when.
	if err := SaveUnread(dir, "team", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if u, ok := Load(dir, "team"); !ok || u.Reported() || !u.Unread.Equal(now.Add(-time.Hour)) || !u.Checked().Equal(u.Unread) {
		t.Fatalf("only a time none was got: %+v %v", u, ok)
	}
	u := Usage{SevenDay: &Window{Used: 37, ResetsAt: now.Add(9 * time.Hour)}, Updated: now.Add(-30 * time.Minute)}
	if err := Save(dir, "team", u); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(dir, "team"); !got.Unread.IsZero() || !got.Checked().Equal(u.Updated) {
		t.Fatalf("an older time none was got still counts: %+v", got)
	}
	if err := SaveUnread(dir, "team", now); err != nil {
		t.Fatal(err)
	}
	got, ok := Load(dir, "team")
	if !ok || !got.Updated.Equal(u.Updated) || got.SevenDay.Used != 37 || !got.Unread.Equal(now) || !got.Checked().Equal(now) {
		t.Fatalf("the report is not kept with the time none was got: %+v", got)
	}
	if c := got.Current(now); !c.Unread.Equal(now) {
		t.Fatalf("as of now, the time is lost: %+v", c)
	}
	// The same reading again is written: it is newer than the time none was got.
	if err := Save(dir, "team", Usage{SevenDay: u.SevenDay, Updated: now.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(dir, "team"); !got.Unread.IsZero() || !got.Updated.Equal(now.Add(time.Second)) {
		t.Fatalf("a new report after none was got: %+v", got)
	}
}

// A window the desktop app's record has (no reset time, so Latest) resets
// when an earlier report of Claude Code's says, if that is after the record:
// it is the same window. One that reset before the record, or a later
// report, says nothing of it.
func TestResetsFrom(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	rec := Usage{Updated: now, Source: SourceDesktop,
		FiveHour: &Window{Used: 54, ResetsAt: now.Add(FiveHourLength), Latest: true},
		SevenDay: &Window{Used: 49, ResetsAt: now.Add(SevenDayLength), Latest: true}}
	measured := Usage{Updated: now.Add(-20 * time.Hour),
		FiveHour: &Window{Used: 100, ResetsAt: now.Add(-18 * time.Hour)}, // reset before the record
		SevenDay: &Window{Used: 37, ResetsAt: now.Add(20 * time.Hour)}}   // still the same window
	got := rec.ResetsFrom(measured)
	if !got.FiveHour.Latest || got.FiveHour.Used != 54 || got.SevenDay.Latest || !got.SevenDay.ResetsAt.Equal(now.Add(20*time.Hour)) ||
		got.SevenDay.Used != 49 || got.Source != SourceDesktop || !got.Updated.Equal(now) {
		t.Fatalf("got 5h %+v, week %+v", got.FiveHour, got.SevenDay)
	}
	if !rec.SevenDay.Latest {
		t.Fatal("the record itself changed")
	}
	later := Usage{Updated: now.Add(time.Minute), SevenDay: &Window{Used: 50, ResetsAt: now.Add(20 * time.Hour)}}
	notStarted := Usage{Updated: now.Add(-time.Hour), SevenDay: &Window{Used: 0}}
	if got := rec.ResetsFrom(later, notStarted); !got.SevenDay.Latest {
		t.Fatalf("from a later report, or one with no time: %+v", got.SevenDay)
	}
	// A report that says when already is left as it is.
	if got := measured.ResetsFrom(rec); !got.SevenDay.ResetsAt.Equal(measured.SevenDay.ResetsAt) {
		t.Fatalf("changed: %+v", got.SevenDay)
	}
}
