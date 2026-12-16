package enrich

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRegistry stands in for deps.dev. Each package name selects a failure mode.
type fakeRegistry struct {
	mu    sync.Mutex
	calls map[string]int
	fixed bool // flips "flaky" from a wrong 404 to the right answer
}

func (r *fakeRegistry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	name := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
	r.mu.Lock()
	r.calls[name]++
	n, fixed := r.calls[name], r.fixed
	r.mu.Unlock()
	ok := func(v string) {
		fmt.Fprintf(w, `{"versions":[{"versionKey":{"version":"1.0.0"}},{"versionKey":{"version":%q},"isDefault":true}]}`, v)
	}
	switch name {
	case "healthy":
		ok("2.4.1")
	case "missing":
		w.WriteHeader(http.StatusNotFound)
	case "ratelimited-once":
		if n == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		ok("3.0.0")
	case "always-503":
		w.WriteHeader(http.StatusServiceUnavailable)
	case "slow":
		time.Sleep(150 * time.Millisecond)
		ok("1.1.0")
	case "garbage":
		fmt.Fprint(w, `{"versions": [ this is not json`)
	case "flaky":
		if !fixed {
			w.WriteHeader(http.StatusNotFound) // registry wrongly says "not published"
			return
		}
		ok("5.2.0")
	}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func setup(t *testing.T) (*Enricher, *fakeRegistry, *clock, *[]time.Duration) {
	reg := &fakeRegistry{calls: map[string]int{}}
	srv := httptest.NewServer(reg)
	t.Cleanup(srv.Close)
	clk := &clock{t: time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)}
	var slept []time.Duration
	f := &Fetcher{Client: &http.Client{Timeout: 50 * time.Millisecond}, MaxRetries: 2,
		Backoff: func(int) time.Duration { return 0 }, Sleep: func(d time.Duration) { slept = append(slept, d) }}
	e := &Enricher{Src: &DepsDev{BaseURL: srv.URL, F: f, Now: clk.now}, Cache: NewCache(DefaultTTLs, clk.now), Now: clk.now}
	return e, reg, clk, &slept
}

func purl(name string) string { return "pkg:npm/" + name + "@1.0.0" }

func TestTransientFailuresAreNeverCached(t *testing.T) {
	cases := []struct {
		pkg, reason string
		tries       int
	}{
		{"always-503", "server_error", 3},
		{"slow", "timeout", 3},
		{"garbage", "malformed", 1},
	}
	for _, tc := range cases {
		t.Run(tc.pkg, func(t *testing.T) {
			e, reg, _, _ := setup(t)
			f := e.Lookup(context.Background(), purl(tc.pkg))
			if f.Status != NotEvaluated || f.Reason != tc.reason {
				t.Fatalf("got %s/%s, want not_evaluated/%s", f.Status, f.Reason, tc.reason)
			}
			if e.Cache.Len() != 0 {
				t.Fatalf("transient failure was cached")
			}
			if reg.calls[tc.pkg] != tc.tries {
				t.Fatalf("tries = %d, want %d", reg.calls[tc.pkg], tc.tries)
			}
			e.Lookup(context.Background(), purl(tc.pkg)) // next run asks again
			if reg.calls[tc.pkg] != 2*tc.tries {
				t.Fatalf("second lookup did not reach the source")
			}
		})
	}
}

func TestRateLimitHonoursRetryAfterThenSucceeds(t *testing.T) {
	e, reg, _, slept := setup(t)
	f := e.Lookup(context.Background(), purl("ratelimited-once"))
	if f.Status != Evaluated || f.Value != "3.0.0" {
		t.Fatalf("got %+v", f)
	}
	if reg.calls["ratelimited-once"] != 2 || len(*slept) != 1 || (*slept)[0] != 7*time.Second {
		t.Fatalf("calls=%d slept=%v, want 2 calls and one 7s wait", reg.calls["ratelimited-once"], *slept)
	}
}

func TestPositiveAnswerIsCachedForADay(t *testing.T) {
	e, reg, clk, _ := setup(t)
	e.Lookup(context.Background(), purl("healthy"))
	clk.t = clk.t.Add(23 * time.Hour)
	if f := e.Lookup(context.Background(), purl("healthy")); f.Value != "2.4.1" || reg.calls["healthy"] != 1 {
		t.Fatalf("cache miss within TTL: calls=%d", reg.calls["healthy"])
	}
	clk.t = clk.t.Add(2 * time.Hour)
	e.Lookup(context.Background(), purl("healthy"))
	if reg.calls["healthy"] != 2 {
		t.Fatalf("expired entry was served")
	}
}

func TestDefiniteNegativeIsCachedButExpiresSooner(t *testing.T) {
	e, reg, clk, _ := setup(t)
	f := e.Lookup(context.Background(), purl("missing"))
	if f.Status != Evaluated || f.Reason != "not_found" || e.Cache.Len() != 1 {
		t.Fatalf("404 should be a cached definite negative, got %+v", f)
	}
	clk.t = clk.t.Add(2 * time.Hour)
	e.Lookup(context.Background(), purl("missing"))
	clk.t = clk.t.Add(2 * time.Hour) // 4h > 3h negative TTL
	e.Lookup(context.Background(), purl("missing"))
	if reg.calls["missing"] != 2 {
		t.Fatalf("calls = %d, want 2 (cached at 2h, refetched at 4h)", reg.calls["missing"])
	}
}

func TestWrongNotPublishedHealsOnItsOwn(t *testing.T) {
	e, reg, clk, _ := setup(t)
	if f := e.Lookup(context.Background(), purl("flaky")); f.Reason != "not_found" {
		t.Fatalf("first answer should be the wrong 404, got %+v", f)
	}
	reg.fixed = true // the registry is corrected
	clk.t = clk.t.Add(3*time.Hour + time.Minute)
	if f := e.Lookup(context.Background(), purl("flaky")); f.Value != "5.2.0" {
		t.Fatalf("wrong negative did not heal after its TTL: %+v", f)
	}
}

func TestOfflineUsesSnapshotOrSaysNotEvaluated(t *testing.T) {
	e, reg, _, _ := setup(t)
	e.Offline, e.SnapDate = true, "2027-01-28"
	e.Snapshot = map[string]string{purl("healthy"): "2.4.0"}
	f := e.Lookup(context.Background(), purl("healthy"))
	if f.Value != "2.4.0" || f.Source != "snapshot:2027-01-28" {
		t.Fatalf("snapshot not used: %+v", f)
	}
	g := e.Lookup(context.Background(), purl("missing"))
	if g.Status != NotEvaluated || g.Reason != "offline" {
		t.Fatalf("offline without snapshot must be not_evaluated/offline: %+v", g)
	}
	if len(reg.calls) != 0 {
		t.Fatalf("offline mode made network calls")
	}
}

func TestUnsupportedEcosystemIsNotEvaluated(t *testing.T) {
	e, _, _, _ := setup(t)
	f := e.Lookup(context.Background(), "pkg:deb/debian/openssl@3.0.11")
	if f.Status != NotEvaluated || f.Reason != "unsupported" {
		t.Fatalf("got %+v", f)
	}
}

func TestCoverageMeter(t *testing.T) {
	facts := []Fact{{Status: Evaluated}, {Status: Evaluated}, {Status: Evaluated, Reason: "not_found"},
		{Status: NotEvaluated, Reason: "unsupported"}, {Status: NotEvaluated, Reason: "unsupported"}}
	c := Measure(facts)
	if c.Evaluated != 2 || c.Percent() != 40 || c.Reasons()[0] != "unsupported" {
		t.Fatalf("got %+v", c)
	}
}
