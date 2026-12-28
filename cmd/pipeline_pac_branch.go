package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"gopkg.in/yaml.v3"
)

// PAC pipelines (type PIPELINEASCODE) clone sources.<id>.branch from the YAML
// definition. CreatePipelineRun branchModeBranchs is the branch-mode selector
// and does not change that clone branch (#442). The CLI cannot make --branch
// take effect, so it warns instead of refusing the run.
//
// The check reads the pipeline (GET .../pipelines/{id}). Dry-run must stay
// offline, and a high-risk trigger without --yes is refused before any write,
// so the warning is only looked up when the run will actually be submitted.

type pacSourceBranch struct {
	ID     string
	Branch string
}

func pipelineRunRequestedBranches(paramsField string, ok bool) []string {
	if !ok || strings.TrimSpace(paramsField) == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(paramsField), &m); err != nil {
		return nil
	}
	raw, exists := m["branchModeBranchs"]
	if !exists || raw == nil {
		return nil
	}
	var out []string
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			s, _ := item.(string)
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
	case []string:
		for _, s := range v {
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
	case string:
		s := strings.TrimSpace(v)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func unwrapPipelineObject(raw map[string]any) map[string]any {
	if raw == nil {
		return nil
	}
	if _, ok := raw["pipelineConfig"]; ok {
		return raw
	}
	if _, ok := raw["type"]; ok {
		return raw
	}
	if data, ok := raw["data"].(map[string]any); ok {
		return data
	}
	return raw
}

func pipelineTypeName(p map[string]any) string {
	if p == nil {
		return ""
	}
	if s, ok := p["type"].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func isPACPipeline(p map[string]any) bool {
	return strings.EqualFold(pipelineTypeName(p), "PIPELINEASCODE")
}

func sourceIsBranchMode(data map[string]any) bool {
	if data == nil {
		return false
	}
	switch v := data["isBranchMode"].(type) {
	case bool:
		if v {
			return true
		}
	case string:
		if strings.EqualFold(strings.TrimSpace(v), "true") {
			return true
		}
	}
	switch bm := data["branchMode"].(type) {
	case map[string]any:
		return true
	case bool:
		return bm
	case string:
		return strings.EqualFold(strings.TrimSpace(bm), "true")
	}
	return false
}

func codeSourceType(typ string) bool {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "codeup", "aliyungit", "github", "githuboauth", "gitlab", "customgitlab",
		"gitee", "giteegit", "svn", "git", "gitsample", "bitbucket":
		return true
	default:
		return false
	}
}

func appendPACSource(branches []pacSourceBranch, id, typ, branch string) []pacSourceBranch {
	branch = strings.TrimSpace(branch)
	// Unknown non-code sources (artifacts, pipelines) without a branch are not clone sources.
	if branch == "" && !codeSourceType(typ) {
		return branches
	}
	if id == "" {
		id = "source"
	}
	return append(branches, pacSourceBranch{ID: id, Branch: branch})
}

func pacBranchesFromSources(p map[string]any) (branches []pacSourceBranch, branchMode bool, ok bool) {
	cfg, _ := p["pipelineConfig"].(map[string]any)
	if cfg == nil {
		return nil, false, false
	}
	raw, exists := cfg["sources"]
	if !exists || raw == nil {
		return nil, false, false
	}
	switch list := raw.(type) {
	case []any:
		for _, item := range list {
			m, _ := item.(map[string]any)
			if m == nil {
				continue
			}
			data, _ := m["data"].(map[string]any)
			if sourceIsBranchMode(data) || sourceIsBranchMode(m) {
				branchMode = true
			}
			id, _ := m["sign"].(string)
			if id == "" {
				id, _ = m["name"].(string)
			}
			typ, _ := m["type"].(string)
			branch := ""
			if data != nil {
				branch, _ = data["branch"].(string)
			}
			if branch == "" {
				branch, _ = m["branch"].(string)
			}
			branches = appendPACSource(branches, id, typ, branch)
		}
		return branches, branchMode, true
	case map[string]any:
		b, bm := pacBranchesFromSourceMap(list)
		return b, bm, true
	default:
		return nil, false, false
	}
}

func pacBranchesFromSourceMap(sources map[string]any) (branches []pacSourceBranch, branchMode bool) {
	for id, item := range sources {
		if id == "defaultWorkspace" {
			continue
		}
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		if sourceIsBranchMode(m) {
			branchMode = true
		}
		typ, _ := m["type"].(string)
		branch, _ := m["branch"].(string)
		branches = appendPACSource(branches, id, typ, branch)
	}
	return branches, branchMode
}

func pacBranchesFromYAML(flow string) (branches []pacSourceBranch, branchMode bool) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(flow), &doc); err != nil || doc == nil {
		return nil, false
	}
	sources, _ := doc["sources"].(map[string]any)
	if sources == nil {
		return nil, false
	}
	return pacBranchesFromSourceMap(sources)
}

func knownPACBranches(branches []pacSourceBranch) []pacSourceBranch {
	var out []pacSourceBranch
	for _, b := range branches {
		if b.Branch != "" {
			out = append(out, b)
		}
	}
	return out
}

func pacBranchWarning(pipelineID string, requested []string, p map[string]any) string {
	p = unwrapPipelineObject(p)
	if len(requested) == 0 || !isPACPipeline(p) {
		return ""
	}
	branches, branchMode, ok := pacBranchesFromSources(p)
	if !ok || len(branches) == 0 {
		if cfg, _ := p["pipelineConfig"].(map[string]any); cfg != nil {
			if flow, _ := cfg["flow"].(string); flow != "" {
				var bm bool
				branches, bm = pacBranchesFromYAML(flow)
				branchMode = branchMode || bm
			}
		}
	}
	// Branch-mode pipelines select the run branch via branchModeBranchs.
	if branchMode {
		return ""
	}
	known := knownPACBranches(branches)
	if len(known) == 0 {
		return fmt.Sprintf("警告：流水线 %s 是 PAC（Pipeline as Code）。--branch 写入的 branchModeBranchs 不会改变构建克隆的分支，构建仍按 YAML sources 里的 branch 克隆。请先用 pipeline update 修改 sources 的 branch 后再触发。（#442）", pipelineID)
	}
	mismatch := false
	parts := make([]string, 0, len(known))
	for _, b := range known {
		parts = append(parts, b.ID+"="+b.Branch)
		matched := false
		for _, req := range requested {
			if req == b.Branch {
				matched = true
				break
			}
		}
		if !matched {
			mismatch = true
		}
	}
	if !mismatch {
		return ""
	}
	return fmt.Sprintf("警告：流水线 %s 是 PAC（Pipeline as Code）。--branch 写入的 branchModeBranchs 不会改变构建克隆的分支。本次请求分支为 %s，YAML 代码源分支为 %s。构建仍按 YAML 分支克隆。请先用 pipeline update 修改 sources 的 branch 后再触发。（#442）", pipelineID, strings.Join(requested, ","), strings.Join(parts, ", "))
}

func warnIfPACIgnoresBranch(ctx context.Context, c *client.Client, pipelineID, paramsField string, paramsOK bool) {
	if globalDryRun || !globalYes {
		return
	}
	requested := pipelineRunRequestedBranches(paramsField, paramsOK)
	if len(requested) == 0 || c == nil {
		return
	}
	path, err := c.FlowPath(ctx, "/pipelines/"+pipelineID)
	if err != nil {
		return
	}
	var raw map[string]any
	if err := c.Get(ctx, path, nil, &raw); err != nil {
		return
	}
	if msg := pacBranchWarning(pipelineID, requested, raw); msg != "" {
		fmt.Fprintln(output.Stderr, msg)
	}
}
