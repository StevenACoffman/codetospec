// Package graph assembles the spec knowledge graph from facts and reduced
// domain outputs, entirely deterministically.
package graph

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/StevenACoffman/codetospec/internal/extract"
	"github.com/StevenACoffman/codetospec/internal/locale"
	"github.com/StevenACoffman/codetospec/internal/reducer"
)

// Node is one markdown file in the spec graph.
type Node struct {
	ID      string // "rule.billing.prorata-activation"
	Type    string // "domain" | "entity" | "endpoint" | "enum" | "service" | "rule"
	Status  string // StatusGenerated, or StatusReviewed for a rule a person owns
	Sources []extract.Ref
	// Callees is the code the cited lines call, one hop (rules only; see
	// drift.Callees): drift re-hashes it to flag a rule whose helper changed.
	Callees []extract.Ref
	Edges   []Edge
	Title   string
	Body    string            // markdown body without frontmatter
	Extra   map[string]string // ears, acceptance (rules only)
}

// Edge links two nodes.
type Edge struct {
	Type string `json:"type"` // "belongs_to" | "touches" | "exposed_by" | "depends_on"
	To   string `json:"to"`
}

// RuleRequirement returns the EARS requirement of a rule body written in any
// supported language, falling back to the body's first line when the body
// has no requirement line.
func RuleRequirement(body string) string {
	texts := locale.All()
	for line := range strings.SplitSeq(body, "\n") {
		for _, text := range texts {
			if rest, ok := strings.CutPrefix(line, text.Requirement); ok {
				return rest
			}
		}
	}
	first, _, _ := strings.Cut(body, "\n")
	return first
}

// CriterionText is an acceptance criterion line ("1. x", RuleCriteria)
// without its number.
func CriterionText(line string) string {
	rest := strings.TrimLeft(line, "0123456789")
	if after, found := strings.CutPrefix(rest, "."); found && len(rest) < len(line) {
		return strings.TrimSpace(after)
	}
	return line
}

// RuleDomain is the domain slug a rule belongs to, by its belongs_to
// edge; "" when it has none.
func RuleDomain(rule *Node) string {
	for _, e := range rule.Edges {
		if e.Type == EdgeBelongsTo {
			return strings.TrimPrefix(e.To, TypeDomain+".")
		}
	}
	return ""
}

// RuleCriteria returns the numbered acceptance criteria lines ("1. ...") of
// a rule body written in any supported language.
func RuleCriteria(body string) []string {
	texts := locale.All()
	var criteria []string
	inList := false
	for line := range strings.SplitSeq(body, "\n") {
		if !inList {
			inList = slices.ContainsFunc(texts, func(text *locale.Text) bool {
				return strings.HasPrefix(line, text.Criteria)
			})
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed[0] < '0' || trimmed[0] > '9' {
			break
		}
		criteria = append(criteria, trimmed)
	}
	return criteria
}

// RuleObservable returns the check of a rule body's observable, written
// in any supported language (see package acceptance): what follows its
// label and its "(channel, source)"; "" when the body has none.
func RuleObservable(body string) string {
	for line := range strings.SplitSeq(body, "\n") {
		for _, text := range locale.All() {
			if rest, ok := strings.CutPrefix(line, text.Observable); ok {
				if strings.HasPrefix(rest, "(") {
					if _, after, closed := strings.Cut(rest, ") "); closed {
						rest = after
					}
				}
				return strings.TrimSpace(rest)
			}
		}
	}
	return ""
}

// RuleNonClaims returns what a rule body, written in any supported
// language, says the rule does not claim: the "- " lines after its label.
func RuleNonClaims(body string) []string {
	var claims []string
	inList := false
	for line := range strings.SplitSeq(body, "\n") {
		if !inList {
			inList = slices.ContainsFunc(locale.All(), func(text *locale.Text) bool {
				return strings.HasPrefix(line, text.NonClaims)
			})
			continue
		}
		item, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok {
			break
		}
		claims = append(claims, item)
	}
	return claims
}

// Edge types a rule node carries.
const (
	EdgeBelongsTo = "belongs_to" // rule → its domain
	EdgeExposedBy = "exposed_by" // rule → an endpoint it guards or serves
	EdgeTouches   = "touches"    // rule → an entity it reads or writes
)

// TypeRule is the Node.Type of a business rule.
const TypeRule = "rule"

// TypeDomain is the node type of a domain.
const TypeDomain = "domain"

// TypeEntity is the node type of a data entity (a table fact).
const TypeEntity = "entity"

// TypeEndpoint is the node type of an endpoint (route facts).
const TypeEndpoint = "endpoint"

// StatusGenerated is the status of every node a run writes.
const StatusGenerated = "generated"

// StatusReviewed is the status of a rule file a person owns: one they
// edited, or marked reviewed. A run keeps it as it is (see
// render.KeepReviewed).
const StatusReviewed = "reviewed"

// Build assembles the node set: entities from table facts, endpoints from
// route facts, enumerations from enum facts, rules and domains from the reduce outputs and from rule facts
// (which must have passed ValidateRuleFacts), and domain
// depends_on edges computed from cross-domain import facts (never by the LLM).
// Node bodies use the labels of the --lang code lang. prior is the graph
// the previous run rendered (nil for none): a rule restating one of its
// rules keeps that rule's id (see MatchRules and assignRuleIDs).
func Build(
	facts []extract.Fact,
	reduced []reducer.Output,
	resolver extract.DomainResolver,
	lang string,
	prior []Node,
) []Node {
	text := locale.For(lang)
	var nodes []Node
	nodes = append(nodes, entityNodes(facts, text)...)
	nodes = append(nodes, endpointNodes(facts, text)...)
	nodes = append(nodes, enumNodes(facts, text)...)

	ruleNodes, domainNodes := ruleAndDomainNodes(reduced, facts, prior, text)
	linkHandlers(ruleNodes, facts)
	nodes = withJourneys(nodes, ruleNodes, facts, text)
	domainDeps := domainDependencies(facts, resolver, domainNodes)
	namespaces := namespaceByPath(facts)
	services, serviceDeps := serviceNodes(facts, func(path string) string {
		return resolver.Resolve(namespaces[path], path)
	}, text)
	for i := range domainNodes {
		slug := strings.TrimPrefix(domainNodes[i].ID, "domain.")
		domainNodes[i].Edges = append(domainNodes[i].Edges, domainDeps[slug]...)
		domainNodes[i].Edges = append(domainNodes[i].Edges, serviceDeps[slug]...)
		sortEdges(domainNodes[i].Edges)
	}
	nodes = append(nodes, ruleNodes...)
	nodes = append(nodes, domainNodes...)
	nodes = append(nodes, services...)

	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	return nodes
}

// EntityID derives the node id for a table fact.
func EntityID(f *extract.Fact) string {
	name := f.Attrs["name"]
	if name == "" {
		name = strings.TrimPrefix(f.ID, "table.")
	}
	return entityIDOf(name)
}

// entityIDOf is the node id of the entity of a table named name, the one
// spelling of an entity id.
func entityIDOf(name string) string { return "entity." + extract.Slugify(name) }

// entityIDs are the ids of the entity nodes facts' tables make.
func entityIDs(facts []extract.Fact) map[string]bool {
	ids := map[string]bool{}
	for i := range facts {
		if facts[i].Kind == "table" {
			ids[EntityID(&facts[i])] = true
		}
	}
	return ids
}

// rootPathSlug names the path "/" in an endpoint id, which would
// otherwise slug to nothing (endpoint. and a hidden nodes/endpoints/.md).
const rootPathSlug = "root"

// EndpointID derives the node id for a route fact: its verb and path,
// slugged. Paths differing only by punctuation share an id (/graphql and
// /graphql/); changing that would rename existing endpoints.
func EndpointID(f *extract.Fact) string {
	verb := strings.ToLower(routeVerb(f))
	path := f.Attrs["path"]
	if extract.Slugify(path) == "" {
		path = rootPathSlug
	}
	return "endpoint." + extract.Slugify(verb+" "+path)
}

func routeVerb(f *extract.Fact) string {
	if v := f.Attrs["method"]; v != "" {
		return v
	}
	return f.Attrs["verb"]
}

func routeHandler(f *extract.Fact) string {
	handler := f.Attrs["handler"]
	if handler == "" {
		handler = f.Attrs["controller"]
		if action := f.Attrs["action"]; action != "" && handler != "" {
			handler += "@" + action
		}
	}
	return handler
}

func entityNodes(facts []extract.Fact, text *locale.Text) []Node {
	var nodes []Node
	for _, f := range facts {
		if f.Kind != "table" {
			continue
		}
		name := f.Attrs["name"]
		if name == "" {
			name = strings.TrimPrefix(f.ID, "table.")
		}
		var body strings.Builder
		body.WriteString(text.Table + "`" + name + "`\n\n")
		if description := f.Attrs[extract.AttrDescription]; description != "" {
			body.WriteString(description + "\n\n")
		}
		body.WriteString(text.Columns + "\n")
		for _, col := range splitList(f.Attrs["columns"]) {
			body.WriteString("- `" + col + "`\n")
		}
		nodes = append(nodes, Node{
			ID:      EntityID(&f),
			Type:    TypeEntity,
			Status:  StatusGenerated,
			Sources: []extract.Ref{f.Source},
			Title:   name,
			Body:    strings.TrimRight(body.String(), "\n"),
		})
	}
	return nodes
}

// splitList splits a comma-separated attribute (a table's columns, a
// rule fact's entities) into its trimmed, non-empty items.
func splitList(list string) []string {
	var items []string
	for item := range strings.SplitSeq(list, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// endpointDraft collects the route facts sharing one endpoint id.
type endpointDraft struct {
	verb     string
	paths    []string
	handlers []string
	sources  []extract.Ref
}

// endpointNodes builds one endpoint node per endpoint id. Routes whose ids
// collide (/login and /login/) share the node: its title and body list
// every path and handler, and it cites every route, all sorted.
func endpointNodes(facts []extract.Fact, text *locale.Text) []Node {
	drafts := map[string]*endpointDraft{}
	for i := range facts {
		f := &facts[i]
		if f.Kind != extract.KindRoute {
			continue
		}
		id := EndpointID(f)
		d := drafts[id]
		if d == nil {
			d = &endpointDraft{verb: strings.ToUpper(routeVerb(f))}
			drafts[id] = d
		}
		d.paths = append(d.paths, f.Attrs["path"])
		if handler := routeHandler(f); handler != "" {
			d.handlers = append(d.handlers, handler)
		}
		d.sources = append(d.sources, f.Source)
	}
	nodes := make([]Node, 0, len(drafts))
	for _, id := range slices.Sorted(maps.Keys(drafts)) {
		d := drafts[id]
		paths := dedupSorted(d.paths)
		body := text.Method + d.verb + "\n\n" + text.Path + codeList(paths)
		if handlers := dedupSorted(d.handlers); len(handlers) > 0 {
			body += "\n\n" + text.Handler + codeList(handlers)
		}
		slices.SortFunc(d.sources, func(a, b extract.Ref) int {
			return cmp.Or(cmp.Compare(a.File(), b.File()), cmp.Compare(a.Lines, b.Lines))
		})
		nodes = append(nodes, Node{
			ID:      id,
			Type:    TypeEndpoint,
			Status:  StatusGenerated,
			Sources: d.sources,
			Title:   d.verb + " " + strings.Join(paths, ", "),
			Body:    body,
		})
	}
	return nodes
}

// codeList renders values as comma-separated inline code.
func codeList(values []string) string {
	return "`" + strings.Join(values, "`, `") + "`"
}

// domainDraft collects one domain's summary and rule nodes before its
// domain node is written.
type domainDraft struct {
	summary string
	rules   []Node
}

// ruleAndDomainNodes builds rule nodes from the reduce outputs and from the
// mechanical rule facts, and one domain node per domain that has rules.
func ruleAndDomainNodes(
	reduced []reducer.Output,
	facts []extract.Fact,
	prior []Node,
	text *locale.Text,
) ([]Node, []Node) {
	drafts := make(map[string]*domainDraft)
	draft := func(domain string) *domainDraft {
		if drafts[domain] == nil {
			drafts[domain] = &domainDraft{}
		}
		return drafts[domain]
	}
	routes, entities := routesByID(facts), entityIDs(facts)

	var llmRules, mechanical []Node
	for _, out := range reduced {
		// A failed output may still hold rules (a merge-mode reduce keeps
		// its unclustered candidates); its gap is recorded apart.
		if len(out.Rules) == 0 {
			continue
		}
		draft(out.Domain).summary = out.DomainSummary
		for i := range out.Rules {
			llmRules = append(llmRules, reducedRuleNode(out.Domain, &out.Rules[i], text))
		}
	}
	for i := range facts {
		f := &facts[i]
		if f.Kind != extract.KindRule {
			continue
		}
		id := "rule." + f.Attrs[extract.AttrDomain] + "." + f.Attrs[extract.AttrSlug]
		mechanical = append(mechanical, mechanicalRuleNode(f, id, routes, entities, text))
	}
	llmRules, mechanical = assignRuleIDs(llmRules, mechanical, prior)
	for _, n := range slices.Concat(llmRules, mechanical) {
		d := draft(RuleDomain(&n))
		d.rules = append(d.rules, n)
	}

	var rules, domains []Node
	for _, domain := range slices.Sorted(maps.Keys(drafts)) {
		d := drafts[domain]
		sort.SliceStable(d.rules, func(i, j int) bool { return d.rules[i].ID < d.rules[j].ID })
		rules = append(rules, d.rules...)
		body := domainBody(d.summary, d.rules, "", text)
		domains = append(domains, Node{
			ID:     "domain." + domain,
			Type:   "domain",
			Status: StatusGenerated,
			Title:  fmt.Sprintf(text.DomainTitleFmt, domain),
			Body:   body,
		})
	}
	return rules, domains
}

// reducedRuleNode turns one reduced rule of domain into a rule node.
func reducedRuleNode(domain string, rule *reducer.Rule, text *locale.Text) Node {
	edges := []Edge{{Type: EdgeBelongsTo, To: "domain." + domain}}
	for _, e := range dedupSorted(rule.Entities) {
		edges = append(edges, Edge{Type: EdgeTouches, To: e})
	}
	for _, e := range dedupSorted(rule.Endpoints) {
		edges = append(edges, Edge{Type: EdgeExposedBy, To: e})
	}
	sortEdges(edges)

	sources := append([]extract.Ref(nil), rule.Citations...)
	sort.SliceStable(sources, func(i, j int) bool {
		if sources[i].File() != sources[j].File() {
			return sources[i].File() < sources[j].File()
		}
		return sources[i].Lines < sources[j].Lines
	})

	var body strings.Builder
	body.WriteString(text.Requirement + rule.Requirement)
	if rule.Rationale != "" {
		body.WriteString("\n\n" + text.Rationale + rule.Rationale)
	}
	if len(rule.AcceptanceCriteria) > 0 {
		body.WriteString("\n\n" + text.Criteria)
		for i, criterion := range rule.AcceptanceCriteria {
			fmt.Fprintf(&body, "\n%d. %s", i+1, criterion)
		}
	}

	return Node{
		ID:      fmt.Sprintf("rule.%s.%s", domain, rule.Slug),
		Type:    TypeRule,
		Status:  StatusGenerated,
		Sources: sources,
		Edges:   edges,
		Title:   rule.Title,
		Body:    body.String(),
		Extra: withCondition(withActions(withEARS(map[string]string{
			"ears":       rule.EarsKind,
			"acceptance": strconv.Itoa(len(rule.AcceptanceCriteria)),
			"nature":     rule.Nature,
			"origin":     rule.Origin,
			"confidence": strconv.FormatFloat(rule.Confidence, 'f', 2, 64),
		}, rule.Requirement), &rule.EARS), string(rule.Condition)),
	}
}

// uniqueID returns id, or id-2, id-3… if taken already holds it.
func uniqueID(id string, taken map[string]bool) string {
	if !taken[id] {
		return id
	}
	for n := 2; ; n++ {
		if candidate := id + "-" + strconv.Itoa(n); !taken[candidate] {
			return candidate
		}
	}
}

// domainDependencies computes depends_on edges between existing domains from
// import facts whose source and target resolve to different domains.
func domainDependencies(
	facts []extract.Fact,
	resolver extract.DomainResolver,
	domains []Node,
) map[string][]Edge {
	existing := make(map[string]bool, len(domains))
	for _, d := range domains {
		existing[strings.TrimPrefix(d.ID, "domain.")] = true
	}
	modules := moduleDomains(facts, resolver)
	dirs := directoryDomains(facts, resolver)
	deps := make(map[string]map[string]bool)
	for i := range facts {
		f := &facts[i]
		if f.Kind != "import" {
			continue
		}
		from := resolver.Resolve(f.Attrs["namespace"], f.Source.Path)
		to := importDomain(modules, dirs, extract.SplitQualified(f.Attrs["target"]))
		if to == "" || to == from || !existing[from] || !existing[to] {
			continue
		}
		if deps[from] == nil {
			deps[from] = make(map[string]bool)
		}
		deps[from][to] = true
	}

	edges := make(map[string][]Edge, len(deps))
	for from, targets := range deps {
		var list []Edge
		for to := range targets {
			list = append(list, Edge{Type: EdgeDependsOn, To: "domain." + to})
		}
		sortEdges(list)
		edges[from] = list
	}
	return edges
}

// moduleDomain is a module fact's qualified name, split, and its domain.
type moduleDomain struct {
	segments []string
	domain   string
}

// moduleDomains lists the named module facts with their domain.
func moduleDomains(facts []extract.Fact, resolver extract.DomainResolver) []moduleDomain {
	var modules []moduleDomain
	for i := range facts {
		f := &facts[i]
		if name := f.Attrs["name"]; f.Kind == "module" && name != "" {
			modules = append(modules, moduleDomain{
				segments: extract.SplitQualified(name),
				domain:   resolver.Resolve(name, f.Source.Path),
			})
		}
	}
	return modules
}

// directoryDomains maps each source directory to the domain of its files,
// from the facts that state a file's namespace (its imports, its module):
// a directory whose files resolve to several domains maps to "". Merging
// keeps one module fact per name, so two packages of one name (Go's cmd
// and pkg/cmd) have one module fact; every importing file has its own
// import facts.
func directoryDomains(facts []extract.Fact, resolver extract.DomainResolver) map[string]string {
	dirs := map[string]string{}
	for i := range facts {
		f := &facts[i]
		namespace := f.Attrs[extract.AttrNamespace]
		if f.Kind == extract.KindModule {
			namespace = f.Attrs[extract.AttrName]
		} else if f.Kind != extract.KindImport {
			continue
		}
		slash := strings.LastIndex(f.Source.Path, "/")
		if slash < 0 || namespace == "" {
			continue // a file at the root: its directory names nothing
		}
		dir := f.Source.Path[:slash]
		domain := resolver.Resolve(namespace, f.Source.Path)
		if prior, seen := dirs[dir]; seen && prior != domain {
			domain = ""
		}
		dirs[dir] = domain
	}
	return dirs
}

// importDomain is the domain of the module an import target names: the
// longest module prefix of the target; else the domain of the longest
// source directory the target ends with (a Go import path names its
// package's directory, whatever the package is called: cmd/pull-topic
// holds package pull_topic); else the single domain whose module is a
// suffix of it (Go imports carry a path, "app/internal/billing", while its
// package fact names "billing"); "" when none resolves.
func importDomain(modules []moduleDomain, dirs map[string]string, target []string) string {
	to, bestLen := "", 0
	for _, m := range modules {
		if len(m.segments) > bestLen && segmentsPrefix(m.segments, target) {
			to, bestLen = m.domain, len(m.segments)
		}
	}
	if to != "" {
		return to
	}
	if to = dirDomain(dirs, target); to != "" {
		return to
	}
	suffixDomains := map[string]bool{}
	for _, m := range modules {
		if len(m.segments) > 0 && segmentsSuffix(m.segments, target) {
			suffixDomains[m.domain] = true
		}
	}
	if len(suffixDomains) != 1 {
		return ""
	}
	for domain := range suffixDomains {
		to = domain
	}
	return to
}

// dirDomain is the domain of the longest directory of dirs that target
// ends with, segment-wise; "" when none, or when the longest are of
// different domains.
func dirDomain(dirs map[string]string, target []string) string {
	to, bestLen, tied := "", 0, false
	for dir, domain := range dirs {
		segments := extract.SplitQualified(dir)
		if len(segments) < bestLen || !segmentsSuffix(segments, target) {
			continue
		}
		if len(segments) == bestLen {
			tied = tied || domain != to
			continue
		}
		to, bestLen, tied = domain, len(segments), false
	}
	if tied {
		return ""
	}
	return to
}

// segmentsPrefix reports whether prefix is a segment-wise prefix of full.
func segmentsPrefix(prefix, full []string) bool {
	if len(prefix) > len(full) {
		return false
	}
	for i, s := range prefix {
		if full[i] != s {
			return false
		}
	}
	return true
}

// segmentsSuffix reports whether suffix is a segment-wise suffix of full.
func segmentsSuffix(suffix, full []string) bool {
	if len(suffix) > len(full) {
		return false
	}
	offset := len(full) - len(suffix)
	for i, s := range suffix {
		if full[offset+i] != s {
			return false
		}
	}
	return true
}

func sortEdges(edges []Edge) {
	sort.SliceStable(edges, func(i, j int) bool {
		if edges[i].Type != edges[j].Type {
			return edgeTypeRank(edges[i].Type) < edgeTypeRank(edges[j].Type)
		}
		return edges[i].To < edges[j].To
	})
}

func edgeTypeRank(t string) int {
	order := []string{EdgeBelongsTo, EdgeTouches, EdgeExposedBy}
	if i := slices.Index(order, t); i >= 0 {
		return i
	}
	return len(order) // depends_on
}

func dedupSorted(values []string) []string {
	seen := make(map[string]bool, len(values))
	var out []string
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// Coverage summarizes how much of the graph the rules reference.
type Coverage struct {
	EndpointsTotal      int
	EndpointsReferenced int
	EntitiesTotal       int
	EntitiesTouched     int
}

// ComputeCoverage counts endpoints and entities referenced by at least one
// rule edge.
func ComputeCoverage(nodes []Node) Coverage {
	var cov Coverage
	referenced := make(map[string]bool)
	for _, n := range nodes {
		if n.Type != TypeRule {
			continue
		}
		for _, e := range n.Edges {
			if e.Type == EdgeTouches || e.Type == EdgeExposedBy {
				referenced[e.To] = true
			}
		}
	}
	for _, n := range nodes {
		switch n.Type {
		case TypeEndpoint:
			cov.EndpointsTotal++
			if referenced[n.ID] {
				cov.EndpointsReferenced++
			}
		case TypeEntity:
			cov.EntitiesTotal++
			if referenced[n.ID] {
				cov.EntitiesTouched++
			}
		}
	}
	return cov
}
