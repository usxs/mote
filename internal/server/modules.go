package server

import (
	"net/http"
	"strings"
)

const settingModulePrefix = "modules."

// moduleCatalog is the source of truth for built-in feature switches.
var moduleCatalog = []struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Group       string `json:"group"`
}{
	{"links", "友链", "友链展示、申请与审核。关闭后前台入口与相关接口均返回 404。", "content"},
	{"probe", "探针", "服务器状态探针页面与数据代理。", "detect"},
	{"monitor", "站点监测", "HTTP 200 可用性定时检测、日志与可用率统计。", "detect"},
	{"stats", "数据统计", "Umami 流量、站点可用性与站内数据看板。", "insight"},
	{"webhooks", "Webhook 通知", "将文章、评论、友链、备份与监测事件异步推送到群机器人或自定义 HTTP 接口；默认关闭。", "integration"},
	{"indexnow", "IndexNow", "向 Bing、Yandex 等支持 IndexNow 的搜索引擎即时通知公开内容变更；默认关闭。", "integration"},
	{"newsletter", "邮件订阅", "读者双重确认订阅、邮件群发与投递记录；默认关闭。", "integration"},
}

var defaultOffModules = map[string]bool{"webhooks": true, "indexnow": true, "newsletter": true}

func defaultModuleEnabled(id string) bool {
	if _, ok := moduleIDs[id]; !ok {
		return true
	}
	return !defaultOffModules[id]
}

var moduleIDs = func() map[string]bool {
	out := map[string]bool{}
	for _, m := range moduleCatalog {
		out[m.ID] = true
	}
	return out
}()

func defaultModules() map[string]bool {
	out := map[string]bool{}
	for id := range moduleIDs {
		out[id] = defaultModuleEnabled(id)
	}
	return out
}

// modulesPayload returns the current switch state. Missing settings fall back to
// each module's catalog default (existing modules on; integration modules off).
func (s *Server) modulesPayload() map[string]bool {
	out := defaultModules()
	st := s.db()
	if st == nil {
		return out
	}
	for id, fallback := range out {
		out[id] = st.Setting(settingModulePrefix+id, boolString(fallback)) != "0"
	}
	return out
}

func (s *Server) moduleEnabled(id string) bool {
	if !moduleIDs[id] {
		return true
	}
	fallback := defaultModuleEnabled(id)
	st := s.db()
	if st == nil {
		return fallback
	}
	return st.Setting(settingModulePrefix+id, boolString(fallback)) != "0"
}

func (s *Server) requireModule(id string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.moduleEnabled(id) {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	}
}

func (s *Server) modulesSnapshot() map[string]bool {
	return s.modulesPayload()
}

func (s *Server) handleAdminModules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeOK(w, map[string]any{
			"modules":  s.modulesSnapshot(),
			"catalog":  moduleCatalog,
			"defaults": defaultModules(),
		}, nil)
	case http.MethodPut:
		var req struct {
			Modules map[string]bool `json:"modules"`
		}
		if !decodeJSON(w, r, &req, 16<<10) {
			return
		}
		st := s.requireStore(w)
		if st == nil {
			return
		}
		if len(req.Modules) == 0 {
			s.badRequest(w, "没有需要更新的模块")
			return
		}
		values := map[string]string{}
		monitorChanged := false
		batch2Changed := false
		for rawID, enabled := range req.Modules {
			id := strings.TrimSpace(rawID)
			if !moduleIDs[id] {
				s.badRequest(w, "未知模块: "+id)
				return
			}
			values[settingModulePrefix+id] = boolString(enabled)
			switch id {
			case "monitor":
				monitorChanged = true
			case "webhooks", "indexnow", "newsletter":
				batch2Changed = true
			}
		}
		if err := st.SetSettings(r.Context(), values); err != nil {
			writeStoreError(w, err)
			return
		}
		// Monitor checks must stop immediately when the module is switched off
		// and resume without a restart when it is switched back on.
		if monitorChanged {
			s.syncMonitorScheduler()
		}
		if batch2Changed {
			s.restartBatch2Workers()
		}
		writeOK(w, map[string]any{"modules": s.modulesSnapshot()}, nil)
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}
