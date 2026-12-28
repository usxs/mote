package arch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/usxs/mote/"

// TestDependencyBoundaries locks in the layering established by the
// decoupling pass. These rules are intentionally about package imports, not
// file layout: moving code inside a package cannot silently re-introduce a
// dependency between layers.
func TestDependencyBoundaries(t *testing.T) {
	imports := loadImports(t)

	// Layer checks: pkg -> forbidden internal imports.
	forbidden := map[string][]string{
		// Persistence must not know about configuration, rendering or transport.
		"internal/store": {
			"internal/config", "internal/server", "internal/markdown",
			"internal/backup", "internal/autobackup", "internal/contentio",
			"internal/theme", "internal/update", "internal/webhook",
			"internal/notify", "internal/safehttp", "internal/i18n",
			"internal/renderassets", "internal/adminui",
		},
		// Backup is a self-contained format/restore utility.
		"internal/backup": {
			"internal/config", "internal/store", "internal/server",
			"internal/autobackup", "internal/contentio", "internal/theme",
			"internal/update", "internal/webhook", "internal/notify",
			"internal/markdown", "internal/safehttp", "internal/i18n",
			"internal/renderassets", "internal/adminui",
		},
		// Auto-backup only orchestrates the backup package.
		"internal/autobackup": {
			"internal/config", "internal/store", "internal/server",
			"internal/contentio", "internal/theme", "internal/update",
			"internal/webhook", "internal/notify", "internal/markdown",
			"internal/safehttp", "internal/i18n", "internal/renderassets",
			"internal/adminui",
		},
		// Config is the lowest-level runtime state; it must stay dependency-free
		// inside the module.
		"internal/config": {
			"internal/store", "internal/server", "internal/backup",
			"internal/autobackup", "internal/contentio", "internal/theme",
			"internal/update", "internal/webhook", "internal/notify",
			"internal/markdown", "internal/safehttp", "internal/i18n",
			"internal/renderassets", "internal/adminui",
		},
		// The HTTP server is composed by cmd/mote; lower layers never import it.
		"internal/contentio":    {"internal/server"},
		"internal/theme":        {"internal/server"},
		"internal/update":       {"internal/server"},
		"internal/webhook":      {"internal/server"},
		"internal/notify":       {"internal/server"},
		"internal/safehttp":     {"internal/server"},
		"internal/markdown":     {"internal/server"},
		"internal/adminui":      {"internal/server"},
		"internal/renderassets": {"internal/server"},
		"internal/i18n":         {"internal/server"},
		// Pure domain types and the generic lifecycle supervisor stay
		// dependency-free with respect to the rest of the application.
		"internal/model": {
			"internal/server", "internal/store", "internal/config",
			"internal/lifecycle", "internal/backup", "internal/theme",
		},
		"internal/lifecycle": {
			"internal/server", "internal/store", "internal/config",
			"internal/model", "internal/backup", "internal/theme",
		},
	}
	for pkg, bad := range forbidden {
		seen := imports[modulePrefix+pkg]
		for _, imp := range bad {
			target := modulePrefix + imp
			if contains(seen, target) {
				t.Errorf("layering violation: %s must not import %s", pkg, imp)
			}
		}
	}

	// Only the composition root and the HTTP server may depend on runtime config.
	for pkg, seen := range imports {
		if !strings.HasPrefix(pkg, modulePrefix) {
			continue
		}
		short := strings.TrimPrefix(pkg, modulePrefix)
		if short == "internal/config" || short == "internal/server" || short == "cmd/mote" {
			continue
		}
		if contains(seen, modulePrefix+"internal/config") && !strings.HasPrefix(short, "internal/arch") {
			t.Errorf("layering violation: %s imports internal/config; only cmd/mote and internal/server may do so", short)
		}
	}

	// Domain services under internal/server/ are isolated leaves: they may
	// share httpx and sitecfg with their siblings, but must never import the
	// parent server package, runtime config, or another domain service.
	domainSubpackages := map[string]bool{
		"internal/server/redirects":     true,
		"internal/server/probe":         true,
		"internal/server/webhooks":      true,
		"internal/server/monitor":       true,
		"internal/server/media":         true,
		"internal/server/modules":       true,
		"internal/server/notifications": true,
		"internal/server/links":         true,
		"internal/server/captcha":       true,
		"internal/server/comments":      true,
		"internal/server/indexnow":      true,
		"internal/server/authn":         true,
		"internal/server/newsletter":    true,
		"internal/server/analytics":     true,
		"internal/server/feed":          true,
		"internal/server/favicon":       true,
		"internal/server/themes":        true,
		"internal/server/portability":   true,
	}
	for pkg, seen := range imports {
		if !strings.HasPrefix(pkg, modulePrefix) {
			continue
		}
		short := strings.TrimPrefix(pkg, modulePrefix)
		if !strings.HasPrefix(short, "internal/server/") {
			continue
		}
		if domainSubpackages[short] {
			for _, target := range seen {
				if !strings.HasPrefix(target, modulePrefix+"internal/server/") {
					continue
				}
				sub := strings.TrimPrefix(target, modulePrefix+"internal/server/")
				if sub != "httpx" && sub != "sitecfg" {
					t.Errorf("layering violation: %s must not import sibling server package %s", short, sub)
				}
			}
		}
		for _, forbidden := range []string{"internal/config", "internal/server"} {
			if contains(seen, modulePrefix+forbidden) {
				t.Errorf("layering violation: %s must not import %s", short, forbidden)
			}
		}
	}
	// Shared packages (httpx, sitecfg) may only rely on each other or leaf
	// packages, never on a domain service.
	for _, shared := range []string{"internal/server/httpx", "internal/server/sitecfg"} {
		seen := imports[modulePrefix+shared]
		for _, target := range seen {
			if !strings.HasPrefix(target, modulePrefix+"internal/server/") {
				continue
			}
			sub := strings.TrimPrefix(target, modulePrefix+"internal/server/")
			if sub != "httpx" && sub != "sitecfg" {
				t.Errorf("layering violation: %s must not import %s", shared, sub)
			}
		}
	}

	// The server package must only be imported by the executable entrypoint.
	for pkg, seen := range imports {
		if !strings.HasPrefix(pkg, modulePrefix) {
			continue
		}
		short := strings.TrimPrefix(pkg, modulePrefix)
		if short == "internal/server" || short == "cmd/mote" {
			continue
		}
		if contains(seen, modulePrefix+"internal/server") {
			t.Errorf("layering violation: %s imports internal/server; only cmd/mote may compose the server", short)
		}
	}
}

func loadImports(t *testing.T) map[string][]string {
	t.Helper()
	root := moduleRoot(t)
	cmd := exec.Command("go", "list", "-f", `{{.ImportPath}}={{join .Imports ","}}`, "./...")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list dependencies: %v\n%s", err, out)
	}
	imports := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, list, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if list != "" {
			imports[pkg] = strings.Split(list, ",")
		} else {
			imports[pkg] = nil
		}
	}
	return imports
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
