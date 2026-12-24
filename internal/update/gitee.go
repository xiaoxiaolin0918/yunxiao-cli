package update

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// DefaultGiteeRepo is the public Gitee mirror (sliverTwo/yunxiao-cli).
const DefaultGiteeRepo = "sliverTwo/yunxiao-cli"

// EnvGiteeRepo overrides the Gitee mirror owner/repo. Set to "off" to disable the Gitee fallback.
const EnvGiteeRepo = "YUNXIAO_CLI_GITEE_REPO"

// DefaultExplicitLookupTimeout bounds the combined GitHub+Gitee lookup for
// yunxiao update / doctor --check-update (DefaultHTTPClient alone allows 60s).
const DefaultExplicitLookupTimeout = 20 * time.Second

// mirrorGrace is how long a successful source waits for the other source so the
// newer of the two can be chosen, without waiting for a hanging peer.
const mirrorGrace = 1500 * time.Millisecond

// Source names recorded on Release.Source.
const (
	SourceGitHub = "github"
	SourceGitee  = "gitee"
)

var gitRefTagRe = regexp.MustCompile(`refs/tags/([^\s\x00\^]+)`)

var (
	githubAPIBase = "https://api.github.com"
	giteeAPIBase  = "https://gitee.com/api/v5"
	giteeWebBase  = "https://gitee.com"
)

// GiteeRepo returns the Gitee mirror owner/repo, or "" when the fallback is disabled.
// The fallback is also disabled when YUNXIAO_CLI_GITHUB_REPO points at a non-default repo.
func GiteeRepo() string {
	if GithubRepo() != DefaultRepo {
		return ""
	}
	v := strings.Trim(strings.TrimSpace(os.Getenv(EnvGiteeRepo)), "/")
	switch strings.ToLower(v) {
	case "off", "0", "false", "no", "none":
		return ""
	case "":
		return DefaultGiteeRepo
	}
	return v
}

func giteeGet(ctx context.Context, client HTTPDoer, u string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "yunxiao-cli-self-update")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func isVersionTag(name string) bool {
	n := NormalizeVersion(name)
	if n == "" || n[0] < '0' || n[0] > '9' {
		return false
	}
	core, _ := splitPre(n)
	for _, p := range strings.Split(core, ".") {
		if p == "" {
			return false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// MaxVersionTag returns the highest version tag (semver-ish compare), ignoring non-version names.
func MaxVersionTag(names []string) string {
	best := ""
	for _, n := range names {
		n = strings.TrimSpace(n)
		if !isVersionTag(n) {
			continue
		}
		if best == "" || Compare(best, n) < 0 {
			best = n
		}
	}
	return best
}

// FetchLatestGiteeRelease finds the highest version tag on the Gitee mirror.
// Gitee /releases/latest returns the most recently created release, not the highest
// version, so it is never used. Tag sources, in order:
//  1. git ref advertisement (https://gitee.com/<repo>.git/info/refs): lists every tag
//     and is not subject to the anonymous API rate limit (observed HTTP 403).
//  2. API v5 tags list (paginated).
//  3. tags.atom feed (latest 10 tags only).
//
// Download URLs are derived from the tag, so no release metadata is needed.
func FetchLatestGiteeRelease(ctx context.Context, client HTTPDoer, giteeRepo string) (*Release, error) {
	if client == nil {
		client = DefaultHTTPClient()
	}
	if giteeRepo == "" {
		return nil, fmt.Errorf("Gitee fallback disabled")
	}
	var errs []string
	names, err := giteeTagsFromGitRefs(ctx, client, giteeRepo)
	if err != nil {
		errs = append(errs, err.Error())
	}
	if MaxVersionTag(names) == "" {
		apiNames, apiErr := giteeTagsFromAPI(ctx, client, giteeRepo)
		if apiErr != nil {
			errs = append(errs, apiErr.Error())
		}
		names = append(names, apiNames...)
	}
	if MaxVersionTag(names) == "" {
		atomNames, atomErr := giteeTagsFromAtom(ctx, client, giteeRepo)
		if atomErr != nil {
			errs = append(errs, atomErr.Error())
		}
		names = append(names, atomNames...)
	}
	tag := MaxVersionTag(names)
	if tag == "" {
		if len(errs) == 0 {
			errs = append(errs, "no version tags")
		}
		return nil, fmt.Errorf("Gitee %s: %s", giteeRepo, strings.Join(errs, "; "))
	}
	return &Release{
		TagName: tag,
		HTMLURL: giteeWebBase + "/" + giteeRepo + "/releases/tag/" + url.PathEscape(tag),
		Source:  SourceGitee,
	}, nil
}

func giteeTagsFromGitRefs(ctx context.Context, client HTTPDoer, giteeRepo string) ([]string, error) {
	u := giteeWebBase + "/" + giteeRepo + ".git/info/refs?service=git-upload-pack"
	body, status, err := giteeGet(ctx, client, u)
	if err != nil {
		return nil, fmt.Errorf("Gitee git refs: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("Gitee git refs %s: HTTP %d", u, status)
	}
	var names []string
	for _, m := range gitRefTagRe.FindAllStringSubmatch(string(body), -1) {
		names = append(names, m[1])
	}
	return names, nil
}

func giteeTagsFromAPI(ctx context.Context, client HTTPDoer, giteeRepo string) ([]string, error) {
	var names []string
	for page := 1; page <= 10; page++ {
		u := fmt.Sprintf("%s/repos/%s/tags?per_page=100&page=%d", giteeAPIBase, giteeRepo, page)
		body, status, err := giteeGet(ctx, client, u)
		if err != nil {
			return names, fmt.Errorf("Gitee tags: %w", err)
		}
		if status != http.StatusOK {
			return names, fmt.Errorf("Gitee API %s: HTTP %d: %s", u, status, truncate(string(body), 200))
		}
		var tags []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(body, &tags); err != nil {
			return names, fmt.Errorf("Gitee tags: %w", err)
		}
		for _, t := range tags {
			names = append(names, t.Name)
		}
		if len(tags) < 100 {
			break
		}
	}
	return names, nil
}

func giteeTagsFromAtom(ctx context.Context, client HTTPDoer, giteeRepo string) ([]string, error) {
	u := giteeWebBase + "/" + giteeRepo + "/tags.atom"
	body, status, err := giteeGet(ctx, client, u)
	if err != nil {
		return nil, fmt.Errorf("Gitee tags.atom: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("Gitee tags.atom %s: HTTP %d", u, status)
	}
	var feed struct {
		Entries []struct {
			Title string `xml:"title"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("Gitee tags.atom: %w", err)
	}
	var names []string
	for _, e := range feed.Entries {
		names = append(names, strings.TrimSpace(e.Title))
	}
	return names, nil
}

type lookupOutcome struct {
	rel *Release
	err error
}

// LookupLatestRelease queries GitHub and the Gitee mirror in parallel and returns
// the newer release. GitHub wins ties (its assets are the canonical ones).
// When one source succeeds, the other gets at most mirrorGrace (bounded by ctx)
// to answer. Errors only when both fail.
func LookupLatestRelease(ctx context.Context, client HTTPDoer, repo string) (*Release, error) {
	if client == nil {
		client = DefaultHTTPClient()
	}
	if repo == "" {
		repo = GithubRepo()
	}
	gitee := GiteeRepo()
	if repo != DefaultRepo {
		gitee = ""
	}

	ghCh := make(chan lookupOutcome, 1)
	go func() {
		rel, err := FetchLatestRelease(ctx, client, repo)
		if rel != nil {
			rel.Source = SourceGitHub
		}
		ghCh <- lookupOutcome{rel, err}
	}()
	if gitee == "" {
		o := <-ghCh
		return o.rel, o.err
	}
	geCh := make(chan lookupOutcome, 1)
	go func() {
		rel, err := FetchLatestGiteeRelease(ctx, client, gitee)
		geCh <- lookupOutcome{rel, err}
	}()

	var gh, ge *lookupOutcome
	var grace <-chan time.Time
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for gh == nil || ge == nil {
		select {
		case o := <-ghCh:
			gh = &o
		case o := <-geCh:
			ge = &o
		case <-grace:
			return pickRelease(gh, ge, ctx.Err())
		case <-ctx.Done():
			// Give goroutines that already finished a chance to be collected.
			for i := 0; i < 2; i++ {
				select {
				case o := <-ghCh:
					gh = &o
				case o := <-geCh:
					ge = &o
				default:
				}
			}
			return pickRelease(gh, ge, ctx.Err())
		}
		if gh != nil && ge != nil {
			return pickRelease(gh, ge, nil)
		}
		if grace == nil && ((gh != nil && gh.err == nil && gh.rel != nil) || (ge != nil && ge.err == nil && ge.rel != nil)) {
			timer = time.NewTimer(mirrorGrace)
			grace = timer.C
		}
	}
	return pickRelease(gh, ge, nil)
}

func pickRelease(gh, ge *lookupOutcome, ctxErr error) (*Release, error) {
	ghOK := gh != nil && gh.err == nil && gh.rel != nil
	geOK := ge != nil && ge.err == nil && ge.rel != nil
	switch {
	case ghOK && geOK:
		if Compare(gh.rel.TagName, ge.rel.TagName) < 0 {
			return ge.rel, nil
		}
		return gh.rel, nil
	case ghOK:
		return gh.rel, nil
	case geOK:
		return ge.rel, nil
	}
	var parts []string
	if gh != nil && gh.err != nil {
		parts = append(parts, "github: "+gh.err.Error())
	}
	if ge != nil && ge.err != nil {
		parts = append(parts, "gitee: "+ge.err.Error())
	}
	if ctxErr != nil {
		parts = append(parts, ctxErr.Error())
	}
	if len(parts) == 0 {
		parts = append(parts, "no release source answered")
	}
	return nil, fmt.Errorf("latest release lookup failed (%s)", strings.Join(parts, "; "))
}

// GiteeReleaseDownloadURL builds the Gitee attachment URL for tag + asset name.
func GiteeReleaseDownloadURL(tag, name string) string {
	gitee := GiteeRepo()
	if gitee == "" || strings.TrimSpace(tag) == "" || strings.TrimSpace(name) == "" {
		return ""
	}
	tag = strings.TrimSpace(tag)
	if !strings.HasPrefix(tag, "v") && !strings.HasPrefix(tag, "V") {
		tag = "v" + tag
	}
	return giteeWebBase + "/" + gitee + "/releases/download/" + url.PathEscape(tag) + "/" + url.PathEscape(name)
}

// IsGiteeDownloadURL reports whether u points at the Gitee mirror.
func IsGiteeDownloadURL(u string) bool {
	return strings.HasPrefix(u, giteeWebBase+"/")
}

func appendUnique(urls []string, extra string) []string {
	if extra == "" {
		return urls
	}
	for _, u := range urls {
		if u == extra {
			return urls
		}
	}
	return append(urls, extra)
}

// ArchiveDownloadCandidatesWithMirror is ArchiveDownloadCandidates plus the Gitee
// attachment as the last fallback.
func ArchiveDownloadCandidatesWithMirror(archiveName, assetURL, tag string) []string {
	return appendUnique(ArchiveDownloadCandidates(archiveName, assetURL), GiteeReleaseDownloadURL(tag, archiveName))
}
