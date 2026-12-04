// Package version holds build metadata and semantic-version helpers.
package version

import (
	"strconv"
	"strings"
)

// These values are overridden at build time with -ldflags.
var (
	Version   = "0.4.5-dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// Compare compares two semantic versions and returns -1, 0 or 1.
// Leading "v" prefixes and build metadata are ignored. A pre-release version
// sorts before the corresponding release (1.0.0-rc.1 < 1.0.0).
func Compare(a, b string) int {
	pa, oka := parse(a)
	pb, okb := parse(b)
	if !oka || !okb {
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	for i := 0; i < 3; i++ {
		if pa.core[i] < pb.core[i] {
			return -1
		}
		if pa.core[i] > pb.core[i] {
			return 1
		}
	}
	// A version without a pre-release has higher precedence.
	if pa.pre == "" && pb.pre == "" {
		return 0
	}
	if pa.pre == "" {
		return 1
	}
	if pb.pre == "" {
		return -1
	}
	return comparePre(pa.pre, pb.pre)
}

type parsed struct {
	core [3]int
	pre  string
}

func parse(v string) (parsed, bool) {
	var p parsed
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if v == "" {
		return p, false
	}
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		p.pre = v[i+1:]
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	for i := 0; i < 3; i++ {
		if i >= len(parts) {
			p.core[i] = 0
			continue
		}
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return p, false
		}
		p.core[i] = n
	}
	return p, true
}

func comparePre(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
		case aerr == nil:
			// Numeric identifiers have lower precedence than alphanumeric ones.
			return -1
		case berr == nil:
			return 1
		default:
			if c := strings.Compare(as[i], bs[i]); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	}
	return 0
}

// Display returns the version with a leading "v" when it looks like a release.
func Display() string {
	if Version == "" {
		return "dev"
	}
	if strings.HasPrefix(Version, "v") {
		return Version
	}
	return "v" + Version
}
