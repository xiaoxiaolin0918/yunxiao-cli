package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

func pacPipeline(branch string, branchMode bool) map[string]any {
	data := map[string]any{"branch": branch, "isBranchMode": branchMode}
	return map[string]any{
		"type": "PIPELINEASCODE",
		"pipelineConfig": map[string]any{
			"sources": []any{
				map[string]any{
					"sign": "main_repo",
					"type": "Codeup",
					"data": data,
				},
			},
		},
	}
}

func TestPACBranchWarningMismatch(t *testing.T) {
	msg := pacBranchWarning("3881", []string{"feature/xxx"}, pacPipeline("master", false))
	if msg == "" {
		t.Fatal("expected warning")
	}
	for _, want := range []string{"PAC", "feature/xxx", "main_repo=master", "pipeline update", "#442"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("warning %q missing %q", msg, want)
		}
	}
}

func TestPACBranchWarningSameBranchSilent(t *testing.T) {
	if msg := pacBranchWarning("1", []string{"master"}, pacPipeline("master", false)); msg != "" {
		t.Fatalf("same branch should not warn: %q", msg)
	}
}

func TestPACBranchWarningNonPACSilent(t *testing.T) {
	p := pacPipeline("master", false)
	p["type"] = nil
	if msg := pacBranchWarning("1", []string{"feature/xxx"}, p); msg != "" {
		t.Fatalf("UI pipeline should not warn: %q", msg)
	}
}

func TestPACBranchWarningBranchModeSilent(t *testing.T) {
	if msg := pacBranchWarning("1", []string{"feature/xxx"}, pacPipeline("master", true)); msg != "" {
		t.Fatalf("branch mode should not warn: %q", msg)
	}
}

func TestPACBranchWarningYAMLBranchModeSilent(t *testing.T) {
	p := map[string]any{
		"type": "PIPELINEASCODE",
		"pipelineConfig": map[string]any{
			"flow": "sources:\n  main_repo:\n    type: codeup\n    branch: master\n    branchMode:\n      baseBranch: master\n",
		},
	}
	if msg := pacBranchWarning("1", []string{"feature/xxx"}, p); msg != "" {
		t.Fatalf("yaml branch mode should not warn: %q", msg)
	}
}

func TestPACBranchWarningFromYAMLFlow(t *testing.T) {
	p := map[string]any{
		"data": map[string]any{
			"type": "PIPELINEASCODE",
			"pipelineConfig": map[string]any{
				"flow": "sources:\n  main_repo:\n    type: codeup\n    branch: master\n",
			},
		},
	}
	msg := pacBranchWarning("9", []string{"dev"}, p)
	if !strings.Contains(msg, "main_repo=master") || !strings.Contains(msg, "dev") {
		t.Fatalf("yaml fallback warning=%q", msg)
	}
}

func TestPACBranchWarningDoesNotInventMaster(t *testing.T) {
	p := map[string]any{
		"type": "PIPELINEASCODE",
		"pipelineConfig": map[string]any{
			"sources": []any{
				map[string]any{"sign": "main_repo", "type": "codeup", "data": map[string]any{}},
				map[string]any{"sign": "artifact", "type": "flowPipeline", "data": map[string]any{}},
			},
		},
	}
	msg := pacBranchWarning("1", []string{"feature/xxx"}, p)
	if msg == "" {
		t.Fatal("expected generic warning")
	}
	if strings.Contains(msg, "master") {
		t.Fatalf("must not invent master: %q", msg)
	}
}

func TestPACBranchWarningArtifactSourceIgnored(t *testing.T) {
	p := pacPipeline("master", false)
	cfg := p["pipelineConfig"].(map[string]any)
	cfg["sources"] = append(cfg["sources"].([]any), map[string]any{
		"sign": "pkg",
		"type": "flowPipeline",
		"data": map[string]any{},
	})
	if msg := pacBranchWarning("1", []string{"master"}, p); msg != "" {
		t.Fatalf("artifact source should not create mismatch: %q", msg)
	}
}

func TestPipelineRunRequestedBranches(t *testing.T) {
	got := pipelineRunRequestedBranches(`{"branchModeBranchs":["feature/xxx"],"envs":{}}`, true)
	if len(got) != 1 || got[0] != "feature/xxx" {
		t.Fatalf("got=%v", got)
	}
	if got := pipelineRunRequestedBranches(`{"envs":{"A":"b"}}`, true); len(got) != 0 {
		t.Fatalf("no branch: %v", got)
	}
	if got := pipelineRunRequestedBranches("", false); len(got) != 0 {
		t.Fatalf("missing params: %v", got)
	}
}

type pacTriggerHits struct {
	mu   sync.Mutex
	gets int
	post int
}

func pacTriggerServer(t *testing.T, pipeline map[string]any) (*httptest.Server, *pacTriggerHits) {
	t.Helper()
	hits := &pacTriggerHits{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.mu.Lock()
		defer hits.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/pipelines/") && !strings.Contains(r.URL.Path, "/runs") {
			hits.gets++
			_ = json.NewEncoder(w).Encode(pipeline)
			return
		}
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/runs") {
			hits.post++
			_, _ = w.Write([]byte("19"))
			return
		}
		hits.gets++
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func pacTriggerEnv(t *testing.T, srvURL, tag string) {
	t.Helper()
	t.Setenv(config.EnvAccessToken, "test-token-pac-"+tag+"-not-real")
	t.Setenv(config.EnvOrganizationID, "org-pac-"+tag)
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srvURL)
	t.Setenv("YUNXIAO_PROFILE", "")
	prevYes := globalYes
	prevDry := globalDryRun
	globalYes = false
	globalDryRun = false
	t.Cleanup(func() { globalYes = prevYes; globalDryRun = prevDry })
	resetStringFlags(t, pipelineRunTriggerCmd, "pipeline-id", "branch", "params", "params-file", "envs", "comment")
}

func TestPipelineRunTriggerPACBranchDryRunSendsNoRequest(t *testing.T) {
	srv, hits := pacTriggerServer(t, pacPipeline("master", false))
	pacTriggerEnv(t, srv.URL, "dry")
	stdout := withCmdJSONCapture(t)
	var stderr strings.Builder
	prevErr := output.Stderr
	output.Stderr = &stderr
	t.Cleanup(func() { output.Stderr = prevErr })

	rootCmd.SetArgs([]string{
		"pipeline", "run", "trigger",
		"--pipeline-id", "pipe-pac",
		"--branch", "feature/xxx",
		"--dry-run",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	if hits.gets != 0 || hits.post != 0 {
		t.Fatalf("dry-run sent requests get=%d post=%d", hits.gets, hits.post)
	}
	if strings.Contains(stderr.String(), "#442") {
		t.Fatalf("dry-run should not warn: %q", stderr.String())
	}
}

func TestPipelineRunTriggerPACBranchWarnsOnYes(t *testing.T) {
	srv, hits := pacTriggerServer(t, pacPipeline("master", false))
	pacTriggerEnv(t, srv.URL, "yes")
	stdout := withCmdJSONCapture(t)
	globalDryRun = false
	globalYes = true
	var stderr strings.Builder
	prevErr := output.Stderr
	output.Stderr = &stderr
	t.Cleanup(func() { output.Stderr = prevErr })

	rootCmd.SetArgs([]string{
		"pipeline", "run", "trigger",
		"--pipeline-id", "pipe-pac",
		"--branch", "feature/xxx",
		"--yes",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	if hits.gets != 1 || hits.post != 1 {
		t.Fatalf("get=%d post=%d stdout=%s stderr=%s", hits.gets, hits.post, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "main_repo=master") || !strings.Contains(stderr.String(), "feature/xxx") {
		t.Fatalf("stderr=%q", stderr.String())
	}
}

func TestPipelineRunTriggerPACBranchWithoutYesSendsNoRequest(t *testing.T) {
	srv, hits := pacTriggerServer(t, pacPipeline("master", false))
	pacTriggerEnv(t, srv.URL, "noyes")
	stdout := withCmdJSONCapture(t)
	globalDryRun = false
	globalYes = false
	prevExit := processExit
	processExit = func(code int) { panic(exitPanic{code: code}) }
	t.Cleanup(func() { processExit = prevExit })
	rootCmd.SetArgs([]string{
		"pipeline", "run", "trigger",
		"--pipeline-id", "pipe-pac",
		"--branch", "feature/xxx",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitPanic); !ok {
					panic(r)
				}
			}
		}()
		_ = rootCmd.Execute()
	}()
	_ = stdout
	if hits.gets != 0 || hits.post != 0 {
		t.Fatalf("refused trigger sent requests get=%d post=%d", hits.gets, hits.post)
	}
}
