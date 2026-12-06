package server

import (
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/usxs/mote/internal/config"
)

type adminPathRequest struct {
	CurrentPath string `json:"current_path"`
	NewPath     string `json:"new_path"`
	Password    string `json:"password"`
	Code        string `json:"code"`
}

func (s *Server) handleAdminPathGet(w http.ResponseWriter, r *http.Request) {
	cfg := s.configSnapshot()
	payload := map[string]any{
		"path":          cfg.AdminPath,
		"editable":      !cfg.AdminPathLocked(),
		"retired_count": len(cfg.RetiredAdminPaths),
	}
	writeOK(w, payload, nil)
}

func (s *Server) handleAdminPathUpdate(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请使用浏览器会话修改管理员入口")
		return
	}
	if !s.adminPathLimiter.allow(clientIP(r)) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
		return
	}
	cfg := s.configSnapshot()
	if cfg.AdminPathLocked() {
		writeFail(w, http.StatusConflict, "admin_path_locked", "管理员入口由 MOTE_ADMIN_PATH 环境变量管理，无法在后台修改")
		return
	}
	var req adminPathRequest
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	if strings.TrimSpace(req.NewPath) == "" {
		s.badRequest(w, "请输入新的管理员入口")
		return
	}
	newPath, err := config.NormalizeAdminPath(req.NewPath)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	currentPath := cfg.AdminPath
	providedCurrent := strings.TrimSpace(req.CurrentPath)
	if normalized, err := config.NormalizeAdminPath(providedCurrent); err == nil {
		providedCurrent = normalized
	}
	if providedCurrent != currentPath {
		writeFail(w, http.StatusConflict, "admin_path_changed", "管理员入口已被其他会话修改，请刷新后重试")
		return
	}
	if newPath == currentPath {
		s.badRequest(w, "新管理员入口不能与当前入口相同")
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		s.badRequest(w, "请输入当前密码以确认修改")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}
	admin, err := st.AdminByID(r.Context(), info.AdminID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)) != nil {
		writeFail(w, http.StatusBadRequest, "wrong_password", "当前密码不正确")
		return
	}
	usedRecovery := false
	var updatedRecovery string
	if admin.TOTPEnabled {
		if strings.TrimSpace(req.Code) == "" {
			s.badRequest(w, "请输入两步验证码或恢复码")
			return
		}
		ok, recovery, next := verifyAdminSecondFactor(admin, req.Code)
		if !ok {
			writeFail(w, http.StatusBadRequest, "invalid_code", "验证码或恢复码不正确")
			return
		}
		usedRecovery, updatedRecovery = recovery, next
	}
	if err := s.changeAdminPath(currentPath, newPath); err != nil {
		if err == errAdminPathChanged {
			writeFail(w, http.StatusConflict, "admin_path_changed", "管理员入口已被其他会话修改，请刷新后重试")
			return
		}
		writeFail(w, http.StatusInternalServerError, "save_failed", "保存管理员入口失败")
		return
	}
	if usedRecovery {
		if err := st.UpdateAdminTOTP(r.Context(), admin.ID, admin.TOTPSecret, true, updatedRecovery); err != nil {
			// The path change already succeeded; keep the response successful but
			// report that the recovery code could not be retired.
			writeOK(w, map[string]any{
				"path": newPath,
				"warn": "管理员入口已更新，但恢复码更新失败，请重新生成恢复码",
			}, nil)
			return
		}
	}
	writeOK(w, map[string]any{"path": newPath}, nil)
}

// changeAdminPath persists the new mount point before switching the in-memory
// route table. Callers must have already re-authenticated the administrator.
func (s *Server) changeAdminPath(currentPath, newPath string) error {
	// Build the new route table before touching persistent state so a failure
	// cannot leave the process pointing at a handler that was never installed.
	handler := s.buildHandler(newPath)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adminPath != currentPath {
		return errAdminPathChanged
	}
	updated := *s.cfg
	retired := append([]string(nil), updated.RetiredAdminPaths...)
	retired = append(retired, currentPath)
	if newPath != config.DefaultAdminPath {
		retired = append(retired, config.DefaultAdminPath)
	}
	updated.AdminPath = newPath
	updated.RetiredAdminPaths = config.NormalizeRetiredAdminPaths(retired, newPath)
	if err := updated.Save(); err != nil {
		return err
	}
	retiredMap := make(map[string]struct{}, len(updated.RetiredAdminPaths))
	for _, p := range updated.RetiredAdminPaths {
		retiredMap[p] = struct{}{}
	}
	if newPath != config.DefaultAdminPath {
		retiredMap[config.DefaultAdminPath] = struct{}{}
	}
	s.cfg = &updated
	s.adminPath = newPath
	s.retiredAdminPath = retiredMap
	s.handler = handler
	return nil
}

type adminPathError string

func (e adminPathError) Error() string { return string(e) }

const errAdminPathChanged adminPathError = "admin path changed concurrently"
