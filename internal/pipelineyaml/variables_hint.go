package pipelineyaml

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// YAMLVariableReport is a local inspection of Flow YAML variables / variableGroups.
// It does not call the API and never decrypts values.
type YAMLVariableReport struct {
	VariableGroups    []string
	EmptyVariableKeys []string
	Warnings          []string
}

// AnalyzeYAMLVariables inspects top-level variableGroups and variables.
// Invalid YAML returns an empty report (create/update still send the body as-is).
func AnalyzeYAMLVariables(content string) YAMLVariableReport {
	var rep YAMLVariableReport
	if strings.TrimSpace(content) == "" {
		return rep
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil || doc == nil {
		return rep
	}
	rep.VariableGroups = stringifyYAMLList(doc["variableGroups"])
	rep.EmptyVariableKeys = emptyYAMLVariableKeys(doc["variables"])
	if len(rep.VariableGroups) > 0 {
		rep.Warnings = append(rep.Warnings, VariableGroupsPlatformWarning())
	}
	for _, k := range rep.EmptyVariableKeys {
		rep.Warnings = append(rep.Warnings, EmptyVariableOverrideWarning(k))
	}
	return rep
}

// VariableGroupsPlatformWarning explains the #420 platform gap without claiming a YAML fix.
func VariableGroupsPlatformWarning() string {
	return "YAML variableGroups is present, but the platform currently rejects both the integer id from flow-variable-groups list/get and the group name (HTTP 400 / 1209300). OpenAPI does not return the UI「变量组 ID」slug. Prefer creating the pipeline without variableGroups, then associate groups with AddPipelineRelations (yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId> --yes, #421). Do not copy encrypted variable values into YAML variables."
}

// EmptyVariableOverrideWarning is the #420 attached pit: empty YAML variables mask variable-group secrets.
func EmptyVariableOverrideWarning(key string) string {
	return fmt.Sprintf("YAML variables key %q has an empty value; Flow gives YAML variables higher priority than variable groups, so this empty value will mask a same-named key in a bound variable group", key)
}

// VariableGroupsNotFoundHint is attached when API error 1209300 says variableGroups do not exist.
func VariableGroupsNotFoundHint() string {
	return "YAML variableGroups currently rejects both the integer id from flow-variable-groups list/get and the group name (HTTP 400 / 1209300). OpenAPI does not return the UI「变量组 ID」slug. After the pipeline exists, associate groups with AddPipelineRelations (yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId> --yes, #421). Do not paste encrypted values into YAML variables."
}

// LooksLikeVariableGroupsNotFound reports whether a YAML validation error is the #420 id rejection.
func LooksLikeVariableGroupsNotFound(issues []YAMLValidationIssue, raw string) bool {
	parts := []string{raw}
	for _, it := range issues {
		parts = append(parts, it.Path, it.ErrorMessage, it.Raw)
	}
	combined := strings.Join(parts, " ")
	hasVG := strings.Contains(combined, "variableGroups") || strings.Contains(strings.ToLower(combined), "variablegroups")
	if !hasVG {
		return false
	}
	return strings.Contains(combined, "不存在") || strings.Contains(strings.ToLower(combined), "not exist")
}

func stringifyYAMLList(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		var out []string
		for _, item := range t {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	default:
		s := strings.TrimSpace(fmt.Sprint(t))
		if s == "" || s == "<nil>" {
			return nil
		}
		return []string{s}
	}
}

func emptyYAMLVariableKeys(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var empty []string
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key := strings.TrimSpace(fmt.Sprint(firstPresent(m, "key", "name")))
		if key == "" || key == "<nil>" {
			continue
		}
		val, has := m["value"]
		if !has {
			continue
		}
		if isEmptyYAMLValue(val) {
			empty = append(empty, key)
		}
	}
	return empty
}

func firstPresent(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return ""
}

func isEmptyYAMLValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	default:
		return false
	}
}

// ListGetIDUsageNote is attached to flow-variable-groups list/get meta (#420).
func ListGetIDUsageNote() string {
	return "The integer id from list/get is the OpenAPI / AddPipelineRelations id (same as ListPipelineRelations refObjectId). Official YAML docs say to put that id in variableGroups, but the platform currently returns 1209300 「不存在」 for those ids and for group names. The UI「变量组 ID」is not returned by this API. After create, bind with flow-variable-groups bind (#421). Encrypted variable values stay ciphertext; do not copy them into YAML variables."
}
