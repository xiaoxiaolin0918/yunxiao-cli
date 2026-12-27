package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
	"github.com/yunxiao-cli/yunxiao/internal/zhiyi"
)

// #445: typed test plan create and add-cases.
// Server quirks sealed here:
//   - POST/PUT .../testPlans ignore testcaseIds in the body (silent, HTTP 200), so create never sends it.
//   - Adding cases is case-sensitive: POST .../testPlans/{planId}/testcases (lowercase) works,
//     .../testCases returns 404.

var testhubPlansCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a test plan (write; does not add cases)",
	Long: "Risk: write\n" +
		"HTTP: POST .../testhub/.../testPlans\n\n" +
		"Creates the plan only. The platform silently ignores testcaseIds on create/update\n" +
		"plan (HTTP 200 but nothing is added), so this command never sends testcaseIds.\n" +
		"Add cases afterwards with: yunxiao testhub plans add-cases --plan-id <id> --case-id <id>... (#445)\n\n" +
		"Required: --name, --manager (plan manager user id; repeatable or comma-separated).\n" +
		"Dates are yyyy-MM-dd. --scope is public or private (platform default public).\n" +
		"--sprint-id requires --project-id.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		name, _ := cmd.Flags().GetString("name")
		projectID, _ := cmd.Flags().GetString("project-id")
		sprintID, _ := cmd.Flags().GetString("sprint-id")
		managers, _ := cmd.Flags().GetStringArray("manager")
		members, _ := cmd.Flags().GetStringArray("member")
		start, _ := cmd.Flags().GetString("start")
		end, _ := cmd.Flags().GetString("end")
		desc, _ := cmd.Flags().GetString("description")
		scope, _ := cmd.Flags().GetString("scope")
		versions, _ := cmd.Flags().GetStringArray("version")

		name = strings.TrimSpace(name)
		if err := requireFlags("name", name); err != nil {
			handleErr(err)
			return
		}
		mgr := splitIDList(managers)
		if len(mgr) == 0 {
			handleErr(fmt.Errorf("missing required flag --manager (test plan manager user id)"))
			return
		}
		if err := checkPlanDate("start", start); err != nil {
			handleErr(err)
			return
		}
		if err := checkPlanDate("end", end); err != nil {
			handleErr(err)
			return
		}
		scope = strings.TrimSpace(scope)
		if scope != "" && scope != "public" && scope != "private" {
			handleErr(fmt.Errorf("--scope must be public or private, got %q", scope))
			return
		}
		if strings.TrimSpace(sprintID) != "" && strings.TrimSpace(projectID) == "" {
			handleErr(fmt.Errorf("--sprint-id requires --project-id (the sprint must belong to that project)"))
			return
		}

		body := map[string]any{"name": name, "managerIdentifiers": mgr}
		if mem := splitIDList(members); len(mem) > 0 {
			body["memberIdentifiers"] = mem
		}
		if v := strings.TrimSpace(projectID); v != "" {
			body["projectIdentifier"] = v
		}
		if v := strings.TrimSpace(sprintID); v != "" {
			body["sprintIdentifier"] = v
		}
		if v := strings.TrimSpace(start); v != "" {
			body["startDate"] = v
		}
		if v := strings.TrimSpace(end); v != "" {
			body["endDate"] = v
		}
		if v := strings.TrimSpace(desc); v != "" {
			body["description"] = v
		}
		if scope != "" {
			body["scope"] = scope
		}
		if vs := splitIDList(versions); len(vs) > 0 {
			body["versionIdentifiers"] = vs
		}

		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.TesthubPath(cmd.Context(), "/testPlans")
		if err != nil {
			handleErr(err)
			return
		}
		after := func(out any, meta map[string]any) (any, map[string]any) {
			id := ""
			if m, ok := out.(map[string]any); ok {
				id = strings.TrimSpace(fmt.Sprint(m["id"]))
				if id == "<nil>" {
					id = ""
				}
			}
			if id != "" {
				zhiyi.EnrichTestPlanMeta(meta, "", id, "")
				meta["add_cases_hint"] = "yunxiao testhub plans add-cases --plan-id " + id + " --case-id <caseId>..."
			}
			meta["note"] = "plan created without test cases: the platform ignores testcaseIds on plan create/update; use testhub plans add-cases to add cases (#445)"
			return out, meta
		}
		handleErr(runJSONMutating(cmd.Context(), c, "testhub plans create", risk.Write, "POST", path, nil, body, after))
	},
}

var testhubPlansAddCasesCmd = &cobra.Command{
	Use:   "add-cases",
	Short: "Add test cases to a test plan (write)",
	Long: "Risk: write\n" +
		"HTTP: POST .../testhub/.../testPlans/{planId}/testcases (lowercase \"testcases\"; the capitalised testCases path returns 404)\n\n" +
		"--case-id is repeatable and accepts comma-separated ids; at most 500 per call.\n" +
		"On success the CLI reads GET .../{planId}/progressRate and reports the number of\n" +
		"cases now in the plan (failureCount + paasCount + postponeCount + todoCount) as\n" +
		"data.planCaseCount, because the platform can answer 200 without adding anything.\n" +
		"If that read fails, data.verifyHint asks you to run testhub plans progress.\n" +
		"HTTP 403 usually means the caller is not a manager of the plan; the error says so.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		planID, _ := cmd.Flags().GetString("plan-id")
		caseIDs, _ := cmd.Flags().GetStringArray("case-id")
		planID = strings.TrimSpace(planID)
		if err := requireFlags("plan-id", planID); err != nil {
			handleErr(err)
			return
		}
		ids := splitIDList(caseIDs)
		if len(ids) == 0 {
			handleErr(fmt.Errorf("missing required flag --case-id (repeatable or comma-separated)"))
			return
		}
		if len(ids) > 500 {
			handleErr(fmt.Errorf("at most 500 test cases per call, got %d; split into several calls", len(ids)))
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.TesthubPath(cmd.Context(), "/testPlans/"+planID+"/testcases")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{"testcaseIds": ids}
		if globalDryRun {
			handleErr(output.DryRunResult(string(risk.Write), c.Preview("POST", path, nil, body)))
			return
		}
		var out any
		if _, err := c.Do(cmd.Context(), "POST", path, nil, body, &out); err != nil {
			handleErr(explainAddCasesError(err, planID))
			return
		}
		data := map[string]any{
			"planId":         planID,
			"requestedCount": len(ids),
			"caseIds":        ids,
			"result":         out,
		}
		meta := map[string]any{"risk": risk.Write}
		zhiyi.EnrichTestPlanMeta(meta, "", planID, "")
		prog, perr := readPlanProgress(cmd.Context(), c, planID)
		if perr != nil {
			data["progressError"] = perr.Error()
			data["verifyHint"] = "could not read plan progress; run: yunxiao testhub plans progress --plan-id " + planID
			meta["warnings"] = []string{"add-cases succeeded but plan progress could not be read; verify with testhub plans progress (#445)"}
		} else {
			data["progress"] = prog
			if n, ok := planCaseCount(prog); ok {
				data["planCaseCount"] = n
			} else {
				data["verifyHint"] = "progress response had no case counts; run: yunxiao testhub plans progress --plan-id " + planID
			}
		}
		handleErr(output.Success(data, meta))
	},
}

var planDateRe = regexp.MustCompile("^[0-9]{4}-[0-9]{2}-[0-9]{2}$")

func checkPlanDate(flag, v string) error {
	v = strings.TrimSpace(v)
	if v == "" || planDateRe.MatchString(v) {
		return nil
	}
	return fmt.Errorf("--%s must be yyyy-MM-dd, got %q", flag, v)
}

// splitIDList flattens repeatable flag values, also splitting comma-separated
// entries, trimming spaces, dropping empties and duplicates (order preserved).
func splitIDList(vals []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range vals {
		for _, p := range strings.Split(v, ",") {
			p = strings.TrimSpace(p)
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func readPlanProgress(ctx context.Context, c *client.Client, planID string) (any, error) {
	path, err := c.TesthubPath(ctx, "/"+planID+"/progressRate")
	if err != nil {
		return nil, err
	}
	var prog any
	if _, err := c.Do(ctx, "GET", path, nil, nil, &prog); err != nil {
		return nil, err
	}
	return prog, nil
}

// planCaseCount sums the progressRate counters. ok is false when none is present.
func planCaseCount(prog any) (int, bool) {
	m, ok := prog.(map[string]any)
	if !ok {
		return 0, false
	}
	total := 0
	found := false
	for _, k := range []string{"failureCount", "paasCount", "postponeCount", "todoCount"} {
		switch v := m[k].(type) {
		case float64:
			total += int(v)
			found = true
		case int:
			total += v
			found = true
		}
	}
	return total, found
}

// explainAddCasesError turns a bare 403 into a readable hint (#445).
func explainAddCasesError(err error, planID string) error {
	var ae *client.APIError
	if !errors.As(err, &ae) {
		return err
	}
	switch ae.Status {
	case http.StatusForbidden:
		return &contextError{
			Context: "testhub plans add-cases " + planID,
			Hint:    "HTTP 403: adding cases usually requires being a manager of this test plan; ask a plan manager to add you as manager, or have them run the command",
			Subtype: "plan_manager_required",
			Err:     err,
		}
	case http.StatusNotFound:
		return &contextError{
			Context: "testhub plans add-cases " + planID,
			Hint:    "HTTP 404: check --plan-id; the add-cases path is lowercase .../testPlans/{planId}/testcases",
			Err:     err,
		}
	}
	return err
}

func init() {
	testhubPlansCreateCmd.Flags().String("name", "", "test plan name (required)")
	testhubPlansCreateCmd.Flags().String("project-id", "", "related project identifier")
	testhubPlansCreateCmd.Flags().String("sprint-id", "", "related sprint identifier (requires --project-id)")
	testhubPlansCreateCmd.Flags().StringArray("manager", nil, "plan manager user id (required; repeatable or comma-separated)")
	testhubPlansCreateCmd.Flags().StringArray("member", nil, "plan member user id (repeatable or comma-separated)")
	testhubPlansCreateCmd.Flags().String("start", "", "start date yyyy-MM-dd")
	testhubPlansCreateCmd.Flags().String("end", "", "end date yyyy-MM-dd")
	testhubPlansCreateCmd.Flags().String("description", "", "test plan description")
	testhubPlansCreateCmd.Flags().String("scope", "", "public|private (platform default public)")
	testhubPlansCreateCmd.Flags().StringArray("version", nil, "related version identifier (repeatable or comma-separated)")
	testhubPlansAddCasesCmd.Flags().String("plan-id", "", "test plan id (required)")
	testhubPlansAddCasesCmd.Flags().StringArray("case-id", nil, "testcase id to add (required; repeatable or comma-separated)")
	testhubPlansCmd.AddCommand(testhubPlansCreateCmd, testhubPlansAddCasesCmd)
}
