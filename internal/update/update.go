// Package update checks the canonical GitHub repository for a newer release.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/usxs/mote/internal/version"
)

// State is the payload shown by the admin banner.
type State struct {
	Repo         string `json:"repo"`
	Current      string `json:"current"`
	CurrentBase  string `json:"current_base,omitempty"`
	Channel      string `json:"channel,omitempty"`
	Latest       string `json:"latest,omitempty"`
	HasUpdate    bool   `json:"has_update"`
	Relation     string `json:"relation,omitempty"`
	ReleaseURL   string `json:"release_url,omitempty"`
	ReleaseNotes string `json:"release_notes,omitempty"`
	ReleasedAt   string `json:"released_at,omitempty"`
	CheckedAt    int64  `json:"checked_at"`
	Error        string `json:"error,omitempty"`
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
}

// Checker polls GitHub releases and caches the answer.
type Checker struct {
	repo    string
	current string
	token   string
	apiBase string
	client  *http.Client
	ttl     time.Duration

	mu        sync.RWMutex
	state     State
	expiresAt time.Time
}

// New builds a checker. repo is "owner/name" and current is the running tag.
func New(repo, current, token string) *Checker {
	return &Checker{
		repo:    strings.TrimSpace(repo),
		current: strings.TrimPrefix(strings.TrimSpace(current), "v"),
		token:   strings.TrimSpace(token),
		apiBase: "https://api.github.com",
		client:  &http.Client{Timeout: 12 * time.Second},
		ttl:     6 * time.Hour,
	}
}

// Enabled reports whether a repository was configured.
func (c *Checker) Enabled() bool { return c != nil && c.repo != "" }

// Repo returns the watched repository slug.
func (c *Checker) Repo() string {
	if c == nil {
		return ""
	}
	return c.repo
}

// State returns the cached state, refreshing it when stale.
func (c *Checker) State(ctx context.Context) State {
	if c == nil || c.repo == "" {
		return State{Current: version.Version, HasUpdate: false}
	}
	c.mu.RLock()
	state, expiresAt := c.state, c.expiresAt
	c.mu.RUnlock()
	if time.Now().Before(expiresAt) {
		return state
	}
	return c.Refresh(ctx)
}

// Refresh forces a GitHub API call.
func (c *Checker) Refresh(ctx context.Context) State {
	if c == nil || c.repo == "" {
		return State{Current: version.Version}
	}
	state := State{Repo: c.repo, Current: c.current, CheckedAt: time.Now().Unix()}
	currentInfo, currentOK := version.ParseInfo(c.current)
	if currentOK {
		state.CurrentBase = currentInfo.Core
		state.Channel = string(currentInfo.Channel)
	} else {
		state.Channel = "unknown"
	}
	release, err := c.fetchLatest(ctx)
	if err != nil {
		state.Error = err.Error()
		state.Relation = "unknown"
		c.storeFor(state, 10*time.Minute)
		return state
	}
	if release == nil {
		state.Relation = "no_release"
		c.storeFor(state, time.Hour)
		return state
	}
	if !version.IsReleaseTag(release.TagName) {
		state.Error = fmt.Sprintf("GitHub 最新 Release 的版本号无效: %s", strings.TrimSpace(release.TagName))
		state.Relation = "unknown"
		c.storeFor(state, 30*time.Minute)
		return state
	}
	latestInfo, _ := version.ParseInfo(release.TagName)
	state.Latest = latestInfo.Core
	state.ReleaseURL = release.HTMLURL
	state.ReleaseNotes = release.Body
	state.ReleasedAt = release.PublishedAt
	if !currentOK || currentInfo.Core == "" {
		state.Error = "当前版本号无法解析，无法与 GitHub Release 比较"
		state.Relation = "unknown"
		c.storeFor(state, 30*time.Minute)
		return state
	}
	switch version.CompareCore(latestInfo.Core, currentInfo.Core) {
	case 1:
		state.HasUpdate = true
		state.Relation = "update_available"
	case -1:
		state.Relation = "ahead"
	default:
		switch currentInfo.Channel {
		case version.ChannelPrerelease:
			// The same core as a stable release is still an upgrade from a
			// release candidate or beta build.
			state.HasUpdate = true
			state.Relation = "update_available"
		case version.ChannelDevelopment:
			state.Relation = "development"
		default:
			state.Relation = "up_to_date"
		}
	}
	c.store(state)
	return state
}

// store saves state and sets when it may be refreshed again.
func (c *Checker) store(state State) {
	c.storeFor(state, c.ttl)
}

func (c *Checker) storeFor(state State, ttl time.Duration) {
	c.mu.Lock()
	c.state = state
	c.expiresAt = time.Now().Add(ttl)
	c.mu.Unlock()
}

func (c *Checker) fetchLatest(ctx context.Context) (*githubRelease, error) {
	base := strings.TrimRight(c.apiBase, "/")
	if base == "" {
		base = "https://api.github.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+c.repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Mote/"+version.Version)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("检查更新失败: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		// No published release yet: not an error worth alarming the user with.
		return nil, nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, fmt.Errorf("GitHub API 触发限流，请稍后再试")
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return nil, fmt.Errorf("解析更新信息失败: %w", err)
	}
	if release.Draft || release.Prerelease {
		return nil, nil
	}
	return &release, nil
}

// Start runs a background loop until ctx is cancelled.
func (c *Checker) Start(ctx context.Context, interval time.Duration) {
	if c == nil || c.repo == "" {
		return
	}
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				c.Refresh(ctx)
				timer.Reset(interval)
			}
		}
	}()
}
