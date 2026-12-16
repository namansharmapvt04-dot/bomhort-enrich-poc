package enrich

import (
	"regexp"
	"strconv"
	"strings"
)

// Distance codes, as proposed for BOMHort #509.
const (
	Current = 0
	Patch   = 1
	Minor   = 2
	Major   = 3
	Unknown = 255
)

var pseudo = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)-(?:0\.)?\d{14}-[0-9a-f]{12}$`)

// parse returns major, minor, patch and whether the version is a pre-release.
func parse(v string) (nums [3]int, pre bool, ok bool) {
	if strings.ContainsAny(v, ":~") || v == "" { // Debian epochs and revisions: not semver
		return nums, false, false
	}
	if m := pseudo.FindStringSubmatch(v); m != nil {
		if m[1] == "0" && m[2] == "0" && m[3] == "0" {
			return nums, false, false // v0.0.0-date-hash: cannot be placed
		}
		for i := 0; i < 3; i++ {
			nums[i], _ = strconv.Atoi(m[i+1])
		}
		return nums, false, true
	}
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		pre = v[i] == '-'
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) > 3 {
		return nums, pre, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nums, pre, false
		}
		nums[i] = n
	}
	return nums, pre, true
}

// Distance says how far the installed version is behind the latest one.
// Pre-releases never count as newer; versions that are not semver give Unknown.
func Distance(installed, latest string) int {
	a, _, okA := parse(installed)
	b, preB, okB := parse(latest)
	if !okA || !okB {
		return Unknown
	}
	if preB {
		return Current
	}
	switch {
	case a[0] < b[0]:
		return Major
	case a[0] > b[0]:
		return Current
	case a[1] < b[1]:
		return Minor
	case a[1] > b[1]:
		return Current
	case a[2] < b[2]:
		return Patch
	}
	return Current
}
