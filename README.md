# codetospec

Turn a legacy codebase into a versionable, verifiable knowledge graph of its
business rules.

```text
 codetospec  old-legacy-app → ./spec-graph                          deepseek-chat · 8 workers

  RULES TO REVIEW   214 proven  ·  278/312 checked                                    ELAPSED
  34                                                                                    6m12s

  ■ extract  →  ■ map  →  ■ reduce  →  ■ check  →  ▢ render

 ╭─────────────────────────────────────────────────────────────────────────────────────╮
 │ RULES PER DOMAIN   +14 more · 252 total                                             │
 │        billing  ███████████████████████████████████████████████░░░   38             │
 │       shipping  ████████████████████████████████░░░░░░░░░░░░░░░░░░   26             │
 │      inventory  █████████████████████████░░░░░░░░░░░░░░░░░░░░░░░░░   20             │
 │           auth  ███████████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░   15             │
 ╰─────────────────────────────────────────────────────────────────────────────────────╯

 ╭─────────────────────────────────────────────────────────────────────────────────────╮
 │ LATEST VERDICTS   214 proven (48 repaired)  ·  32 partial  ·  34 to review          │
 │ ✓ rule.billing.prorata-refund                                                       │
 │ ✓ rule.shipping.freight-surcharge-tiers                                             │
 │ ≈ rule.auth.session-idle-timeout                                                    │
 │ ✗ rule.inventory.backorder-threshold                                                │
 ╰─────────────────────────────────────────────────────────────────────────────────────╯

 tokens  map 1.1M+322k · reduce 189k+88k · total 1.6M+450k      6m12s      [q] quit
```

`codetospec` reads a source repository and produces a markdown graph: domain,
entity, endpoint and rule nodes (requirements written in the EARS format),
linked by typed edges in YAML frontmatter. The output is meant to be read by
humans (GitLab, Obsidian) **and** consumed by agents (`graph.json`,
`llms.txt`) — typically as the specification baseline for a rewrite.

```
---
id: rule.billing.prorata-activation
type: rule
status: generated
sources:
  - path: app/Services/Billing/ProrataCalculator.php
    lines: "42-118"
edges:
  - {type: belongs_to, to: domain.billing}
  - {type: touches, to: entity.invoices}
ears: event
acceptance: 3
nature: business          # business | presentation | technical
origin: explicit          # explicit | implicit
confidence: 0.90
crosscheck: supported     # supported | partial | unsupported | repaired | unchecked
grounding: grounded       # grounded | ungrounded | unchecked
---

# Prorated billing on activation

**Requirement (EARS)**: WHEN a subscriber activates mid-month, the system
shall bill prorated to the remaining days.
...
```

> **New to this problem?** The [Field Guide to Code-to-Spec](docs/README.md)
> is a tool-agnostic walkthrough of the discipline — the principles, the
> [failure modes](docs/03-failure-modes.md) nobody warns you about (the
> line-number trap, reduce truncation, metrics that lie…), and how the state
> of the art fits together.

## The approach

LLMs are good at reading code and bad at being trusted. `codetospec` keeps
the LLM inside a loop it does not control:

- **The program drives; the LLM only does the cognitive work.** Chunking,
  merging, graph building and cross-domain edges are computed
  deterministically. The LLM never invents structure.
- **Every LLM output is mechanically validated** before it enters the graph:
  JSON schema, EARS components that make one sentence, citations that must resolve to real files
  and line ranges, references that must exist. Invalid output is sent back
  for correction (twice max), then the unit is marked failed and the run
  continues — one bad chunk never kills a run.
- **The model writes EARS components, not sentences**, after the generic
  syntax `[Trigger] [Precondition] Actor Action [Object]`: `where`
  (features) and `while` (states and preconditions, 0 or more), `when`
  and `if` (0 or 1 each; both make two triggers), `system` (the actor, from the
  config's `actors`; "the system" when left out), `shall` (1 or more
  responses, one per action — "log an error" and "return the cached
  value" are two — each its `text` and its `action` — the opening words naming
  what is done, kept beside the sentence as `ears_actions: create; sound`
  so `graph.json` reads the components back whole). The
  sentence (`WHERE …, WHILE … AND …, WHEN …, IF …, THEN the system shall
  …; …`) and the kind are derived, so an LLM rule always has its kind's
  form. A rule with two or more keywords is `ears: complex`, and
  `ears_patterns: state, event` lists what it combines (derived from the
  sentence, for every rule). Sentences written otherwise read back too:
  a precondition after the trigger (`WHEN t AND p`, capital AND; a
  lowercase "and" stays in the trigger, which a parser cannot split),
  any actor "the <system name>";
  `graph.json` carries every rule's components, read back from its
  sentence (98.7 % of today's sentences parse,
  `docs/verification/ears-components-2026-10-27.md`). A sentence nobody
  wrote as components — an inherited rule, one a person edited — is
  checked: lacking its kind's form (no "shall", two of them — two
  behaviors —, an `event` rule not opening with WHEN, an `unwanted` one
  without IF … THEN, `docs/verification/ears-generic-syntax-2026-10-27.md`),
  it is kept and flagged `ears_issue` in its
  frontmatter, counted in the output README. An extractor's rule with a
  bad form is dropped: the extractor is deterministic, so it is its bug.
- **Mechanically extracted facts are the anchors.** Symbols, routes, tables
  and imports are extracted by parsers, not by the model. The LLM consumes
  facts; it never produces them.
- **Everything is a citation.** Each rule points to exact `path:lines` in the
  source. `codetospec verify` re-checks a graph against the tree at any time.
- **An adversarial reviewer refutes each rule** (`--crosscheck`): a
  fresh-context LLM sees only the rule and the lines it cites, and votes
  `supported | partial | unsupported`. A disputed rule is flagged, never
  silently dropped; a rule the reviewer never judged is marked `unchecked`,
  so it cannot pass for a supported one.
- **Stated values are checked against the code, without an LLM**: every
  number (`30`, `1 000`, `10 %` ↔ `0.1`, read with the `--lang` decimal
  separator: `1,5` in French, `1,000` = one thousand in English) and quoted
  string in a rule's requirement must occur in its cited lines (a call quoted
  on one line matches the same call split over several lines, or spaced
  differently around operators). The map step checks
  this as it goes: a reply with ungrounded rules gets one correction
  exchange, kept only if it is valid, keeps every rule and grounds more of
  them (cached map outputs are re-asked only with `--reground`, once each).
  A citation that is merely too narrow is widened without an LLM: when every
  missing value occurs at exactly one other line of the file, within 30
  lines of the citation (and is not a lone digit), that line is added and
  listed in `grounding_widened`. A rule that still states a value its
  citation lacks is marked `grounding: ungrounded` and listed in the output
  README, with where the value does appear in the file (usually where the
  citation should point). A rule with nothing checkable is `unchecked`,
  never counted as a pass.
- **Flagged rules are repaired, not just flagged** (`--repair`, needs a SCIP
  index): a rule the reviewer rejected gets one chance to re-cite the exact
  span of a precise symbol that implements it. The model picks symbols by
  label from a numbered list and never writes a range: each label maps to
  that symbol's exact span, so the citation is grounded by construction. It
  is then
  reviewed again, blind: the reviewer never sees the first verdict or why the
  rule was rejected. The repair is adopted only if that review says
  `supported`; otherwise the rule keeps its first verdict and citation, and
  the cached verdict records the re-review (`repair_review`).
- **Rules are classified**, not just listed: `nature` (business /
  presentation / technical) and `origin` (explicit / implicit) separate real
  business rules from plumbing; `confidence` × `crosscheck` gives a triage
  signal.

## Language-agnostic by construction

The core knows nothing about any particular language. Language knowledge
lives in three layers:

1. **tree-sitter** (universal structure): error-tolerant AST for chunking and
   symbols, whatever state the code is in. Grammars are driven by declarative
   `.scm` query files — adding a language means adding a grammar and one
   query file, zero core changes. PHP, Go, JavaScript, TypeScript/TSX and
   Rust ship out of the box; unknown files fall back to line-window chunks.
   Files whose header says `// Code generated … DO NOT EDIT.` (Go's
   convention, before the first code line) keep their facts but are not
   mapped; the output README counts them.
2. **External native extractors** (ecosystem semantics): standalone
   executables speaking a small JSON protocol, free to use the target
   ecosystem's own tooling. Three ship today — PHP/Laravel (routes, schema
   tables, optional runtime introspection), Go (gin/echo/chi routes and SQL
   tables via `go/packages`), and a SCIP converter that turns any indexer's
   output into precise symbol facts. Adding an ecosystem means writing an
   executable, zero binary changes.
3. **The LLM**: reads chunks directly, natively multi-language.

Any OpenAI-compatible endpoint works: a self-hosted vLLM, DeepSeek, or any
other `/chat/completions` provider — pick your model with three environment
variables.

## Pipeline

```
extract (layers 1+2) ──▶ chunk (AST) ──▶ map (LLM, parallel, per chunk)
       ──▶ reduce (LLM, per domain) ──▶ crosscheck (LLM, optional)
       ──▶ build + grounding + verify + render (pure Go)
```

- **map**: one call per chunk extracts candidate rules with citations.
  A chunk is one top-level definition, and adjacent small definitions of a
  file (same namespace and domain) are packed up to 150 lines: each call
  carries several hundred tokens of fixed prompt, so packing cuts calls ~3×
  on a codebase of small functions. When
  precise symbols are supplied (Go extractor, or a SCIP index via the SCIP
  converter), each chunk's prompt is
  grounded with the exact signatures and line spans of the symbols it
  contains, so the model cites real code spans instead of guessing.
- **reduce**: one call per domain deduplicates and consolidates candidates;
  citations must exist verbatim among the candidates — the model cannot
  invent or alter them. A domain with more than `--reduce-batch` candidates
  (default 30) is reduced in batches and merged; a batch that still truncates
  is split in half and retried, so a large domain never loses its rules.
- **build/verify/render**: nodes are assembled and cross-checked (unique
  ids, resolvable edges and citations, frontmatter round-trip). Nothing is
  written unless verification passes, and the render never leaves half an
  output: `nodes/` (and `models/`) is built aside and swapped in, and each
  top-level file is written by rename.

Runs are **resumable** (Ctrl-C safe: state is saved after every unit, cached
units are skipped on rerun) and **deterministic** (two warm-cache runs
produce byte-for-byte identical output). Cache keys cover the model and the
prompt templates, so editing a prompt or switching models re-runs only what
it affects. Token usage is tracked per phase
and shown live.

Rule ids are **stable across runs**. The model names each rule's slug, so a
re-reduced domain could rename every rule in it. Instead, a new rule that
restates a rule of the previous output (the same requirement, or
overlapping citations with a similar requirement or the same id) keeps that
rule's id. A rule that moved to another domain keeps its id too when its
citations overlap; its id keeps the old domain's slug, a historical name. Extractor rules take their ids first, so theirs
depend on the extractor alone, and an id the previous output held is never
given to a different rule in the next one.

## Quick start

Requirements: Go ≥ 1.27.4, a C toolchain (CGo for tree-sitter), an
OpenAI-compatible endpoint.

```sh
make build

export LLM_BASE_URL=https://api.deepseek.com/v1   # or your vLLM, or any provider
export LLM_API_KEY=sk-...                          # empty accepted (local vLLM)
export LLM_MODEL=deepseek-chat

bin/codetospec run --src /path/to/legacy-repo --out /path/to/spec-graph
```

On an interactive terminal, `run` shows a full-screen dashboard (files
parsed, facts, map/reduce progress, failures, live token counts; `q` stops
cleanly and the run resumes later). Use `--no-tui` for plain logs (CI):
every LLM phase logs a progress line per unit (map every 25 chunks;
reduce, crosscheck and acceptance each domain or rule; quality each
batch), so a log that stays quiet for minutes is a stall.
An output directory belongs to one source: `run` refuses an `--out` whose
`.codetospec/state.json` records another `--src`, before writing anything.
When the endpoint throttles (429, or a 5xx naming a wait), every call
pauses together for the wait it names (`Retry-After` or Gemini's
`retryDelay`), else a minute, then resumes; network errors, timeouts and
other 5xx are retried three times with jittered backoff. Each pause and
retry is logged as a warning, so a stalled run shows which it is.

Other commands:

```sh
bin/codetospec verify --src <repo> --out <graph>   # re-check citations, exit 1 on violation
bin/codetospec drift  --src <repo> --out <graph>   # flag rules whose cited code changed, exit 1 on drift
bin/codetospec stats  --out <graph>                # phase counters; tokens of the last run and all runs
bin/codetospec diff   --old <graph> --new <graph>  # rules added, removed, renamed or changed between two runs
bin/codetospec export --out <graph> --to <dir>     # the rules as ISO 29148 FRs and NFRs in the Quire format (quoin)
bin/codetospec export --out <graph> --to <dir> --format kiro  # the rules as Kiro specs
bin/codetospec policies --out <graph> [--registry reg.json] [--checkers c.json] [--compare c2.json] [--lang en|fr] [--format md|json]  # policy inventory, each check defined and verified
bin/codetospec export --out <graph> --to <dir> --format cerbos [--checkers c.json] [--registry reg.json] [--join <graph>=<checkers>]  # access guards as Cerbos policies
bin/codetospec export --out <graph> --to <dir> --format cedar-policy  # ... in the Cedar policy language
bin/codetospec export --out <graph> --to <dir> --format views [--checkers c.json] [--capabilities-from <admin graph>] [--lang en|fr]  # access matrix and decision diagrams
bin/codetospec export --out <graph> --to <dir> --format anarch [--anarch anarch.json]  # who may write each stored state field, as anarch-lint proposals
```

`make build` also builds `bin/codetospec-d2`, which draws the diagrams
(D2, laid out by ELK, in the diagram-design skill's default skin, light
and dark). `run` and `export` find it beside `bin/codetospec`, then on
`PATH` (`--d2-renderer` names another); without it they write each
diagram's D2 source, and the README shows the source instead of the
picture.

`--format views` writes an access matrix (`index.html`): a row per
exported operation and item kind, a column per kind of caller
(anonymous, a push message, a service administrator call, a signed-in
user, a phantom account, a site administrator, each role granted at each
scope, each capability held explicitly), callers decided alike merged
into one column; each cell is what the exported policies in the Cedar
policy language decide, loaded as their contract says: allowed, denied,
or what it depends on (the caller being the user concerned, a relation,
the request's country or locale against the grant). Operations the
exports leave out are listed with why. Each guarded operation also gets
a decision diagram (`operations/<slug>.svg`): its checks in rule order,
each a question.

`--format anarch` writes `anarch-proposals.json`: architecture rules for
[anarch-lint](https://github.com/StevenACoffman/anarch-lint) to review,
in its proposals format (`anarch-lint schema --proposals`). For each
enumerated field of a stored struct (a Datastore kind the Go
extractor names, with `stored_by`) that the code writes, it proposes a
`fields` rule letting only today's writing packages write it, with the
writes and the rules citing the writing code as evidence. A method writing its
own type's fields doesn't count, as anarch-lint doesn't count it. The Go
extractor's `writes` and `package` facts are needed, so re-extract a graph
made before them. A proposal states what the code does, not what it
should: review the file with `anarch-lint proposals report`, add a rule
with `anarch-lint proposals accept`, and reject one by accepting it with
its gate off. `--anarch` names the target's model, whose declared rules,
accepted or rejected, are not proposed again. SQL tables name no Go
type, so Postgres-backed state is left out
(`docs/verification/anarch-proposals-2026-11-11.md`).

`--format cerbos` and `--format cedar-policy` (the Cedar policy language,
not Khan's CEDAR analytics pipeline) write the extractor's access guards
as authorization policies for the service the graph is named after: an
allow per operation and a deny per guard, traced to its rule id. A guard
translates only when every check it calls has a meaning in the pinned
vocabulary (login, a capability on a pinned scope, self, coach,
service-admin, task, Okta lifecycle, Pub/Sub push, a relation, an
attribute of the caller, resource or request): the extractor's, or one
a person pins in a checkers file (`--checkers`, repeatable, files
merged; JSON, or the same document in YAML, validated against
`internal/policy/schema/checkers.schema.json`: an unknown key is an
error naming its JSON path. An entry is one check, `any`/`all`/`not` of
them, or `cases` keyed on a literal argument (`when_arg`), read from the
checker's code; `item: <Kind>` makes a visibility filter a `view` policy
on that kind; `unpinnable: <reason>` records why a check can't be
pinned; `approx: true` that the pin is stricter than the code; `digest`
the checker's code it was written for, so `export --src` reports a stale
pin and `policies --src` prints each check's digest). A case may key on
`"@caller"`, an argument that is the caller's own kaid; an item filter may
state, beside when one item is visible, what it means where a guard tests
the filter itself (`call`). A capability's
scopes include `locale` and `content` (a grant for the request's locale
and one content kind; a grant on every locale or every kind, `"*"` in the
loader's data, matches too, as webapp's admin service decides). `--join <graph>=<checkers>` lets a check that
calls one operation of another service take the pin of the check that
operation answers there (reported, never guessed, when it doesn't map).
A guard returning webapp's `RequestUser()` error is read as a
service-admin rejection, so the loader must deny a request whose identity
fails validation rather than load it as anonymous (both loader contracts
say so).
An operation is left out whole (logged at debug level), never exported
as a bare allow, when a guard doesn't translate, a rule of it names no
check, its resolver calls a recognized check its guards don't (one it
returns as its value, `answers`, excepted), or its checks are about a
local or about more than two users; one that only delegates to an
exported operation shares its policies. Each operation's user bindings
(`arg:kaid`, `parent:Kaid`; a second user's as `subject2`) are
annotations on its policies. An operation whose guards pass only some
principal kinds (a Pub/Sub handler: push) is allowed for those alone.
A rate-limit guard is no deny: its operation is exported with the limit
as an obligation the enforcement point must apply (Cerbos
`obligation:<action>` annotation, the Cedar policy language
`@obligation`), since the policy alone allows what the code throttles.
`--registry` reports each relation a checker names that the registry
doesn't declare. Cerbos gets a resource policy and
a test suite whose expectations come from the rules' own conditions
(`cerbos compile <dir>` runs it); the Cedar policy language gets the
policies and a schema, parsed and validated with cedar-go before they're
written. Each package's doc states the loader contract (how grants,
roles and site admins become principal data). LLM rules are never
exported as policy.

`policies` writes the policy inventory of a graph built with the webapp
and Go extractors: each enforcement point (endpoint, or a field
resolver's operation) with the checks its guards call and their operands
(capability, scope matcher, subject, rate limit); each check with what it
reads, up to 3 calls deep, sorted by structure into fields, datastore
loads, capabilities (`staff`), feature flags and other values, beside the
LLM rules describing it; then the open, `acl.TODO` and unguarded
handlers. With `--registry` (a YAML map from each PIP property or
relation to its sources: `teacher_of: {from:
[models.ClassroomDistrictInfo.AllTeacherUDIsIDs], condition: …}`, `from:
["load UserMetaInfo"]` for a kind), each field and load input is marked
with the entry declaring it, and the undeclared inputs and unread entries
are listed (a method the check calls, too: `from: ["models.Classroom.HasTeacher()"]`).
The registry is also the glossary: each entry's `phrase` (per language)
and `concept` word the business statements.

With `--checkers`, each check gets its definition (JSON:
`internal/policy/schema/inventory.schema.json`; every state a boolean):
the code's allowing paths (read by the webapp extractor, or
`not_analyzable` with the reason), the pin, its business statement in
`--lang` ("Allowed when the caller is signed in, or the caller teaches
the class."), and its verification: each leaf grounded or not in what
the check reads and calls, the pin's alternatives matched with the
code's paths both ways (`path_coverage`; a path's `any` reads as its
alternatives, each of which the pin must state), a stale digest, and the
relations the registry lacks; a checkers entry's `bugs` (a doc comment
the code contradicts, a dead branch) are listed as questions with stable
ids. `--compare <file>` compares each pin with
a second reader's by truth table and names a counterexample. "Who can
do what" lists, per concept, each operation's guards as statements, or
why one is undecided. It reads the graph and `.codetospec/facts.json`,
never writes them.

`export` writes each rule as a functional requirement in the Quire format
of [quoin](https://github.com/agent-ix/quoin) (module spec-artifacts-iso
0.3.0): `<dir>/functional/FR-001-<domain>-<slug>.md`… numbered in rule id
order, plus `functional/index.md`. Each FR states the EARS requirement
(`## Description`), the acceptance criteria as a `FR-001-AC-1` table, and
the domain, cited code and nearest tests (`## Dependencies`); the
frontmatter carries `quality_attribute` (from `--quality`) and the source
rule (`codetospec_rule`, `codetospec_crosscheck`). A rule with no criteria
(`--reduce-mode merge` keeps such rules) has its requirement as its one
criterion, marked `codetospec_criteria: requirement`; a rule the crosscheck
refuted is left out. A rule's observable (`--acceptance`, unless its
review refuted it) is one more criterion, named by `codetospec_observable: FR-001-AC-3`, and what it
does not claim is `codetospec_non_claims` (as criteria they would read as
requirements to test an absence). It bootstraps a spec a team then edits in quoin, so
`<dir>` must be new or empty: a second export would overwrite their work.
A technical rule serving a quality (`--quality`, other than
`functional_suitability`) is a non-functional requirement instead:
`<dir>/non-functional/NFR-001-<domain>-<slug>.md` with `## Statement`,
`## Measurement and Evaluation` (one `Metric | Target | Threshold |
Method` row) and `## Verification`. The code rarely states a target: when
the rule's requirement states a number that grounding found in the cited
code, the run records it (`threshold: "30 seconds"` in the rule's
frontmatter) and the NFR exports it, `codetospec_threshold: stated`;
a requirement stating no number takes the numeric constants its cited
lines name (`MaxAttempts = 3`; enum values aside). Otherwise the row
says the target is unknown, `codetospec_threshold: unknown`. Only an NFR
whose requirement states a quantity it couldn't ground (`quantity:
stated`) names an `nfr_target` question of `questions.json`
(`codetospec_question`) a person answers; one naming none says so. A business rule serving a
quality (authorization is `security`) stays an FR. Not exported:
enumerations (another module's object types).

A person answers an `nfr_target` question in `<out>/targets.yaml`, keyed
by rule id (stable across runs, where a question id changes with the
cited code), with one of three kinds of target and the rule's `digest`:

```yaml
rule.billing.invoice-latency:
  digest: 3f2a9c01d4e5b6a7
  measure:                       # Planguage: scale, meter, must and/or plan
    scale: p95 latency of POST /invoices
    meter: load test, 10 minutes
    must: 200 ms
    plan: 120 ms
rule.billing.audit-trail:
  digest: 9b0c1d2e3f4a5b6c
  policy: Every change to an invoice is logged with its author.
rule.checkout.plain-forms:
  digest: 0a1b2c3d4e5f6a7b
  example: the checkout of the 2026 redesign   # a reference case
```

The run sets the rule's `threshold` from it (`target: measure`), which
closes the question, and the NFR exports `codetospec_threshold: set`: a
measure fills the Measurement row, a policy becomes an Acceptance
Criteria row (the NFR skeleton's place for a policy), an example the
reference case. A person's target wins over a threshold the code states.
When the cited code changes, the target is kept, the rule gets
`target_stale` and a `stale_target` question asks whether it still holds
(update the digest once checked). A target whose rule is gone, or no
longer non-functional, is counted in the README; a malformed entry stops
the run before any LLM call. codetospec never writes the file.

A person ranks requirements for an MVP in `<out>/priorities.yaml`, keyed
by rule id, with a MoSCoW tier (`must`, `should`, `could`, `wont`), an
optional reason and the rule's `digest`. codetospec never infers a
priority: the code doesn't record one, and the exports' "shall" is
conformance, not priority.

```yaml
rule.billing.invoice-latency:
  tier: must
  reason: the invoice page times out without it
  digest: 3f2a9c01d4e5b6a7
```

The rule gets `priority`; Quire exports `codetospec_priority`, Kiro the
trace comment. The README counts the rules per tier and names the domains
with the most unranked ones. When the cited code changes, the tier is
kept with `priority_stale` and a `stale_priority` question. A malformed
entry stops the run before any LLM call.

`export --format kiro` writes one [Kiro](https://kiro.dev) spec per
domain, `<dir>/.kiro/specs/<domain>/`: `requirements.md` (Introduction
from the domain summary, a Glossary of the system and the actors the rules
name, then `### Requirement N` per rule, its EARS sentence the one
acceptance criterion, written in Kiro's capitals — `WHEN …, THE SYSTEM
SHALL …`) and, when rules have acceptance criteria, `design.md`, whose
Correctness Properties each `**Validates: Requirements N.1**`. Each
requirement carries its rule id, verdict and cited code in an HTML
comment, with what it does not claim; its observable joins the property's
criteria (`requirements.md` takes EARS sentences only). No user story
(the code states none) and no `tasks.md` (the code exists); refuted rules
are left out. On districts and assignments every
exported criterion reads back into its rule's components
(`docs/verification/kiro-export-2026-10-27.md`).

`diff` compares two outputs of one code base rule by rule, without an LLM:
rules added and removed, rules renamed (a rule restating an old one under
another id, matched as for stable ids), and rules kept under their id that
changed, with why: `reworded` (the requirement reads otherwise), `code`
(the cited code changed), `moved` (same code, other lines), `verdict` (the
crosscheck changed). After a prompt or model change it shows how much of
the spec was merely reworded; `--format json` for scripts. It always exits
0.

Each rule stores a digest of its cited code, so `drift` reports which rules
went stale as the source evolves — the spec stays honest about what it still
matches. When call facts are available (the Go extractor), a rule also
stores the code its cited lines call, one hop (`callees`, `callees_digest`):
a rule whose citation is unchanged but whose helper changed is reported
**affected**, without failing the run, since a callee edit is often
unrelated to the rule. A rule also stores a hash of each cited span's text
alone (`source_hashes`): when lines are added or removed above it, `drift`
finds the same text elsewhere in the file and reports the rule **moved**,
with its new lines, instead of stale; moving fails nothing either.
`drift --format json` emits the counts and each rule's status and exits 1
on drift, so it drops straight into CI (see `examples/spec-drift.yml`).

**Which rules a test reaches.** The Go extractor also emits `test` facts:
what each `TestXxx`/`FuzzXxx` function, or testify-style suite method
`TestXxx()`, uses, itself or through helpers of its `_test.go` files. Following the call facts from there, at most 3
definitions deep (1 = the test uses the cited function itself; an
end-to-end test reaches everything and asserts little), each rule citing
the analyzed code records `tests` (how many reach it, 0 included),
`test_depth` (the nearest) and `tested_by` (the nearest three,
`path#TestName`); the output README counts them. Without test facts (other
languages) the fields are absent: unknown, not untested. Mechanical, no LLM.
A call `x.M()` on a value of one of the module's interfaces is linked to
each of the module's implementations of `M`, marked as a dispatch: those
are tests that *may* run the code, so they are counted apart, in
`tests_via_interface`, and `tests` keeps counting direct uses only.
Interfaces of other modules (`error`, `io.Writer`) are not followed, and
domain placement and drift's callees ignore dispatch links (the
implementations include test doubles).

**What the tests executed.** Give the Go extractor a coverage profile made
at the analyzed commit (`go test -coverpkg=./... -coverprofile=FILE ./...`,
then `-cover FILE`, or `COVER=FILE` for the scan scripts) and each rule
records `executed: k/n`: of the `n` statement lines it cites, the run
executed `k`. Observed, where `tests` is derived, so both are kept. A file
changed since the profile is left out, and a rule citing a file the profile
does not cover gets no field. A profile does not say which test ran a line,
nor that anything asserted on it.

**Edits to rule files survive re-runs.** `graph.json` records a hash of
every node file it wrote; a rule file whose bytes no longer match (or that
says `status: reviewed`) belongs to a person, and the next run writes it
back as it is, marked `status: reviewed`, for as long as the run still
produces that rule's id. It keeps its own digest, so `drift` flags it stale
once its cited code changes, and the run warns too. Delete the file to have
it regenerated. A reviewed rule whose citation no longer resolves stops the
run before any LLM call; an edited domain, entity or endpoint file is
overwritten, with a warning.

**Findings a person has checked stay checked.** Each finding about one
rule or domain (an ungrounded rule, an `ears_issue`, a refuted rule, a
stale inherited verdict, a condition or an example at odds with the
text, code without rules) is a question in
`questions.json`, with an id that depends on the finding and the digest of
the cited code, not on its wording. Answer one in `<out>/resolutions.yaml`:

```yaml
q-3f9a1c0d2e4b:
  disposition: verified      # or out-of-scope
  reason: the 30 days come from the contract; the citation is right
```

and the README stops listing it. When the cited code changes, the id
changes and the question comes back; the README counts the resolutions
that no longer match anything. codetospec never writes the file; a
malformed entry stops the run before any LLM call. The
output README also lists near-duplicate rule candidates (a deterministic
consistency check, split into intra- and cross-domain) for a reviewer to
reconcile; two extractor rules are never paired, since they come from one
template and name different operations. It also lists **scattered domains**:
domains whose files fall into several communities of the import graph
(gonum's Louvain over a graph iterated by id, split into connected parts,
fixed seed), a sign a domain
lumps unrelated code together (every Go `main` package, a catch-all schema
file). It also lists **shared entities**: entities that rules of several
domains touch, either a shared kernel to name as such or a sign a domain
boundary runs through one concept. A route fact may carry its handler's code span (`handler_path`,
`handler_lines`): any rule citing that span is linked to the endpoint
(`exposed_by`) without the LLM, so the link holds on a warm cache. With
`call` facts (Go extractor), the endpoint also gets its **journey**: the
rules its handler applies, then those of what it calls (at most three
calls deep, calls through an interface left out), in the order a request
meets them — frontmatter `journey`, and a numbered list with each
requirement in the body: the start of an acceptance test of that endpoint.
Which endpoint a person calls next is not in the code, so a journey never
spans two endpoints.

**Conditions.** Besides its EARS sentence, a rule carries what its code
checks before the response as a tree a machine can hash and evaluate:
frontmatter `condition` (`{"all": [...]}`, `{"any": [...]}`, `{"not": c}`,
`{"exists": "v"}`, `{"var": "v", "op": "less_than", "value": 3}` or
`"var2"`: [go-rule-engine](https://github.com/faustbrian/go-rule-engine)'s
operators) and `condition_hash`, equal for two rules that check the same
thing the same way, however they are worded. An extractor states it on its
rule facts (the webapp extractor does for its access and rate-limit
guards: `caller.loggedIn`, `caller.hasPermission.<P>`…); the map writes it
for its own rules, offered a **vocabulary** per chunk: the variables of the
extractor rules of its file, the tables' columns, enumerations and Go
struct fields it mentions (`shop.Order.Status`, offered where the chunk
also names the struct: the Go extractor's `struct` facts, the shared
`-shared` types the module reaches included), then the attributes of
`--domain-model` models; a variable outside
it is kept under `local.`. A condition that does not parse, or compares with
a value its cited lines lack, gets the map's one repair exchange, and is
dropped if still wrong (`condition_dropped`), never its rule. The reduce
keeps the condition its merged candidates share, else the one it writes.
A kept condition with values the EARS text doesn't state (in a value,
a variable's name, or the value of a constant a variable names) is a
`condition_mismatch` question (`condition_disagreement` says which values, and whether the
cited code holds each); neither side is changed.

**Acceptance facts** (`--acceptance`). One LLM call per rule the map wrote
and the crosscheck did not refute, reading its cited code and its two
nearest tests, cached in `.codetospec/acceptance/` (no map or reduce cache
invalidated): the **observable** — where an observer sees that the rule
held, not a plausible imitation (`response`, `state`, `event`, `log`),
what to check, and whether a test or the code states it — what the rule
**does not claim**, and, for a rule with a condition, **examples**
(`given` values → the condition holds or not) at its boundaries. Checked
without an LLM: the observable's values against what it was read from
(`observable_grounding`), each example against the condition
(go-rule-engine, `examples: 3/3`); a contradicted example is an
`example_contradicted` question: the requirement or the condition is
wrong. Body sections "Observable", "Does not claim", "Condition examples".
With `--crosscheck` too, a second, blind call tries to refute each
observable from the rule, the observable, the cited code and the tests
alone (`observable_crosscheck: supported | partial | unsupported`,
cached beside the facts). A refuted observable stays in the body, with
the reason in `observable_refuted` and an `observable_refuted` question,
and no export takes it as a criterion.

`--reduce-mode merge` makes reduce much cheaper: only candidates with a
near-duplicate (similar requirement or overlapping citation) go to the LLM;
the others are kept as mapped, without rationale or acceptance criteria.

Useful flags: `--crosscheck` (adversarial review pass; with Go test facts
the reviewer also reads the two nearest tests of each rule, as evidence
never credited for what only a test does), `--repair` (fix
flagged citations, needs a SCIP index), `--quality` (classify each
rule but the presentation ones by the ISO 25010 quality characteristic it
serves — an authorization rule is business behavior and `security` at
once —
`security`, `reliability`, `performance_efficiency`… as the frontmatter
`quality_attribute`, the field an ISO 29148 NFR carries; one LLM call per
40 rules, the rules' text alone, cached by text in
`.codetospec/quality.json`; no map or reduce cache is invalidated),
`--acceptance` (acceptance facts, above), `--domain-depth N` (split a repo that
lives under one root namespace into `core-controller`, `core-server`… instead
of one mega-domain; a namespace declared in several directories, such as
Go's `main` for every `cmd/<tool>`, is never one domain: each file takes its
directory's, `cmd-seedroster`), `--reground` (give cached map outputs with ungrounded
rules one correction exchange), `--workers N` (map
parallelism), `--max-tokens N` (raise it if a large domain truncates its
reduce output), `--lang fr|en` (output language: EARS requirements, node labels, README and
llms.txt; default `en`),
`--exclude 'vendor,node_modules,*.md,*.csv'` (directory names and
file globs; replaces the defaults `vendor`, `node_modules`, `storage`,
`dist`, `build`, `.git` and `*_test.go` — Go tests are evidence the Go
extractor links to rules, not behavior to map; an extractor's rule or
domain fact citing an excluded path is dropped too), `--facts extra.facts.json` (inject facts from anywhere),
`--ref-root name=dir` (repeatable; also on `verify` and `drift`: an extra
source tree extractor rules may cite, see below).

**Layers.** `nature_by_path:` in `codetospec.yaml` places the code in
layers of a nature, as Go package patterns relative to `--src`:

```yaml
nature_by_path:
  technical: [handlers/..., cmd/..., internal/middleware]
  business: [rostering/..., models/...]
```

(`nature_by_layer: {adapter: technical, domain: business}` reads the layers
of the target's anarch-lint `anarch.json` instead.) A rule whose cited
code lies in layers of another nature than the one its text was given
gets `nature_by_position` in its frontmatter. Every rule with structural
evidence (entities it touches, endpoints, a condition on an entity, a
technical quality attribute, platform code) records it in
`nature_evidence`, and the nature that evidence alone gives in
`nature_by_evidence` (business, technical, or open when it holds both);
the output README tables them per domain ("Nature by evidence"). A
security rule that checks something gets `facets: access`: access control
is a facet of the concept it guards, not a domain. It is a
`nature_mismatch` question only when that evidence backs the layer; its
`nature` is never changed: a layer says where code lives, not what a rule
is about. The output README's "Layers" table gives each layer's rules,
disagreements and questions: a layer that disagrees with most of its
rules is likely mapped wrong.

**Human domain models.** `--domain-model billing.modelith.yaml` (repeatable;
or `domain_models:` in `codetospec.yaml`, relative to `--src`) compares the
graph with a [modelith](https://github.com/stacklok/modelith) model that
people wrote, without an LLM and without changing the model. The model is
linted first: a lint error fails the run before any LLM call. The output
README then gets a **Domain model** section listing:

- model entities with no code entity: matched by name, with case and
  punctuation ignored and a regular plural accepted (`Invoice` matches the
  `invoices` table)
- code entities that no model names
- invariants that no rule states
- rules about modeled entities that state no invariant
- model actions that no rule of their entity performs, and the verbs of
  rules about modeled entities that no model action names (an EARS
  response's recorded action, first word, negation skipped: `not reopen`
  performs `reopenVisit`; a response whose action is unknown is skipped)

Invariants are matched to the rules that touch their entity by word
similarity (Jaccard ≥ 0.3, EARS keywords ignored). A pairing is a lead to
check, not a verdict, and it works only when the model and `--lang` use the
same language. When names differ, map them in the config file:

**Actors.** A rule states "the system" unless the config names the actors
it may name instead — a glossary, as Kiro specs have:

```yaml
actors:
  the scheduler: Runs the nightly jobs (cmd/scheduler).
  the notifier:
    description: Pages the owner.
    aliases: [the pager]   # other names a rule may give it
```

The map and reduce models get the names as `ALLOWED_ACTORS` (outside the
cache key: a cached rule naming an actor no longer listed states the
system). A reply naming an alias states the actor's name, without a
correction, and so does a cached rule after a rename that keeps the old
name as an alias. A name or alias a sentence cannot open with (no
article, a comma, "the system" itself), an alias that is a name, or one
that stands for two actors stops the run before any call. The output
README lists the actors no rule names; the Kiro export describes them.

```yaml
domain_models: [docs/billing.modelith.yaml]
domain_model_entities:
  billing.Ticket: PaperTicket   # model entity → code entity title or node id
```

**Writing models.** `--write-domain-model` (or `write_domain_model: true`)
writes modelith models under `<out>/models/`, never into the source tree:

- each human model, copied at its path relative to `--src`, with what the
  code adds. Human definitions, comments and order are kept. A placeholder
  definition is replaced by a draft of the entity's authored description
  when there is one. Columns the entity lacks become attributes. Single-entity ubiquitous
  rules that no invariant states become invariants.
- one proposed concepts model, `generated/concepts.modelith.yaml`, for the
  concepts no human model names: code tables, and the API entity types the
  code owns (`@key` types it declares) that no table stands for. A table
  with a NOT NULL foreign key to a single parent is `owned` by it; other
  keys are `referenced`. Types the code only extends (other services'
  concepts) and deprecated ones are named in its description, never
  defined. One model for the whole output, not one per domain: today's
  domains are code layers, and a proposal must not carry them into the
  concepts. Table entities are named in the singular (`assignments` →
  `Assignment`). An owned key that is the child's whole primary key is
  `1:0..1`. A GraphQL type implementing exactly one interface the code
  owns is its `subtypeOf`. A column whose code type is an enumeration
  takes it as its type. An entity is defined by a draft of the code's own
  documentation (a schema comment, a doc comment, a GraphQL docstring,
  opening with "Draft, from the code's documentation:") or, failing that,
  a placeholder; the README lists those placeholders as questions.
  Column comments describe the attributes. A column named like a
  foreign key elsewhere that no key declares (a document store's
  `assignment_id`) is a `column_link` question, never a relationship.
- `models/provenance.json`, which says where each field codetospec decided
  comes from (human, description, placeholder, column or rule).

Copy a model back into your repository, edit it, and pass it with
`--domain-model` next time: definitions you write are kept.

**Concepts.** With `--domain-model`, each rule whose evidence says business
is placed in a concept of the models: the entity whose table it touches or
whose columns its condition reads (`concept`, `concept_evidence`). A rule
touching several goes to their nearest common owner (an `owned`
relationship); concepts with none in common are a `concept_conflict`
question listing each with its evidence. Each placed rule then moves
into its model's context domain (named after the model's scope), listed
there under its concept; a rule a person reviewed stays where it is, and
rule ids don't change. The output README's "Concepts" section says how
many rules each context took and where they came from. Only a model
you pass with `--domain-model` moves rules: the proposal codetospec
draws from the code is shown, never applied. A model passed while it
still holds definitions codetospec wrote (placeholders or drafts) is
flagged there as unreviewed. An actor of
`codetospec.yaml` that `owns` concepts (`owns: [assignments.Assignment]`,
or a whole model by its scope) becomes the EARS subject of the rules
placed in them, the sentence rewritten from its components without an
LLM; a reviewed rule keeps its own. An owned concept no model declares
stops the run before any LLM call.

**Concepts and code.** With `--domain-model`, the output README also
compares the models with the code, from facts alone. Each pair of concepts
either converges (the model relates them and the code shows it), diverges
(the code relates them and the model doesn't: a `concept_divergence`
question with its evidence), is absent (declared and not shown), or is
unobservable (one concept has neither placed rules nor a table, so
nothing could show it). The code shows a relationship through a foreign
key between the concepts' tables, or a direct call from code one concept's
rules cite into code another's cite. It also lists how many directories
each concept's rules come from and how many concepts each directory
serves, with rule counts beside them (a large concept reaches more
directories by size alone), and how far the import graph's communities
recover the concepts (adjusted Rand index). The concept conflicts become
the fewest questions that settle them all: answering whether some
concepts share an owner settles every conflict among them. These are
descriptions, not quality scores.

## Output

```
<out>/
├── llms.txt          # navigation guide for agents
├── README.md         # summary, coverage report, package and concept maps
├── diagrams/         # packages.d2, concepts.d2, and their light and dark SVGs when drawn
├── graph.json        # whole graph, machine format
├── questions.json    # findings to review, with their ids
├── resolutions.yaml  # yours: answers to questions (never written by codetospec)
├── targets.yaml      # yours: NFR targets by rule id (never written by codetospec)
├── priorities.yaml   # yours: MoSCoW tiers by rule id (never written by codetospec)
└── nodes/
    ├── domains/<slug>.md
    ├── entities/<slug>.md
    ├── endpoints/<slug>.md
    └── rules/<domain>.<slug>.md
```

Domain `depends_on` edges are computed from import facts crossing domain
boundaries — never by the LLM. The README draws two diagrams. The
package dependencies come from the import facts alone (a Go import
resolves to its exact import path; packages of a shared tree the code
imports are drawn apart; labels drop the prefix all packages share):
the code's structure, not its business domains. The concept map draws
the concepts of the `--domain-model` models and their relationships,
each with its rules; without a model, it draws codetospec's proposal,
marked as one. The output README reports coverage: endpoints
referenced by at least one rule, entities touched, failed chunks/domains,
files without a grammar.

Each domain node says whether a missing rule means anything there:
`coverage: complete` when every chunk placed in the domain was mapped and
reduced, `coverage: partial` plus `coverage_gaps` (generated files, failed
map chunks, a failed reduce) otherwise. In a partial domain, "no rule about
refunds" proves nothing; the output README lists the gaps under **Code
without rules**. Excluded paths and files without a grammar belong to no
domain, so they never make one partial.

`llms.txt` indexes every node for an agent; each rule line carries its
citations, crosscheck verdict and grounding, grouped by domain, so an agent
knows which rules to rely on (grounded and supported, repaired or
mechanical) before opening one, and that `confidence` is the model's own
rating, not a check.

## Extractor protocol (facts v1)

An extractor is any executable configured in `codetospec.yaml` that writes
this to stdout:

```json
{"schema": "codetospec/facts/v1", "facts": [
  {"kind": "route", "id": "route.post./api/activate",
   "attrs": {"method": "POST", "path": "/api/activate", "controller": "..."},
   "source": {"path": "routes/web.php", "lines": "5-5"},
   "origin": "php", "certainty": "static"}
]}
```

```yaml
# codetospec.yaml (at the analyzed repo root)
extractors:
  - name: php
    cmd: php
    args: [extractors/php/extract.php, --root, "{src}"]
    timeout: 300s
```

`kind`: `symbol`, `route`, `table`, `module`, `import`. `certainty`:
`static` or `proved` (runtime-verified). Facts merge by id with priority
`proved` > extractor > tree-sitter, so a runtime-proved route overrides a
statically guessed one. A failing extractor is a warning, not a fatal error.
A `table` fact may carry `description`, the entity's authored description
(a struct's doc comment, a schema comment, on one line); the entity page
shows it. Also `primary_key` (columns joined by `+`), `column_descriptions`
(a JSON object, column → comment) and `stored_by` (the code type its rows
are stored as, when named otherwise): the proposed model reads them. The Go
extractor reads `.sql` files in name order as one schema, as a database
running them as migrations would: later `ALTER TABLE`, `DROP TABLE` and
renames apply, rollbacks (`.down.sql`, goose or dbmate down sections) don't.

Arguments may use `{src}` (the analyzed root) and `{lang}` (`--lang`).
Two more kinds let an extractor contribute beyond structure (contract in
`internal/extract`):

- `rule` — a business rule derived deterministically from the code. `source`
  is its exact citation; attrs `slug`, `title`, `requirement` (EARS text in
  the output language), `ears`, `nature`, `domain`. Malformed rule facts are
  dropped and counted in the output README. Valid ones become rule nodes
  with `extracted_by: <extractor>` and `crosscheck: mechanical` (never sent to
  the LLM reviewer), are listed to the map prompt as `MECHANICAL_RULES` so the
  model does not restate them, and are grounded like any rule.
  An optional attr `route` (a route fact id) links the rule to that
  endpoint (`exposed_by`); an optional attr `condition` is its condition
  in the notation above (one JSON object; one that does not parse rejects
  the fact). Its `source` may carry `"root": "<name>"`: the
  citation is then in the tree given by `--ref-root <name>=dir`, not
  `--src` — shared code the analyzed one builds on (a monorepo's `pkg/`).
  Such a rule is grounded, digested and verified against that tree, shown
  as `@<name>/path:lines`, and kept as `root:` in the frontmatter; a root
  not given is a `verify` violation and a `drift` "broken" rule. Only
  extractor rules carry a root (chunks come from `--src`).
  A rule fact may also be **inherited** from another spec: attr
  `inherited_from` (that spec's name) with its `crosscheck` verdict,
  `origin` and `confidence`. Such a rule (an LLM rule of shared code) is
  rendered `inherited_from: <spec>` — never `extracted_by` — and is not
  reviewed again by `--crosscheck`; it is grounded and digested like any.

**Shared code in a workspace.** A Go workspace whose modules build on a
shared module (districts-jobs and its `pkg/`) gets one spec per module that
includes the rules of the shared code the module uses:

- scan the shared module once, as a spec of its own;
- run the Go extractor on a module with `-shared pkg=<dir>`. It emits a
  `reach` fact for every shared declaration the module reaches: what its
  code names and, in turn, what those declarations name; a reached type
  reaches its methods; interfaces are not followed (a lower bound);
- run codetospec on the module with `--inherit pkg=<shared spec>` and
  `--ref-root pkg=<dir>`. Each rule of the shared spec with one citation in
  reached code is inherited (`inherited_from: pkg`, domain
  `shared-<domain>`, cited `@pkg/…`), keeping its verdict — while that
  verdict still describes the code: when the shared code no longer has the
  digest the shared spec stored, the rule is `unchecked` and the old verdict
  is kept as `stale_verdict`, until the shared spec is regenerated.

`scandistricts.sh pkg`, then `scandistricts.sh <module>` (or `all`), does
this for districts-jobs, into `~/spec-graphs/districts-jobs/<module>`
(`~/spec-graphs/districts` is the webapp districts service's, from
`scanwebapp.sh`).

For Khan webapp, `scanwebapp-authz.sh` lists the authorization rules of every
Go service at once (no LLM): `extractors/webapp -all` on the checkout, the Go
extractor per service, then `scripts/authzall.py` writes `authz.html` (the
authzview page), `authz.csv` and `authz.md` into `~/authz-webapp`.

An endpoint's node id is its verb and path, slugged (`endpoint.safelist-add`);
the path `/` is `root` (`endpoint.root`, `endpoint.get-root`). Routes whose
ids collide (`/login` and `/login/`) share one endpoint node citing both.
- `domain` — attr `domain` assigns the code in `source` to a domain,
  overriding the domain strategy for chunks starting there.
- `call` — attrs `callee_path` and `callee_lines`: the definition at
  `source` calls the one there. A chunk no `domain` fact places takes the
  domain all its callers in its own directory agree on, callers decided
  first (a helper of a helper follows the operation at the top);
  disagreeing callers, no caller or a call cycle leave it be. Callers in
  other directories are ignored: they use a package, whose domain stands.
  The Go extractor emits these. Optional `dispatch: interface` (on `call`
  and `test` facts): the callee implements an interface method the caller
  calls, so it may run, not must; domains and drift ignore such facts,
  test reach counts them apart.
- `reach` — the shared declaration at `source` (rooted) is reached by the
  scanned code; read by `--inherit`.
- `constant` — attrs `name` (as written in code, e.g.
  `http.StatusBadRequest`) and `value`: grounding then finds a stated `400`
  behind the constant's name.
- `doc` — attr `text`: authored documentation (e.g. a GraphQL field
  description) shown to the map prompt for the chunks overlapping `source`.
- `dependency` — attrs `service` and `operation`: the code at `source`
  calls an operation another service owns. Each service becomes a
  `service` node listing the calls, and calling domains get `depends_on`
  edges to it. Optional `as` (`service-admin` | `user`): the authority the
  call is made with; service-admin calls are marked on the service node.
- `test` — attrs `name` (`TestClose`, or `accountSuite.TestClose` for a
  testify-style suite method), `callee_path`, `callee_lines`: the test at
  `source` uses that definition. See "Which rules a test reaches".
- `executed` — attrs `executed` and `unexecuted`, comma-separated `a-b`
  spans: the lines of the file at `source` a profiled test run executed,
  and the statement lines it did not. See "What the tests executed".
- `enum`, `enum_value`, `transition` — an enumeration (attr `name`, e.g.
  `shop.Status`, citing the type), each of its values (attrs `enum` = the
  enum fact id, `name`, `value`, citing the constant), and each change of
  state the code guards (attrs `enum`, `from`, `to`: code that, while the
  value is `from`, sets it to `to`). Each enumeration becomes an `enum`
  node (`nodes/enums/`) listing its values and a transitions table
  (`transitions:` counts them). The Go extractor emits them: a named
  string or integer type with at least two constants, outside generated
  files; a transition is `x = B` inside `if x == A` (alone or in an `&&`
  chain), `case A:` of `switch x`, or `case x == A:`. An unguarded
  assignment says where a state is entered, not from where, so it is no
  transition; most real code changes state elsewhere (SQL, constructors),
  so expect few.

A `route` fact may carry `handler_path` (the handler's file): its chunks may
then cite the endpoint, without matching handler names to symbols.

## Development

```sh
make check    # lint, test, race, go mod tidy -diff, govulncheck — every module
make corpus   # re-check real rendered graphs against baselines (no LLM)
```

CI runs the same targets, one job each (`.github/workflows/ci.yml`, lint in
`lint.yaml`), plus the anarch-lint architecture gate (`anarch.json`, against
`anarch-baseline.json`; re-record the baseline in a change of its own).
The extractors and the renderer are separate Go modules, so every target
loops over the root, `extractors/{go,scip,webapp}` and `renderers/d2`.
Releases (`bin/release.sh vX.Y.Z` from a clean, pushed `main`) ship
`codetospec` and `codetospec-d2` for Linux amd64 and arm64; tree-sitter
needs cgo, so elsewhere build from source. Lint
uses the repository's `.golangci.yaml`; do not relax it. `make corpus`
re-runs grounding, verify and drift over the graphs listed in
`internal/corpus/testdata/corpus.json` and fails on any count worse than its
baseline; entries absent from the machine, or whose source moved off the
recorded commit, skip. `CODETOSPEC_CORPUS_UPDATE=1 make corpus` re-records
the baselines.

## Limitations (v0.1)

- Citations are guaranteed to resolve inside the cited chunk and file — not
  to point at the exact statement.
- Deduplication happens per domain; the same behavior surfaced in two
  domains yields two rules (the output README lists them as cross-domain
  near-duplicate candidates, it does not merge them).
- No agentic reduce, no SQLite, no MCP server. See
  [docs/05-limits.md](docs/05-limits.md) for what the method itself cannot
  guarantee.

## License

MIT
