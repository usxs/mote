package main

import (
	"github.com/usxs/mote/internal/backup"
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

// openStore wires configuration to the persistence layer at the composition
// root. Store receives the markdown renderer as an injected dependency.
func openStore(cfg *config.Config) (*store.Store, error) {
	return store.Open(store.Options{
		Driver:         cfg.Database.Driver,
		DSN:            cfg.Database.DSN,
		DataDir:        cfg.DataDir,
		RenderMarkdown: markdown.Render,
	})
}

func backupEnv(cfg config.Config) backup.Env {
	return backup.Env{
		DataDir:    cfg.DataDir,
		UploadsDir: cfg.UploadsDir(),
		SQLiteFile: cfg.SQLiteFile(),
		Database: backup.Database{
			Driver: cfg.Database.Driver,
			DSN:    cfg.Database.DSN,
		},
	}
}
