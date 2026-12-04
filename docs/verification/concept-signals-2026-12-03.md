# Concept signals, measured before building (2026-12-03)

Seven open TODO items each asked for a signal to be found or measured
before anything was built: concept evidence from endpoints (DOMAIN_PLAN.md
recommendation 12), cruft questions (21), ownership from code paths (10),
terminology (9), termhood (IMPROVEMENTS #17), an audit facet (5), boundary
error handling (6) and lifecycle (11). This records what each measure
found and what was built from it.

## Revisions and method

- Outputs: `~/spec-graphs` after the remap of 2026-12-01 (webapp
  `64525a8f4f6`), codetospec at `e6b2791` plus the working tree.
- Each measure reads the node files, `graph.json` and `facts.json`; no
  LLM call. The scripts were throwaways; each method below is stated so it
  can be redone.

## Endpoint journeys as concept evidence (recommendation 12)

Method: an `ENTITY` endpoint (a federated entity resolver) resolves one
owned type, named in its path (`findMany<Type>By…`); its `journey` lists
the rules its handler reaches, three calls deep. For each business rule
(`nature_by_evidence: business`), count the types whose journeys reach
it.

| service     | entity types | business rules | reached by a journey | by one type | reached, touching no entity |
| ----------- | -----------: | -------------: | -------------------: | ----------: | --------------------------: |
| assignments |           20 |            981 |             86 (9 %) |          73 |                          34 |
| districts   |           20 |          1,883 |             76 (4 %) |          71 |                          37 |
| coaches     |           11 |          1,125 |             21 (2 %) |          19 |                          19 |
| users       |            2 |          1,521 |              3 (0 %) |           3 |                           3 |

- The evidence is mostly unambiguous (one type for 85–100 % of the rules
  reached), but scarce: 2–9 % of business rules, and only the last column
  gains evidence it lacks today.
- Queries and mutations name no owned type, so they give none.
- Not built: it would place at most 37 more rules in a service, and only
  once a confirmed model matches these API types. No confirmed model
  matches assignments' entities today (0 rules placed).

## Cruft (recommendation 21)

- Deprecated API types (`api_type` facts whose fields are all
  `@deprecated`): coaches' `HomepageNavigation` and `MobileNavigation`,
  none elsewhere. Declared, so precise.
- Built: a `still_needed` question per deprecated API type
  (`questions.KindStillNeeded`, `extract.DeprecatedAPITypes`). Its id
  hashes the name only: the question is about the declaration.
- Conditions with hard-coded ids or flags, by the condition variable's
  name: none holds a literal shaped like an identifier. The id-like
  variables (`kaid`, `…_id`) are comparisons between two users, which are
  access checks. Names with flag, gate or enabled match content
  moderation (`local.isFlagged`) and age gates (`isUnderAgeGate`). Not
  built: precision near zero.

## Ownership from code paths (recommendation 10)

- `ALTER TABLE … ADD CONSTRAINT … FOREIGN KEY … REFERENCES` and
  `ALTER TABLE … ADD COLUMN … REFERENCES` were already read by the Go
  extractor's `sql.go`. The TODO item said otherwise. Two replay test
  cases now pin it.
- Delete paths, assignments: 13 `delete-*` and 3 `archive-*` sqlc queries.
  `broker/delete.go` deletes an assignment's configs, student tasks and
  students, then the assignment, in one transaction: composition
  evidence. The `NOT NULL` foreign keys already state the same
  ownership for those SQL tables.
- Not built: for SQL it repeats the foreign keys. It would add something
  for Datastore kinds, whose key fields are links (`null`, never
  ownership); measure their delete paths first.

## Terminology (recommendation 9)

Domain names equal once plurals and hyphens are dropped:

| output      | groups                                                                                                          |
| ----------- | --------------------------------------------------------------------------------------------------------------- |
| assignments | `content-assignment(s)`, `writing-coach-assignment(s)`, `mastery-assignment(s)`, `course-mastery-assignment(s)` |
| admin       | `permission(s)`, `team-page` / `teampage`, `admin-log` / `adminlog`                                             |
| coaches     | `invitation(s)`, `classroom(s)`                                                                                 |
| ai-guide    | `invitation(s)`                                                                                                 |
| districts   | `district(s)`                                                                                                   |
| users       | `password(s)`                                                                                                   |

- Exact and cheap: 12 groups over 977 domains, each one concept under two
  names. Domains follow packages, so each pair is two packages.
- Not built here: one name for several concepts needs the near-synonym
  method (REVV), not this. The pairs are a question kind waiting for a
  decision on what a person does with one: rename a package, or merge
  the domains in the output.

## Termhood for concept proposals (IMPROVEMENTS #17)

Method: weirdness, the mean over an entity name's words of the log ratio
of their frequency in the service's rule texts to that in the other
outputs' rule texts.

- assignments: all 30 entities of the proposal score above 0 (specific
  to it). The least specific are still domain types
  (`CustomQuizAssignmentStudentData` 0.9).
- districts, coaches, users: 1–2 entities below 0, and they are domain
  types too (`ExternalTestCourseMapping`, `PublicClassroomInfo`,
  `UserSearchResults`).
- Not built: the proposals are built from tables and owned API types,
  which hold no infrastructure for termhood to filter.

## Audit (recommendation 5)

Entities named like change events or logs (`…ChangeEvent`, `…Log`,
`…AuditLog`, `…History`), and the rules touching them:

| output      | entities | rules touching them | of which security |
| ----------- | -------: | ------------------: | ----------------: |
| districts   |        8 |                  95 |                61 |
| assignments |        3 |                  61 |                11 |
| users       |        3 |                  43 |                11 |
| admin       |        1 |                  18 |                 2 |
| ai-guide    |        1 |                  17 |                 0 |

- A structural signal exists (a `touches` edge to an audit-like entity),
  but the entity is told by its name. 61 of districts' 95 already serve
  security, so the quality pass sees most.
- Not built: the facet needs a person's list of audit entities (a model
  attribute) rather than a name pattern.

## Boundary error handling (recommendation 6)

- Shape: an `if` trigger and every response an error return or a log
  (`return`, `propagate`, `log`, `wrap`…). It matches 210 assignments rules
  and 438 districts rules, most of them business by text and by evidence.
- A sample of 12 districts rules: about 4 are boundary handling ("IF
  retrieving the district by ID returns an error, THEN return …"). The
  rest are domain preconditions ("reject the email mismatch"), which
  recommendation 6 keeps in the concept.
- Narrowed to a trigger naming a failing call (retrieving, loading,
  publishing, unmarshaling … fails or returns an error): 30 in
  assignments, 44 in districts; a sample of 20 is all boundary handling.
- Not built: the narrow signal reads the words of the `if` clause, and
  nature evidence takes no words of a rule's text by design. The
  structural version needs the Go extractor to mark the cited code's
  error-return branches (`if err != nil { return …, err }`).

## Lifecycle (recommendation 11)

Rules whose condition reads a lifecycle field (`IsArchived`, `IsDraft`,
`DueDate`, `StartDate`, `deleted_at`, `status`…), against rules whose text
only mentions such a word:

| output      | condition on a lifecycle field | domains | text mentions |
| ----------- | -----------------------------: | ------: | ------------: |
| assignments |                            122 |      26 |           452 |
| districts   |                             95 |      25 |           518 |
| coaches     |                             27 |      12 |           290 |

- The condition is structural and spreads as the keyword count did (26
  domains in assignments), confirming the cross-cut.
- `StatusCode` (an HTTP status, 5 per service) is a false positive the
  field list must leave out.
- Not built: recommendation 11 leaves concept or facet to a person.
- Enumerations with at least two lifecycle values (draft, scheduled,
  archived…): 7 in assignments, 3 in districts.

## Limits

- One run of each output; samples read by one person.
- Name patterns (audit entities, lifecycle fields, the failing-call
  words) were chosen by reading these outputs, so they fit them.
