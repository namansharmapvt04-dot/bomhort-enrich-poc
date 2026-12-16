// Command coverage reads a CycloneDX SBOM, asks deps.dev for each package's latest version through the
// enrichment layer, and prints the coverage meter and how outdated the packages are.
//
//	go run ./cmd/coverage sbom.cdx.json [more.cdx.json ...]
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/namansharmapvt04-dot/bomhort-enrich-poc/enrich"
)

type sbom struct {
	Components []struct {
		Type    string `json:"type"`
		PURL    string `json:"purl"`
		Version string `json:"version"`
	} `json:"components"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: coverage sbom.cdx.json ...")
		os.Exit(2)
	}
	e := &enrich.Enricher{
		Src:   &enrich.DepsDev{BaseURL: "https://api.deps.dev/v3", F: enrich.NewFetcher(15 * time.Second)},
		Cache: enrich.NewCache(enrich.DefaultTTLs, nil),
	}
	for _, path := range os.Args[1:] {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var s sbom
		if err := json.Unmarshal(raw, &s); err != nil {
			fmt.Fprintln(os.Stderr, path, err)
			os.Exit(1)
		}
		var facts []enrich.Fact
		dist := map[int]int{}
		seen := map[string]bool{}
		for _, c := range s.Components {
			if c.Type != "library" || c.PURL == "" || seen[c.PURL] {
				continue
			}
			seen[c.PURL] = true
			f := e.Lookup(context.Background(), c.PURL)
			facts = append(facts, f)
			if f.Status == enrich.Evaluated && f.Value != "" {
				_, _, installed, _ := enrich.ParsePURL(c.PURL)
				dist[enrich.Distance(installed, f.Value)]++
			}
		}
		cov := enrich.Measure(facts)
		var reasons []string
		for _, r := range cov.Reasons() {
			reasons = append(reasons, fmt.Sprintf("%s %d", r, cov.NotEvaluated[r]))
		}
		fmt.Printf("%s\n  packages: %d, latest version known for %d (%.0f%%); not evaluated: %s\n",
			path, cov.Total, cov.Evaluated, cov.Percent(), strings.Join(reasons, ", "))
		fmt.Printf("  current %d, patch behind %d, minor behind %d, major behind %d, unknown %d\n",
			dist[enrich.Current], dist[enrich.Patch], dist[enrich.Minor], dist[enrich.Major], dist[enrich.Unknown])
	}
}
