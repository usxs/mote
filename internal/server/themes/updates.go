package themes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/theme"
	"github.com/usxs/mote/internal/version"
)

const (
	themeUpdateSuccessTTL   = 6 * time.Hour
	themeUpdateFailureTTL   = 10 * time.Minute
	themeUpdateNoReleaseTTL = time.Hour
	themeUpdateTimeout      = 15 * time.Second
)

var updateRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// ThemeUpdateState describes the result of checking one theme's GitHub release.
type ThemeUpdateState struct {
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	HasUpdate  bool   `json:"has_update"`
	Relation   string `json:"relation"`
	ReleaseURL string `json:"release_url"`
	ReleasedAt string `json:"released_at"`
	CheckedAt  int64  `json:"checked_at"`
	Error      string `json:"error"`
}

// ThemeUpdatesResponse is the payload for the admin theme update endpoints.
type ThemeUpdatesResponse struct {
	Enabled bool                        `json:"enabled"`
	States  map[string]ThemeUpdateState `json:"states"`
}

type themeUpdateCacheEntry struct {
	state     ThemeUpdateState
	expiresAt time.Time
}

type themeUpdateInflight struct {
	done  chan struct{}
	state ThemeUpdateState
}

// UpdateCache caches per-theme update checks. Successful checks are cached for
// six hours, failures for ten minutes and missing releases for one hour.
type UpdateCache struct {
	mu       sync.Mutex
	entries  map[string]themeUpdateCacheEntry
	inflight map[string]*themeUpdateInflight
	now      func() time.Time

	successTTL   time.Duration
	failureTTL   time.Duration
	noReleaseTTL time.Duration
}

// NewUpdateCache creates an empty theme update cache with production TTLs.
func NewUpdateCache() *UpdateCache {
	return &UpdateCache{
		entries:      map[string]themeUpdateCacheEntry{},
		inflight:     map[string]*themeUpdateInflight{},
		successTTL:   themeUpdateSuccessTTL,
		failureTTL:   themeUpdateFailureTTL,
		noReleaseTTL: themeUpdateNoReleaseTTL,
	}
}

// SetNow overrides the clock used for checked_at and cache expiry (tests).
func (c *UpdateCache) SetNow(now func() time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}

// SetTTLs overrides cache lifetimes for successful, failed and no-release
// checks. Non-positive values keep the existing/default TTL.
func (c *UpdateCache) SetTTLs(success, failure, noRelease time.Duration) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if success > 0 {
		c.successTTL = success
	}
	if failure > 0 {
		c.failureTTL = failure
	}
	if noRelease > 0 {
		c.noReleaseTTL = noRelease
	}
	c.mu.Unlock()
}

func (c *UpdateCache) ensureLocked() {
	if c.entries == nil {
		c.entries = map[string]themeUpdateCacheEntry{}
	}
	if c.inflight == nil {
		c.inflight = map[string]*themeUpdateInflight{}
	}
	if c.successTTL <= 0 {
		c.successTTL = themeUpdateSuccessTTL
	}
	if c.failureTTL <= 0 {
		c.failureTTL = themeUpdateFailureTTL
	}
	if c.noReleaseTTL <= 0 {
		c.noReleaseTTL = themeUpdateNoReleaseTTL
	}
}

func (c *UpdateCache) nowLocked() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *UpdateCache) ttlForLocked(state ThemeUpdateState) time.Duration {
	if state.Error != "" {
		return c.failureTTL
	}
	if state.Relation == "no_release" {
		return c.noReleaseTTL
	}
	return c.successTTL
}

// InvalidateTheme drops cached checks for one theme id.
func (c *UpdateCache) InvalidateTheme(id string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	for key := range c.entries {
		if themeIDFromUpdateKey(key) == id {
			delete(c.entries, key)
		}
	}
	c.mu.Unlock()
}

// Clear drops every cached check.
func (c *UpdateCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries = map[string]themeUpdateCacheEntry{}
	c.mu.Unlock()
}

func (c *UpdateCache) pruneLocked(valid map[string]bool) {
	for key := range c.entries {
		if !valid[key] {
			delete(c.entries, key)
		}
	}
}

func updateCacheKey(id, repo, current string) string {
	return id + "\x00" + repo + "\x00" + strings.TrimSpace(current)
}

func themeIDFromUpdateKey(key string) string {
	if i := strings.IndexByte(key, 0); i >= 0 {
		return key[:i]
	}
	return key
}

func validUpdateRepository(repo string) bool {
	if len(repo) == 0 || len(repo) > 200 || !updateRepoPattern.MatchString(repo) {
		return false
	}
	for _, segment := range strings.Split(repo, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// CheckThemeUpdates checks every installed theme that declares a valid
// repository. When force is true cached results are ignored and all checks run
// again.
func (s *Service) CheckThemeUpdates(ctx context.Context, force bool) ThemeUpdatesResponse {
	resp := ThemeUpdatesResponse{Enabled: true, States: map[string]ThemeUpdateState{}}
	mgr := s.manager()
	if mgr == nil {
		return resp
	}
	cache := s.deps.Updates
	if cache == nil {
		cache = NewUpdateCache()
	}
	type updateJob struct {
		theme   theme.Theme
		repo    string
		key     string
		current string
	}
	var jobs []updateJob
	validKeys := map[string]bool{}
	for _, t := range mgr.List() {
		repo := strings.TrimSpace(t.Repository)
		if repo == "" || !validUpdateRepository(repo) {
			continue
		}
		key := updateCacheKey(t.ID, repo, t.Version)
		validKeys[key] = true
		jobs = append(jobs, updateJob{theme: t, repo: repo, key: key, current: t.Version})
	}
	results := make([]ThemeUpdateState, len(jobs))
	var wg sync.WaitGroup
	for i := range jobs {
		wg.Add(1)
		go func(i int, job updateJob) {
			defer wg.Done()
			results[i] = s.resolveThemeUpdate(ctx, cache, job.theme, job.repo, job.key, force)
		}(i, jobs[i])
	}
	wg.Wait()
	for i, job := range jobs {
		resp.States[job.theme.ID] = results[i]
	}
	cache.mu.Lock()
	cache.pruneLocked(validKeys)
	cache.mu.Unlock()
	return resp
}

func (s *Service) resolveThemeUpdate(ctx context.Context, cache *UpdateCache, t theme.Theme, repo, key string, force bool) ThemeUpdateState {
	cache.mu.Lock()
	cache.ensureLocked()
	if !force {
		if entry, ok := cache.entries[key]; ok && cache.nowLocked().Before(entry.expiresAt) {
			state := entry.state
			cache.mu.Unlock()
			return state
		}
	}
	if call, ok := cache.inflight[key]; ok {
		cache.mu.Unlock()
		select {
		case <-call.done:
			cache.mu.Lock()
			state := call.state
			cache.mu.Unlock()
			return state
		case <-ctx.Done():
			return ThemeUpdateState{
				ID:         t.ID,
				Repository: repo,
				Current:    strings.TrimPrefix(strings.TrimSpace(t.Version), "v"),
				HasUpdate:  false,
				Relation:   "unknown",
				CheckedAt:  cache.currentTime().Unix(),
				Error:      "检查主题更新已取消",
			}
		}
	}
	call := &themeUpdateInflight{done: make(chan struct{})}
	cache.inflight[key] = call
	cache.mu.Unlock()

	state := s.fetchThemeUpdateState(ctx, t, repo, cache.currentTime())

	cache.mu.Lock()
	cache.ensureLocked()
	expiresAt := cache.nowLocked().Add(cache.ttlForLocked(state))
	cache.entries[key] = themeUpdateCacheEntry{state: state, expiresAt: expiresAt}
	call.state = state
	delete(cache.inflight, key)
	close(call.done)
	cache.mu.Unlock()
	return state
}

func (c *UpdateCache) currentTime() time.Time {
	c.mu.Lock()
	now := c.nowLocked()
	c.mu.Unlock()
	return now
}

func (s *Service) fetchThemeUpdateState(ctx context.Context, t theme.Theme, repo string, now time.Time) ThemeUpdateState {
	state := ThemeUpdateState{
		ID:         t.ID,
		Repository: repo,
		CheckedAt:  now.Unix(),
	}
	rawCurrent := strings.TrimSpace(t.Version)
	currentInfo, currentOK := version.ParseInfo(rawCurrent)
	if !currentOK || currentInfo.Core == "" {
		state.Current = rawCurrent
		state.Relation = "unknown"
		state.Error = "当前主题版本号无法解析，无法与 GitHub Release 比较"
		return state
	}
	state.Current = currentInfo.Core
	release, err := s.fetchLatestThemeRelease(ctx, repo)
	if err != nil {
		state.Relation = "unknown"
		state.Error = err.Error()
		return state
	}
	if release == nil {
		state.Relation = "no_release"
		return state
	}
	tag := strings.TrimSpace(release.TagName)
	if !version.IsReleaseTag(tag) {
		state.Relation = "unknown"
		state.Error = fmt.Sprintf("GitHub 最新 Release 的版本号无效: %s", tag)
		return state
	}
	latestInfo, ok := version.ParseInfo(tag)
	if !ok || latestInfo.Core == "" {
		state.Relation = "unknown"
		state.Error = fmt.Sprintf("GitHub 最新 Release 的版本号无效: %s", tag)
		return state
	}
	state.Latest = latestInfo.Core
	state.ReleaseURL = strings.TrimSpace(release.HTMLURL)
	state.ReleasedAt = release.PublishedAt
	switch version.CompareCore(latestInfo.Core, currentInfo.Core) {
	case 1:
		state.HasUpdate = true
		state.Relation = "update_available"
	case -1:
		state.Relation = "ahead"
	default:
		state.Relation = "up_to_date"
	}
	return state
}

func (s *Service) fetchLatestThemeRelease(ctx context.Context, repo string) (*githubReleaseInfo, error) {
	reqCtx, cancel := context.WithTimeout(ctx, themeUpdateTimeout)
	defer cancel()
	base := s.ThemeGitHubBase()
	client := s.ThemeHTTP()
	token := strings.TrimSpace(os.Getenv("MOTE_UPDATE_TOKEN"))
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return nil, fmt.Errorf("构造主题更新请求失败")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Mote/"+version.Version)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("检查主题更新失败: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, fmt.Errorf("GitHub API 触发限流，请稍后再试")
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("解析主题 Release 信息失败: %w", err)
	}
	if len(body) > 1<<20 {
		return nil, fmt.Errorf("解析主题 Release 信息失败: 响应体超过 1MB 限制")
	}
	var release githubReleaseInfo
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, fmt.Errorf("解析主题 Release 信息失败: %w", err)
	}
	if release.Draft || release.Prerelease {
		return nil, nil
	}
	return &release, nil
}

// HandleAdminThemeUpdates returns cached theme update states, refreshing stale
// entries inside the request. It never starts background polling.
func (s *Service) HandleAdminThemeUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	httpx.WriteOK(w, s.CheckThemeUpdates(r.Context(), false), nil)
}

// HandleAdminThemeUpdatesCheck force-refreshes every checkable theme.
func (s *Service) HandleAdminThemeUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	httpx.WriteOK(w, s.CheckThemeUpdates(r.Context(), true), nil)
}
