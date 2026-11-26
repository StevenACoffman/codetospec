# Outstanding domain models

Models to add after `district-partnerships.modelith.yaml`, in order. The
first two are imported by the later ones, so they come first. Each item
names the webapp services and districts-jobs modules it covers, and the
finding it addresses from `../webapp_bounded_contexts.md` (webapp) or
`../districts_jobs_bounded_contexts.md` (districts-jobs).

- [ ] **Identity and accounts** (webapp `users`). Drafted in
  `identity-and-accounts.modelith.yaml`. Settled: ages vary by country (US:
  age gate 13, adulthood 18; other countries are a planned feature in active
  development); the temporary-domain check stays fail-open. Still open: two
  product decisions, on accounts with no birthdate staying under the age
  gate, and on teachers with no birthdate getting no role (see "Code
  findings"). A shared vocabulary model
  for `KhanAccount`, the age gate and linked accounts, imported by every
  other model. Settles where user roles live (webapp finding 2).
- [ ] **Teaching relationships** (webapp `coaches`). Drafted in
  `teaching-relationships.modelith.yaml`; review answers applied. Records
  current behaviour; parent links are due to be split out (see "Changes to
  existing models"). `Classroom`,
  `CoachCoacheePair`, `ParentChildPair`, `CoachRequest`, `EmailInvitation`.
  Holds the confirmed coaching rule (a student may coach a student when the
  coach is above the age gate and the coachee may change their coaches) and
  the grassroots classroom rules (no primary teacher, may have no teachers,
  owner is the founder or first teacher).
- [x] **Teacher feature access** (the `districts` `classroom_features`
  evaluator). Drafted in `teacher-feature-access.modelith.yaml`, moved out
  of Teaching relationships. Which teacher features a person gets, from
  roles, age, rostered classes, Khanmigo status and MAP scores. Kept apart
  from Khanmigo entitlement because most of its rules are not about
  Khanmigo; that model will supply its Khanmigo facts.
- [ ] **Khanmigo entitlement** (webapp `ai-guide`, `donations`, `districts`;
  districts-jobs `khanx`). Who may use Khanmigo and why (webapp finding 1).
  Gives "premium feature" in the agreement rules a precise meaning.
- [ ] **District reporting** (webapp `progress-reports`,
  `districts/reporting`; districts-jobs `admin-reports`). The report-request
  lifecycle split across both repositories, and the report-configuration
  kinds (webapp findings 5 and 7; districts-jobs findings 2 and 5).
- [ ] **Learning Paths and external test results** (webapp `assessments`,
  `districts/map_placement`, `coaches`, `progress-reports`; districts-jobs
  `pull-test-results`, `pull-demographics`, `instructional-area-gen`). MAP
  test results, placements and the instructional-area mapping (webapp
  finding 4). Ties to the KMAP offering.
- [ ] **LMS Connect and Classroom assignments** (districts-jobs
  `lms-connect`; webapp `assignments`). The synced assignment and
  submission model, and the events and fields it depends on (districts-jobs
  finding 3). Includes assigning Khan Academy content to Google
  Classroom classes, which is separate from Google Classroom roster sync
  (modelled in Teaching relationships).

## Changes to existing models

- [ ] **Partnership-tree editing** (districts-jobs `khanx`, `khanxadmin`).
  Add to `district-partnerships.modelith.yaml` as its own part of the model
  rather than a new model.
- [x] **Import shared entities into District partnerships.** Replace the
  local `KhanAccount` and `Classroom` entities with imports from the
  Identity and accounts and Teaching relationships models. This changes an
  existing model: list what moves and get agreement first. Agreed to wait
  until Identity and accounts is settled, since its two open decisions may
  change `KhanAccount`. The three purge rules on the local `KhanAccount`
  stay in District partnerships as top-level rules. Done 2026-11-25: the
  two entities are imported as `identity.KhanAccount` and
  `teaching.Classroom` (Teaching relationships already imports District
  partnerships; the two-way import lints clean), the purge rules are
  top-level invariants, and the prose names the qualified entities.
- [ ] **Separate family links from teaching relationships.** Intended
  direction: parent-child links and teacher-student connections become
  distinct concepts, matching the Family and Classroom products and
  separating personal from institutional accounts. Today one
  `CoachingRelationship` carries both types, and removal treats them
  inconsistently. Splitting `ParentLink` out of `CoachingRelationship`
  changes an existing model. Agreed: write it as a separate target-state
  model once the parent revamp's design (due February 2027) is settled,
  and keep Teaching relationships true to current code.

## Code findings to raise

Found while modelling. Not modelled as rules, because they look like gaps
rather than intent.

- Roles are recomputed only when the evidence changes, never on a
  birthday, so someone turning 13 or 18 keeps their old computed role until
  something else changes (`users/unified_roles`).
- Teacher signup asks for a birth month and year but does not require it,
  and signing up through Google, Apple or Facebook gives none. Either way
  the teacher gets no computed role (frontend
  `libs/auth/signup/src/teacher-extra-info-form.tsx`).
- The temporary-domain check doesn't lowercase the domain, ignores
  subdomains, and runs only for email signup and Microsoft sign-in
  (`users/login_data/auth_emails.go`).
- `coaches/classrooms/creation.go:113` checks `err` instead of `innerErr`.

## Housekeeping

- [ ] Commit the models, reports, context maps and analysis scripts under
  `~/Documents/agent-orange/write/` when ready.

## Later, if needed

Progress and mastery, content, recommendations, rewards and community.
These are large parts of webapp but far from the districts code, and no
current finding depends on them.
