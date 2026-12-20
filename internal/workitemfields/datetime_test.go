package workitemfields

import (
	"testing"
	"time"
)

func TestNormalizeDateTimeValue(t *testing.T) {
	cases := []struct {
		in      any
		want    string
		changed bool
		wantErr bool
	}{
		{in: float64(1797391800000), want: "2026-12-16 11:30:00", changed: true},
		{in: "1797391800000", want: "2026-12-16 11:30:00", changed: true},
		{in: float64(1797391800), want: "2026-12-16 11:30:00", changed: true},
		{in: "2026-12-16 11:30:00", want: "2026-12-16 11:30:00"},
		{in: "2026-12-16 11:30", want: "2026-12-16 11:30:00", changed: true},
		{in: "2026-12-16", want: "2026-12-16 00:00:00", changed: true},
		{in: "2026-12-16T03:30:00Z", want: "2026-12-16 11:30:00", changed: true},
		{in: "tomorrow", wantErr: true},
		{in: float64(12345), wantErr: true},
		{in: true, wantErr: true},
	}
	for _, tc := range cases {
		got, ch, err := NormalizeDateTimeValue(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%v: want error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want || ch != tc.changed {
			t.Errorf("%v: got %q changed=%v err=%v; want %q changed=%v", tc.in, got, ch, err, tc.want, tc.changed)
		}
	}
}

func TestNormalizeDateTimeValueNoZoneDB(t *testing.T) {
	t.Setenv("ZONEINFO", `C:\nonexistent-zoneinfo.zip`)
	// Force the fallback path directly as well.
	loc := time.FixedZone("CST", 8*3600)
	got, _, err := epochToText(1797391800000, loc)
	if err != nil || got != "2026-12-16 11:30:00" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestNormalizeDateTimeFields(t *testing.T) {
	fields := []Field{
		{ID: "dt", Name: "计划部署时间", Format: "dateTime"},
		{ID: "num", Name: "n", Format: "int"},
	}
	cf := map[string]any{"dt": float64(1797391800000), "num": float64(1797391800000)}
	changed, err := NormalizeDateTimeFields(fields, cf)
	if err != nil || len(changed) != 1 || cf["dt"] != "2026-12-16 11:30:00" {
		t.Fatalf("changed=%v err=%v cf=%v", changed, err, cf)
	}
	if cf["num"] != float64(1797391800000) {
		t.Fatalf("non-dateTime field modified: %v", cf["num"])
	}
	_, err = NormalizeDateTimeFields(fields, map[string]any{"dt": "soon"})
	de, ok := err.(*DateTimeError)
	if !ok || de.FieldID != "dt" {
		t.Fatalf("want DateTimeError, got %v", err)
	}
}
