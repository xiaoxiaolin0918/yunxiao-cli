package cmd

import (
	"strings"
	"testing"
)

// #431: dateTime custom fields given as epoch are converted to platform text
// "YYYY-MM-DD HH:MM:SS" (Asia/Shanghai); unrecognized values are rejected client-side.
func TestWorkitemCreateDateTimeCustomField431(t *testing.T) {
	fields := strings.Replace(wiFieldsFixture, ` {"id":"note"`,
		` {"id":"dt-1","name":"计划部署时间","type":"CustomField","format":"dateTime","required":false,"showWhenCreate":true},
 {"id":"note"`, 1)
	if fields == wiFieldsFixture {
		t.Fatal("fixture patch failed")
	}
	dt := func(s *wiCreateServer) any {
		if len(s.posts) != 1 {
			t.Fatalf("posts=%d", len(s.posts))
		}
		cf, _ := s.posts[0]["customFieldValues"].(map[string]any)
		return cf["dt-1"]
	}
	base := []string{"--priority", "高", "--custom-fields"}

	s := newWiCreateServer(t, fields)
	res := runWiCreate(t, false, false, append(base, `{"mod-1":"m-a","dt-1":1797391800000}`, "--yes")...)
	if res.code != 0 || dt(s) != "2026-12-16 11:30:00" {
		t.Fatalf("epoch ms: code=%d dt=%v stderr=%s", res.code, dt(s), res.stderr)
	}

	s = newWiCreateServer(t, fields)
	res = runWiCreate(t, true, false, append(base, `{"mod-1":"m-a","dt-1":"1797391800"}`)...)
	if res.code != 0 || !strings.Contains(res.stdout, "2026-12-16 11:30:00") || len(s.posts) != 0 {
		t.Fatalf("epoch s dry-run: code=%d posts=%d out=%s", res.code, len(s.posts), res.stdout)
	}

	s = newWiCreateServer(t, fields)
	res = runWiCreate(t, false, false, append(base, `{"mod-1":"m-a","dt-1":"2026-12-16 11:30:00"}`, "--yes")...)
	if res.code != 0 || dt(s) != "2026-12-16 11:30:00" {
		t.Fatalf("text passthrough: code=%d dt=%v", res.code, dt(s))
	}

	s = newWiCreateServer(t, fields)
	res = runWiCreate(t, false, false, append(base, `{"mod-1":"m-a","dt-1":"next tuesday"}`, "--yes")...)
	if res.code == 0 || len(s.posts) != 0 {
		t.Fatalf("bad value should be rejected before POST: code=%d posts=%d", res.code, len(s.posts))
	}
	for _, want := range []string{"invalid_datetime_value", "计划部署时间", "YYYY-MM-DD HH:MM:SS", "2026-12-16 11:30:00"} {
		if !strings.Contains(res.stderr, want) {
			t.Fatalf("stderr lacks %q: %s", want, res.stderr)
		}
	}
}
