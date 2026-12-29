// Package version holds build metadata and semantic-version helpers.
package version

import (
	"regexp"
	"strconv"
	"strings"
)

// These values are overridden at build time with -ldflags.
var (
	Version   = "1.1.2"
	Commit    = "none"
	BuildDate = "unknown"
	// ThemeVersion is the official theme release tag paired with this build
	// (for example "v1.0.4"). It is injected at release time and may be empty
	// for development builds.
	ThemeVersion = ""
)

// Channel describes how a version was produced.
type Channel string

const (
	ChannelRelease     Channel = "release"
	ChannelPrerelease  Channel = "prerelease"
	ChannelDevelopment Channel = "development"
)

// Info is a parsed version. Core always contains three numeric components.
type Info struct {
	Raw        string
	Core       string
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Channel    Channel
	Components int
}

var gitDescribeSuffix = regexp.MustCompile(`^(?:[0-9]+-g[0-9a-fA-F]{4,})(?:-dirty)?$`)

// ParseInfo parses release tags as well as development versions produced by
// "git describe --tags --always --dirty", for example 0.4.6-29-gf9b962b.
func ParseInfo(v string) (Info, bool) {
	info := Info{Raw: strings.TrimSpace(v)}
	value := info.Raw
	value = strings.TrimPrefix(value, "v")
	value = strings.TrimPrefix(value, "V")
	if value == "" {
		return Info{}, false
	}
	if value == "dev" {
		info.Channel = ChannelDevelopment
		return info, true
	}
	if i := strings.IndexByte(value, '+'); i >= 0 {
		value = value[:i]
	}
	core := value
	suffix := ""
	if i := strings.IndexByte(value, '-'); i >= 0 {
		core, suffix = value[:i], value[i+1:]
	}
	parts := strings.Split(core, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return Info{}, false
	}
	numbers := [3]int{}
	for i, part := range parts {
		if part == "" {
			return Info{}, false
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return Info{}, false
		}
		numbers[i] = n
	}
	info.Major, info.Minor, info.Patch = numbers[0], numbers[1], numbers[2]
	info.Core = strconv.Itoa(numbers[0]) + "." + strconv.Itoa(numbers[1]) + "." + strconv.Itoa(numbers[2])
	info.Components = len(parts)
	switch {
	case suffix == "":
		info.Channel = ChannelRelease
	case suffix == "dev" || strings.HasPrefix(suffix, "dev.") || strings.HasPrefix(suffix, "dev-") || suffix == "dirty" || gitDescribeSuffix.MatchString(suffix):
		info.Channel = ChannelDevelopment
	default:
		info.Channel = ChannelPrerelease
		info.Prerelease = suffix
	}
	return info, true
}

// IsReleaseTag reports whether v is a complete, stable semantic version
// (v1.2.3 or 1.2.3), as expected from a GitHub Release tag.
func IsReleaseTag(v string) bool {
	info, ok := ParseInfo(v)
	return ok && info.Channel == ChannelRelease && info.Components == 3
}

// CompareCore compares the numeric core of two versions, ignoring
// pre-release and development suffixes.
func CompareCore(a, b string) int {
	ia, oka := ParseInfo(a)
	ib, okb := ParseInfo(b)
	if !oka || !okb {
		return Compare(a, b)
	}
	for _, pair := range [][2]int{
		{ia.Major, ib.Major},
		{ia.Minor, ib.Minor},
		{ia.Patch, ib.Patch},
	} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	return 0
}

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
