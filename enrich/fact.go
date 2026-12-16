// Package enrich is a proof of concept for BOMHort's dependency-intelligence layer: one fact shape, one cache,
// and one set of failure rules shared by every external source.
package enrich

import (
	"context"
	"time"
)

// Status says whether a source gave a definite answer.
type Status string

const (
	Evaluated    Status = "evaluated"     // a value, or a definite "not found"
	NotEvaluated Status = "not_evaluated" // offline, unreachable, rate-limited, malformed or unsupported
)

// Fact is one answer about one package, with where it came from.
type Fact struct {
	PURL      string
	Signal    string // "latest_version"
	Value     string // "" when the source definitely has nothing (Reason says why)
	Status    Status
	Reason    string // "timeout", "rate_limited", "server_error", "malformed", "offline", "not_found", "unsupported"
	Source    string // "deps.dev", "snapshot:2027-02-01"
	FetchedAt time.Time
	ExpiresAt time.Time
}

// Definite reports whether the fact may be cached.
func (f Fact) Definite() bool { return f.Status == Evaluated }

// Source is one external data source.
type Source interface {
	Name() string
	Supports(purl string) bool
	Fetch(ctx context.Context, purl string) Fact
}
