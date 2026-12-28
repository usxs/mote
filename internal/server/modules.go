package server

import (
	"net/http"

	"github.com/usxs/mote/internal/server/modules"
)

// Thin facades keep existing call sites and tests stable while the catalog,
// gating and admin toggle implementation lives in internal/server/modules.

const settingModulePrefix = modules.SettingPrefix

var moduleCatalog = modules.Catalog()

var moduleIDs = modules.IDs()

func defaultModuleEnabled(id string) bool {
	return modules.DefaultEnabled(id)
}

func defaultModules() map[string]bool {
	return modules.Defaults()
}

// modulesPayload returns the current switch state. Missing settings fall back to
// each module's catalog default (existing modules on; integration modules off).
func (s *Server) modulesPayload() map[string]bool {
	return modules.Payload(s.db())
}

func (s *Server) moduleEnabled(id string) bool {
	return modules.Enabled(s.db(), id)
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
	modules.HandleAdmin(w, r, modules.Deps{
		DB:               s.db,
		OnMonitorChanged: s.syncMonitorScheduler,
		OnBatch2Changed:  s.restartBatch2Workers,
	})
}
