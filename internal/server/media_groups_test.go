package server_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

type mediaGroupResp struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	UUID      string `json:"uuid"`
	IsDefault bool   `json:"is_default"`
	Count     int64  `json:"count"`
}

type mediaResp struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	GroupID   int64  `json:"group_id"`
	GroupUUID string `json:"group_uuid"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

func uploadTestMedia(t *testing.T, c *client, groupID int64) (int, response, mediaResp) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if groupID > 0 {
		if err := mw.WriteField("group_id", strconv.FormatInt(groupID, 10)); err != nil {
			t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile("file", "测试图片.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/media", &body)
	req.Host = "blog.example.com"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", "http://blog.example.com")
	req.AddCookie(c.cookie)
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	var resp response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode upload response: %v body=%s", err, rec.Body.String())
	}
	var media mediaResp
	if resp.OK {
		_ = json.Unmarshal(resp.Data, &media)
	}
	return rec.Code, resp, media
}

func listMediaGroups(t *testing.T, c *client) []mediaGroupResp {
	t.Helper()
	code, resp, raw := c.call(http.MethodGet, "/api/admin/media/groups", "", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("list groups: %d %+v %s", code, resp.Error, raw)
	}
	var groups []mediaGroupResp
	if err := json.Unmarshal(resp.Data, &groups); err != nil {
		t.Fatalf("decode groups: %v", err)
	}
	return groups
}

func publicMediaRequest(srv http.Handler, method, path, referer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Host = "blog.example.com"
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestMediaGroupsCRUDAndValidation(t *testing.T) {
	_, c := configuredInstance(t)

	groups := listMediaGroups(t, c)
	if len(groups) != 1 || !groups[0].IsDefault || groups[0].UUID != "default" || groups[0].Name != "默认分组" {
		t.Fatalf("initial groups = %+v", groups)
	}
	defaultGroup := groups[0]

	// Auto-generated UUID.
	code, resp, _ := c.call(http.MethodPost, "/api/admin/media/groups", "http://blog.example.com", map[string]any{
		"name": "  文章配图  ",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create auto group: %d %+v", code, resp.Error)
	}
	var autoGroup mediaGroupResp
	_ = json.Unmarshal(resp.Data, &autoGroup)
	if autoGroup.Name != "文章配图" || autoGroup.IsDefault || len(autoGroup.UUID) != 36 || autoGroup.UUID == "default" {
		t.Fatalf("auto group = %+v", autoGroup)
	}

	// Manually specified UUID is normalized to lowercase.
	const customUUID = "123E4567-E89B-42D3-A456-426614174000"
	code, resp, _ = c.call(http.MethodPost, "/api/admin/media/groups", "http://blog.example.com", map[string]any{
		"name": "相册", "uuid": customUUID,
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create custom group: %d %+v", code, resp.Error)
	}
	var customGroup mediaGroupResp
	_ = json.Unmarshal(resp.Data, &customGroup)
	if customGroup.UUID != strings.ToLower(customUUID) {
		t.Fatalf("custom UUID = %q", customGroup.UUID)
	}

	// Invalid names and UUIDs are rejected with clear errors.
	for _, tc := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"empty name", map[string]any{"name": "   "}, 400, "invalid_group_name"},
		{"long name", map[string]any{"name": strings.Repeat("长", 81)}, 400, "invalid_group_name"},
		{"reserved uuid", map[string]any{"name": "保留", "uuid": "default"}, 400, "invalid_group_uuid"},
		{"bad uuid", map[string]any{"name": "坏 UUID", "uuid": "not-a-uuid"}, 400, "invalid_group_uuid"},
		{"duplicate name", map[string]any{"name": "文章配图"}, 409, "group_name_exists"},
		{"duplicate uuid", map[string]any{"name": "重复 UUID", "uuid": customUUID}, 409, "group_uuid_exists"},
	} {
		code, resp, _ := c.call(http.MethodPost, "/api/admin/media/groups", "http://blog.example.com", tc.body)
		if code != tc.status || resp.Error == nil || resp.Error.Code != tc.code {
			t.Errorf("%s: status=%d err=%+v, want %d %s", tc.name, code, resp.Error, tc.status, tc.code)
		}
	}

	// Rename allowed for every group; UUID is immutable.
	code, resp, _ = c.call(http.MethodPut, "/api/admin/media/groups/"+strconv.FormatInt(defaultGroup.ID, 10), "http://blog.example.com", map[string]any{
		"name": "默认素材", "uuid": "default",
	})
	if code != 200 || !resp.OK {
		t.Fatalf("rename default group: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodPut, "/api/admin/media/groups/"+strconv.FormatInt(customGroup.ID, 10), "http://blog.example.com", map[string]any{
		"name": "相册", "uuid": "123e4567-e89b-42d3-a456-426614174001",
	})
	if code != 400 || resp.Error == nil || resp.Error.Code != "group_uuid_immutable" {
		t.Fatalf("change uuid: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodPut, "/api/admin/media/groups/"+strconv.FormatInt(customGroup.ID, 10), "http://blog.example.com", map[string]any{
		"name": "新相册",
	})
	if code != 200 || !resp.OK {
		t.Fatalf("rename custom group: %d %+v", code, resp.Error)
	}

	// Default group cannot be deleted; empty custom groups can.
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/media/groups/"+strconv.FormatInt(defaultGroup.ID, 10), "http://blog.example.com", nil)
	if code != 400 || resp.Error == nil || resp.Error.Code != "default_group_undeletable" {
		t.Fatalf("delete default group: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/media/groups/"+strconv.FormatInt(customGroup.ID, 10), "http://blog.example.com", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("delete custom group: %d %+v", code, resp.Error)
	}
	groups = listMediaGroups(t, c)
	if len(groups) != 2 || groups[0].UUID != "default" {
		t.Fatalf("groups after delete = %+v", groups)
	}
}

func TestMediaGroupUploadMoveStableURLAndHotlink(t *testing.T) {
	_, c := configuredInstance(t)

	groups := listMediaGroups(t, c)
	defaultGroup := groups[0]

	createGroup := func(name string) mediaGroupResp {
		t.Helper()
		code, resp, _ := c.call(http.MethodPost, "/api/admin/media/groups", "http://blog.example.com", map[string]any{"name": name})
		if code != 201 || !resp.OK {
			t.Fatalf("create group %s: %d %+v", name, code, resp.Error)
		}
		var g mediaGroupResp
		_ = json.Unmarshal(resp.Data, &g)
		return g
	}
	sourceGroup := createGroup("来源分组")
	targetGroup := createGroup("目标分组")

	// Upload without group_id keeps the legacy default-group behavior and all
	// media files use stable flat URLs regardless of group.
	code, resp, defaultMedia := uploadTestMedia(t, c, 0)
	if code != 201 || !resp.OK {
		t.Fatalf("upload default: %d %+v", code, resp.Error)
	}
	if defaultMedia.GroupID != defaultGroup.ID || defaultMedia.GroupUUID != "default" ||
		!strings.HasPrefix(defaultMedia.Path, "/media/") || strings.HasPrefix(defaultMedia.Path, "/media/default/") {
		t.Fatalf("default upload = %+v", defaultMedia)
	}

	code, resp, media := uploadTestMedia(t, c, sourceGroup.ID)
	if code != 201 || !resp.OK {
		t.Fatalf("upload custom: %d %+v", code, resp.Error)
	}
	if media.GroupID != sourceGroup.ID || media.GroupUUID != sourceGroup.UUID ||
		!strings.HasPrefix(media.Path, "/media/") || strings.Contains(media.Path, sourceGroup.UUID) {
		t.Fatalf("custom upload = %+v", media)
	}
	code, resp, _ = uploadTestMedia(t, c, 987654321)
	if code != 404 || resp.Error == nil || resp.Error.Code != "group_not_found" {
		t.Fatalf("upload unknown group: %d %+v", code, resp.Error)
	}

	// Group counts and list filtering.
	groups = listMediaGroups(t, c)
	for _, g := range groups {
		switch g.ID {
		case defaultGroup.ID:
			if g.Count != 1 {
				t.Errorf("default count = %d", g.Count)
			}
		case sourceGroup.ID:
			if g.Count != 1 {
				t.Errorf("source count = %d", g.Count)
			}
		}
	}
	code, resp, raw := c.call(http.MethodGet, "/api/admin/media?group_id="+strconv.FormatInt(sourceGroup.ID, 10), "", nil)
	if code != 200 || !strings.Contains(string(resp.Data), media.Path) || strings.Contains(string(resp.Data), defaultMedia.Path) {
		t.Fatalf("list source group: %d %s", code, raw)
	}

	// References point at the stable URL.
	postContent := "![cover](" + media.Path + ")"
	code, resp, raw = c.call(http.MethodPost, "/api/admin/posts", "http://blog.example.com", map[string]any{
		"title": "分组移动", "slug": "group-move", "content": postContent,
		"excerpt": "摘录 " + media.Path, "cover": media.Path, "status": "published",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create post: %d %+v %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodPost, "/api/admin/moments", "http://blog.example.com", map[string]any{
		"content": "瞬间 " + media.Path, "images": []string{media.Path}, "status": "published",
	})
	if code != 201 || !resp.OK {
		t.Fatalf("create moment: %d %+v %s", code, resp.Error, raw)
	}
	code, resp, raw = c.call(http.MethodPut, "/api/admin/settings", "http://blog.example.com", map[string]any{
		"site": map[string]any{"title": "Mote Test", "logo": media.Path},
	})
	if code != 200 || !resp.OK {
		t.Fatalf("save settings: %d %+v %s", code, resp.Error, raw)
	}

	// Moving changes group membership only: path, files and references stay.
	code, resp, raw = c.call(http.MethodPost, "/api/admin/media/move", "http://blog.example.com", map[string]any{
		"ids": []int64{media.ID}, "group_id": targetGroup.ID,
	})
	if code != 200 || !resp.OK {
		t.Fatalf("move media: %d %+v %s", code, resp.Error, raw)
	}
	var moveResult struct {
		Moved   int         `json:"moved"`
		Skipped int         `json:"skipped"`
		Items   []mediaResp `json:"items"`
	}
	_ = json.Unmarshal(resp.Data, &moveResult)
	if moveResult.Moved != 1 || moveResult.Skipped != 0 || len(moveResult.Items) != 1 {
		t.Fatalf("move result = %+v", moveResult)
	}
	moved := moveResult.Items[0]
	if moved.Path != media.Path || moved.GroupID != targetGroup.ID || moved.GroupUUID != targetGroup.UUID {
		t.Fatalf("moved media = %+v", moved)
	}
	for endpoint, marker := range map[string]string{
		"/api/v1/posts/group-move": media.Path,
		"/api/v1/site":             media.Path,
		"/api/v1/moments":          media.Path,
	} {
		code, _, body := c.call(http.MethodGet, endpoint, "", nil)
		if code != 200 || !strings.Contains(string(body), marker) {
			t.Fatalf("%s after move: %d %s", endpoint, code, body)
		}
	}

	// Media remains at its stable URL with hotlink protection headers.
	rec := publicMediaRequest(c.srv, http.MethodGet, media.Path, "")
	if rec.Code != 200 {
		t.Fatalf("media after move = %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("media Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
		t.Errorf("CORP = %q", got)
	}
	if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Referer") {
		t.Errorf("Vary = %v", rec.Header().Values("Vary"))
	}
	for _, tc := range []struct {
		referer string
		status  int
	}{
		{"https://blog.example.com/hello", 200},
		{"https://blog.example.com:443/hello", 200},
		{"http://blog.example.com:80/hello", 200},
		{"https://evil.example.com/hello", 403},
		{"https://blog.example.com.evil.test/hello", 403},
		{"not a url", 403},
	} {
		rec = publicMediaRequest(c.srv, http.MethodGet, media.Path, tc.referer)
		if rec.Code != tc.status {
			t.Errorf("referer %q: status = %d, want %d", tc.referer, rec.Code, tc.status)
		}
		if rec.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("referer %q: CORP = %q", tc.referer, rec.Header().Get("Cross-Origin-Resource-Policy"))
		}
	}
	rec = publicMediaRequest(c.srv, http.MethodPost, media.Path, "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST media = %d", rec.Code)
	}
	for _, missing := range []string{"/media/default/missing-file.webp", "/media/missing-file.webp", "/media/"} {
		rec = publicMediaRequest(c.srv, http.MethodGet, missing, "")
		if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("missing/invalid media %s = %d cache=%q", missing, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}

	// Self move is skipped; deleting a non-empty group is rejected.
	code, resp, _ = c.call(http.MethodPost, "/api/admin/media/move", "http://blog.example.com", map[string]any{
		"ids": []int64{media.ID}, "group_id": targetGroup.ID,
	})
	if code != 200 || !resp.OK {
		t.Fatalf("self move: %d %+v", code, resp.Error)
	}
	_ = json.Unmarshal(resp.Data, &moveResult)
	if moveResult.Moved != 0 || moveResult.Skipped != 1 {
		t.Fatalf("self move result = %+v", moveResult)
	}
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/media/groups/"+strconv.FormatInt(targetGroup.ID, 10), "http://blog.example.com", nil)
	if code != 409 || resp.Error == nil || resp.Error.Code != "group_not_empty" {
		t.Fatalf("delete non-empty target: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodPost, "/api/admin/media/move", "http://blog.example.com", map[string]any{
		"media_ids": []int64{media.ID}, "group_uuid": defaultGroup.UUID,
	})
	if code != 200 || !resp.OK {
		t.Fatalf("move back to default: %d %+v", code, resp.Error)
	}
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/media/groups/"+strconv.FormatInt(defaultGroup.ID, 10), "http://blog.example.com", nil)
	if code != 400 || resp.Error == nil || resp.Error.Code != "default_group_undeletable" {
		t.Fatalf("delete default: %d %+v", code, resp.Error)
	}
	for _, g := range []mediaGroupResp{sourceGroup, targetGroup} {
		code, resp, _ = c.call(http.MethodDelete, "/api/admin/media/groups/"+strconv.FormatInt(g.ID, 10), "http://blog.example.com", nil)
		if code != 200 || !resp.OK {
			t.Fatalf("delete empty group %s: %d %+v", g.Name, code, resp.Error)
		}
	}

	// Deleting media removes the file so both stable and old-style paths 404.
	code, resp, _ = c.call(http.MethodDelete, "/api/admin/media/"+strconv.FormatInt(media.ID, 10), "http://blog.example.com", nil)
	if code != 200 || !resp.OK {
		t.Fatalf("delete media: %d %+v", code, resp.Error)
	}
	for _, gone := range []string{media.Path, "/media/default/" + strings.TrimPrefix(media.Path, "/media/")} {
		rec = publicMediaRequest(c.srv, http.MethodGet, gone, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s after delete = %d, want 404", gone, rec.Code)
		}
	}
}
