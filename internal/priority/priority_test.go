package priority_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/StevenACoffman/codetospec/internal/graph"
	"github.com/StevenACoffman/codetospec/internal/priority"
)

// The ids of the rules the cases rank.
const (
	activate = "rule.billing.activate"
	round    = "rule.billing.round"
)

// write writes content as the priorities file of a new output directory.
func write(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, priority.File), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestLoad: a well-formed file loads; a malformed entry fails, naming the
// entry and what is wrong; no file is no priorities.
func TestLoad(t *testing.T) {
	cases := map[string]struct {
		content string
		want    string // "" when valid
	}{
		"a tier": {activate + ":\n  tier: must\n  digest: d1\n", ""},
		"a tier, a reason": {
			activate + ":\n  tier: wont\n  reason: after the pilot\n  digest: d1\n",
			"",
		},
		"empty":            {"", ""},
		"not a rule id":    {"q-0123456789ab:\n  tier: must\n  digest: d1\n", "not a rule id"},
		"an unknown tier":  {activate + ":\n  tier: p0\n  digest: d1\n", `tier "p0"`},
		"no tier":          {activate + ":\n  digest: d1\n", `tier ""`},
		"no digest":        {activate + ":\n  tier: must\n", "digest"},
		"an unknown field": {activate + ":\n  tier: must\n  digest: d1\n  why: x\n", "why"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := priority.Load(write(t, tc.content))
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("Load: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("error = %v, want one holding %q", err, tc.want)
			}
		})
	}
	got, err := priority.Load(t.TempDir())
	if err != nil || len(got) != 0 {
		t.Errorf("no file: %v, %v; want no priorities", got, err)
	}
}

// TestAnnotate: a ranked rule gets its tier, and the digest it was ranked
// for when its code changed since; a priority of no rule is unused; the
// input is not modified; Counted counts the tiers and the unranked rules
// by domain.
func TestAnnotate(t *testing.T) {
	rule := func(id, digest string) graph.Node {
		return graph.Node{
			ID: id, Type: graph.TypeRule,
			Edges: []graph.Edge{{Type: graph.EdgeBelongsTo, To: "domain.billing"}},
			Extra: map[string]string{graph.ExtraDigest: digest},
		}
	}
	nodes := []graph.Node{
		rule(activate, "d1"),
		rule(round, "d2"),
		rule("rule.billing.refund", "d3"),
		{ID: "domain.billing", Type: graph.TypeDomain},
	}
	priorities := map[string]priority.Priority{
		activate:            {Tier: priority.Must, Digest: "d1"},
		round:               {Tier: priority.Could, Digest: "old"},
		"rule.billing.gone": {Tier: priority.Wont, Digest: "d9"},
	}

	got, unused := priority.Annotate(nodes, priorities)

	cases := map[string]struct {
		node        graph.Node
		tier, stale string
	}{
		"current":  {got[0], "must", ""},
		"stale":    {got[1], "could", "old"},
		"unranked": {got[2], "", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if tier := tc.node.Extra[graph.ExtraPriority]; tier != tc.tier {
				t.Errorf("priority = %q, want %q", tier, tc.tier)
			}
			if stale := tc.node.Extra[graph.ExtraPriorityStale]; stale != tc.stale {
				t.Errorf("priority_stale = %q, want %q", stale, tc.stale)
			}
		})
	}
	if !slices.Equal(unused, []string{"rule.billing.gone"}) {
		t.Errorf("unused = %q", unused)
	}
	if nodes[0].Extra[graph.ExtraPriority] != "" {
		t.Error("Annotate changed its input")
	}
	c := priority.Counted(got)
	if c.ByTier[priority.Must] != 1 || c.ByTier[priority.Could] != 1 || c.Unranked != 1 ||
		c.UnrankedByDomain["billing"] != 1 {
		t.Errorf("Counted = %+v, want must 1, could 1, 1 unranked in billing", c)
	}
}
