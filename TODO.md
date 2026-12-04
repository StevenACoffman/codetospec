# TODO

Outstanding work for codetospec found by comparing it with the
harness-engineering notes (`~/Documents/git/harness-engineering/docs`), with
anarch-lint (`~/Documents/git/anarch-lint`) and with the NLP4RE tools catalog
(`nlp4re-tools.md`), with Akka's report on porting 65 projects with a
spec-driven harness (`~/Documents/agent-orange/write/spec_driven_porting.md`),
plus what the policy work left open. `IMPROVEMENTS.md`
keeps the survey of neighbouring projects and its measurements; this file
holds the rest.

## Map Input

- [x] Exclude test files from the map by default for the languages whose
      extractor indexes them as evidence. `config.DefaultExclude`
      (`internal/config/config.go:113`) lists only directories, so every
      `_test.go` file is mapped by the LLM, although the Go extractor's
      `test` facts already link each test to the rules it reaches
      (`internal/testreach`). Only `scanwebapp.sh:122` passes `*_test.go`.
  - Exclusion already accepts globs, so the default can name `*_test.go`.
  - Keep test files of languages with no test indexing (PHP): excluding
    them loses their evidence.
  - Done: `config.DefaultExclude` names `*_test.go` (Go only); `source`
    test through the real walk.
- [x] Find which map-prompt change lost the technical rules after the
      remap (`docs/verification/remap-rule-drop-2026-11-04.md`: pkg's
      candidates 1,477 → 1,212, technical 786 → 550), and correct it.
  - Measured (2026-11-04): no single change; EARS components and the
    structured condition each cost a third of the technical rules, and
    together drop a quarter of all rules on big chunks. Not truncation.
    Naming observable technical behaviour as a rule restores the old
    count (`docs/verification/map-technical-rules-2026-11-04.md`).
  - Done: the map prompt says so. It changes the prompt key: the next
    run of every output re-maps.
- [x] Measure run-to-run variance after the next remap. Remap one output
      (pkg) twice with the same prompt and model into two `--out`
      directories, then compare candidates per chunk and by nature, and
      the rules `diff --old --new` reports removed or added. Folded into
      `scripts/remap.sh` (the second pkg run into
      `~/spec-graphs.variance/pkg`, `scripts/remapcheck.py` for the
      comparison): record its report as a `docs/verification` file. Decide from
      it how large a change in rule counts (the corpus baselines, a
      prompt change's A/B) is a real one. The 4-reply ablation on 60
      chunks gave a per-chunk sd of ~0.5 rules; a whole run's is unknown.
  - Also check the new prompt on the full run: technical candidates back
    near 786, small chunks not inflated (the ablation gave +29 % rules
    on chunks under 100 lines). Section 2 of the same report, against
    the snapshot and `~/spec-graphs.before-remap-2026-11-02`.
  - Measured (2026-11-05, `docs/verification/remap-2026-11-05.md`):
    whole-run totals move 0.4 % (about 2 % within a nature), so a count
    change beyond a few percent is real; but about half the rules have
    no match between the two runs, so compare counts, not rule lists.
    Technical candidates 907–926 against 786 before the loss; rules on
    chunks under 100 lines +24–31 %, as the ablation predicted.

## Requirement Classification

- [x] Ask the quality pass about authorization rules. The map prompt counts
      authorization as `business` (`internal/mapper/mapper.go:39`), the
      webapp extractor hard-codes its role rules as `natureBusiness`
      (`extractors/webapp/roles.go:103`), and `technicalRules` sends only
      `technical` rules to the quality pass
      (`internal/quality/quality.go:241-246`). No authorization rule can
      carry `security`, although it is functional behaviour and a security
      requirement at once.
  - Widen the pass to business rules, or only to rules an extractor role or
    the rule's entities mark as access control. Measure with a `--quality`
    run of `scanwebapp.sh` or `scandistricts.sh` before and after:
    `scanwebapp-authz.sh` runs no LLM and never reaches the quality pass.
  - Revisit the package comment's "functional by definition"
    (`quality.go:5-6`): a quality attribute can sit on a functional rule.
  - Done: every rule but presentation is asked; on districts 438/439
    extractor authorization rules and 351 LLM business rules get
    `security` (`docs/verification/quality-business-rules-2026-11-01.md`).

- [x] Derive a deterministic `nature` signal from where the cited code lives.
      A rule whose citations all fall in an adapter, middleware or
      infrastructure package is `technical` by position, whatever its text
      says.
  - Take the layers from the target's anarch-lint `anarch.json`
    (`subsystems`, `layers`, `roles`) when it has one, else from a
    `codetospec.yaml` mapping.
  - Report a disagreement between the LLM's `nature` and the positional one
    as a question; override neither. Measure how often they disagree before
    deciding which wins.
  - Done: `internal/position` (`nature_by_path`, or `nature_by_layer` over
    anarch.json): `nature_by_position` + `nature_mismatch` question,
    nature never overridden; 21.5 % disagreement on districts with a
    careful mapping, text usually right
    (`docs/verification/positional-nature-2026-11-01.md`).

- [x] After the remap, measure how many questions the narrowed
      `nature_mismatch` rules would raise, then decide. Today every
      disagreement is a question: one placed rule in five on districts
      with a careful mapping, mostly answered "the text is right".
  - Per rule: ask only when the positional nature would change an
    outcome, either the quality pass (presentation rules are not asked)
    or the export (only technical rules become NFRs). Keep
    `nature_by_position` in the frontmatter for the rest.
  - Per layer: one question for each layer whose disagreement rate is
    high, to fix the mapping or split a package that mixes concerns
    (a lead for the anarch-lint rule proposals). Choose the threshold
    from the measured rates.
  - Measured (2026-11-04): per rule, 226 questions → 81; per layer, `cmd`
    88 %, `handlers` 94 %, `models` 26 %, the rest ≤ 4 %. Against
    `DOMAIN_PLAN.md`'s evidence, text and evidence agree against the
    position in 128 of 226, almost all in `cmd/` (one-off backfills) and
    `handlers/`: mapping errors
    (`docs/verification/post-remap-measurements-2026-11-04.md`).
  - Decided (2026-11-04): build neither. Fold it into `DOMAIN_PLAN.md`
    recommendation 4 (below).

- [x] Fold `nature_mismatch` into the subject-matter / technical split of
      `DOMAIN_PLAN.md` (recommendation 4). Position becomes one evidence
      signal beside the plan's; a question only when the signals
      conflict, listing each with its evidence (recommendation 15), never
      a majority vote. Each layer's disagreement rate goes in the output
      README as a check on the mapping, not as a question.
  - Decided (2026-11-04): structural evidence only (touched entities,
    endpoints, conditions on an entity's columns or a domain model's
    attributes, a technical quality attribute), no word lists: they are
    English and hand-made. A disagreement is asked only when that
    evidence backs the position; evidence backing the text, or none,
    leaves it recorded (`nature_evidence`) and counted per layer.
  - Done: on districts with mapping A, 226 questions → 49
    (`docs/verification/nature-evidence-2026-11-04.md`).
## Business Concepts (`DOMAIN_PLAN.md`)

- [x] Keep rule ids across a domain move (recommendation 25):
      `graph.MatchRules` matches across domains when the cited code
      overlaps (`docs/verification/cross-domain-ids-2026-11-04.md`).
- [x] Split subject matter from technical by structural evidence
      (recommendations 4, 13, 19): `nature_by_evidence`, `facets: access`
      (`docs/verification/nature-by-evidence-2026-11-04.md`).
- [x] Concept seeds from code (recommendations 7, 10): `api_type` facts
      (webapp), foreign keys on `table` facts (Go extractor).
- [x] One proposed concepts model instead of one per domain
      (recommendations 1, 2, 10;
      `docs/verification/concept-proposal-2026-11-04.md`).
- [x] Concept assignment from a confirmed model, recorded and sized
      (recommendations 3, 12, 15;
      `docs/verification/concept-assignment-2026-11-04.md`).
- [x] Actors that own concepts are the EARS subject (recommendation 23).
- [x] Apply the concept regrouping: with `--domain-model`, each placed
      rule moves into its model's context domain, under its concept
      (`concept.Regroup`, `graph.Move`); the README's domain map became a
      package dependency map and a concept map (confirmed, else the
      proposal, marked)
      (`docs/verification/concept-regrouping-2026-11-10.md`: assignments,
      786 rules into one context on its proposal taken as confirmed).
- [x] Compare the confirmed models with the code (`beyond_static_analysis`
      ideas: reflexion models, recovery against ground truth, the smallest
      question): `alignment.Measure` (pairs converge / diverge / absent /
      unobservable from foreign keys and direct calls, `concept_divergence`
      questions; scattering and tangling; adjusted Rand index of the
      communities against the concepts) and `concept.ConflictSets`
      (`docs/verification/concept-alignment-2026-11-11.md`: assignments,
      16 divergent pairs, 11 conflicts settled by 4 questions, index 0.00).
- [x] A proposal from more of the code: schema migrations replayed
      (ALTER TABLE, rollbacks skipped), primary keys (`1:0..1`), drafts
      from SQL comments, field comments and GraphQL docstrings, GraphQL
      interfaces as `subtypeOf`, enums from `enum` facts, singular names,
      `column_link` questions, and unreviewed models flagged
      (`docs/verification/proposal-from-code-2026-11-11.md`: assignments,
      placeholders 28 → 14, 5 `1:0..1`, 12 `subtypeOf`, 3 enums, 3 links).
- [ ] Link a SQL column to the Go enum it holds (`assignments.assignment_type`
      ↔ `models.AssignmentType`): needs a struct ↔ table mapping no fact
      gives yet.
- [ ] Concepts from API types touch no rule (rules touch tables), so the
      alignment calls their relationships unobservable: place rules on
      them through the endpoint journeys of the types they resolve
      (recommendation 12 below).
- [ ] Must and may graphs across services (`beyond_static_analysis` idea
      5): reachability and propagation cost as an interval, direct imports
      and calls against those plus interface dispatch, `callee_var` and
      `dependency` facts, with the assumptions neither includes listed.
      Wait for a second repo with cross-service edges (only webapp emits
      `dependency` facts).
- [ ] Decision-point coverage: a Go extractor fact per branch on a
      business-relevant value, and the share some rule cites; plus the
      chunks that mapped without error and produced no rule.
- [ ] Variants (`DOMAIN_PLAN.md` recommendation 17): revisit when a
      confirmed model names the dimension; code enums find 8 of 67 pairs
      (`docs/verification/enum-variants-2026-11-04.md`).
- [ ] Pilot on assignments with an expert (recommendations 26, 27): have
      a person correct `generated/concepts.modelith.yaml` (definitions,
      taxonomy, the change-event kinds the 11 conflicts name, vestigial
      Datastore models), then re-measure assignment on it. Every
      placement number so far used the unreviewed proposal.
- [ ] Measure the EARS subject change (recommendation 23) on a real
      output with an `owns` glossary: rules rewritten, `ears_issue`
      count, MatchRules keeping their ids on the next run.
- [ ] Concept evidence from endpoints (recommendation 12): rules reached
      by the journeys of an endpoint whose type the model owns. Today
      only `touches` edges and condition variables place a rule.
  - Measured (2026-12-03, `docs/verification/concept-signals-2026-12-03.md`):
    entity resolvers' journeys reach 2–9 % of business rules, 85–100 % of
    them from one type; 3–37 per service would gain evidence they lack.
    Waits for a confirmed model matching the API types (none matches
    assignments' entities today).
- [ ] Declared vs computed (recommendation 16): let a person declare the
      concept of a file or a rule, and ask when the computed one
      disagrees. No place to declare it yet (modelith has none).
- [ ] Taxonomy (recommendation 8): GraphQL interfaces now give
      `subtypeOf` (the six platform assignment types under
      `BaseAssignment`); still unmarked: whether the SQL `Assignment`
      table is those types' storage, readable from its `assignment_type`
      values, as a QUESTION for a person.
- [ ] Terminology checks (recommendation 9): one concept under several
      domain names (`content-assignment` / `content-assignments`), one
      name for several concepts. The concept table shows the first;
      nothing reports it. Method: REVV's near-synonym detection over the
      rules' `touches` and condition variables (IMPROVEMENTS #17), as a
      question kind.
  - Measured (2026-12-03, `concept-signals-2026-12-03.md`): domain names
    equal without plurals and hyphens give 12 groups over 977 domains,
    each one concept under two names (`content-assignment(s)` and three
    more in assignments). Decide what a person does with one (rename a
    package, merge the output's domains) before a question kind.
- [x] Termhood for concept proposals (IMPROVEMENTS #17): score
      identifiers by how specific they are to this repository against
      every graph under `~/spec-graphs` (C-value, weirdness), so
      `domainmodel.ConceptsFile` proposes domain entities, not
      infrastructure. Measure on the assignments proposal the pilot
      reviews.
  - Decided (2026-12-03, `concept-signals-2026-12-03.md`): not built.
    Weirdness scores all 30 entities of the assignments proposal as
    specific to it, and the few low scorers elsewhere are domain types:
    proposals built from tables and owned API types hold no
    infrastructure to filter.
- [ ] Audit facet (recommendation 5): change events and audit trails
      have no structural signal yet; only `access` is a facet.
  - Measured (2026-12-03, `concept-signals-2026-12-03.md`): rules touching
    an audit-like entity (`…ChangeEvent`, `…AuditLog`): 95 in districts
    (61 already security), 61 in assignments, 43 in users. The entity is
    told by its name; the facet needs a person's list of audit entities
    (a model attribute) instead.
- [ ] Boundary error handling as platform (recommendation 6): the 70
      subject → technical disagreements of
      `nature-by-evidence-2026-11-04.md` are mostly "IF retrieving X
      fails" inside business flows; find a structural signal (EARS
      `if` trigger + responses that only propagate or log) before
      deciding.
  - Measured (2026-12-03, `concept-signals-2026-12-03.md`): that shape
    also catches domain preconditions (about 4 of 12 sampled are
    boundary handling). Narrowed to an `if` naming a failing call, 30
    rules in assignments and 44 in districts, 20 of 20 sampled right; but
    it reads the clause's words, which nature evidence excludes. Next:
    the Go extractor marks the cited code's error-return branches.
- [x] Cruft (recommendation 21): deprecated API types are only named in
      the proposal's description; make them, and conditions on
      hard-coded ids or flags, "still needed?" questions. One-off `cmd/`
      commands: next item.
  - Done (2026-12-03, `concept-signals-2026-12-03.md`): a `still_needed`
    question per deprecated API type (coaches' two). Conditions on
    hard-coded ids or flags: none found; the names match access checks
    and age gates instead, so not built.
- [ ] Ask "still needed?" about one-off `cmd/` commands (`DOMAIN_PLAN.md`
      recommendation 21): backfills, purges, seeds (`CLASS-15005-purge`,
      `dist-4399-backfill`). Telling a one-off command from a lasting one
      (`validate`, `rosterutil`) needs a convention the code does not
      state; decide one first.
- [ ] Ownership from code paths (recommendation 10): delete and archive
      paths. (`ALTER TABLE … REFERENCES` is read by the Go extractor's
      `sql.go`, foreign keys added by constraint or by column; tested
      2026-12-03.)
  - Measured (2026-12-03, `concept-signals-2026-12-03.md`): assignments'
    `broker/delete.go` deletes an assignment's children then it in one
    transaction, which repeats its `NOT NULL` foreign keys. Next: measure
    Datastore kinds' delete paths, where keys are links, not ownership.
- [ ] Lifecycle as a concept or facet (recommendation 11): 232
      assignments rules in 30 domains mention due, archived, scheduled,
      draft.
  - Measured (2026-12-03, `concept-signals-2026-12-03.md`): a structural
    signal, a condition on a lifecycle field (`IsArchived`, `DueDate`…;
    `StatusCode` left out): 122 rules in 26 domains in assignments, 95 in
    districts. Waits for a person to choose concept or facet.
- [ ] Layers by spread across concepts (recommendation 14), split/merge
      by measured distribution (18), per-service bounds (20), thin
      services (22), roles in modelith `actor` from guards (24): need a
      confirmed model and the pilot first.

## Nonfunctional Requirements

- [x] Export NFRs as incomplete proof obligations instead of as FRs. The
      Quire export writes every rule the crosscheck did not refute as an FR
      (`internal/quire/quire.go:76-88`), technical ones included with their
      `quality_attribute` as an extension key (`quire.go:54`); no NFR
      artifact is ever written, because the code states no target or
      threshold (`README.md:267-268`).
  - Export each with its `quality_attribute`, its requirement and its
    threshold marked unknown, and add a `questions.json` entry asking for the
    target. Planguage's Scale, Meter, Must and Plan fields are one
    machine-readable form for the answer.
  - Check whether quoin's spec-artifacts-iso schema accepts an NFR without a
    threshold before choosing the shape.
  - Qualitative attributes such as usability may never get a number: let the
    answer be a reviewer policy or an example.
  - Done: technical rules serving a quality export as
    `non-functional/NFR-*.md`, unknown threshold naming its `nfr_target`
    question; shape checked against the schema
    (`docs/verification/quire-nfr-export-2026-11-01.md`). Planguage
    answers not read back yet.

- [x] Look for stated thresholds in config and code. Timeouts, rate limits,
      retry counts and size limits are often literal values. When an NFR's
      cited lines carry one, grounding already checks that it occurs there
      (`internal/grounding`), so that NFR can export with its threshold.
  - Done: `quality.AnnotateThresholds` (frontmatter `threshold`, from
    `grounding.StatedNumbers` of a grounded NFR); such an NFR exports
    `codetospec_threshold: stated`. Config files are not read.

- [x] Measure whether config files hold the missing NFR thresholds, then
      decide whether to read them. Today a threshold comes only from the
      numbers in an NFR's cited code (`quality.AnnotateThresholds`); values
      set in YAML, environment variables or flags are never read.
  - After the remap, count the NFRs still raising `nfr_target`, and sample
    them by hand: how many have their value in config, and in which form
    (viper, environment variables, struct tags, gqlgen config).
  - If that share is large, have the Go extractor emit `config` facts (key,
    value, `file:line`) and let a threshold come from a config value the
    cited code reads. First decide which value counts when environments
    differ: production, development, or the default in code.
  - Otherwise leave config unread: a person's target answer covers the gap.
  - Measured (2026-11-04): 2,280 `nfr_target` questions, 1,229 distinct
    rules. None of 23 sampled states a quantity, so none has one in
    config: most are technical behaviour classified as a quality. 175
    carry a measurable word; where a quantity exists it lives in code (a
    package constant or variable, a field the caller sets)
    (`docs/verification/post-remap-measurements-2026-11-04.md`).
  - Decided (2026-11-04): config stays unread.

- [x] Ask `nfr_target` only for an NFR that states or names a quantity
      (a number, or a timeout, limit, TTL… the cited code names), not for
      every technical rule with a quality attribute. Let a threshold come
      from a named constant the cited code reads (the `constant` facts,
      as grounding maps `400` ↔ `http.StatusBadRequest`), beside the
      numbers stated in the requirement.
  - Done (2026-11-06): 3,732 → 20 questions on the corpus; a constant
    threshold excludes enum values
    (`docs/verification/checker-definitions-2026-11-06.md`).

- [x] Read a person's NFR target answer back into the export. Today an NFR
      without a stated threshold exports `codetospec_threshold: unknown` and
      raises an `nfr_target` question, and nothing reads the answer.
  - Decided (2026-11-02): a separate `targets.yaml` keyed by rule id, not a
    `resolutions.yaml` entry. A resolution is keyed by question id, which
    hashes the cited code, so any edit to those lines would discard a
    target that still holds; rule ids are stable across runs and renames
    (`graph.MatchRules`).
  - Each answer is a typed choice: `measure` (Planguage subset: Scale,
    Meter, Must, Plan), `policy` (a reviewer policy) or `example` (a
    reference case), so qualitative attributes such as usability get an
    answer too. Each type maps to its own Quire field.
  - A stored target fills the `threshold` frontmatter, which closes the
    `nfr_target` question by itself; the export marks it
    `codetospec_threshold: set`, apart from `stated` and `unknown`.
  - Store the cited code's digest with each answer. When the code changes,
    keep the target and raise a `stale_target` question, as inherited rules
    raise `stale_verdict`. Report an answer whose rule no longer exists,
    like a resolution without a question.
  - Done: `internal/nfrtarget` as decided; the Quire export maps a measure
    to the Measurement row, a policy to an Acceptance Criteria row, an
    example to the reference case (validated against the schemas). A
    person's target also wins over a stated threshold.

- [ ] Stop the export turning an aim into a ship-blocker, and take up
      Planguage's full set of levels. `setMeasurement` fills the Threshold
      cell with `cmp.Or(measure.Must, measure.Plan)` (`quire.go:306`), so
      a Plan-only measure ("aim for this, not a ship-blocker") exports as
      a pass/fail threshold. A Must-only measure has the same confusion in
      reverse: its Target cell shows the floor as the aim (`quire.go:305`).
      No test covers either case: every fixture sets both levels.
  - Decided (2026-11-20): render an explicit none and adopt the levels
    of Gilb's *Competitive Engineering* (2005); background in
    `formal_prioritization.md`. Rejected: requiring
    `must` (forces people to invent a ship-blocker for an aim, breaks the
    README's "must and/or plan" and stops runs on Plan-only entries
    already written); a `blocking:` flag (repeats what the presence of a
    constraint level already says, can contradict it, and overlaps the
    MoSCoW tier of `priorities.yaml` below); leaving the cell `unknown`
    (reads as an open question beside `codetospec_threshold: set`).
  - Levels: constraints `survival` (beyond it the system is useless) and
    `fail` (beyond it the system fails); targets `goal` (committed),
    `stretch` and `wish` (not committed). `must` and `plan`, the earlier
    Planguage names, stay accepted as aliases of `fail` and `goal`;
    giving both a name and its alias is an error. A measure needs a scale,
    a meter and at least one level.
  - Export: the Threshold cell is `fail`, with `survival` beside it, or
    "None: a target only, not a ship-blocker" when neither is set; the
    Target cell is `goal`, with `stretch` and `wish` beside it, or "None:
    a constraint only" when none is set. `Target.Summary()` (the rule's
    threshold frontmatter) lists the levels set in the order survival,
    fail, goal, stretch, wish, so a re-run changes `must …; plan …` to
    `fail …; goal …` once.
  - Fix the `nfrtarget.go:46` comment: Fail is the level the system must
    not fall below, not one it must reach. Update README.md:430,
    AGENTS.md:429 and quire.go's package comment for the new levels.
  - Say in the README and in `priorities.yaml`'s docs that the MoSCoW
    `must` tier, a Planguage constraint level and the exports' "shall"
    are independent: a Could-have rule can still have a Fail level.
  - Not adopted yet: Planguage's `[qualifier]` levels (`goal [release
    1]: 300 ms`), which tie a level to a release. Add them when someone
    asks for per-release or MVP-only targets; `priorities.yaml` covers
    the common case.
  - Check the Must ≈ Fail, Plan ≈ Goal mapping against *Competitive
    Engineering*'s glossary before writing the docs.

## Acceptance

- [x] Add a journey node that orders endpoints and rules into a path someone
      can run end to end, as the starting point of an acceptance test or a QA
      agent. Rules, entities and endpoints exist; nothing groups them into a
      user journey. Candidate sources: call facts from a handler through its
      callees, and endpoint sequences an extractor can see.
  - Done: as an endpoint field, not a node type (one entry point; the code
    shows no sequence of endpoints): `journey` frontmatter and body list,
    from handler spans and direct call facts (`graph/journeys.go`).

- [x] Record the two acceptance facts EARS does not carry: how an observer
      tells success from a plausible imitation, and what the rule does not
      claim. The EARS components already give the starting state (`while`),
      the trigger (`when`, `if`) and the behaviour (`shall`). The Kiro and
      Quire exports would carry the new facts as criteria.
  - Decided (2026-11-02), source: a separate opt-in pass after the build,
    shaped like `--quality` and outside the map and reduce caches, so it
    needs no remap. It reads each rule's cited code and its nearest tests
    (`testreach.NearestTests`), has its own cache by hash, and skips
    extractor and inherited rules. Where tests exist, facts derived from
    their assertions seed it; each fact records its source.
  - Shape: structured, `observable: {channel: response | state | event |
    log, check: ...}` and `non_claims: [...]`, written as a locale-labelled
    body section read back like `graph.RuleCriteria`, so a reviewed rule
    keeps them. Grounding checks the values of `check` against the cited
    code or tests; the crosscheck may try to refute the observable.
  - Exports: the observable becomes an acceptance criterion (Quire
    criteria, Kiro N.2 and up). The non-claims become
    `codetospec_non_claims` in Quire (or the schema's own field, if
    spec-artifacts-iso 0.3.0 has one) and go in Kiro's trace comment:
    as criteria they would read as requirements to test an absence.
  - The same pass writes the executable examples of IMPROVEMENTS #5 (see
    Conditions).
  - Done: `internal/acceptance` (`--acceptance`); exports as decided, except
    that Kiro's observable joins the `design.md` property (its
    `requirements.md` takes EARS sentences only). Facts derived from test
    assertions come from the model reading the tests (`source: test`),
    not from a mechanical parser. With `--crosscheck`, a blind review
    tries to refute each observable (`observable_crosscheck`); a refuted
    one gets a question and leaves the exports. On three districts-jobs
    modules, 66 observables, 27
    grounded (`docs/verification/conditions-acceptance-2026-11-02.md`).

## Domain Models

- [x] Match each EARS `shall` action to the actions the modelith model gives
      the rule's entities. The action is already recorded (`shall[].action`,
      `internal/graph/rulefacts.go`); `--domain-model` matches entities and
      invariants but not actions (`internal/domainmodel`).
  - Normalize verbs as entity names are normalized. Report model actions no
    rule performs, and actions on modeled entities that no model action
    names, as leads in the form of the invariant pairings.
  - This files functional rules under the domain model's actions without an
    LLM.
  - Check whether the `indomain` fork reads actions; it may need adding.
  - Done: `domainmodel/actions.go`: model actions ↔ the rules' recorded
    actions by first verb; unperformed actions and unmodeled verbs in the
    README. `indomain` already reads actions.

- [x] Share one modelith reader with anarch-lint. codetospec reads models
      through `indomain`; anarch-lint has its own `internal/modelith` adapter,
      so every model feature, actions included, is built twice. Decide whether
      anarch-lint can depend on `indomain`, or both on a shared package.
  - Found done (2026-11-02): anarch-lint already requires `indomain`
    v0.3.0, and its `internal/modelith` parses through `indomain/pkg/model`,
    translating into its own `arch` types. Decided: anarch-lint depends on
    `indomain`; changes either tool needs go into `indomain`.

- [x] Have anarch-lint recommend `modelith lint` for an invalid model.
      Decided (2026-11-02): anarch-lint does not run `indomain`'s lint (it
      decodes strictly; checking the rest of the format is modelith's job).
      Today only the package comment of `internal/modelith` says so: say it
      in anarch-lint's README and in its error for an invalid model.
  - Done in anarch-lint (`0c3fc95`): `modelith.Parse`'s EINVALID message
    ends with "(check the file with `modelith lint`)", and the README's
    Domain Models section says so.

## Repository Checks

- [x] Re-record the corpus baselines: `make corpus` skips every entry
      since webapp moved past the baselines' commit (`88b55ce5c33` →
      `bfad3957bf1`), so it has compared nothing since. Folded into
      `scripts/remap.sh`: it re-records them after the remap and shows the
      manifest's diff (old counts against new) for review before commit.
  - Done (2026-11-05): webapp `c55b04b0090`; rules +26–44 % per output,
    share proven unchanged, no violations, drift or `ears_issue`
    (`docs/verification/remap-2026-11-05.md`).
- [x] Regenerate `~/spec-graphs` and re-record the corpus
      (`scripts/remap.sh`). The outputs predate FIX R1-R3 (admin still
      carries the leaked `testutil` role rule, and the corpus baseline
      counts it) and the checker recognition (new `check_args`,
      `access_check` and route facts, and changed extractor conditions,
      which re-map the chunks they feed). Until then, `make corpus`
      measures stale outputs. Review the baseline diff before committing.
  - Done (2026-11-07, `docs/verification/remap-2026-11-07.md`): 0 map or
    reduce failures but ai-guide's known chunk; rules +0.4–2.1 %,
    `condition_mismatches` down on users (−78), assignments and coaches;
    admin's `testutil` rule gone.
- [x] Fix what checking admin's role rules against their code found
      (2026-11-05): findings, recommendations and the step-by-step plan
      are in `FIX.md`. The 46 role rules are exact, but `--exclude` doesn't
      reach extractor rule facts (a `testutil` role and domain leaked in),
      and tests that name a package-level `var` reach nothing, so every
      role rule says `tests: 0`. The remap has finished, so it can start.
      Only the exclusion fix moves the corpus (admin loses its leaked
      `testutil` rule): one reviewed re-record after it. The corpus
      doesn't count `tests`. `policy_inventory_plan.md` builds on the same
      package-level `var` index (its Part 2 design 8, after FIX R3).
  - Done in the working tree (2026-11-06): R1 (`source.Excluded`,
    `extract.WithoutExcluded`), R2 (webapp `-exclude-dirs`), R3
    (`extractors/go/vars.go`; 50 admin rules gain tests,
    `docs/verification/testreach-package-vars-2026-11-06.md`). R4 done
    (2026-11-06: the role sentence names the grant's scope; re-run on a
    scratch copy: 46 role rules reworded, ids kept,
    `docs/verification/quality-promise-and-admin-rerun-2026-11-06.md`;
    `~/spec-graphs/admin` itself waits for the remap). R5 done
    (2026-11-08: admin's `adopted.facts.json`, FIX.md step 6). Open: R6,
    deferred until the concept regrouping is measured.
  - R6 done (2026-12-03): a rule fact's `entities` (`extract.AttrEntities`)
    become `touches` edges; the role rules name `UserPermissions`. On a
    rerun of admin (no LLM call), all 46 role rules touch it and get
    `nature_by_evidence: business` (none had evidence). Placing them
    waits for a confirmed model with that entity.
- [x] Enforce the `AGENTS.md` architecture rules that exist only as prose.
      Each failure should name the rule and the repair.
  - "`internal/atomicfs` is the only writer of output" (`AGENTS.md:239-241`):
    an anarch-lint `calls` rule forbidding `os.WriteFile`, `os.Create`,
    `os.Rename` and the like outside `internal/atomicfs`, with one model per
    module because the extractors are separate modules. A forbidigo pattern
    would also work; `.golangci.yaml` is a shared copy that is never relaxed,
    so check whether a local tightening is allowed.
  - "All fixed output strings live in `internal/locale`"
    (`AGENTS.md:242-245`): neither anarch-lint nor golangci-lint sees string
    literals, so this needs a small analyzer or a test over the writers.
  - Done: `internal/atomicfs/onlywriter_test.go` (all modules; atomicfs on
    renameio/v2, `ReplaceDir(dir, files)`) and
    `internal/locale/onlylocale_test.go` (spec writers; llms.txt and the
    pinned export formats exempt). The shared `.golangci.yaml` is
    untouched.

- [x] Propose structural rules to anarch-lint. When a technical rule states a
      dependency constraint, such as "package X never calls Y", emit it as a
      candidate `fitness` rule for a person to accept into the target's
      `anarch.json`. No format is fixed yet.
  - Decided (2026-11-02): a proposals file that anarch-lint can read; a
    person accepts each proposed rule into `anarch.json` explicitly.
    Nothing is written into `anarch.json` itself. The per-layer
    `nature_mismatch` questions are a lead for it.
  - Measured (2026-11-02): none of the ~19,000 rules of `~/spec-graphs`
    states a dependency constraint ("only through X", "never calls Y");
    the keyword matches all describe behaviour (a read-only client). A
    mapped rule describes what code does, not how packages depend on
    each other, so rule text is not the source. Deferred until after the
    remap: decide from the per-layer `nature_mismatch` counts (above)
    whether they, or the enum transitions (a `fields` write rule per
    state field), give proposals worth a file.
  - Measured (2026-11-04): neither. The high per-layer rates are mapping
    errors, not dependencies to forbid; 10 enum transitions over every
    output (`docs/verification/post-remap-measurements-2026-11-04.md`).
  - Decided (2026-11-04): re-scope to state-field writers. Have the Go
    extractor report which packages write each enum-typed struct field
    (guarded or not, not only transitions), then measure whether that
    gives `fitness.fields` proposals worth a file, with the rules citing
    the writes as each proposal's reason. A proposal records today's
    writers, not intent: a person judges each.
  - Measured (2026-11-11, `docs/verification/anarch-proposals-2026-11-11.md`),
    on six webapp services, each candidate checked by anarch-lint on
    webapp. The enum-typed fields of stored Datastore kinds: 64, of which
    46 are written outside tests, 34 by a single package, about 8 `fields`
    rules per service. Codetospec knows which structs are stored (`table`
    facts, `stored_by`); without that filter the scan finds 284 written
    fields, mostly request and parameter structs. Cross-service calls
    gave 57 `calls` rules, all holding, but they name operation
    functions: 76 commits touched those services' operation files in
    three months, and each one adding a cross-service operation needs a
    new proposal and acceptance; calls deferred
    through `tasks.GraphQLTask` escape them. That convention belongs in
    anarch-lint as one rule per service over the supergraph's ownership
    (anarch-lint's TODO).
  - Done (2026-11-11): the Go extractor's `writes` facts;
    `export --format anarch [--anarch model]` (`internal/anarch`): one
    `fields` rule per written enumerated field of a stored struct, its
    evidence the writes and the rules citing the writing code, id the
    rule's hash, a rule the model declares never proposed again (a
    rejection is a rule kept with its gate off); anarch-lint's
    proposals format, `schema --proposals`, `proposals report` and
    `proposals accept`. On six webapp services: 55 proposals, all passing
    on today's code. Left: SQL tables name no Go type, so Postgres
    state is not covered; a pilot with a service's owners, to learn how
    many proposals a person accepts.
- [x] Keep a domain's unclustered candidates when a merge-mode reduce
      fails. `reduceDomain` adds the candidates no cluster holds only
      when the model's part succeeded (`if !out.Failed`,
      `internal/reducer/reducer.go:234`), so one rejected cluster drops
      the whole domain: ai-guide's `trace` lost all 78 rules from 114
      candidates on the 2026-12-01 remap
      (`docs/verification/remap-2026-12-01.md`).
  - Keep the as-is rules, record the failure, and leave the domain
    `partial` with its `reduce-failed` gap, so the domain keeps a node.
  - Decide whether the failed clusters' candidates stay out (today's
    gap) or go in unmerged (near-duplicates a person sees).
  - A cached failed reduce is reused until its file is removed. Decide
    whether a failure should be retried on the next run instead: both
    failures of 2026-12-01 succeeded on a plain retry (2026-12-03).
  - Done (2026-12-03): the unclustered candidates are kept, the domain is
    `partial`; the failed clusters stay out (merged as is, they would be
    the near-duplicates the reduce removes); a cached failure is retried
    on the next run.
- [x] Make the corpus see a failed map chunk or reduce domain. Its
      `partial_domains` counts domain nodes marked `coverage: partial`,
      and a domain whose only reduce failed has no node: `trace`'s loss
      left the baseline at 2 while ai-guide's rule total rose. The
      output's `questions.json` holds a `coverage_gap` question for it
      (`reduce-failed`), but the corpus builds its questions from the
      nodes alone (`internal/corpus/corpus.go:109`). Count the coverage
      gaps by reason instead, as a baseline that must not grow.
      ai-guide's `partial_domains` was 2 with `trace` failed and 2
      after its retry.
  - Done (2026-12-03): `map_failed` and `reduce_failed`, counted from
    `questions.json` (`render.LoadQuestions`); ai-guide's baseline holds
    its one failed chunk.
- [x] Explain the grounded and proven drops of the 2026-12-01 remap:
      grounded 4,431 → 4,347 and proven 4,312 → 4,202 while rules rose
      2.0 %, mostly assignments (434 → 401) and districts (714 → 682).
      Split them into rules kept by `MatchRules` whose grounding
      changed, and removed or added rules; then check whether the
      nature shift below accounts for them.
  - Measured (2026-12-03, `docs/verification/grounding-drop-2026-12-03.md`):
    kept rules lost almost no grounding; the drop is turnover, new rules
    stating fewer values, plus extractor rules lost. webapp's secret
    rotation (`GetCandidates`, two calls down) hid every authenticator
    from the webapp extractor: fixed, 35 guard rules back on the next
    run. The nature shift would raise grounding, not lower it; why new
    rules state fewer values is left open.
- [x] Detect a shift behind the model id at every remap. On 2026-12-01,
      replies a month apart, with the same `gemini-3.8-flash` and the same
      prompt key, called 20 % fewer pkg rules business; replies mapped
      the same day moved 0.6 % (`docs/verification/remap-2026-12-01.md`).
      Each output now mixes the two labelings, so nature-based counts
      move with how much of its code changed.
  - Have `scripts/remapcheck.py` compare the fresh variance run with the
    previous remap's fresh run, and report the reply dates in each
    output's map cache, so the mix is visible.
  - Check whether the provider offers a dated version of the model to
    pin; otherwise decide whether a remap re-maps cached replies older
    than a date (the cost of a full map per output).
  - Done (2026-12-03): remapcheck.py's section 3 compares B with the
    previous fresh run (`--previous`, which remap.sh keeps), section 4
    splits A's replies by date (it reproduces the remap's +0.6 % and
    −20.3 %). No dated `gemini-3.8-flash` exists to pin (the provider's
    model list, 2026-12-03). Left: whether to re-map old replies.
- [x] Make `scripts/remap.sh` safe to resume on a later day. The default
      snapshot name takes the day the script starts, so a resume the
      next day snapshots the half-remapped outputs as the "before" (the
      2026-12-01 remap was resumed with `SNAPSHOT=` set by hand). Reuse
      an existing snapshot of this remap, for instance one recorded by
      the first run, and say so.
  - Done (2026-12-03): `<GRAPHS>.remap` keeps the start date and snapshot
    until the remap is done; a resume reuses them, another `SNAPSHOT` is
    an error. Found too: nothing made the variance run fresh; a new
    remap now moves the last one to `<VARIANCE_DIR>.previous`.
- [x] Keep `scripts/remap.sh`'s log in a file. Throttle pauses, retries
      and failures log at WARN to the terminal only, so the 2026-12-01
      remap recorded none of them. Also print a summary of failed map
      chunks and reduce domains at the end, before the corpus diff.
  - Done (2026-12-03): `LOG`, `<VARIANCE_DIR>/../remap-<start>.log`, and
    `scripts/remapfailures.py` after the corpus diff, with the cache file
    to remove for a failed chunk.
- [x] Add districts-jobs to the corpus. It has no entry, so its 22
      modules are compared with the snapshot only by hand; on the
      2026-12-01 remap, `drift` was run on each module separately.
  - Done (2026-12-03): one entry per module (22), 5,174 rules, no
    violation or drift; the corpus runs in about 25 s.
- [x] Fix ai-guide's map chunk that has failed at three remaps
      (`teacher_tools/eval/smart_goal_writer_eval.go:23-88`): after two
      corrections, an EARS action still isn't the opening words of its
      text. Read the rejected reply before deciding between the prompt
      and the check.
  - Done (2026-12-03): the check was wrong. The action "map the overall
    goal to title" opens its text but is followed by a comma, and
    `opensWith` took only a space as a word's end; now `,;:` end it too.
    The chunk stays failed in ai-guide's cache until its file is removed
    (`scripts/remapfailures.py` names it).

## Measurement Against Outside Data (`nlp4re-tools.md`)

- [ ] Measure `--quality` on labeled requirement sets (IMPROVEMENTS #14).
      Attribute half done (2026-11-06): 83.4 % accuracy, detection
      precision 92.0 % and recall 96.3 % on the relabeled PROMISE set
      (`docs/verification/quality-promise-and-admin-rerun-2026-11-06.md`);
      left: confusions per class (the record keeps counts only), repeats
      for flips, and the nature check. The original item:
      Dalpiaz's RE-2019 sets and NoRBERT's PROMISE splits, downloaded at
      evaluation time (GPL-3.0), through an eval harness modeled on
      `CODETOSPEC_EVAL`. Decide the PROMISE `O` (operational) mapping
      first. Also check nature on the sets labeled both functional and
      quality: `technical`, `business` or `open`? Add the ZSL4REQ
      baseline only if the result is ambiguous.
- [ ] Check condition logic against the EARS text with CiRA
      (IMPROVEMENTS #15): an offline script over one `~/spec-graphs`
      output, counting rules whose AND/OR/NOT structure disagrees with
      their condition while the values agree. If the count is
      meaningful, decide whether it becomes a question kind beside
      `condition_mismatch`.
- [ ] Add NL2RT's EARS specifications and MAANA's coordination cases as
      `ears` test inputs (IMPROVEMENTS #18); use MAANA's method on the
      lowercase-"and" trigger case. Measure a vagueness check's precision
      before adding one.
- [ ] Measure citations against TAROT's gold links (IMPROVEMENTS #16).
      Blocked on a Java grammar in `internal/sitter`; start with iTrust,
      at file level.
- [ ] Read the Ross-taxonomy business-rule papers (Anish et al. 2019,
      2022) before the next change to rule nature or concepts, and the
      system-states paper (Pudlitz et al. 2019) before the next change
      to `enum` nodes.

## Policy Inventory and Exports

Left open by `policy_inventory_plan.md` and the checker work
(`docs/verification/checker-recognition-2026-11-06.md`). Never
over-permit stays the rule: an operation the export can't decide whole is
left out.

- [ ] Cross-service join of inventories: built (`--join`, `policy.Join`)
      for a target check about no user. Left: a target check about a user
      needs to know which of the call's arguments is that user.
  - Decided (2026-11-06): run the join across the reviewed graphs first
    and count the checkers whose target check is about a user. A handful:
    a person pins the mapping (`join_subject_arg`). Most, with static
    queries: the extractor maps the GraphQL variables at the call site.
    Never match parameters by name (a wrong match can over-permit).
  - Measured (2026-11-07): across six re-run graphs the join reaches 2
    checks, both "the operation answers no check". It is blocked
    upstream, not by the user mapping: `dependency` facts name the root
    field a query starts from (`users:Query.user`, 36 of ai-guide's 119),
    not the federated field that decides, and several cross-service
    checkers aren't recorded as checks. Next: dependency facts that name
    the answering field; the mapping decision waits for that.
  - Not built (2026-11-08): naming the answering field needs the target
    service's types (`docs/verification/policy-work-2026-11-08.md`).
- [x] Two-subject operations: two bound users built (`subject2`, self,
      coach and subject relations about the caller). The reviewed
      two-subject checkers check a relation held by a named user who is
      not the caller.
  - Decided (2026-11-06): first check whether those `User.can*` field
    resolvers return the check's result as their value with nothing else
    gating them. If so they are answers (`answers`), not guards. A leaf
    for another user's relation only if a real guard of that shape turns
    up.
  - Done (2026-11-07): the five districts `User.can*` resolvers are
    answers (their callees fail only on a failed load, their rules gate
    nothing). Their guard call sites pass the caller's own kaid, so the
    webapp extractor binds `<local>.Kaid` of a top-level `RequestUser()`
    local to `from: caller`, and a pin case keys on it with `when_arg:
    {"N": "@caller"}`. No guard about a second user turned up.
- [x] A call-level reading for item filters. Three districts guards use a
      visibility filter's failure as a call-level check, which an item
      pin with `self`/`coach` can't state.
  - Decided (2026-11-06): an item entry may carry an explicit call-level
    checker (`call: {…}`), pinned by a person beside the item meaning and
    verified the same way; without one, the operation stays out.
  - Done (2026-11-07): two of the three guards were extractor misreads
    (a branch returning `true` from a bool resolver allows; it is no
    longer a guard). The third is a real call-level use, so `call` is
    built (`Checker.Call`, `atCall`), worded and compared; the visibility
    filter is `self`/`coach` with a call-level meaning, and the three
    operations are kept.
- [ ] Path coverage: read more of the code before flagging a pin. A
      review of the 13 flagged definitions (users, coaches, ai-guide,
      districts) found 10 pins correct and the flags due to these limits,
      in order of how many they explain:
  - [x] reuse the pins of the checkers a path calls, and inline a package's
    private helpers (`_checkActorCapabilityScopes`,
    `_actorCanViewAllAssignmentDistrictInfos`, an unpinned wrapper of the
    coach lookup). Done (2026-11-07): a call of a check with no meaning
    and no pin inlines that check's own paths (`pathReader`, depth
    `MaxDepth`, cycles cut);
  - [x] make checks under `any` and `not(any(…))` readable: split `a || b`
    into paths and push negations to the leaves before matching;
  - [x] read the decision from the function's error when it denies with an
    authorization error, and don't take a bool that isn't the decision
    (`AuthorizeCSVExportRequest`'s means "is the current user");
  - [x] treat a nil result from a function returning a pointer as a deny
    (the extractor read `return nil, nil` from a `*bool` as an allow);
  - [x] don't count a `cache.Cache` wrapper as a call level when grounding
    leaves (two capability leaves read 4 calls down looked ungrounded);
  - [x] compare an item filter's pin with its per-item decision, never with
    the function's own bool (`AdministeredSchoolsInDistrict`'s second
    result is a stricter, separate decision callers gate on);
  - Done (2026-11-08, `docs/verification/policy-work-2026-11-08.md`):
    the five above (`condition.Disjuncts`; `errorDecides`; `nilDenies`;
    `callee_var`; a collection first result is a filter, and an item
    pin never states the call's own bool), plus an unqualified call
    within the package now finds its check's pin and paths. Flags 16 →
    9 on six graphs, none new; exports unchanged. Left: the three items
    still open here, and pins for the helpers deciding in loops
    (districts' `_checkActorCapabilityScopes`, `_actorHasNWEAScopedGrant`,
    admin's `actorHasGlobalPermission`).
  - [x] follow a check one level into a cross-service helper. Done
    (2026-11-07) for capability helpers: the webapp extractor reads a
    helper whose decision is admin's `hasPermission` from its genqlient
    operation (`means: capability`, scope from the enum, capability a
    literal, a constant or the call's argument). Helpers on
    `hasContentPermission` (locale and kind from the call) done
    2026-11-08: scope `content_args`, which no pin states, so their
    operations stay out;
  - recognize `actor.Kaid == kaid` and the coach-coachee lookup as
    `self` and `coach` (6 guards; the extractor reads guards as calls,
    and a comparison has none to carry the meaning);
  - don't count a call that only builds the result (`moaPayload`) as a
    check (its flag cleared by the `any` reading; the call is still
    named).
- [x] `checksBelow` can't tell a check returned as data from a deeper
      guard. Done (2026-11-06): the webapp extractor's `answers` (a check
      returned as the resolver's value, its error unable to reach the
      caller); coaches regains one operation.
- [ ] The 34 reviewed checkers still unrecorded, by why:
  - **16 have a pin but no guard of their own.** Most are helpers called
    only from inside checkers the extractor does record (a capability
    helper inside `isActorCoachOrAdmin`, a content-kind helper inside
    `checkEditContentKindPermission`). The rest are results passed into a
    write or a transaction (`canEditDevProps` into `ReviseProgram`).
  - **3 decide in another service** (the cross-service join, above).
  - **About 6 are per-item or per-field filters and data predicates**
    (feedback visibility, assessment access status).
  - **8 are helpers whose results steer a mutation** rather than guard
    it (users' settings ACLs).

  Recording a helper or a steering result as a guard would claim
  decisions the resolver doesn't make. Data-access authorization needs
  the inventory to read it first.
- [x] Pins keyed on argument values: `cases` with `when_arg`. Three of the
      five districts checkers take the value as a literal and were
      re-pinned by two blind readers; the other two take a variable.
  - [x] A visibility filter pinned with `self`/`coach` doesn't translate
        where a guard uses the filter's failure as a call-level check (3
        districts operations); decide what that guard means. Done
        (2026-11-07): the item entry's `call` meaning, above.
- [ ] Content-kind scopes: built (`scope: content`, `content_kind` or a
      literal `content_kind_arg`; loader contract updated). Re-pin the 7
      content-editing checkers (and the 8 request-locale ones with
      `scope: locale`).
- [x] Re-pin the review's checkers files with the vocabulary added since
      (`docs/verification/checker-recognition-2026-11-06.md`) and
      re-measure the six exports:
  - `scope: locale` for the request-locale checkers;
  - `capability_arg` for checkers that take their capability as an
    argument;
  - `self`/`coach` in item filters instead of invented relations;
  - a context `attribute` for feature-flag gates pinned at their
    strictest reading;
  - `unpinnable` reasons for the rest;
  - `digest` on every pin.

  One entry alone took users from 112 to 118 operations. The files are
  private.
  - Progress (2026-11-06): the 20 files converted to JSON (all pass the
    schema; inventories byte-identical); three districts checkers
    re-pinned with `cases` by two blind readers, compared with
    `policies --compare`. `policies --checkers` now shows, per pin, its
    coverage by the code's paths: 26 of 31 covered on users, coaches,
    assignments and ai-guide, 6 of 14 on districts
    (`docs/verification/checker-definitions-2026-11-06.md`). Admin,
    re-run after its role sentences changed: export unchanged (37
    operations, 96/96 `cerbos compile`).
  - Reviewed (2026-11-06): of the 13 flagged pins, none over-permits; 10
    are correct (the flags are the path-coverage limits above), and
    `governingMoa`, `UserAdministersAdminAggregate` (the MOA flag, now a
    context attribute) and `GetAllVisibleUDIs` (`cases` on
    `includeDeleted`) are exact now. The JSON files, generated from the
    review's YAML with every comment carried into `note` fields (or a
    per-service notes file), and the 13 approx pins marked
    `approx: true`, live beside the review (private).
  - Done (2026-11-06): 20 checkers re-read by two blind readers each with
    the new vocabulary (`scope: locale` and `content`, `capability_arg`,
    `cases`, context attributes, `self`/`coach` in an item filter), the
    differences adjudicated in the code: 18 pinned, 2 kept unpinnable
    with a firmer reason. Every recorded checker's pin carries its
    `digest`, and every unpinnable checker an `unpinnable` entry (the
    review's 24 files: 152 pins, 128 unpinnable). Exports: users 112 →
    118 operations; `cerbos compile` OK on all five re-run graphs. One
    item filter keeps its relations until a filter can carry a
    call-level meaning (the item above). The re-read also found that
    webapp's current-locale and content checks accept a grant on every
    locale or kind, so the `locale` and `content` templates now accept
    `"*"` (`policy.EveryValue`) too.
- [x] Permits scoped by principal type. Done (2026-11-06):
      `Operation.Principals`, from the denies; on the five re-measured
      graphs, 423 of 846 permits are restricted.
- [x] Rate limits as obligations: today a rate-limit guard keeps its
      operation out (52 guards). Exporting it as an annotation would
      allow what the code throttles. That is a policy decision for the
      people running the export: decide first, then build.
  - Decided (2026-11-08, the user): export, the limit an obligation.
  - Done (2026-11-08): `Operation.Obligations`, Cerbos
    `obligation:<action>`, the Cedar policy language `@obligation`, both
    loader contracts. Users 118 → 142 operations (27 limits on 24),
    `cerbos compile` OK on all six graphs.
- [x] Registry entries naming methods (`ParseRegistry`). Built with the
      definitions (`cbf7429`: `Type.Method()` sources, `define_test.go`).
- [ ] Extractor shapes not followed:
  - a local any-combinator passed to a helper (`_anyPermission`, 20 of
    22 sites), which needs higher-order inlining. Measured (2026-11-08):
    every site passes the combinator into a getter
    (`_getLoginWithPermission`) that tests its function parameter; the
    getter must be inlined first, then the combinator split;
  - import aliases (one case);
  - shared-secret principals (the gateways, no graph);
  - an `item` scope on a filter whose denial is an error passed through
    from another service.
- [ ] A `pin` command: an LLM proposes each pin from the checker's code,
      a blind second model refutes it, and the export's oracle checks the
      result, as the crosscheck does for rules. It writes proposals for a
      person, never the checkers file. Needs its own eval, as the
      crosscheck has. Deferred by the user (2026-11-08).
- [x] Checker bugs as questions (`checker_comment_mismatch`,
      `dead_branch`): recorded by a pin's author (the checkers entry's
      `note` starts it), reviewed beside the rules.
  - Done (2026-11-08): an entry's `bugs` (kind, detail; schema'd) become
    `Definition.Questions` in `policies`, ids from `questions.ID`. None
    recorded in the review's files yet.

## Conditions

IMPROVEMENTS #1 (structured `condition` per rule) and #5 (executable
examples) land before the remap. Decided 2026-11-02:

- [x] Add `github.com/faustbrian/go-rule-engine/v2` to the main module: it
      parses, hashes canonically and evaluates the conditions.
- [x] Give the map a vocabulary for condition variables, so an LLM rule and
      an extractor rule about the same check hash equal. Sources, in order:
      the variables of extractor rule conditions, schema facts (tables and
      columns, enums), then the human domain models where present; each
      chunk gets only the terms that appear in it. A variable outside the
      vocabulary is coined under `local.`. The vocabulary stays out of
      `promptKey`, as the actors do.
- [x] When the reduce merges rules: if every merged candidate's condition
      hashes equal, keep it without the LLM; otherwise the reduce writes the
      merged condition, which must parse and ground or is dropped (never a
      run failure). The condition hash is also one more "same rule" signal
      for the reduce's clustering.
- [x] When a rule's condition and its EARS text disagree, neither wins: a
      question, whose detail says which side's values occur in the cited
      code. Never an automatic override; measure the volume and precision
      after the remap.
  - Measured (2026-11-04): 2,133 disagreements; extractor rules 788 (none
    useful as a question: 490 only names the condition carries in a
    variable path, 298 also a check's scope or a rate limit the
    extractor's condition leaves out), LLM rules 924 (condition side 0 of
    19 useful, text side about 1 in 4)
    (`docs/verification/post-remap-measurements-2026-11-04.md`).

- [x] Narrow `condition_mismatch`. Count a value as present when it
      occurs in a condition variable's name or as a constant a variable
      names; drop the condition side (a condition's values are already
      grounded in the cited code, so it only says the text is vaguer).
  - Done (2026-11-06): 2,525 → 802 questions on the corpus; re-annotation
    now replaces a stale disagreement.
- [x] Have the webapp extractor's conditions carry what its EARS text
      states: a permission check's scope and a rate limit's numbers.
  - Done (2026-11-06) beside the condition rather than in it: rule facts'
    `check_args` carry each check's capability, scope matcher, subject and
    a rate limit's key and numbers, and grounding counts them as stated.
    Extractor-rule disagreements 164 → 98 (districts), 170 → 87 (users);
    what remains is the text quoting a whole call the condition names as
    a variable, the next item's
    (`docs/verification/check-args-disagreement-2026-11-06.md`).
- [x] Executable examples (#5): written by the acceptance pass (see
      Acceptance), not the map, as `{given, expect}` rows checked against
      the condition with go-rule-engine; a contradicted example flags a
      wrong requirement or a wrong condition, with no LLM.
- Done: `internal/condition`, `internal/vocabulary`, the webapp
  extractor's guard conditions, map, reduce, build checks and the two
  questions. On three districts-jobs modules: 45 of 66 rules got a
  condition, none dropped; 5 disagreements (1 wrong condition, 4 vaguer
  texts); 116 of 116 examples hold
  (`docs/verification/conditions-acceptance-2026-11-02.md`).

- [x] Grow the condition vocabulary for Go services. On districts-jobs,
      66 of 69 condition variables were coined under `local.`: those
      modules have no tables, no domain model, and the Go extractor states
      no rule conditions, so map rules cannot hash equal across chunks.
      Candidate source: the Go extractor's types (struct fields as
      `Type.field`), as the enumerations already are (`moa.State` was
      used where offered). Measure the coined share before and after.
  - Done: `struct` facts (module types, and with `-shared` the shared
    types the module reaches), offered as `pkg.Type.Field` where the
    struct is named. Coined variables 62/64 → 39/66, variables shared by
    two rules 7 → 13; 20 of 21 vocabulary uses right
    (`docs/verification/condition-vocabulary-go-structs-2026-11-02.md`).
- [x] Measure conditions on webapp after the remap: its extractor
      conditions (34 in the goldens) are the vocabulary's richest source,
      and how often map conditions reuse them is unmeasured.
  - Measured (2026-11-04): 74 of 6,531 map conditions (1.1 %) name an
    extractor variable, 5 hash equal to one: expected, since the map is
    told not to restate `MECHANICAL_RULES`. 35 % name a vocabulary
    variable, mostly struct fields
    (`docs/verification/post-remap-measurements-2026-11-04.md`).

## Ideas From Spec-Driven Porting (`spec_driven_porting.md`)

Akka ported 65 projects with a spec-driven harness. Its finding: the
spec's discipline (enumerated claims, cited evidence, typed answers) and
checks that say no decided first-pass correctness, more than the model or
the effort. Its specification has five sections: scope with reasoned
exclusions, domain model, numbered rules, open decisions, conformance
(rule to source and test). codetospec already holds most of that. These
are the parts it lacks, in the order to take them. Each starts with a
measurement.

- [ ] Enumerate the code's interface and require every entry to be
      covered. The Go extractor emits routes and the webapp extractor
      resolvers and cross-service calls, but not the environment
      variables (`os.Getenv`, `os.LookupEnv`), flags (`flag.*`), config
      keys, scheduled jobs or pub/sub topics. Coverage is per domain,
      never per interface entry.
  - First measure, on webapp and districts-jobs: how many such entries,
    and what share no rule cites.
  - Then: `interface` facts (kind, name, `file:line`); an entry no rule
    cites raises an `interface_unspecified` question, answered
    `verified` or `out-of-scope` in `resolutions.yaml`; the README counts
    coverage per interface kind. Deterministic: no LLM, no cache.
- [ ] Give each exclusion a reason. `--exclude` patterns are bare; the
      spec's scope should say why code is out. An optional `reason` per
      exclusion in `codetospec.yaml`; the README lists each exclusion,
      its reason and the files it removed (with the out-of-scope
      interface entries above).
- [ ] Flag tested behaviour no rule states: the mirror of "rule without a
      test". The reach machinery (`internal/testreach`) links tests to
      rules; invert it to list the test functions whose reached code no
      rule cites, as a `tested_unspecified` question. Measure the count
      on districts first. Reading the assertions themselves
      (`assert.Equal`, `t.Errorf` conditions) can follow.
- [ ] Require a claim about a class to enumerate it ("any claim about a
      class needs a list": the porting runs' cheapest fix for rework). A
      rule naming "privileged roles" or "supported types" without the
      members gets a `vague_claim` question; where its condition or a
      cited enum holds the list, the exports spell it out. Measure the
      precision by hand on one service before adding it: the last
      clause-level check measured about 25 %, and the NLP4RE item above
      says the same of a vagueness check.
- [ ] Measure whether a rule's text alone carries its behaviour (the
      porting report's "build from the specification alone"). An opt-in
      eval like `CODETOSPEC_EVAL`: a model gets a rule's EARS text only,
      never the code, and predicts each acceptance example's outcome;
      agreement with `condition.Evaluate` scores the text. Low scorers
      are the rules whose prose is plausible and wrong.
- [ ] Measure each check's sensitivity on real code ("break the
      specification on purpose"). For a sample of rules of a real graph,
      mutate the cited code (drop the guard, change a constant) and
      record which of drift, grounding and the crosscheck flags it:
      `TestPlantedFaults` does this on fixtures only.
- [ ] Try lower effort for the LLM phases. The porting runs found low
      effort as good as high at a fraction of the cost. Run the
      crosscheck and quality evals at a lower reasoning effort or a
      cheaper model, under AGENTS.md's adoption criterion (balanced
      accuracy no lower, no more false alarms, no more flips).
- [x] Let a person rank requirements for an MVP. Every rule is an equal
      "shall" today: neither the Quire nor the Kiro export carries a
      priority, and Planguage's `must`/`plan` in `targets.yaml` are two
      levels within one NFR, not a ranking between requirements.
      Priority is a product decision the code doesn't record, so
      codetospec never infers it (`/akka:specify` treats such decisions
      as policy: asked, never guessed). A `priorities.yaml` beside
      `targets.yaml` and `resolutions.yaml`, keyed by rule id, MoSCoW
      (`must`, `should`, `could`, `wont`) with the `digest` it was set
      for, never written by codetospec; a malformed entry stops the run
      before any LLM call. The exports carry it, and the README counts
      rules per tier and lists the unranked.
  - Done (2026-12-03): `internal/priority` (`tier`, optional `reason`,
    `digest`); frontmatter `priority`, and `priority_stale` with a
    `stale_priority` question when the code changed; Quire
    `codetospec_priority`, Kiro's trace comment. The README names the five
    domains with the most unranked rules rather than listing thousands,
    and says nothing until a rule is ranked.
- [ ] Draft tiers from evidence to speed that ranking. A suggested core
      from what the graph already holds: exposed by an endpoint
      (`exposed_by`, journeys), reached by a test (`tests`, `executed`),
      serving security, safety or compliance (`facets: access`),
      placed on a core concept, the service's own code rather than
      `inherited_from`. Labelled evidence, never priority, like the
      concept proposal's drafts. Before building it, compare the drafts
      with a person's ranking of one service, as the concept pilot did.
      A related use: propose a first porting slice (the article ported
      up to 10 % of each surface first) as the endpoints and rules a
      chosen set of user tasks reaches.

Not adopted: the differential oracle, adverse-condition observation and
copy-time provenance need the system running or a port being built;
codetospec reads code and never runs it.
