package graph_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/StevenACoffman/codetospec/internal/extract"
	"github.com/StevenACoffman/codetospec/internal/graph"
)

// ruleFact is a valid mechanical rule fact; tests override single fields.
func ruleFact(id string) extract.Fact {
	return extract.Fact{
		Kind: extract.KindRule,
		ID:   id,
		Attrs: map[string]string{
			extract.AttrSlug:        "authz-mutation-addcoachrole",
			extract.AttrTitle:       "Authorization: Mutation.addCoachRole",
			extract.AttrRequirement: "IF the caller is not the user `kaid`, THEN the system shall reject Mutation.addCoachRole.",
			extract.AttrEARS:        "unwanted",
			extract.AttrNature:      natureBusiness,
			extract.AttrDomain:      "role",
		},
		Source: extract.Ref{Path: "resolvers/add_coach_role.go", Lines: "37-39"},
		Origin: webappOrigin,
	}
}

func TestValidateRuleFacts(t *testing.T) {
	cases := map[string]struct {
		mutate     func(f *extract.Fact)
		wantReason string // "" when the fact is valid
	}{
		"valid": {mutate: func(*extract.Fact) {}},
		"empty requirement": {
			mutate:     func(f *extract.Fact) { f.Attrs[extract.AttrRequirement] = " " },
			wantReason: "empty requirement",
		},
		"empty title": {
			mutate:     func(f *extract.Fact) { f.Attrs[extract.AttrTitle] = "" },
			wantReason: "empty title",
		},
		"bad slug": {
			mutate:     func(f *extract.Fact) { f.Attrs[extract.AttrSlug] = "Not A Slug" },
			wantReason: "is not a slug",
		},
		"bad domain": {
			mutate:     func(f *extract.Fact) { f.Attrs[extract.AttrDomain] = "" },
			wantReason: "domain",
		},
		"unknown ears": {
			mutate:     func(f *extract.Fact) { f.Attrs[extract.AttrEARS] = "sometimes" },
			wantReason: "EARS",
		},
		"unknown nature": {
			mutate:     func(f *extract.Fact) { f.Attrs[extract.AttrNature] = "magic" },
			wantReason: "nature",
		},
		"no path": {
			mutate:     func(f *extract.Fact) { f.Source.Path = "" },
			wantReason: "path",
		},
		"bad lines": {
			mutate:     func(f *extract.Fact) { f.Source.Lines = "37" },
			wantReason: "line range",
		},
		"not EARS": {
			mutate: func(f *extract.Fact) {
				f.Attrs[extract.AttrRequirement] = notEARS
			},
			wantReason: "requirement: no \"shall\"",
		},
		"with a condition": {
			mutate: func(f *extract.Fact) { f.Attrs[extract.AttrCondition] = notSelf },
		},
		"bad condition": {
			mutate: func(f *extract.Fact) {
				f.Attrs[extract.AttrCondition] = `{"var": "caller.isSubject", "op": "is"}`
			},
			wantReason: "condition.op",
		},
		"inherited, not EARS": { // another spec's LLM wrote it: kept, flagged by Build
			mutate: func(f *extract.Fact) {
				f.Attrs[extract.AttrRequirement] = notEARS
				f.Attrs[extract.AttrInheritedFrom] = sharedRoot
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := ruleFact("rule.x")
			tc.mutate(&f)
			other := extract.Fact{Kind: extract.KindRoute, ID: "route.x"}
			kept, rejected := graph.ValidateRuleFacts([]extract.Fact{other, f})
			if tc.wantReason == "" {
				if len(kept) != 2 || len(rejected) != 0 {
					t.Fatalf("valid fact: kept=%d rejected=%v", len(kept), rejected)
				}
				return
			}
			if len(kept) != 1 || kept[0].ID != "route.x" {
				t.Fatalf("kept = %v, want only the non-rule fact", kept)
			}
			if len(rejected) != 1 || !strings.Contains(rejected[0], tc.wantReason) {
				t.Fatalf("rejected = %v, want a reason containing %q", rejected, tc.wantReason)
			}
		})
	}
}

func TestBuildMechanicalRules(t *testing.T) {
	second := ruleFact("rule.y") // same slug and domain: must get a distinct id
	nodes := graph.Build(
		[]extract.Fact{ruleFact("rule.x"), second},
		nil,
		extract.DomainResolver{},
		"en",
		nil,
	)

	byID := make(map[string]graph.Node)
	for _, n := range nodes {
		byID[n.ID] = n
	}
	first, ok := byID[mechRule]
	if !ok {
		t.Fatalf("no mechanical rule node; got %v", nodeIDs(nodes))
	}
	if _, renumbered := byID["rule.role.authz-mutation-addcoachrole-2"]; !renumbered {
		t.Fatalf("colliding slug not renumbered; got %v", nodeIDs(nodes))
	}
	if first.Extra[graph.ExtraExtractedBy] != webappOrigin ||
		first.Extra["origin"] != originExplicit {
		t.Errorf("extra = %v, want extracted_by webapp and origin explicit", first.Extra)
	}
	if got := graph.RuleRequirement(first.Body); !strings.Contains(got, "Mutation.addCoachRole") {
		t.Errorf("requirement does not parse back: %q", got)
	}
	domain, ok := byID["domain.role"]
	if !ok {
		t.Fatalf("no domain node for a mechanical-only domain; got %v", nodeIDs(nodes))
	}
	if !strings.Contains(domain.Body, "(../rules/role.authz-mutation-addcoachrole.md)") {
		t.Errorf("domain body does not link the rule:\n%s", domain.Body)
	}
}

// notSelf is the condition of ruleFact's requirement: the caller is not
// the user named.
const notSelf = `{"var": "caller.isSubject", "op": "equal", "value": false}`

// TestMechanicalRuleCondition: a rule fact's condition reaches its node in
// canonical form with its hash, and reads back; without one, neither key.
func TestMechanicalRuleCondition(t *testing.T) {
	cases := map[string]struct {
		raw       string
		canonical string
	}{
		"with":    {notSelf, `{"var":"caller.isSubject","op":"equal","value":false}`},
		"without": {"", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := ruleFact("rule.x")
			if tc.raw != "" {
				f.Attrs[extract.AttrCondition] = tc.raw
			}
			var rule graph.Node
			for _, n := range graph.Build([]extract.Fact{f}, nil, extract.DomainResolver{}, "en", nil) {
				if n.ID == mechRule {
					rule = n
				}
			}
			if got := rule.Extra[graph.ExtraCondition]; got != tc.canonical {
				t.Errorf("condition = %q, want %q", got, tc.canonical)
			}
			c := graph.RuleCondition(&rule)
			if (rule.Extra[graph.ExtraConditionHash] != "") != (tc.raw != "") ||
				c.Hash() != rule.Extra[graph.ExtraConditionHash] {
				t.Errorf("hash = %q, read back %q", rule.Extra[graph.ExtraConditionHash], c.Hash())
			}
		})
	}
}

func nodeIDs(nodes []graph.Node) []string {
	ids := make([]string, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	return ids
}

func TestMechanicalRuleRoute(t *testing.T) {
	route := extract.Fact{
		Kind: extract.KindRoute,
		ID:   "route.graphql.mutation.addCoachRole",
		Attrs: map[string]string{
			extract.AttrMethod:      "MUTATION",
			extract.AttrPath:        "addCoachRole",
			extract.AttrHandlerPath: "resolvers/add_coach_role.go",
		},
		Source: extract.Ref{Path: "role.graphql", Lines: "4-4"},
	}
	guarded := ruleFact("rule.x")
	guarded.Attrs[extract.AttrRoute] = route.ID
	dangling := ruleFact("rule.y")
	dangling.Attrs[extract.AttrRoute] = "route.graphql.mutation.nope"

	kept, rejected := graph.ValidateRuleFacts([]extract.Fact{route, guarded, dangling})
	if len(rejected) != 1 || !strings.Contains(rejected[0], "unknown route") {
		t.Fatalf("rejected = %v, want the dangling route", rejected)
	}
	var rule, endpoint graph.Node
	for _, n := range graph.Build(kept, nil, extract.DomainResolver{}, "en", nil) {
		switch n.Type {
		case graph.TypeRule:
			rule = n
		case "endpoint":
			endpoint = n
		}
	}
	if endpoint.ID != "endpoint.mutation-addcoachrole" {
		t.Fatalf("endpoint node = %q", endpoint.ID)
	}
	found := false
	for _, e := range rule.Edges {
		found = found || (e.Type == "exposed_by" && e.To == endpoint.ID)
	}
	if !found {
		t.Fatalf("rule edges %v lack exposed_by %s", rule.Edges, endpoint.ID)
	}
}

// TestMechanicalRuleEntities: a rule fact's entities become touches edges,
// one per entity node whatever the name's spelling; a name no table fact
// has gets no edge and costs the rule nothing.
func TestMechanicalRuleEntities(t *testing.T) {
	table := extract.Fact{
		Kind:   "table",
		ID:     "table.kind.UserPermissions",
		Attrs:  map[string]string{"name": "UserPermissions"},
		Source: extract.Ref{Path: "models/user_permissions.go", Lines: "117-124"},
	}
	cases := map[string]struct {
		entities string
		want     []string
	}{
		"a known table": {"UserPermissions", []string{"entity.userpermissions"}},
		"two spellings, one id": {
			"UserPermissions, userpermissions",
			[]string{"entity.userpermissions"},
		},
		"an unknown table": {"Grant", nil},
		"none":             {"", nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := ruleFact("rule.role")
			f.Attrs[extract.AttrEntities] = tc.entities
			kept, rejected := graph.ValidateRuleFacts([]extract.Fact{table, f})
			if len(rejected) != 0 {
				t.Fatalf("rejected = %v", rejected)
			}
			var touched []string
			for _, n := range graph.Build(kept, nil, extract.DomainResolver{}, "en", nil) {
				for _, e := range n.Edges {
					if n.Type == graph.TypeRule && e.Type == graph.EdgeTouches {
						touched = append(touched, e.To)
					}
				}
			}
			if !slices.Equal(touched, tc.want) {
				t.Errorf("touches = %q, want %q", touched, tc.want)
			}
		})
	}
}

// TestBuildInheritedRule: a rule fact inherited from another spec is
// labeled with it — never as an extractor's — and keeps its verdict (here
// unchecked, the shared code having changed under a stale one), origin and
// confidence.
func TestBuildInheritedRule(t *testing.T) {
	f := ruleFact("rule.inherited")
	f.Attrs[extract.AttrInheritedFrom] = sharedRoot
	f.Attrs[extract.AttrCrosscheck] = "unchecked"
	f.Attrs[extract.AttrStaleVerdict] = "supported"
	f.Attrs[extract.AttrOrigin] = "implicit"
	f.Attrs[extract.AttrConfidence] = "0.80"
	nodes := graph.Build([]extract.Fact{f}, nil, extract.DomainResolver{}, "en", nil)
	for _, n := range nodes {
		if n.Type != graph.TypeRule {
			continue
		}
		want := map[string]string{
			graph.ExtraInheritedFrom: sharedRoot, "crosscheck": "unchecked",
			graph.ExtraStaleVerdict: "supported", "origin": "implicit", "confidence": "0.80",
		}
		for k, v := range want {
			if n.Extra[k] != v {
				t.Errorf("extra[%s] = %q, want %q", k, n.Extra[k], v)
			}
		}
		if n.Extra[graph.ExtraExtractedBy] != "" || graph.Reviewable(&n) {
			t.Errorf("an inherited rule reads as extracted or reviewable: %v", n.Extra)
		}
		return
	}
	t.Fatal("no rule node")
}
