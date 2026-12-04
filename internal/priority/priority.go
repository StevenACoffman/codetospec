// Package priority reads a person's ranking of the requirements for an
// MVP: <out>/priorities.yaml, keyed by rule id, MoSCoW tiers (must,
// should, could, wont), which codetospec never writes. Priority is a
// product decision the code doesn't record, so codetospec never infers
// it; every rule is an equal "shall" until a person ranks it
// (formal_prioritization.md: conformance is not priority, a priority
// without a reason is only an opinion). Like nfrtarget's targets, each
// entry records the digest of the code it was set for, and a rule whose
// code changed keeps its tier with a stale_priority question.
//
// The tier is independent of a Planguage constraint level and of the
// exports' "shall": a could-have rule may still have a fail level. Pure
// but for Load.
package priority

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/StevenACoffman/codetospec/internal/graph"
	"gopkg.in/yaml.v3"
)

// File is the human-owned file, in the output directory, that ranks the
// rules by id.
const File = "priorities.yaml"

// Tier is a MoSCoW tier.
type Tier string

// The tiers, from what the MVP cannot ship without to what it leaves out.
const (
	Must   Tier = "must"
	Should Tier = "should"
	Could  Tier = "could"
	Wont   Tier = "wont"
)

// Tiers are the tiers in MoSCoW order: the order the README counts them.
func Tiers() []Tier { return []Tier{Must, Should, Could, Wont} }

// Priority is a person's ranking of one rule: its tier, why (optional,
// but what lets the ranking be argued later), and the digest of the rule's
// cited code when it was set (its frontmatter digest).
type Priority struct {
	Tier   Tier   `yaml:"tier"`
	Reason string `yaml:"reason,omitempty"`
	Digest string `yaml:"digest"`
}

// Load reads the priorities of outDir; an empty set when the file does not
// exist.
//
// Requires: nothing.
// Ensures:  every entry is keyed by a rule id, has a known tier and a
// digest; otherwise an error naming the file and the entry, so a typo
// fails the run before any LLM call instead of leaving a rule unranked.
func Load(outDir string) (map[string]Priority, error) {
	path := filepath.Join(outDir, File)
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Priority{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var priorities map[string]Priority
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err = decoder.Decode(&priorities); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, id := range slices.Sorted(maps.Keys(priorities)) {
		if problem := invalid(id, priorities[id]); problem != "" {
			return nil, fmt.Errorf("%s: %s: %s", path, id, problem)
		}
	}
	if priorities == nil {
		priorities = map[string]Priority{}
	}
	return priorities, nil
}

// invalid says what is wrong with the priority p of id; "" when nothing.
func invalid(id string, p Priority) string {
	switch {
	case !strings.HasPrefix(id, graph.TypeRule+"."):
		return "not a rule id (rule.<domain>.<slug>)"
	case !slices.Contains(Tiers(), p.Tier):
		return fmt.Sprintf("tier %q is not one of must, should, could, wont", p.Tier)
	case p.Digest == "":
		return "a priority needs the digest of the code it was set for (the rule's digest frontmatter)"
	}
	return ""
}

// Annotate sets the tier of each rule priorities ranks (ExtraPriority),
// and, for a rule whose cited code changed since, ExtraPriorityStale, the
// digest the tier was set for. It returns the ids of the priorities no
// rule of nodes takes.
//
// Requires: nodes stamped (graph.ExtraDigest set); priorities from Load.
// Ensures:  nodes is not modified; unused sorted. A priority of a rule
// that is gone is unused, not an error: the rule may come back.
func Annotate(nodes []graph.Node, priorities map[string]Priority) ([]graph.Node, []string) {
	out := slices.Clone(nodes)
	used := make(map[string]bool, len(priorities))
	for i := range out {
		p, ok := priorities[out[i].ID]
		if !ok || out[i].Type != graph.TypeRule {
			continue
		}
		used[out[i].ID] = true
		out[i].Extra = maps.Clone(out[i].Extra)
		if out[i].Extra == nil {
			out[i].Extra = map[string]string{}
		}
		out[i].Extra[graph.ExtraPriority] = string(p.Tier)
		if p.Digest != out[i].Extra[graph.ExtraDigest] {
			out[i].Extra[graph.ExtraPriorityStale] = p.Digest
		}
	}
	var unused []string
	for _, id := range slices.Sorted(maps.Keys(priorities)) {
		if !used[id] {
			unused = append(unused, id)
		}
	}
	return out, unused
}

// Count is how a graph's rules are ranked.
type Count struct {
	ByTier   map[Tier]int // rules per tier
	Unranked int          // rules no priority ranks
	// UnrankedByDomain is, per domain, its unranked rules: a service has
	// thousands, so the README names domains, not rules.
	UnrankedByDomain map[string]int
}

// Counted counts nodes' rules by the tier Annotate set.
//
// Requires: nodes from Annotate.
func Counted(nodes []graph.Node) Count {
	c := Count{ByTier: make(map[Tier]int), UnrankedByDomain: map[string]int{}}
	for i := range nodes {
		if nodes[i].Type != graph.TypeRule {
			continue
		}
		if tier := Tier(nodes[i].Extra[graph.ExtraPriority]); tier != "" {
			c.ByTier[tier]++
			continue
		}
		c.Unranked++
		c.UnrankedByDomain[graph.RuleDomain(&nodes[i])]++
	}
	return c
}
