package server

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/usxs/mote/internal/theme"
)

const maxThemeUpload = 30 << 20

func (s *Server) activeThemeID() string {
	st := s.db()
	if st == nil {
		return theme.DefaultID
	}
	id := strings.TrimSpace(st.Setting("active_theme", theme.DefaultID))
	if id == "" {
		return theme.DefaultID
	}
	if _, err := s.themes.Get(id); err != nil {
		return theme.DefaultID
	}
	return id
}

// activeThemeDir returns the directory of the active, usable external theme.
func (s *Server) activeThemeDir() (string, bool) {
	st := s.db()
	if st == nil {
		return "", false
	}
	id := strings.TrimSpace(st.Setting("active_theme", theme.DefaultID))
	if id == "" || id == theme.DefaultID {
		return "", false
	}
	t, err := s.themes.Get(id)
	if err != nil || !t.External || t.Path == "" {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(t.Path, "index.html")); err != nil {
		return "", false
	}
	return t.Path, true
}

// activeFrontendRoot selects the active external theme, falling back to the
// embedded frontend at any sign of trouble. It is intentionally uncached so a
// switch takes effect on the next request without restarting the process.
func (s *Server) activeFrontendRoot() fs.FS {
	if s.frontend == nil {
		return nil
	}
	if dir, ok := s.activeThemeDir(); ok {
		return os.DirFS(dir)
	}
	return s.frontend
}

// activeThemeIsExternal reports whether the current public template comes
// from a themes directory. External assets must not be cached aggressively:
// the same theme id can be replaced on disk while the server keeps running.
func (s *Server) activeThemeIsExternal() bool {
	_, ok := s.activeThemeDir()
	return ok
}

func (s *Server) handleAdminThemes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	writeOK(w, map[string]any{
		"themes": s.themes.List(),
		"active": s.activeThemeID(),
		"dir":    s.themes.Dir(),
	}, nil)
}

func (s *Server) handleAdminThemeActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		id = theme.DefaultID
	}
	if _, err := s.themes.Get(id); err != nil {
		writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在或已损坏")
		return
	}
	if err := st.SetSettings(r.Context(), map[string]string{"active_theme": id}); err != nil {
		writeStoreError(w, err)
		return
	}
	writeOK(w, map[string]any{"active": id}, nil)
}

func (s *Server) handleAdminTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	active := s.activeThemeID()
	if err := s.themes.Remove(id); err != nil {
		switch {
		case errors.Is(err, theme.ErrBuiltin):
			writeFail(w, http.StatusBadRequest, "builtin_theme", "内置主题不能删除")
		case errors.Is(err, theme.ErrNotFound):
			writeFail(w, http.StatusNotFound, "theme_not_found", "主题不存在")
		default:
			writeStoreError(w, err)
		}
		return
	}
	if active == id {
		active = theme.DefaultID
		if err := st.SetSettings(r.Context(), map[string]string{"active_theme": active}); err != nil {
			writeStoreError(w, err)
			return
		}
	}
	writeOK(w, map[string]any{"deleted": true, "active": active}, nil)
}

func (s *Server) handleAdminThemeInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if s.requireStore(w) == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxThemeUpload+(1<<20))
	if err := r.ParseMultipartForm(maxThemeUpload + (1 << 20)); err != nil {
		s.badRequest(w, "无法读取上传内容")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.badRequest(w, "请选择主题 zip 文件")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		s.badRequest(w, "仅支持 .zip 主题包")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxThemeUpload+1))
	if err != nil {
		s.badRequest(w, "读取上传内容失败")
		return
	}
	if len(data) > maxThemeUpload {
		s.badRequest(w, "主题包不能超过 30MB")
		return
	}
	t, err := s.themes.InstallZip(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		switch {
		case errors.Is(err, theme.ErrExists):
			writeFail(w, http.StatusConflict, "theme_exists", "同名主题已安装，请先删除后重试")
		case errors.Is(err, theme.ErrInvalidTheme):
			s.badRequest(w, err.Error())
		default:
			writeStoreError(w, err)
		}
		return
	}
	writeCreated(w, t)
}

func (s *Server) handleAdminThemePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	t, err := s.themes.Get(id)
	if err != nil || !t.External {
		http.NotFound(w, r)
		return
	}
	file, err := s.themes.PreviewFile(id, t.Preview)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentTypeFor(filepath.Base(file)))
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, file)
}
