package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeMirrors serves GitHub- and Gitee-shaped endpoints from one httptest server.
type fakeMirrors struct {
	githubStatus int
	githubTag    string
	githubDelay  time.Duration
	giteeTags    []string
	giteeStatus  int
	giteeDelay   time.Duration
	giteeLatest  string // what /releases/latest would (wrongly) say
	refsStatus   int
	refsTags     []string // nil => same as giteeTags
	atomStatus   int
	latestHits   *int32
	hits         map[string]*int32
}

func (f *fakeMirrors) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/gh/"):
			if f.githubDelay > 0 {
				select {
				case <-time.After(f.githubDelay):
				case <-r.Context().Done():
					return
				}
			}
			if f.githubStatus != 0 && f.githubStatus != 200 {
				w.WriteHeader(f.githubStatus)
				_, _ = w.Write([]byte("rate limited"))
				return
			}
			_ = json.NewEncoder(w).Encode(Release{TagName: f.githubTag, HTMLURL: "https://github.com/x/releases/tag/" + f.githubTag})
		case strings.HasSuffix(p, ".git/info/refs"):
			if f.refsStatus != 0 && f.refsStatus != 200 {
				w.WriteHeader(f.refsStatus)
				return
			}
			rt := f.refsTags
			if rt == nil {
				rt = f.giteeTags
			}
			var b strings.Builder
			for _, n := range rt {
				b.WriteString("0040" + strings.Repeat("a", 40) + " refs/tags/" + n + "\n")
				b.WriteString("0042" + strings.Repeat("b", 40) + " refs/tags/" + n + "^{}\n")
			}
			_, _ = w.Write([]byte(b.String()))
		case strings.HasSuffix(p, "/tags.atom"):
			if f.atomStatus != 0 && f.atomStatus != 200 {
				w.WriteHeader(f.atomStatus)
				return
			}
			var b strings.Builder
			b.WriteString(`<feed xmlns="http://www.w3.org/2005/Atom">`)
			for _, n := range f.giteeTags {
				b.WriteString("<entry><title>" + n + "</title></entry>")
			}
			b.WriteString("</feed>")
			_, _ = w.Write([]byte(b.String()))
		case strings.Contains(p, "/releases/latest"):
			if f.latestHits != nil {
				atomic.AddInt32(f.latestHits, 1)
			}
			_ = json.NewEncoder(w).Encode(Release{TagName: f.giteeLatest})
		case strings.HasSuffix(p, "/tags"):
			if f.giteeDelay > 0 {
				select {
				case <-time.After(f.giteeDelay):
				case <-r.Context().Done():
					return
				}
			}
			if f.giteeStatus != 0 && f.giteeStatus != 200 {
				w.WriteHeader(f.giteeStatus)
				return
			}
			if r.URL.Query().Get("page") != "1" {
				_, _ = w.Write([]byte("[]"))
				return
			}
			var tags []map[string]string
			for _, n := range f.giteeTags {
				tags = append(tags, map[string]string{"name": n})
			}
			_ = json.NewEncoder(w).Encode(tags)
		case strings.Contains(p, "/releases/tags/"):
			tag := p[strings.LastIndex(p, "/")+1:]
			_ = json.NewEncoder(w).Encode(Release{TagName: tag, Assets: []Asset{{Name: "checksums.txt", BrowserDownloadURL: "https://gitee.com/x/" + tag}}})
		default:
			w.WriteHeader(404)
		}
	})
}

func setupMirrors(t *testing.T, f *fakeMirrors) {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	og, oge, ow := githubAPIBase, giteeAPIBase, giteeWebBase
	githubAPIBase = srv.URL + "/gh"
	giteeAPIBase = srv.URL + "/api/v5"
	giteeWebBase = srv.URL
	t.Cleanup(func() { githubAPIBase, giteeAPIBase, giteeWebBase = og, oge, ow })
	t.Setenv(EnvGithubRepo, "")
	t.Setenv(EnvGiteeRepo, "")
	t.Setenv(EnvDownloadBase, "")
}

func TestMaxVersionTagIgnoresStringOrder(t *testing.T) {
	// Gitee lists tags in string order: v0.16.9 sorts after v0.16.50.
	got := MaxVersionTag([]string{"v0.15.4", "v0.16.9", "v0.16.50", "v0.16.10", "nightly", ""})
	if got != "v0.16.50" {
		t.Fatalf("MaxVersionTag = %q, want v0.16.50", got)
	}
	if got := MaxVersionTag([]string{"foo", "bar"}); got != "" {
		t.Fatalf("non-version tags should yield empty, got %q", got)
	}
	if Compare("v0.16.9", "v0.16.50") >= 0 {
		t.Fatal("v0.16.9 must be older than v0.16.50")
	}
}

func TestGiteeLatestEndpointIsNotUsed(t *testing.T) {
	setupMirrors(t, &fakeMirrors{
		githubStatus: 503,
		giteeTags:    []string{"v0.16.9", "v0.16.49", "v0.16.50"},
		giteeLatest:  "v0.16.9",
	})
	rel, err := FetchLatestGiteeRelease(context.Background(), nil, DefaultGiteeRepo)
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.16.50" || rel.Source != SourceGitee {
		t.Fatalf("got %+v, want v0.16.50 from gitee", rel)
	}
}

func TestGiteeTagSourcesFallbacks(t *testing.T) {
	var latestHits int32
	// git refs unavailable, API rate limited (403): fall through to tags.atom.
	setupMirrors(t, &fakeMirrors{refsStatus: 500, giteeStatus: 403, giteeTags: []string{"v0.16.49", "v0.16.50"}, giteeLatest: "v0.16.9", latestHits: &latestHits})
	rel, err := FetchLatestGiteeRelease(context.Background(), nil, DefaultGiteeRepo)
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.16.50" {
		t.Fatalf("atom fallback got %q", rel.TagName)
	}
	if atomic.LoadInt32(&latestHits) != 0 {
		t.Fatal("Gitee /releases/latest must never be queried")
	}

	// git refs win over API ordering.
	setupMirrors(t, &fakeMirrors{refsTags: []string{"v0.16.9", "v0.16.50"}, giteeTags: []string{"v0.16.9"}})
	rel, err = FetchLatestGiteeRelease(context.Background(), nil, DefaultGiteeRepo)
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.16.50" {
		t.Fatalf("git refs got %q", rel.TagName)
	}

	setupMirrors(t, &fakeMirrors{refsStatus: 500, giteeStatus: 403, atomStatus: 500})
	if _, err := FetchLatestGiteeRelease(context.Background(), nil, DefaultGiteeRepo); err == nil {
		t.Fatal("all Gitee sources failing must error")
	}
}

func TestLookupFallsBackToGiteeWhenGitHubFails(t *testing.T) {
	setupMirrors(t, &fakeMirrors{
		githubStatus: 403,
		giteeTags:    []string{"v0.16.9", "v0.16.50"},
		giteeLatest:  "v0.16.9",
	})
	rel, err := LookupLatestRelease(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.16.50" || rel.Source != SourceGitee {
		t.Fatalf("got %+v", rel)
	}
}

func TestLookupFallsBackWhenGitHubHangs(t *testing.T) {
	setupMirrors(t, &fakeMirrors{
		githubTag:   "v0.16.50",
		githubDelay: 10 * time.Second,
		giteeTags:   []string{"v0.16.50"},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	rel, err := LookupLatestRelease(ctx, &http.Client{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Source != SourceGitee || rel.TagName != "v0.16.50" {
		t.Fatalf("got %+v", rel)
	}
	if el := time.Since(start); el > 4*time.Second {
		t.Fatalf("fallback took %s, should return soon after grace", el)
	}
}

func TestLookupPicksNewerOfBoth(t *testing.T) {
	setupMirrors(t, &fakeMirrors{githubTag: "v0.16.49", giteeTags: []string{"v0.16.50"}})
	rel, err := LookupLatestRelease(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.16.50" || rel.Source != SourceGitee {
		t.Fatalf("newer Gitee should win: %+v", rel)
	}

	setupMirrors(t, &fakeMirrors{githubTag: "v0.16.50", giteeTags: []string{"v0.16.50", "v0.16.9"}})
	rel, err = LookupLatestRelease(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Source != SourceGitHub {
		t.Fatalf("tie should prefer GitHub: %+v", rel)
	}

	setupMirrors(t, &fakeMirrors{githubTag: "v0.16.51", giteeTags: []string{"v0.16.50"}})
	rel, err = LookupLatestRelease(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.16.51" || rel.Source != SourceGitHub {
		t.Fatalf("newer GitHub should win: %+v", rel)
	}
}

func TestLookupGitHubOKGiteeFails(t *testing.T) {
	setupMirrors(t, &fakeMirrors{githubTag: "v0.16.50", giteeStatus: 500})
	rel, err := LookupLatestRelease(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Source != SourceGitHub {
		t.Fatalf("got %+v", rel)
	}
}

func TestLookupBothFail(t *testing.T) {
	setupMirrors(t, &fakeMirrors{githubStatus: 500, giteeStatus: 500})
	_, err := LookupLatestRelease(context.Background(), nil, "")
	if err == nil || !strings.Contains(err.Error(), "github:") || !strings.Contains(err.Error(), "gitee:") {
		t.Fatalf("want combined error, got %v", err)
	}
}

func TestLookupGiteeDisabledForRepoOverride(t *testing.T) {
	setupMirrors(t, &fakeMirrors{githubStatus: 500, giteeTags: []string{"v0.16.50"}})
	t.Setenv(EnvGithubRepo, "someone/fork")
	if _, err := LookupLatestRelease(context.Background(), nil, ""); err == nil {
		t.Fatal("Gitee fallback must be off when GitHub repo is overridden")
	}
	t.Setenv(EnvGithubRepo, "")
	t.Setenv(EnvGiteeRepo, "off")
	if _, err := LookupLatestRelease(context.Background(), nil, ""); err == nil {
		t.Fatal("Gitee fallback must be off when YUNXIAO_CLI_GITEE_REPO=off")
	}
}

func TestHintFallsBackToGitee(t *testing.T) {
	setupMirrors(t, &fakeMirrors{githubStatus: 502, giteeTags: []string{"v0.16.9", "v99.0.0"}})
	dir := t.TempDir()
	var buf strings.Builder
	MaybePrintUpdateHint(context.Background(), HintConfig{
		CurrentVersion: "0.16.50",
		CommandName:    "whoami",
		ConfigDir:      dir,
		Stderr:         &buf,
		Now:            time.Unix(1_700_000_000, 0),
	})
	if !strings.Contains(buf.String(), "0.16.50 → 99.0.0") {
		t.Fatalf("hint should come from Gitee fallback, got %q", buf.String())
	}
}

func TestArchiveCandidatesAppendGiteeLast(t *testing.T) {
	setupMirrors(t, &fakeMirrors{})
	name := "yunxiao-cli-0.16.50-linux-amd64.tar.gz"
	urls := ArchiveDownloadCandidatesWithMirror(name, "https://github.com/xiaoxiaolin0918/yunxiao-cli/releases/download/v0.16.50/"+name, "v0.16.50")
	last := urls[len(urls)-1]
	if !strings.HasSuffix(last, "/sliverTwo/yunxiao-cli/releases/download/v0.16.50/"+name) || !IsGiteeDownloadURL(last) {
		t.Fatalf("last candidate should be Gitee mirror, got %v", urls)
	}
	if !strings.Contains(urls[0], "github.com") {
		t.Fatalf("GitHub stays first: %v", urls)
	}
	t.Setenv(EnvGiteeRepo, "off")
	if got := GiteeReleaseDownloadURL("v0.16.50", name); got != "" {
		t.Fatalf("disabled mirror should give no URL, got %s", got)
	}
}

type countingDoer struct{ n int32 }

func (c *countingDoer) Do(req *http.Request) (*http.Response, error) {
	atomic.AddInt32(&c.n, 1)
	return nil, errors.New("offline")
}

func TestGiteeDownloadMissingAttachmentFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		fmt.Fprint(w, `{"message":"404 Not Found"}`)
	}))
	defer srv.Close()
	dest := t.TempDir() + "/a.zip"
	_, err := DownloadFirstOK(context.Background(), nil, []string{srv.URL + "/releases/download/v0.16.49/a.zip"}, dest)
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("missing Gitee attachment must fail clearly, got %v", err)
	}
}
