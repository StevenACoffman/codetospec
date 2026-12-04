// Package reducer runs the REDUCE phase: one LLM call per domain (in a worker
// pool), consolidating candidate rules into a deduplicated specification.
package reducer

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/StevenACoffman/codetospec/internal/atomicfs"
	"github.com/StevenACoffman/codetospec/internal/ears"
	"github.com/StevenACoffman/codetospec/internal/extract"
	"github.com/StevenACoffman/codetospec/internal/llm"
	"github.com/StevenACoffman/codetospec/internal/locale"
	"github.com/StevenACoffman/codetospec/internal/mapper"
	"github.com/StevenACoffman/codetospec/internal/workpool"
)

const systemPrompt = `You are a requirements engineer. You consolidate candidate business rules extracted from legacy code into a clean, deduplicated specification for one domain.

Hard rules:
- Output ONLY a valid JSON object matching the schema. No markdown fences, no prose.
- Merge duplicates and near-duplicates. Keep the union of their citations verbatim; never invent or alter citations.
- entities and endpoints MUST be subsets of the provided allowed lists.
- Keep each rule's requirement as EARS components in "ears", in <LANG>, one behavior per rule, each part a phrase without its keyword: "where" features (0 or more), "while" states and preconditions (0 or more, a precondition of the trigger included), "when" the triggering event (0 or 1), "if" the unwanted condition (0 or 1; with a "when" it is a second trigger), "system" one of ALLOWED_ACTORS when that part of the system performs the response (omit it otherwise), "shall" what the actor does (1 or more; one item per action: "log an error and return the cached value" is two, "log an error" and "return the cached value"; a list the action applies to stays one, "validate the role, the source and the invariants"), each {"text": the verb phrase that follows "the system shall", "action": its opening words naming what is done, negation included ("not store" in "not store card numbers")}. When merging candidates, keep the conditions they share; never add one the candidates do not state. The sentence is written from them, in this order:
<EARS>
- condition: the candidates' "condition" (what the code checks before the response, a JSON tree). Keep it when the candidates you merge share it; otherwise write the one the merged requirement states, in the same notation with the candidates' variable names, never a check they do not state. Omit it for an unconditional rule.
- slug: lowercase ascii, words separated by "-", max 5 words, unique within the domain.
- acceptance_criteria: 2 to 5 concrete, testable checks per rule, each restating a behavior the requirement and its cited code actually establish. Do NOT invent error cases, edge cases, thresholds, defaults or inputs the requirement does not state — a criterion that reaches beyond the cited behavior gets the whole rule rejected at review. Written in <LANG>.
- nature ("business"|"presentation"|"technical") and origin ("explicit"|"implicit"): carry over from the merged candidates; when they disagree, pick the dominant one.
- confidence: number in [0,1], your certainty in the consolidated rule (roughly the max confidence of the candidates you merged).`

const userPromptFormat = `DOMAIN: %s
ALLOWED_ENTITIES: %s
ALLOWED_ENDPOINTS: %s
ALLOWED_ACTORS: %s

OUTPUT JSON SCHEMA:
{"domain_summary": string, "rules": [{"slug": string, "title": string, "ears": {"where": [string], "while": [string], "when": string, "if": string, "system": string, "shall": [{"text": string, "action": string}]}, "condition": object, "rationale": string, "citations": [{"path": string, "lines": "A-B"}], "entities": [string], "endpoints": [string], "acceptance_criteria": [string], "nature": "business|presentation|technical", "origin": "explicit|implicit", "confidence": number}]}

CANDIDATE_RULES:
%s`

// Rule is one consolidated business rule.
type Rule struct {
	Slug  string          `json:"slug"`
	Title string          `json:"title"`
	EARS  ears.Components `json:"ears"`
	// Condition is what the code checks before the response (package
	// condition's notation, canonical once settled); see settleConditions.
	Condition json.RawMessage `json:"condition,omitempty"`
	// EarsKind and Requirement are derived from EARS (ears.KindOf,
	// ears.Render) by withText, as mapper.Rule's are.
	EarsKind           string        `json:"-"`
	Requirement        string        `json:"-"`
	Rationale          string        `json:"rationale"`
	Citations          []extract.Ref `json:"citations"`
	Entities           []string      `json:"entities"`
	Endpoints          []string      `json:"endpoints"`
	AcceptanceCriteria []string      `json:"acceptance_criteria"`
	Nature             string        `json:"nature"`
	Origin             string        `json:"origin"`
	Confidence         float64       `json:"confidence"`
}

// Output is the persisted result of reducing one domain.
type Output struct {
	Domain         string `json:"domain"`
	DomainSummary  string `json:"domain_summary"`
	Rules          []Rule `json:"rules"`
	CandidatesHash string `json:"candidates_hash,omitempty"` // content of the candidates this was reduced from
	Failed         bool   `json:"failed,omitempty"`
	Error          string `json:"error,omitempty"`
}

// reducePayload mirrors the JSON schema requested from the LLM.
type reducePayload struct {
	DomainSummary string `json:"domain_summary"`
	Rules         []Rule `json:"rules"`
}

// Reducer drives the reduce phase.
type Reducer struct {
	LLM llm.Chatter
	// Log receives progress and degraded-mode warnings (required).
	Log       *slog.Logger
	Model     string // model id, folded into the cache key
	Lang      string
	OutDir    string        // <out>/.codetospec/reduce
	Entities  []string      // allowed entity ids
	Endpoints []string      // allowed endpoint ids
	Actors    mapper.Actors // actors a rule may name (mapper.Mapper.Actors)
	BatchSize int           // candidates per reduce call; 0 uses DefaultBatchSize
	Workers   int           // parallel domains; 0 or 1 means sequential
	Mode      string        // ModeFull (default when empty) or ModeMerge
	// OnUnit is called after each finished domain with its token usage.
	OnUnit func(out Output, usage llm.Usage)
}

// Run reduces every domain, in a worker pool (domains are independent —
// cross-domain edges are computed later, in the build phase). Domains whose
// cached output still matches their candidates are reused. Results are
// returned sorted by domain for determinism.
func (r *Reducer) Run(ctx context.Context, candidates map[string][]mapper.Rule) ([]Output, error) {
	domains := make([]string, 0, len(candidates))
	for domain := range candidates {
		domains = append(domains, domain)
	}
	sort.Strings(domains)

	var (
		outputs []Output
		runErr  error
	)
	workpool.Run(ctx, r.Workers, domains,
		func(ctx context.Context, domain *string) reduced {
			out, usage, err := r.reduceDomain(ctx, *domain, candidates[*domain])
			return reduced{out: out, usage: usage, err: err}
		},
		func(res reduced) {
			if res.err != nil {
				runErr = cmp.Or(runErr, res.err)
				return
			}
			outputs = append(outputs, res.out)
			if r.OnUnit != nil {
				r.OnUnit(res.out, res.usage)
			}
		})
	if runErr == nil && ctx.Err() != nil {
		runErr = ctx.Err()
	}
	sort.SliceStable(outputs, func(i, j int) bool { return outputs[i].Domain < outputs[j].Domain })
	return outputs, runErr
}

// reduced is one domain's result.
type reduced struct {
	out   Output
	usage llm.Usage
	err   error
}

// DefaultBatchSize caps how many candidate rules go into one reduce call.
// Sized so a batch's consolidated output fits comfortably under a typical
// max-tokens (a domain with more candidates is reduced in batches then
// merged, so a huge domain never truncates its JSON and gets lost).
const DefaultBatchSize = 30

// consolidate sends rules to the LLM, in batches when they exceed the batch
// size. A failure that is not a cancellation is recorded in the Output.
func (r *Reducer) consolidate(
	ctx context.Context,
	domain string,
	rules []mapper.Rule,
) (Output, llm.Usage, error) {
	batchSize := r.BatchSize
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	if len(rules) > batchSize {
		return r.reduceInBatches(ctx, domain, rules, batchSize)
	}
	payload, usage, err := r.reduceBatch(ctx, domain, rules, reduceCorrections)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return Output{}, usage, err
	}
	if err != nil {
		r.Log.WarnContext(ctx, "domain failed", "domain", domain, "err", err)
	}
	return outcomeFrom(domain, payload, err), usage, nil
}

// reduceDomain reduces one domain, reusing a cached output when present.
// Domains larger than the batch size are reduced in batches and merged
// deterministically.
//
// Ensures: a failed output (Failed, Error) still holds, in merge mode, the
// candidates no cluster holds, as is: one rejected cluster no longer
// drops the domain (ai-guide's trace lost 78 rules, remap 2026-12-01). A
// cached failed output is reduced again, never reused: both failures of
// that remap succeeded on a plain retry.
func (r *Reducer) reduceDomain(
	ctx context.Context,
	domain string,
	rules []mapper.Rule,
) (Output, llm.Usage, error) {
	outPath := filepath.Join(r.OutDir, domain+".json")
	hash := candidatesHash(r.promptKey(), rules)
	if data, err := os.ReadFile(filepath.Clean(outPath)); err == nil {
		var cached Output
		switch unmarshalErr := json.Unmarshal(data, &cached); {
		case unmarshalErr != nil:
			r.Log.WarnContext(ctx, "corrupt reduce cache, re-reducing", "path", outPath)
		case cached.CandidatesHash == hash && cached.Failed:
			r.Log.InfoContext(ctx, "cached reduce failed, retrying", "domain", domain)
		case cached.CandidatesHash == hash: // candidates and prompt unchanged
			rules, stale := keepAllowed(cached.Rules, &mapper.Allowed{
				Entities: r.Entities, Endpoints: r.Endpoints, Actors: r.Actors,
			})
			if stale != (mapper.Stale{}) {
				r.Log.InfoContext(ctx, "cached rules name labels no longer allowed; "+
					"unlisted actors now state the system, other ids are dropped",
					"domain", domain, "actors", stale.Actors, "labels", stale.Labels)
			}
			cached.Rules = withText(rules, r.Lang)
			return cached, llm.Usage{}, nil
		default:
			r.Log.InfoContext(
				ctx,
				"reduce cache stale (candidates, model or prompt changed), re-reducing",
				"domain",
				domain,
			)
		}
	}

	toLLM, asIsRules := rules, []mapper.Rule(nil)
	if r.Mode == ModeMerge {
		toLLM, asIsRules = splitClusters(rules)
	}
	out := Output{Domain: domain}
	var usage llm.Usage
	if len(toLLM) > 0 {
		var err error
		out, usage, err = r.consolidate(ctx, domain, toLLM)
		if err != nil {
			return Output{}, usage, err
		}
	}
	if len(asIsRules) > 0 {
		for i := range asIsRules {
			out.Rules = append(out.Rules, asIs(&asIsRules[i]))
		}
		out.Rules = mergeBatchRules(out.Rules)
	}
	out.CandidatesHash = hash

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return Output{}, usage, fmt.Errorf("encode reduce output: %w", err)
	}
	if err = atomicfs.WriteFile(outPath, append(data, '\n')); err != nil {
		return Output{}, usage, fmt.Errorf("write reduce output: %w", err)
	}
	return out, usage, nil
}

// reduceBatch runs one reduce LLM call over a candidate set, allowing up to
// maxRepairs correction rounds. In the adaptive path maxRepairs is 0: a
// truncated batch cannot be fixed by resending at the same size — halving is
// the recovery — so retries there would only waste calls.
func (r *Reducer) reduceBatch(
	ctx context.Context,
	domain string,
	rules []mapper.Rule,
	maxRepairs int,
) (reducePayload, llm.Usage, error) {
	candidateJSON, err := json.Marshal(rules)
	if err != nil {
		return reducePayload{}, llm.Usage{}, fmt.Errorf("encode candidates: %w", err)
	}
	userPrompt := fmt.Sprintf(userPromptFormat,
		domain, mustJSON(r.Entities), mustJSON(r.Endpoints), mustJSON(r.Actors.Names),
		string(candidateJSON))
	msgs := []llm.Message{
		{
			Role:    "system",
			Content: locale.For(r.Lang).Prompt(systemPrompt),
		},
		{Role: "user", Content: userPrompt},
	}
	allowedCitations := citationSet(rules)
	var usage llm.Usage
	payload, err := llm.ChatJSON(ctx, r.LLM, msgs, maxRepairs, func(u llm.Usage) { usage.Add(u) },
		func(reply string) (reducePayload, error) {
			return validateReduceReply(reply, r.Lang,
				&mapper.Allowed{Entities: r.Entities, Endpoints: r.Endpoints, Actors: r.Actors},
				allowedCitations)
		})
	if err == nil {
		var dropped int
		if payload.Rules, dropped = settleConditions(payload.Rules, rules); dropped > 0 {
			r.Log.InfoContext(ctx, "merged conditions dropped: they do not parse",
				"domain", domain, "rules", dropped)
		}
	}
	return payload, usage, err
}

// reduceCorrections is how many times a malformed reduce reply is sent back
// for correction (the smallest batch only; larger ones are split instead).
const reduceCorrections = 2

// halves is how many parts a failing batch is split into.
const halves = 2

// MinBatchSize is the smallest batch still reduced; a batch this small that
// still fails to produce valid JSON is genuinely unprocessable and gets
// dropped rather than split further.
const MinBatchSize = 5

// reduceInBatches reduces a large domain in fixed-size batches, then merges
// the batch outputs deterministically (dedup by identical requirement,
// slugs renumbered on collision). A batch that truncates its JSON is split
// in half and retried down to MinBatchSize, so growth in output size can
// never lose a whole batch (let alone a domain).
func (r *Reducer) reduceInBatches(
	ctx context.Context,
	domain string,
	rules []mapper.Rule,
	batchSize int,
) (Output, llm.Usage, error) {
	var usage llm.Usage
	var merged []Rule
	summary := ""
	dropped := 0
	for i := 0; i < len(rules); i += batchSize {
		end := min(i+batchSize, len(rules))
		batchRules, batchSummary, err := r.reduceBatchAdaptive(
			ctx,
			domain,
			rules[i:end],
			&usage,
			&dropped,
		)
		if err != nil {
			return Output{}, usage, err // cancellation only
		}
		if summary == "" {
			summary = batchSummary
		}
		merged = append(merged, batchRules...)
	}
	r.Log.InfoContext(ctx, "reduced large domain in batches", "domain", domain,
		"candidates", len(rules), "rules", len(merged), "dropped_candidates", dropped)

	out := Output{Domain: domain}
	if len(merged) == 0 {
		out.Failed = true
		out.Error = "every reduce batch failed"
		return out, usage, nil
	}
	out.DomainSummary = summary
	out.Rules = mergeBatchRules(merged)
	return out, usage, nil
}

// reduceBatchAdaptive reduces one batch, halving and retrying on failure
// until batches succeed or shrink to MinBatchSize. Returns cancellation
// errors; persistent small-batch failures are counted in *dropped, not
// returned.
func (r *Reducer) reduceBatchAdaptive(
	ctx context.Context,
	domain string,
	rules []mapper.Rule,
	usage *llm.Usage,
	dropped *int,
) ([]Rule, string, error) {
	// Fail fast while we can still halve; allow real correction rounds only
	// at the floor, where halving is no longer an option.
	maxRepairs := 0
	if len(rules) <= MinBatchSize {
		maxRepairs = reduceCorrections
	}
	payload, batchUsage, err := r.reduceBatch(ctx, domain, rules, maxRepairs)
	usage.Add(batchUsage)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, "", err
	}
	if err == nil {
		return payload.Rules, payload.DomainSummary, nil
	}
	if len(rules) > MinBatchSize {
		mid := len(rules) / halves
		left, leftSummary, leftErr := r.reduceBatchAdaptive(
			ctx,
			domain,
			rules[:mid],
			usage,
			dropped,
		)
		if leftErr != nil {
			return nil, "", leftErr
		}
		right, rightSummary, rightErr := r.reduceBatchAdaptive(
			ctx,
			domain,
			rules[mid:],
			usage,
			dropped,
		)
		if rightErr != nil {
			return nil, "", rightErr
		}
		summary := leftSummary
		if summary == "" {
			summary = rightSummary
		}
		return append(left, right...), summary, nil
	}
	*dropped += len(rules)
	r.Log.WarnContext(
		ctx,
		"dropping unprocessable reduce batch",
		"domain",
		domain,
		"candidates",
		len(rules),
		"err",
		err,
	)
	return nil, "", nil
}

// outcomeFrom turns a reduce payload/error into a domain Output.
func outcomeFrom(domain string, payload reducePayload, err error) Output {
	out := Output{Domain: domain}
	if err != nil {
		out.Failed = true
		out.Error = err.Error()
		return out
	}
	out.DomainSummary = payload.DomainSummary
	out.Rules = payload.Rules
	return out
}

// mergeBatchRules deduplicates rules merged from several batches: identical
// requirements collapse (unioning their citations, keeping a condition
// only when both state the same one), and colliding slugs are renumbered
// so they stay unique within the domain.
func mergeBatchRules(rules []Rule) []Rule {
	byRequirement := make(map[string]int) // requirement -> index in out
	slugs := make(map[string]bool)
	var out []Rule
	for _, rule := range rules {
		if idx, ok := byRequirement[rule.Requirement]; ok {
			out[idx].Citations = unionRefs(out[idx].Citations, rule.Citations)
			out[idx].Condition = sharedCondition(out[idx].Condition, rule.Condition)
			continue
		}
		rule.Slug = uniqueSlug(normalizeSlug(rule.Slug), slugs)
		slugs[rule.Slug] = true
		byRequirement[rule.Requirement] = len(out)
		out = append(out, rule)
	}
	return out
}

// unionRefs merges two citation slices, dropping duplicates, stably sorted.
func unionRefs(a, b []extract.Ref) []extract.Ref {
	seen := make(map[string]bool, len(a)+len(b))
	var out []extract.Ref
	for _, ref := range append(append([]extract.Ref(nil), a...), b...) {
		key := ref.Path + "|" + ref.Lines
		if !seen[key] {
			seen[key] = true
			out = append(out, ref)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Lines < out[j].Lines
	})
	return out
}

// validateReduceReply enforces the deterministic contract on a reduce reply:
// map-level checks plus slug uniqueness and verbatim citations. Slugs are
// repaired mechanically (slugify, truncate to 5 words, numeric suffix on
// duplicates) instead of burning LLM correction rounds on formatting.
func validateReduceReply(
	reply, lang string,
	lists *mapper.Allowed,
	allowedCitations map[string]bool,
) (reducePayload, error) {
	var payload reducePayload
	if err := json.Unmarshal([]byte(llm.StripFences(reply)), &payload); err != nil {
		return payload, fmt.Errorf("invalid JSON: %w", err)
	}
	slugs := make(map[string]bool)
	for i := range payload.Rules {
		rule := &payload.Rules[i]
		slug := normalizeSlug(rule.Slug)
		if slug == "" {
			slug = normalizeSlug(rule.Title)
		}
		if slug == "" {
			return payload, fmt.Errorf("rules[%d] has neither a usable slug nor a usable title", i)
		}
		slug = uniqueSlug(slug, slugs)
		slugs[slug] = true
		rule.Slug = slug
	}
	for i := range payload.Rules {
		rule := &payload.Rules[i]
		if err := checkCitations(i, rule.Citations, allowedCitations); err != nil {
			return payload, err
		}
		normalized := rule.EARS.Normalized()
		rule.EARS = lists.Actors.Named(&normalized)
		labels := mapper.Labels{
			EARS: &rule.EARS, Nature: rule.Nature, Origin: rule.Origin,
			Confidence: rule.Confidence, Entities: rule.Entities, Endpoints: rule.Endpoints,
		}
		if err := mapper.CheckLabels(&labels, lists); err != nil {
			return payload, fmt.Errorf("rules[%d].%w", i, err)
		}
	}
	payload.Rules = withText(payload.Rules, lang)
	return payload, nil
}

// keepAllowed returns rules with their labels as mapper.KeepAllowed keeps
// them, and the stale counts summed. The lists are outside the candidates
// hash: an LLM-merged rule may name an entity no candidate does.
func keepAllowed(rules []Rule, a *mapper.Allowed) ([]Rule, mapper.Stale) {
	out := slices.Clone(rules)
	var total mapper.Stale
	for i := range out {
		r := &out[i]
		kept, stale := mapper.KeepAllowed(&mapper.Labels{
			EARS: &r.EARS, Entities: r.Entities, Endpoints: r.Endpoints,
		}, a)
		r.EARS, r.Entities, r.Endpoints = *kept.EARS, kept.Entities, kept.Endpoints
		total.Actors += stale.Actors
		total.Labels += stale.Labels
	}
	return out, total
}

// withText returns rules with the kind and sentence their components make
// in lang.
//
// Requires: each rule's EARS passed ears.Validate.
func withText(rules []Rule, lang string) []Rule {
	out := slices.Clone(rules)
	for i := range out {
		out[i].EarsKind = ears.KindOf(&out[i].EARS)
		out[i].Requirement = ears.Render(&out[i].EARS, lang)
	}
	return out
}

// checkCitations requires rule i to cite at least one span, each copied
// verbatim from the candidates.
func checkCitations(i int, citations []extract.Ref, allowed map[string]bool) error {
	if len(citations) == 0 {
		return fmt.Errorf("rules[%d] has no citation", i)
	}
	for _, c := range citations {
		if _, _, err := extract.ParseLines(c.Lines); err != nil {
			return fmt.Errorf("rules[%d]: %w", i, err)
		}
		if !allowed[citationKey(c)] {
			return fmt.Errorf("rules[%d] cites %s:%s which is not among the candidate citations",
				i, c.Path, c.Lines)
		}
	}
	return nil
}

// slugWords is the most words a rule slug keeps.
const slugWords = 5

// normalizeSlug lowercases, slugifies and truncates a slug to slugWords
// words.
func normalizeSlug(s string) string {
	slug := extract.Slugify(s)
	words := strings.Split(slug, "-")
	if len(words) > slugWords {
		words = words[:slugWords]
	}
	return strings.Join(words, "-")
}

// uniqueSlug appends a numeric suffix until slug is unused within the domain.
func uniqueSlug(slug string, taken map[string]bool) string {
	if !taken[slug] {
		return slug
	}
	for n := 2; ; n++ {
		candidate := slug + "-" + strconv.Itoa(n)
		if !taken[candidate] {
			return candidate
		}
	}
}

// promptKey covers everything besides the candidates that shapes a reduce
// output: model, language, prompt templates and a non-default mode.
func (r *Reducer) promptKey() string {
	parts := []string{locale.For(r.Lang).Prompt(systemPrompt), userPromptFormat}
	if r.Mode == ModeMerge {
		// Only a non-default mode joins the key, so ModeFull caches written
		// before modes existed stay valid.
		parts = append(parts, r.Mode)
	}
	return llm.PromptKey(r.Model, parts...)
}

// candidatesHash is a stable content hash of a domain's candidate rules and
// the prompt key (model + prompt templates), so the reduce cache is
// invalidated when the candidates change (e.g. after the source was edited
// and re-mapped), the model changes or the prompt is edited.
func candidatesHash(promptKey string, rules []mapper.Rule) string {
	sorted := append([]mapper.Rule(nil), rules...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Requirement != sorted[j].Requirement {
			return sorted[i].Requirement < sorted[j].Requirement
		}
		return sorted[i].Title < sorted[j].Title
	})
	data, err := json.Marshal(sorted)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(append([]byte(promptKey+"\n"), data...))
	return hex.EncodeToString(sum[:])[:16]
}

func citationSet(rules []mapper.Rule) map[string]bool {
	set := make(map[string]bool)
	for _, rule := range rules {
		for _, c := range rule.Citations {
			set[citationKey(c)] = true
		}
	}
	return set
}

func citationKey(c extract.Ref) string {
	return c.Path + "|" + c.Lines
}

func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil || string(data) == "null" {
		return "[]"
	}
	return string(data)
}
