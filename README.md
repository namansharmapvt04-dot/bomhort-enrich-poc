# BOMHort enrichment layer: proof of concept

A small Go version of the enrichment layer proposed for the OpenSSF BOMHort mentorship project
"Dependency Intelligence". One fact shape, one cache and one set of failure rules, with a fault-injection harness
that proves the rules, a version-distance function for outdated components (BOMHort #509), and a coverage meter.

It is standalone on purpose: the mentorship-reserved issues in BOMHort (#481, #489, #509, #510, #516, #529, #530,
#532) are left for the mentee, so nothing here is a PR to BOMHort.

## Run it

```bash
go test ./... -count=1 -v                                   # no network: the fake registry runs in-process
go run ./cmd/coverage testdata/python-app.cdx.json testdata/go-module.cdx.json   # live deps.dev lookups
```

## The rules

| Answer from the source | Becomes | Cached? |
| --- | --- | --- |
| 200 with a value | evaluated | yes, 24 hours |
| 404 / no default version | evaluated, reason not_found | yes, 3 hours, so a wrong "not found" heals |
| 429 | retried after Retry-After | only the final answer |
| 5xx, timeout, malformed body | not evaluated, with the reason | never |
| offline, snapshot configured | evaluated, source = snapshot date | n/a |
| offline, no snapshot | not evaluated, reason offline | never |
| ecosystem the source doesn't support | not evaluated, reason unsupported | never |

## Fault-injection harness results

A fake registry (`httptest`) returns a chosen failure for each package name. 13 tests and subtests, all passing:

| Scenario | Expected | Result |
| --- | --- | --- |
| 503 on every try | not evaluated, nothing cached, next run asks again | Passed (3 tries, cache empty) |
| Response slower than the client timeout | not evaluated (timeout), nothing cached | Passed |
| Malformed JSON | not evaluated (malformed), nothing cached | Passed |
| 429 with Retry-After: 7, then 200 | waits 7 s, then a cached value | Passed |
| Positive answer | served from cache for 24 h, refetched after | Passed |
| 404 | cached, refetched after 3 h | Passed |
| Wrong "not published", fixed upstream later | heals after 3 h with no manual action | Passed |
| Offline with and without a snapshot | snapshot value with its date; otherwise "offline" | Passed, zero network calls |
| deb package (unsupported) | not evaluated, reason unsupported | Passed |

Tests that must fail when the bug comes back:

| Change made on purpose | Tests that fail |
| --- | --- |
| Cache every result, including transient failures (BOMHort's behaviour in #481) | all 3 transient-failure subtests |
| Give negatives the same 24 h lifetime as positives | the two negative-lifetime tests |

## Coverage meter on two real SBOMs (Syft, CycloneDX 1.5, 15 December 2026)

| SBOM | Packages | Latest version known | Not evaluated | Behind the latest |
| --- | --- | --- | --- | --- |
| Python app (Django 4.2, Flask 2.3, requests 2.31, Celery 5.3) | 29 | 29 (100%) | none | 2 major, 3 minor, 23 current, 1 unknown |
| Go module (prometheus/client_golang v1.19.0) | 31 | 23 (74%) | 8 unsupported (GitHub Actions references) | 11 minor, 2 patch, 7 current, 3 unknown |

## What it taught me

1. **The harness is the spec.** Writing the failure cases first made the cache rules concrete, and reintroducing
   BOMHort's current behaviour made exactly the right tests fail.
2. **Coverage gaps are real and specific.** A Go module's SBOM includes GitHub Actions references (`pkg:github/...`)
   that deps.dev can't answer: 26% of that SBOM. Without a coverage meter, those would look "current".
3. **Version strings need care.** Go pseudo-versions based on v0.0.0 and Debian epochs can't be placed, so they
   stay "unknown" instead of being guessed.
