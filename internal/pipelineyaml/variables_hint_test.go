package pipelineyaml

import (
	"strings"
	"testing"
)

func TestAnalyzeYAMLVariables_emptyOverridesAndGroups(t *testing.T) {
	content := `variableGroups: [37325, 29044]
variables:
  - key: APP_NAME
    value: blade-system
  - key: NACOS_PASSWORD
    value: ""
  - key: PLUME_LOG_OPS
    value: "   "
sources:
  repo_0:
    type: codeup
    endpoint: https://example.invalid/repo.git
    branch: test
`
	rep := AnalyzeYAMLVariables(content)
	if strings.Join(rep.VariableGroups, ",") != "37325,29044" {
		t.Fatalf("groups=%v", rep.VariableGroups)
	}
	got := strings.Join(rep.EmptyVariableKeys, ",")
	if got != "NACOS_PASSWORD,PLUME_LOG_OPS" {
		t.Fatalf("empty keys=%v", rep.EmptyVariableKeys)
	}
	if len(rep.Warnings) < 3 {
		t.Fatalf("expected group warning + two empty-key warnings, got %#v", rep.Warnings)
	}
	joined := strings.Join(rep.Warnings, "\n")
	if !strings.Contains(joined, "1209300") || !strings.Contains(joined, "bind") {
		t.Fatalf("missing platform/bind hint: %s", joined)
	}
	if !strings.Contains(joined, "NACOS_PASSWORD") || !strings.Contains(joined, "mask") {
		t.Fatalf("missing empty-key override warning: %s", joined)
	}
	// must not invent decrypted secrets
	if strings.Contains(joined, "plaintext") {
		t.Fatalf("unexpected secret material: %s", joined)
	}
}

func TestAnalyzeYAMLVariables_noFalseWarnings(t *testing.T) {
	content := `variables:
  - key: APP_NAME
    value: blade-system
stages:
  stage_0:
    name: build
`
	rep := AnalyzeYAMLVariables(content)
	if len(rep.VariableGroups) != 0 || len(rep.EmptyVariableKeys) != 0 || len(rep.Warnings) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestAnalyzeYAMLVariables_invalidYAML(t *testing.T) {
	rep := AnalyzeYAMLVariables(":\n  - not: [valid")
	if len(rep.Warnings) != 0 {
		t.Fatalf("invalid yaml should not warn: %+v", rep)
	}
}

func TestLooksLikeVariableGroupsNotFound(t *testing.T) {
	body := `{"errorCode":"1209300","errorMessage":"InvalidPipeline.createOrUpdateError variableGroups:[\"37325\",\"29044\"]不存在"}`
	code, issues, ok := ParseYAMLValidationError(body)
	if !ok || code != "1209300" {
		t.Fatalf("parse %v %q %#v", ok, code, issues)
	}
	if !LooksLikeVariableGroupsNotFound(issues, body) {
		t.Fatalf("should detect variableGroups 不存在: issues=%#v", issues)
	}
	nameBody := `{"errorCode":"1209300","errorMessage":"variableGroups:[\"智衣-测试环境\"]不存在"}`
	_, issues2, ok2 := ParseYAMLValidationError(nameBody)
	if !ok2 || !LooksLikeVariableGroupsNotFound(issues2, nameBody) {
		t.Fatalf("should detect name rejection")
	}
	other := `{"errorCode":"1209300","errorMessage":"yaml校验失败 {\"errorMessage\":\"validators invalid\",\"path\":\"stages[0].jobs[0].steps[0].with.validators\"}"}`
	_, issues3, ok3 := ParseYAMLValidationError(other)
	if !ok3 || LooksLikeVariableGroupsNotFound(issues3, other) {
		t.Fatalf("should not treat unrelated 1209300 as #420: %#v", issues3)
	}
}

func TestListGetIDUsageNote(t *testing.T) {
	s := ListGetIDUsageNote()
	for _, needle := range []string{"variableGroups", "1209300", "bind", "ciphertext", "变量组 ID"} {
		if !strings.Contains(s, needle) {
			t.Fatalf("note missing %q: %s", needle, s)
		}
	}
}
