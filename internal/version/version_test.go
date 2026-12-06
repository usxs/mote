package version

import "testing"

func TestParseInfo(t *testing.T) {
	cases := []struct {
		in      string
		core    string
		channel Channel
		release bool
	}{
		{"v0.4.6", "0.4.6", ChannelRelease, true},
		{"0.4.6", "0.4.6", ChannelRelease, true},
		{"0.4.6-29-gf9b962b", "0.4.6", ChannelDevelopment, false},
		{"v0.4.6-29-gf9b962b-dirty", "0.4.6", ChannelDevelopment, false},
		{"0.4.9-dev", "0.4.9", ChannelDevelopment, false},
		{"0.4.9-dev.2", "0.4.9", ChannelDevelopment, false},
		{"0.4.9-rc.1", "0.4.9", ChannelPrerelease, false},
		{"0.4.9-beta", "0.4.9", ChannelPrerelease, false},
		{"1.2.3+build.5", "1.2.3", ChannelRelease, true},
	}
	for _, c := range cases {
		info, ok := ParseInfo(c.in)
		if !ok {
			t.Fatalf("ParseInfo(%q) failed", c.in)
		}
		if info.Core != c.core || info.Channel != c.channel {
			t.Errorf("ParseInfo(%q) = core %q channel %q, want %q %q", c.in, info.Core, info.Channel, c.core, c.channel)
		}
		if got := IsReleaseTag(c.in); got != c.release {
			t.Errorf("IsReleaseTag(%q) = %v, want %v", c.in, got, c.release)
		}
	}
	for _, invalid := range []string{"", "v", "1.2.3.4", "1..3", "1.2.x", "release-1.2.3"} {
		if _, ok := ParseInfo(invalid); ok {
			t.Errorf("ParseInfo(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestCompareCore(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.4.6", "0.4.6-29-gf9b962b", 0},
		{"v0.4.6", "0.4.6-dev", 0},
		{"0.4.10", "0.4.9", 1},
		{"0.5.0", "0.4.99", 1},
		{"1.0.0", "1.0.1", -1},
	}
	for _, c := range cases {
		if got := CompareCore(c.a, c.b); got != c.want {
			t.Errorf("CompareCore(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"1.0.0", "1.1.0", -1},
		{"2.0.0", "10.0.0", -1},
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-rc.2", "1.0.0-rc.1", 1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0+build.5", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
