package enrich

import (
	"context"
	"time"
)

// Enricher answers lookups from the cache, a snapshot when offline, or the live source.
type Enricher struct {
	Src      Source
	Cache    *Cache
	Offline  bool
	Snapshot map[string]string // purl -> latest version, for air-gapped installs
	SnapDate string            // e.g. "2027-02-01"
	Now      func() time.Time
}

func (e *Enricher) Lookup(ctx context.Context, purl string) Fact {
	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	if f, ok := e.Cache.Get("latest_version", purl); ok {
		return f
	}
	if e.Offline {
		if v, ok := e.Snapshot[purl]; ok {
			return Fact{PURL: purl, Signal: "latest_version", Value: v, Status: Evaluated,
				Source: "snapshot:" + e.SnapDate, FetchedAt: now()}
		}
		return Fact{PURL: purl, Signal: "latest_version", Status: NotEvaluated, Reason: "offline", FetchedAt: now()}
	}
	f := e.Src.Fetch(ctx, purl)
	e.Cache.Put(f)
	return f
}
