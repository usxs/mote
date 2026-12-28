package server

import (
	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/store"
)

// openStore is the server-side composition adapter between configuration and
// the persistence layer. Store itself no longer imports config or markdown.
func openStore(db config.Database, dataDir string) (*store.Store, error) {
	return store.Open(store.Options{
		Driver:         db.Driver,
		DSN:            db.DSN,
		DataDir:        dataDir,
		RenderMarkdown: markdown.Render,
	})
}
