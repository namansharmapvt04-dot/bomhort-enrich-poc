package enrich

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// DepsDev resolves the latest (default) version of a package from the deps.dev API.
type DepsDev struct {
	BaseURL string // https://api.deps.dev/v3
	F       *Fetcher
	Now     func() time.Time
}

var systems = map[string]string{"npm": "npm", "pypi": "pypi", "golang": "go", "maven": "maven", "cargo": "cargo", "nuget": "nuget"}

func (d *DepsDev) Name() string { return "deps.dev" }

// ParsePURL splits pkg:type/namespace/name@version into type, full name and version.
func ParsePURL(p string) (typ, name, version string, ok bool) {
	if !strings.HasPrefix(p, "pkg:") {
		return "", "", "", false
	}
	rest := strings.TrimPrefix(p, "pkg:")
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	slash := strings.Index(rest, "/")
	if slash < 0 {
		return "", "", "", false
	}
	typ, rest = rest[:slash], rest[slash+1:]
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		rest, version = rest[:at], rest[at+1:]
	}
	name, _ = url.PathUnescape(rest)
	if typ == "maven" {
		name = strings.Replace(name, "/", ":", 1)
	}
	return typ, name, version, name != ""
}

func (d *DepsDev) Supports(p string) bool {
	t, _, _, ok := ParsePURL(p)
	_, known := systems[t]
	return ok && known
}

func (d *DepsDev) Fetch(ctx context.Context, p string) Fact {
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	f := Fact{PURL: p, Signal: "latest_version", Source: d.Name(), FetchedAt: now()}
	t, name, _, ok := ParsePURL(p)
	if !ok || !d.Supports(p) {
		f.Status, f.Reason = NotEvaluated, "unsupported"
		return f
	}
	res := d.F.Get(ctx, d.BaseURL+"/systems/"+systems[t]+"/packages/"+url.PathEscape(name))
	switch {
	case res.Reason != "":
		f.Status, f.Reason = NotEvaluated, res.Reason
	case res.Status == 404:
		f.Status, f.Reason = Evaluated, "not_found"
	default:
		var body struct {
			Versions []struct {
				VersionKey struct{ Version string } `json:"versionKey"`
				IsDefault  bool                     `json:"isDefault"`
			} `json:"versions"`
		}
		if err := json.Unmarshal(res.Body, &body); err != nil {
			f.Status, f.Reason = NotEvaluated, "malformed"
			return f
		}
		for _, v := range body.Versions {
			if v.IsDefault {
				f.Value = v.VersionKey.Version
			}
		}
		f.Status = Evaluated
		if f.Value == "" {
			f.Reason = "not_found"
		}
	}
	return f
}
