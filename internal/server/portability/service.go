// Package portability owns admin content export/import (Mote archive and
// WordPress WXR), media import and cleanup. It is an isolated leaf package
// that depends only on the standard library and shared leaf packages; the
// server injects narrow port callbacks through Deps.
package portability

import (
	"errors"
	"io"
	"time"

	"github.com/usxs/mote/internal/store"
)

const (
	contentExportFormat          = "mote-export"
	contentExportVersion         = 1
	contentExportGenerator       = "Mote/"
	contentWXRFormat             = "wordpress-wxr"
	contentWXRVersion            = 1
	maxExportZipBytes      int64 = 1 << 30 // 1 GiB safeguard for media payloads
	maxExportMediaBytes    int64 = 64 << 20

	maxImportUploadBytes int64 = 256 << 20
	maxWXRUploadBytes    int64 = 64 << 20
	maxImportZipEntries        = 2000
	maxImportZipEntry    int64 = 32 << 20
	maxImportZipTotal    int64 = 512 << 20
	maxImportZipRatio          = 200
	maxImportManifest    int64 = 2 << 20

	maxRemoteMediaPerItem = 20
	maxRemoteMediaTotal   = 100
	remoteMediaTimeout    = 15 * time.Second

	// defaultMediaUploadLimit matches the media service's standard per-file
	// cap and is used only when no MediaUploadLimit port is supplied.
	defaultMediaUploadLimit int64 = 25 << 20
)

// Deps are the narrow ports the portability service needs from the server.
// Store access, upload directory and temp directory are functions so
// setup/restore swaps on a live Server are picked up on every call.
type Deps struct {
	DB                 func() *store.Store
	UploadsDir         func() string
	TempDir            func() string
	MediaUploadLimit   func() int64
	ProcessMediaUpload func(file io.Reader, filename, mime, ext string) (*store.Media, error)
	RemoveMediaFiles   func(m *store.Media)
}

// Service owns content export/import handlers.
type Service struct {
	deps Deps
}

// New creates a portability service with the given ports.
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) uploadsDir() string {
	if s.deps.UploadsDir == nil {
		return ""
	}
	return s.deps.UploadsDir()
}

func (s *Service) tempDir() string {
	if s.deps.TempDir == nil {
		return ""
	}
	return s.deps.TempDir()
}

func (s *Service) mediaUploadLimit() int64 {
	if s.deps.MediaUploadLimit == nil {
		return defaultMediaUploadLimit
	}
	return s.deps.MediaUploadLimit()
}

func (s *Service) processMediaUpload(file io.Reader, filename, mime, ext string) (*store.Media, error) {
	if s.deps.ProcessMediaUpload == nil {
		return nil, errors.New("媒体处理服务不可用")
	}
	return s.deps.ProcessMediaUpload(file, filename, mime, ext)
}

func (s *Service) removeMediaFiles(m *store.Media) {
	if s.deps.RemoveMediaFiles != nil && m != nil {
		s.deps.RemoveMediaFiles(m)
	}
}
