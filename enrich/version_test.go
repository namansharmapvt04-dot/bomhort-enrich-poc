package enrich

import "testing"

func TestDistance(t *testing.T) {
	cases := []struct {
		installed, latest string
		want              int
	}{
		{"1.2.3", "2.0.0", Major},
		{"v1.4.0", "v1.5.2", Minor},
		{"1.4.0", "1.4.7", Patch},
		{"2.0.0", "2.0.0", Current},
		{"2.0.0", "3.0.0-rc.1", Current},                          // pre-releases never count as newer
		{"3.1.0", "3.0.0", Current},                               // ahead of the default (e.g. a newer branch)
		{"v1.2.4-0.20240101120000-abcdef123456", "v1.3.0", Minor}, // pseudo-version placed on its base
		{"v0.0.0-20240101120000-abcdef123456", "v0.3.0", Unknown}, // cannot be placed
		{"1:2.3-4", "2.4", Unknown},                               // Debian epoch: not semver
		{"2.31", "2.32.5", Minor},
	}
	for _, c := range cases {
		if got := Distance(c.installed, c.latest); got != c.want {
			t.Errorf("Distance(%q, %q) = %d, want %d", c.installed, c.latest, got, c.want)
		}
	}
}

func TestParsePURL(t *testing.T) {
	cases := []struct{ in, typ, name, ver string }{
		{"pkg:npm/%40angular/core@17.0.0", "npm", "@angular/core", "17.0.0"},
		{"pkg:golang/github.com/spf13/cobra@v1.10.2", "golang", "github.com/spf13/cobra", "v1.10.2"},
		{"pkg:maven/org.slf4j/slf4j-api@2.0.9?type=jar", "maven", "org.slf4j:slf4j-api", "2.0.9"},
		{"pkg:pypi/requests@2.32.5", "pypi", "requests", "2.32.5"},
	}
	for _, c := range cases {
		typ, name, ver, ok := ParsePURL(c.in)
		if !ok || typ != c.typ || name != c.name || ver != c.ver {
			t.Errorf("ParsePURL(%q) = %q %q %q %v", c.in, typ, name, ver, ok)
		}
	}
}
