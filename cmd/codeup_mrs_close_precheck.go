package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
	"github.com/yunxiao-cli/yunxiao/internal/zhiyi"
)

// precheckMrsClose (#454) reads the current MR detail (one read-only GET,
// also under --dry-run) before the close POST. A MERGED or CLOSED MR is
// refused locally with a structured subtype and a Chinese next step, instead
// of forwarding the platform HTTP 400 "can not close merge request".
// The GET failure is fatal (fail closed, same as merge precheck #130).
// A passing check returns a meta.precheck / request.precheck map including mr_status.
func precheckMrsClose(ctx context.Context, c *client.Client, repoID, localID string) (map[string]any, error) {
	detailPath, err := c.CodeupPath(ctx, "/repositories/"+repoID+"/changeRequests/"+localID)
	if err != nil {
		return nil, err
	}
	var out any
	if _, err := c.Do(ctx, "GET", detailPath, nil, nil, &out); err != nil {
		return nil, &contextError{
			Context: "close precheck GET " + detailPath,
			Hint:    "无法读取该 MR 详情，已停止关闭，不会发送 close POST。请先查看：yunxiao codeup mrs get --repo <repo> --local-id " + localID,
			Err:     err,
		}
	}
	mr := zhiyi.UnwrapMergeRequestPayload(asStringMap(out))
	if mr == nil {
		return nil, &detailedError{
			Subtype: "mr_detail_unreadable",
			Message: fmt.Sprintf("close precheck: MR %s detail is not a JSON object; refusing to close blindly", localID),
			Hint:    "请先查看原始详情：yunxiao codeup mrs get --repo <repo> --local-id " + localID + " --full",
			Details: map[string]any{"local_id": localID},
		}
	}
	status := zhiyi.MRStatus(mr)
	pre := map[string]any{
		"status":    "ok",
		"source":    "changeRequests/" + localID,
		"mr_status": status,
	}
	getHint := "yunxiao codeup mrs get --repo <repo> --local-id " + localID
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "MERGED":
		return nil, &detailedError{
			Subtype: "mr_already_merged",
			Message: fmt.Sprintf("close precheck: MR !%s is already merged (status MERGED); nothing to close", localID),
			Hint:    "该 MR 已合入，无需关闭。查看状态：" + getHint,
			Details: map[string]any{"local_id": localID, "mr_status": status},
		}
	case "CLOSED":
		return nil, &detailedError{
			Subtype: "mr_closed",
			Message: fmt.Sprintf("close precheck: MR !%s is already closed (status CLOSED); nothing to close", localID),
			Hint:    "该 MR 已关闭，无需再次关闭。查看状态：" + getHint,
			Details: map[string]any{"local_id": localID, "mr_status": status},
		}
	}
	return pre, nil
}

// runMrsClose is the mrs close execution path (#454): same gate contract as
// runJSONMutating (high-risk-write → --yes before any request). After the gate,
// a read-only precheck runs before the close POST. A failing precheck refuses
// the close without POSTing; success attaches meta.precheck.
// Dry-run is handled by the command before this is called, so the preview can
// include request.precheck.
func runMrsClose(ctx context.Context, c *client.Client, repoID, localID, path string, rp client.RequestPreview) error {
	return runMutating("codeup mrs close", risk.HighRiskWrite, globalDryRun, globalYes, rp, func() error {
		pre, perr := precheckMrsClose(ctx, c, repoID, localID)
		if perr != nil {
			return perr
		}
		var out any
		if _, err := c.Do(ctx, "POST", path, nil, nil, &out); err != nil {
			return err
		}
		meta := map[string]any{"risk": risk.HighRiskWrite, "precheck": pre}
		return output.Success(out, meta)
	})
}
