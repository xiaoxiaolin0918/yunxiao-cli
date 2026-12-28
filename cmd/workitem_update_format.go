package cmd

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/client"
)

// #448: UpdateWorkitem treats a description update without formatType as RICHTEXT,
// so a MARKDOWN work item silently loses Markdown rendering. When --description is
// sent and --format-type is omitted, read the current formatType (one read-only GET,
// also under --dry-run) and send it back unchanged.

func normalizeWorkitemFormatType(v string) (string, error) {
	u := strings.ToUpper(strings.TrimSpace(v))
	switch u {
	case "MARKDOWN", "RICHTEXT":
		return u, nil
	}
	return "", fmt.Errorf("--format-type 只接受 MARKDOWN 或 RICHTEXT，收到 %q", v)
}

var (
	mdHeadingRe = regexp.MustCompile("(?m)^ {0,3}#{1,6}\\s+\\S")
	mdTableRe   = regexp.MustCompile("(?m)^\\s*\\|?\\s*:?-{3,}:?\\s*\\|")
	mdLinkRe    = regexp.MustCompile("\\[[^\\]\\n]+\\]\\([^)\\n]+\\)")
	mdListRe    = regexp.MustCompile("(?m)^\\s*(?:[-*+]\\s+|\\d+\\.\\s+)\\S")
)

// descriptionLooksLikeMarkdown reports common Markdown syntax: ATX headings,
// fenced code, tables, links/images, bold, inline code, lists, block quotes.
func descriptionLooksLikeMarkdown(s string) bool {
	if s == "" {
		return false
	}
	if mdHeadingRe.MatchString(s) || mdTableRe.MatchString(s) || mdLinkRe.MatchString(s) || mdListRe.MatchString(s) {
		return true
	}
	if strings.Contains(s, "```") || strings.Contains(s, "**") {
		return true
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "> ") {
			return true
		}
	}
	return false
}

func workitemFormatTypeOf(item map[string]any) string {
	s, _ := item["formatType"].(string)
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "MARKDOWN" || s == "RICHTEXT" {
		return s
	}
	return ""
}

func loadWorkitemForFormat(ctx context.Context, c *client.Client, id string, item *map[string]any) (map[string]any, error) {
	if *item != nil {
		return *item, nil
	}
	loaded, err := fetchWorkItemMap(ctx, c, id)
	if err != nil {
		return nil, err
	}
	*item = loaded
	return loaded, nil
}

// applyWorkitemUpdateFormatType fills body["formatType"] for workitem update.
// Returns a Chinese warning (possibly empty) for the fallback case where the
// original formatType cannot be determined.
func applyWorkitemUpdateFormatType(cmd *cobra.Command, c *client.Client, id string, body map[string]any, item *map[string]any) (string, error) {
	flagVal, _ := cmd.Flags().GetString("format-type")
	explicit := strings.TrimSpace(flagVal)
	if explicit == "" {
		if v, ok := body["formatType"]; ok {
			explicit = strings.TrimSpace(fmt.Sprint(v))
			if explicit == "" {
				delete(body, "formatType")
			}
		}
	}
	_, hasDesc := body["description"]
	if explicit != "" {
		norm, err := normalizeWorkitemFormatType(explicit)
		if err != nil {
			return "", err
		}
		body["formatType"] = norm
		if !hasDesc {
			// UpdateWorkitem applies the description format together with the
			// description, so resend the current description unchanged.
			loaded, err := loadWorkitemForFormat(cmd.Context(), c, id, item)
			if err != nil {
				return "", fmt.Errorf("只传 --format-type 时需要同时带上原描述，但读取工作项 %s 失败: %w。请同时传入 --description", id, err)
			}
			if desc, ok := loaded["description"].(string); ok && desc != "" {
				body["description"] = desc
			}
		}
		return "", nil
	}
	if !hasDesc {
		delete(body, "formatType")
		return "", nil
	}
	loaded, err := loadWorkitemForFormat(cmd.Context(), c, id, item)
	if err != nil {
		return "", fmt.Errorf("无法读取工作项 %s 的原 formatType，已停止更新描述，避免服务端把描述格式改成 RICHTEXT: %w。请重试，或显式传入 --format-type MARKDOWN 或 --format-type RICHTEXT", id, err)
	}
	if ft := workitemFormatTypeOf(loaded); ft != "" {
		body["formatType"] = ft
		return "", nil
	}
	desc, _ := body["description"].(string)
	if descriptionLooksLikeMarkdown(desc) {
		return fmt.Sprintf("未能从工作项读到原 formatType，请求体未带 formatType，服务端会按 RICHTEXT 保存描述；当前描述含 Markdown 语法，网页可能不再按 Markdown 渲染。下一步：加上 --format-type MARKDOWN 重试，例如 yunxiao workitem update --id %s --description <全文> --format-type MARKDOWN --yes", id), nil
	}
	return "", nil
}
