package zhiyi

import "testing"

func TestTestPlanRootDirectoryID(t *testing.T) {
	live := map[string]any{
		"repo-bucket": []any{
			map[string]any{
				"identifier":       "03d997825eaf15c0bec271a907",
				"name":             "all",
				"parentIdentifier": nil,
				"children": []any{
					map[string]any{"identifier": "a1a4889843fd2b2d22cb4b0f08", "name": "child", "parentIdentifier": "03d997825eaf15c0bec271a907", "children": nil},
				},
			},
		},
	}
	if got := TestPlanRootDirectoryID(live); got != "03d997825eaf15c0bec271a907" {
		t.Fatalf("live root=%q", got)
	}
	if got := TestPlanRootDirectoryID(map[string]any{}); got != "" {
		t.Fatalf("empty plan must have no directory, got %q", got)
	}
	if got := TestPlanRootDirectoryID([]any{}); got != "" {
		t.Fatalf("empty array must have no directory, got %q", got)
	}
	if got := TestPlanRootDirectoryID(nil); got != "" {
		t.Fatalf("nil must have no directory, got %q", got)
	}
	arr := []any{map[string]any{"id": "d-arr", "name": "root"}}
	if got := TestPlanRootDirectoryID(arr); got != "d-arr" {
		t.Fatalf("array root=%q", got)
	}
	multi := map[string]any{
		"b-repo": []any{map[string]any{"identifier": "root-b", "parentIdentifier": nil}},
		"a-repo": []any{map[string]any{"identifier": "root-a", "parentIdentifier": nil}},
	}
	for i := 0; i < 20; i++ {
		if got := TestPlanRootDirectoryID(multi); got != "root-a" {
			t.Fatalf("multi repo must be stable by sorted key, got %q", got)
		}
	}
}

func TestTestPlanMapsAndItemDirectoryID423(t *testing.T) {
	data := []any{
		map[string]any{"testPlanIdentifier": "p1", "url": "https://devops.aliyun.com/projex/project/s/testplan/p1"},
		map[string]any{"id": "p2", "planDirectoryId": "d2"},
	}
	out := AttachTestPlanIDsAndURLs(data)
	items := TestPlanMaps(out)
	if len(items) != 2 {
		t.Fatalf("items=%d", len(items))
	}
	if items[0]["url"] != "https://devops.aliyun.com/testhub/plan/p1/case" {
		t.Fatalf("platform projex url must be replaced: %v", items[0]["url"])
	}
	if TestPlanItemDirectoryID(items[0]) != "" || TestPlanItemDirectoryID(items[1]) != "d2" {
		t.Fatalf("dir ids: %q %q", TestPlanItemDirectoryID(items[0]), TestPlanItemDirectoryID(items[1]))
	}
	SetTestPlanURL(items[0], TestPlanID(items[0]), "root1")
	if items[0]["url"] != "https://devops.aliyun.com/testhub/plan/p1/case#selectedTreeIdentifier=root1" {
		t.Fatalf("url=%v", items[0]["url"])
	}
	SetTestPlanURL(items[0], TestPlanID(items[0]), "")
	if items[0]["url"] != "https://devops.aliyun.com/testhub/plan/p1/case" {
		t.Fatalf("no directory must omit fragment: %v", items[0]["url"])
	}
}
