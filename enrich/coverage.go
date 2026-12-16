package enrich

import "sort"

// Coverage is the "coverage meter": how much of an SBOM a signal could actually evaluate, and why not the rest.
type Coverage struct {
	Total, Evaluated int
	NotEvaluated     map[string]int // reason -> count
}

func Measure(facts []Fact) Coverage {
	c := Coverage{Total: len(facts), NotEvaluated: map[string]int{}}
	for _, f := range facts {
		if f.Status == Evaluated && f.Reason == "" {
			c.Evaluated++
		} else {
			r := f.Reason
			if r == "" {
				r = "unknown"
			}
			c.NotEvaluated[r]++
		}
	}
	return c
}

func (c Coverage) Percent() float64 {
	if c.Total == 0 {
		return 0
	}
	return 100 * float64(c.Evaluated) / float64(c.Total)
}

// Reasons returns the not-evaluated reasons, largest first.
func (c Coverage) Reasons() []string {
	var rs []string
	for r := range c.NotEvaluated {
		rs = append(rs, r)
	}
	sort.Slice(rs, func(i, j int) bool {
		if c.NotEvaluated[rs[i]] != c.NotEvaluated[rs[j]] {
			return c.NotEvaluated[rs[i]] > c.NotEvaluated[rs[j]]
		}
		return rs[i] < rs[j]
	})
	return rs
}
