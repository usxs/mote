// Package modules owns the built-in feature switch catalog, defaults,
// persistence and admin toggle handler. It is stateless: store access is
// passed explicitly so setup/restore swapping the underlying store works.
package modules

import (
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// SettingPrefix is the settings table key prefix for module switches.
const SettingPrefix = "modules."

// Module describes one built-in feature switch in the admin catalog.
type Module struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Group       string `json:"group"`
}

// catalog is the source of truth for built-in feature switches.
var catalog = []Module{
	{"links", "友链", "友链展示、申请与审核。关闭后前台入口与相关接口均返回 404。", "content"},
	{"probe", "探针", "服务器状态探针页面与数据代理。", "detect"},
	{"monitor", "站点监测", "HTTP 200 可用性定时检测、日志与可用率统计。", "detect"},
	{"stats", "数据统计", "Umami 流量、站点可用性与站内数据看板。", "insight"},
	{"webhooks", "Webhook 通知", "将文章、评论、友链、备份与监测事件异步推送到群机器人或自定义 HTTP 接口；默认关闭。", "integration"},
	{"indexnow", "IndexNow", "向 Bing、Yandex 等支持 IndexNow 的搜索引擎即时通知公开内容变更；默认关闭。", "integration"},
	{"newsletter", "邮件订阅", "读者双重确认订阅、邮件群发与投递记录；默认关闭。", "integration"},
}

var defaultOff = map[string]bool{"webhooks": true, "indexnow": true, "newsletter": true}

var ids = func() map[string]bool {
	out := map[string]bool{}
	for _, m := range catalog {
		out[m.ID] = true
	}
	return out
}()

// Catalog returns a copy of the module catalog in declaration order.
func Catalog() []Module {
	out := make([]Module, len(catalog))
	copy(out, catalog)
	return out
}

// IDs returns a copy of the known module ID set.
func IDs() map[string]bool {
	out := make(map[string]bool, len(ids))
	for id := range ids {
		out[id] = true
	}
	return out
}

// DefaultEnabled reports whether id is enabled when no setting is stored.
// Unknown IDs behave as enabled.
func DefaultEnabled(id string) bool {
	if _, ok := ids[id]; !ok {
		return true
	}
	return !defaultOff[id]
}

// Defaults returns the default state for every known module.
func Defaults() map[string]bool {
	out := map[string]bool{}
	for id := range ids {
		out[id] = DefaultEnabled(id)
	}
	return out
}

func boolString(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// Enabled reports whether a single module is enabled using st. Missing settings
// fall back to the catalog default.
func Enabled(st *store.Store, id string) bool {
	if !ids[id] {
		return true
	}
	fallback := DefaultEnabled(id)
	if st == nil {
		return fallback
	}
	return st.Setting(SettingPrefix+id, boolString(fallback)) != "0"
}

// Payload returns the current switch state for every known module. Missing
// settings fall back to each module's catalog default (existing modules on;
// integration modules off).
func Payload(st *store.Store) map[string]bool {
	out := Defaults()
	if st == nil {
		return out
	}
	for id, fallback := range out {
		out[id] = st.Setting(SettingPrefix+id, boolString(fallback)) != "0"
	}
	return out
}

// Deps supplies the server's dynamic dependencies to the admin handler.
type Deps struct {
	DB               func() *store.Store
	OnMonitorChanged func()
	OnBatch2Changed  func()
}

func (d Deps) db() *store.Store {
	if d.DB == nil {
		return nil
	}
	return d.DB()
}

// HandleAdmin implements GET/PUT /api/admin/modules.
func HandleAdmin(w http.ResponseWriter, r *http.Request, deps Deps) {
	switch r.Method {
	case http.MethodGet:
		httpx.WriteOK(w, map[string]any{
			"modules":  Payload(deps.db()),
			"catalog":  Catalog(),
			"defaults": Defaults(),
		}, nil)
	case http.MethodPut:
		var req struct {
			Modules map[string]bool `json:"modules"`
		}
		if !httpx.DecodeJSON(w, r, &req, 16<<10) {
			return
		}
		st := httpx.RequireStore(w, deps.db())
		if st == nil {
			return
		}
		if len(req.Modules) == 0 {
			httpx.BadRequest(w, "没有需要更新的模块")
			return
		}
		values := map[string]string{}
		monitorChanged := false
		batch2Changed := false
		for rawID, enabled := range req.Modules {
			id := strings.TrimSpace(rawID)
			if !ids[id] {
				httpx.BadRequest(w, "未知模块: "+id)
				return
			}
			values[SettingPrefix+id] = boolString(enabled)
			switch id {
			case "monitor":
				monitorChanged = true
			case "webhooks", "indexnow", "newsletter":
				batch2Changed = true
			}
		}
		if err := st.SetSettings(r.Context(), values); err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		// Monitor checks must stop immediately when the module is switched off
		// and resume without a restart when it is switched back on.
		if monitorChanged && deps.OnMonitorChanged != nil {
			deps.OnMonitorChanged()
		}
		if batch2Changed && deps.OnBatch2Changed != nil {
			deps.OnBatch2Changed()
		}
		httpx.WriteOK(w, map[string]any{"modules": Payload(deps.db())}, nil)
	default:
		w.Header().Set("Allow", "GET, PUT")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}
