package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/pipelineyaml"
)

func TestAPIErrorHintVariableGroupsNotFound(t *testing.T) {
	ae := &client.APIError{
		Status: 400,
		Method: "POST",
		URL:    "https://example.invalid/oapi/v1/flow/organizations/org/pipelines",
		Body:   `{"errorCode":"1209300","errorMessage":"InvalidPipeline.createOrUpdateError variableGroups:[\"37325\",\"29044\"]不存在"}`,
	}
	body := apiErrorBody(ae)
	if body.Subtype != "yaml_validation" {
		t.Fatalf("subtype=%q", body.Subtype)
	}
	if !strings.Contains(body.Hint, "bind") || !strings.Contains(body.Hint, "1209300") {
		t.Fatalf("hint=%q", body.Hint)
	}
	if apiErrorHint(ae) != pipelineyaml.VariableGroupsNotFoundHint() {
		t.Fatalf("apiErrorHint=%q", apiErrorHint(ae))
	}
}

func TestPipelineCreateDryRunWarnsEmptyVariablesAndGroups(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	t.Cleanup(srv.Close)

	t.Setenv(config.EnvAccessToken, "test-token-pipe-yaml-vg-not-real")
	t.Setenv(config.EnvOrganizationID, "org-pipe-yaml-vg")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")

	yaml := "variableGroups: [37325, 29044]\nvariables:\n  - key: APP_NAME\n    value: blade-system\n  - key: NACOS_PASSWORD\n    value: \"\"\n"
	stdout := withCmdJSONCapture(t)
	globalYes = false
	globalDryRun = false
	resetStringFlags(t, pipelineCreateCmd, "name", "content", "file")
	rootCmd.SetArgs([]string{
		"pipeline", "create",
		"--name", "blade-system-test-hint",
		"--content", yaml,
		"--dry-run",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	if !env.OK || !env.DryRun {
		t.Fatalf("%+v", env)
	}
	raw, _ := json.Marshal(env.Meta)
	s := string(raw)
	if !strings.Contains(s, "NACOS_PASSWORD") || !strings.Contains(s, "1209300") || !strings.Contains(s, "bind") {
		t.Fatalf("expected warnings in meta: %s", s)
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestPipelineFlowVGGetMetaUsageNote(t *testing.T) {
	var gets int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/variableGroups/37325") {
			gets++
			_, _ = io.WriteString(w, `{"id":37325,"name":"zhiyi-test","variables":[{"isEncrypted":true,"name":"NACOS_PASSWORD","value":"ciphertext-not-plain"}]}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"errorCode":"NotFound"}`)
	}))
	t.Cleanup(srv.Close)

	t.Setenv(config.EnvAccessToken, "test-token-pipe-fvg-get-note-not-real")
	t.Setenv(config.EnvOrganizationID, "org-pipe-fvg-get-note")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")

	stdout := withCmdJSONCapture(t)
	globalYes = false
	globalDryRun = false
	resetStringFlags(t, pipelineFlowVGGetCmd, "id")
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "get",
		"--id", "37325",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	if gets != 1 {
		t.Fatalf("gets=%d stdout=%s", gets, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	note, _ := env.Meta["yaml_variable_groups"].(string)
	if !strings.Contains(note, "1209300") || !strings.Contains(note, "bind") {
		t.Fatalf("meta note=%q env=%s", note, stdout.String())
	}
	raw, _ := json.Marshal(env.Data)
	if !strings.Contains(string(raw), "ciphertext-not-plain") {
		t.Fatalf("should keep ciphertext as returned, not drop the field: %s", raw)
	}
}

func TestPipelineCreateLongMentionsVariableGroupsGap(t *testing.T) {
	if !strings.Contains(pipelineCreateCmd.Long, "#420") {
		t.Fatalf("create Long should mention #420: %s", pipelineCreateCmd.Long)
	}
	if !strings.Contains(pipelineFlowVGListCmd.Long, "1209300") {
		t.Fatalf("list Long should mention 1209300: %s", pipelineFlowVGListCmd.Long)
	}
}
