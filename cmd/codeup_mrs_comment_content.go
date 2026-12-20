package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yunxiao-cli/yunxiao/internal/client"
)

// #433: UpdateChangeRequestComment rejects a body with only "resolved"
// (HTTP 400: Invalid param value [null]: "content" not given), although the
// official doc marks content optional. resolve/reopen therefore look up the
// original comment content via ListMergeRequestComments and send it back
// unchanged together with resolved.

// mrCommentContentLookup describes how the original content was found (meta).
type mrCommentContentLookup struct {
	Content string
	Via     string
}

func mrCommentString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// findMRComment walks root comments and their replies (child_comments_list, recursive).
func findMRComment(items []any, bizID string) (map[string]any, bool) {
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if mrCommentString(m, "comment_biz_id", "commentBizId") == bizID {
			return m, true
		}
		for _, key := range []string{"child_comments_list", "childCommentsList", "childComments"} {
			if kids, ok := m[key].([]any); ok {
				if found, ok := findMRComment(kids, bizID); ok {
					return found, true
				}
			}
		}
	}
	return nil, false
}

func listMRCommentsForLookup(ctx context.Context, c *client.Client, listPath string, body map[string]any) ([]any, error) {
	var out any
	if err := c.Post(ctx, listPath, body, &out); err != nil {
		return nil, err
	}
	if items, ok := out.([]any); ok {
		return items, nil
	}
	if items := client.ExtractListItems(out); items != nil {
		return items, nil
	}
	if m, ok := out.(map[string]any); ok {
		if inner, ok := m["result"]; ok {
			if items, ok := inner.([]any); ok {
				return items, nil
			}
			return client.ExtractListItems(inner), nil
		}
	}
	return nil, nil
}

// lookupMRCommentContent finds the current content of comment bizID.
// It asks for comment_biz_id_list first (documented to return from the root
// comment), then falls back to listing all GLOBAL_COMMENT and INLINE_COMMENT in
// DRAFT,OPENED. No resolved filter is sent, so reopen can still find resolved comments.
func lookupMRCommentContent(ctx context.Context, c *client.Client, repoID, localID, bizID string) (*mrCommentContentLookup, error) {
	listPath, err := c.CodeupPath(ctx, "/repositories/"+repoID+"/changeRequests/"+localID+"/comments/list")
	if err != nil {
		return nil, err
	}
	base := func() map[string]any {
		return map[string]any{
			"comment_type": "GLOBAL_COMMENT,INLINE_COMMENT",
			"state":        "DRAFT,OPENED",
		}
	}
	byID := base()
	byID["comment_biz_id_list"] = []string{bizID}
	var errs []string
	found := false
	deleted := false
	for _, step := range []struct {
		via  string
		body map[string]any
	}{{"comments/list comment_biz_id_list", byID}, {"comments/list all", base()}} {
		items, err := listMRCommentsForLookup(ctx, c, listPath, step.body)
		if err != nil {
			errs = append(errs, step.via+": "+err.Error())
			continue
		}
		m, ok := findMRComment(items, bizID)
		if !ok {
			continue
		}
		found = true
		if d, _ := m["is_deleted"].(bool); d {
			deleted = true
			continue
		}
		if v, present := m["content"]; present && v != nil {
			if s, ok := v.(string); ok {
				return &mrCommentContentLookup{Content: s, Via: step.via}, nil
			}
		}
	}
	switch {
	case len(errs) == 2:
		return nil, fmt.Errorf("could not read MR comments to get the original content of %s: %s", bizID, strings.Join(errs, "; "))
	case deleted:
		return nil, fmt.Errorf("comment %s is deleted; refusing to send its content back", bizID)
	case found:
		return nil, fmt.Errorf("comment %s was found but has no content to send back", bizID)
	case len(errs) == 1:
		return nil, fmt.Errorf("comment %s not found in MR %s comments, and one lookup failed (%s)", bizID, localID, errs[0])
	}
	return nil, fmt.Errorf("comment %s not found in MR %s comments (GLOBAL_COMMENT/INLINE_COMMENT, DRAFT/OPENED, including replies)", bizID, localID)
}

func mrCommentContentHint(repo, localID, bizID string) string {
	return fmt.Sprintf("UpdateChangeRequestComment requires content together with resolved (#433); the CLI reads the original content from comments list and never sends resolved alone. Check the id with: yunxiao codeup mrs comments list --repo %s --local-id %s (replies are nested in child_comments_list)", repo, localID)
}

// mrCommentUpdateError adds a hint when the platform rejects the update for a missing content.
func mrCommentUpdateError(err error, repo, localID, bizID string) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	var ae *client.APIError
	if errors.As(err, &ae) && ae.Status >= 400 && ae.Status < 500 && strings.Contains(msg, "content") {
		return &contextError{Err: err, Hint: mrCommentContentHint(repo, localID, bizID)}
	}
	return err
}
