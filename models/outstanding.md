# Outstanding domain models

Models to add after `district-partnerships.modelith.yaml`, in order. The
first two are imported by the later ones, so they come first. Each item
names the webapp services and districts-jobs modules it covers, and the
finding it addresses from `../webapp_bounded_contexts.md` (webapp) or
`../districts_jobs_bounded_contexts.md` (districts-jobs).

- [x] **Identity and accounts** (webapp `users`). Drafted in
  `identity-and-accounts.modelith.yaml`. Settled: ages vary by country (US:
  age gate 13, adulthood 18; other countries are a planned feature in active
  development); the temporary-domain check stays fail-open; accounts with no
  birthdate staying under the age gate (and keeping their current age-gate
  state when a birthdate is cleared or updated unless the transition rules
  allow it) and non-district teachers with no birthdate getting no computed
  role (with roles recomputed when evidence changes) match the intended
  product behavior. A shared vocabulary model
  for `KhanAccount`, the age gate and linked accounts, imported by every
  other model. Settles where user roles live (webapp finding 2).
- [x] **Teaching relationships** (webapp `coaches`). Drafted in
  `teaching-relationships.modelith.yaml`; review answers applied. Records
  current behaviour; parent links are due to be split out (see "Changes to
  existing models"). `Classroom`, `CoachCoacheePair` (`CoachingRelationship`),
  `ParentLink` (derived from the parent type of a `CoachingRelationship`),
  `CoachRequest`, `EmailInvitation`. Holds the confirmed coaching rule (a
  student may coach a student when the coach is above the age gate and the
  coachee may change their coaches) and the grassroots classroom rules (no
  primary teacher, may have no teachers, owner is the founder or first
  teacher, and classless coaching relationships survive so teachers can
  re-add those students into new classrooms).
- [x] **Teacher feature access** (the `districts` `classroom_features`
  evaluator). Drafted in `teacher-feature-access.modelith.yaml`, moved out
  of Teaching relationships. Which teacher features a person gets, from
  roles, age, rostered classes, Khanmigo status and MAP scores. Kept apart
  from Khanmigo entitlement because most of its rules are not about
  Khanmigo; that model will supply its Khanmigo facts.
- [x] **Khanmigo entitlement** (webapp `ai-guide`, `donations`, `districts`;
  districts-jobs `khanx`, `roster`). Drafted in
  `khanmigo-entitlement.modelith.yaml`. Who may use Khanmigo and why (webapp
  finding 1): `Enrollment` (`AIGuideEnrollment`) reconciled from per-channel
  `AccessPlan` grants (`AIGuideAccessPlan`), `PersonalSubscription`
  (`UserPurchase` and `KhanmigoCancellationRequest`), `Invitation`
  (`AIGuideInvitation` and `AIGuideInvitationAcceptance`),
  `DistrictKhanmigoConfig` (district/school/grade precedence, include/exclude
  lists, and the 10-day teacherless-student grace period), and
  `DistrictSeatPurchase` (`OrgPurchase` seat cap and overage tracking for
  self-serve districts). Gives "premium feature" in the agreement rules a
  precise meaning and defines the personas and channel gates.
- [x] **District reporting** (webapp `progress-reports`,
  `districts/reporting`; districts-jobs `admin-reports`, `lockwatch`). Drafted
  in `district-reporting.modelith.yaml`. The report-request lifecycle split
  across both repositories (`ReportRequest` (`EphemeralRecordEvent`),
  `ReportSchedule` (`EphemeralRecordEventSchedule`), and `ReportConfig` across
  the eight `DistrictReportConfig*` kinds), together with `DistrictGoal` (`goal`,
  `target`, `target_history`), `ApprovedCourseMapping` (`course_sis_approved`,
  `unit_due_date`), and `RollupJobLock` (`RollupLock`) in `progress-reports`
  (webapp findings 5 and 7; districts-jobs findings 2 and 5).
- [x] **Learning Paths and external test results** (webapp `assessments`,
  `districts/map_placement`, `coaches`, `progress-reports`; districts-jobs
  `pull-test-results`, `pull-demographics`, `instructional-area-gen`). Drafted
  in `learning-paths.modelith.yaml`. MAP test results (`MapTestResult`),
  Interim Assessment series scores (`AssessmentStudentScore`), test blueprints,
  strands, score bands, term-grade cutoffs and course mappings
  (`LearningPathTest`, `TestStrand`, `ScoreBand`, `TermGradeBandCutoff`,
  `CourseMapping`, mirrored in `progress-reports` `map_course_strand`),
  placements, recommendations and assignment reconciliation
  (`LearningPathsPlacement`, `LearningPathsPlacementAuditLog`), teacher
  actionable insights (`LearningPathsTeacherInsight`), and NWEA OData/SFTP
  ingestion (`NweaDemographicArchive`) (webapp finding 4; districts-jobs
  findings 3 and 6). Ties to the KMAP and ASSESSMENT offerings.
- [x] **LMS Connect and Classroom assignments** (districts-jobs
  `lms-connect`; webapp `assignments`, `assign-content`; frontend Google
  Classroom share). Drafted in `lms-connect.modelith.yaml`. Platform
  assignments and student completion (`PlatformAssignment`,
  `StudentAssignmentWork`), legacy Datastore course mastery goals
  (`CourseMasteryGoal`), external LMS sync and grade passback via Clever LMS
  Connect and Ednition LMS Link (`SyncedLmsAssignment` (`AssignmentDistrictInfo`),
  `SyncedLmsSubmission` (`SubmissionDistrictInfo`), and their audit logs), and
  grassroots Google Classroom content sharing (`GoogleClassroomShare`), which is
  separate from Google Classroom roster sync (modelled in Teaching
  relationships) (districts-jobs finding 3; webapp findings 6 and 9).

## Changes to existing models

- [x] **Partnership-tree editing** (districts-jobs `khanx`, `khanxadmin`).
  Added to `district-partnerships.modelith.yaml` as its own part of the model
  rather than a new model: `PartnershipSpreadsheet` (Google Sheet generation,
  reset, cell/row validation, SHA-256 checksum checkpointing, and transactional
  tree promotion with cascading updates to `MetaDistrict`, `District`, `School`,
  `RosteredUser`, `PartnershipAdmin`, `RosteredClassroom`, AI Guide, ancestor
  CEDAR events and the AlloyDB `meta_district` table), `CountryEduOrgDataset`
  (`EduOrgDatasetDistrictInfo` synchronized from `edu_org_dataset_publications`
  by `khanxadmin`), and `KhanxRoleGrant` (Google Cloud Identity admin and
  per-country partner groups, role impersonation, and country MOA and
  grace-period overviews) (districts-jobs findings 1 and 2).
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
  `CoachingRelationship` (`CoachCoacheePair`, whose `coach_type` holds
  parent, teacher or both) carries both, and removing a coach deletes the
  whole relationship, so a parent who is also a teacher loses both types at
  once. After `ParentLink` is split out of `CoachingRelationship`, removing
  a coach will keep any `ParentLink` between the two accounts. Splitting it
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
- `districts-jobs/roster/pkg/rostering/khanmigo.go`: `ProcessKhanmigoJob` loads
  `DistrictKhanmigoGrades` into `allOnGrades`, `allOffGrades` and
  `subsetGrades` via `getKhanmigoConfig`, but never passes or uses those maps
  in `checkIfShouldBeEnrolled`—only school-level `AllOnGrades` and
  `AllOffGrades` are evaluated when a district's preference is `SUBSET`.
- `ai-guide/models/ai_guide_enrollment.go`: `SetEnableByAdmin()` preserves
  `DisabledReason` when it is `DISABLED_BY_USER`, so `ReconcileEnrollment`
  leaves a user disabled if they ever self-disabled in the past, even when a
  new `AccessPlan` is activated for them.
- `ai-guide/grassroots/activate_child.go`: `acquiredProductsIncludeChildAccounts`
  treats `writing-coach` as a product that includes child accounts (it only
  excludes `teachers-free`), and also allows any legacy `AIGuideEnrollment`
  whose `EnrollmentGroup` is not `access-plan-manager` even if the user's only
  active access plan is `teachers-free`.
- `ai-guide/invitations/invitation.go`: `EnrollViaInvitation` checks
  `if userAge != 0 && userAge < 18`, allowing an account with no birthdate on
  file (`userAge == 0`) to redeem an adult-only invitation based on
  self-attestation alone.
- `ai-guide/resolvers/activate_teacher_tools.go`: `ActivateTeacherTools` is
  defined on `*Resolver` rather than `*mutationResolver` and has a TODO noting
  that it lacks an `acl.IsLoggedIn` check.
- `districts-jobs/admin-reports/pkg/logic/report_scheduler.go`:
  `triggerActiveSchedules` queries running `EphemeralRecordEvent` entities with
  `.FilterField("status", "=", int(models.RunningStatus))`, but the Datastore
  property on `EphemeralRecordEvent` is `"ephemeral_status"`, so
  `runningEphemeralRecords` is always empty and the concurrency cap
  (`availableSlots`) ignores currently running report jobs.
- `districts-jobs/admin-reports/pkg/logic/report_scheduler.go`:
  `MinAllowedInterval` is `24 * time.Hour`, but the `TooFrequent` failure reason
  returned when a schedule's interval is shorter than `MinAllowedInterval` says
  `"Schedule frequency must be a minimum of 7 days"`.
- `districts-jobs/lockwatch/main.go`: an `if len(locks) == 0` early return on
  line 102 makes the second `if len(locks) == 0` Slack alert block on line 110
  unreachable dead code.
- `districts/rostering/learning_paths.go`: `UpdateLearningPathsPlacementsDueDate`
  saves per-test due dates in `ClassroomDistrictInfo.LearningPathsTestDueDates`,
  but `GetLearningPathsTestDueDate` ignores `cdi.LearningPathsTestDueDates` and
  always returns `district.SchoolYearEnd` (or `district.SchoolYearDates`'s next
  start date).
- `districts/rostering/learning_paths.go`: `UpsertLearningPathPlacements`
  soft-deletes a student's active MAP placements on other MAP tests
  (`placementsToSoftDelete`) without writing `LearningPathsPlacementAuditLog`
  (`SOFT_DELETION`) entries for them.
- `districts/models/external_test_term_grade_band_score.go`: `Intersects` uses
  strict `After` and `Before` comparisons against `TermStartDate` and
  `TermEndDate` rather than inclusive bounds.
- `progress-reports/queries/district/map_course_strand.sql` and
  `progress-reports/district/learning_paths.go`: `GetCoursesForStrandAndBands`
  filters with `WHERE (@all_strands::bool OR (strand_id = @strand_id or test_id = @test_id or test_type = @test_type))`,
  so passing a non-empty `testType` returns all rows of that `test_type` across
  every strand and test; because `band_id` values are shared across all strands
  of a test, filtering in Go only by `band_id`/`score` returns courses from
  every strand of the test rather than only the requested `StrandKey`. In
  addition, `if strandKey == "" || ...` in `CoursesForLearningPathsStrandAndBands`
  skips `bands` filtering altogether when `strandKey` is empty.
- `districts-jobs/pull-test-results/cmd/publish.go`: `Publish` calls
  `gcp.GetActiveMapDistricts(ctx, datastoreClient, isTest, isSingle)`, passing
  `isSingle` instead of the `force` flag as the fourth parameter (`force bool`),
  so `publish --district=all --force` ignores `--force` while
  `publish --district=<id>` always forces even when `--force` is false.
- `districts-jobs/pull-test-results/cmd/pull-topic.go`: `receiveMessage` logs an
  invalid HMAC signature (`signature != expectedSignature`) without returning or
  acking/nacking, and on protobuf unmarshal error calls `msg.Ack()` without
  returning, proceeding in both cases to launch a Kubernetes Job.
- `districts-jobs/lms-connect/pkg/sync/assignment_handler.go`:
  `updateAssignmentInLMS` checks `if err == nil` instead of `if err != nil`
  after `getAssigneeProviderIDs`, so when resolving student provider IDs succeeds
  (`err == nil`), it falls into the error branch (`else if len(studentKaids) == 0`)
  or overwrites `assigneeIDs = nil`, syncing targeted `individual` assignments to
  the external LMS with `AssigneeIDs = nil` (all students in the LMS class) on
  update unless `getAssigneeProviderIDs` returns an error.
- `districts-jobs/lms-connect/pkg/sync/assignment_handler.go`:
  `syncSubmissionsForAssignment` checks `len(existingSubmissions) == 0 && len(eventStudentKaids) <= 0`
  before loading `existingSubmissions` from Datastore, so `existingSubmissions`
  is always empty at that check and an assignment updated to have zero students
  returns early without deleting existing `SubmissionDistrictInfo` rows.
- `districts-jobs/lms-connect/pkg/sync/submission_handler.go`: when
  `GetSubmissionDistrictInfo` returns a non-NotFound Datastore error, the error
  is logged and execution continues with `sdi == nil` to `createSubmissionInLMS`,
  risking duplicate LMS submission creation on transient Datastore read failures.
- `assignments/lms-connect/publish_active_assignments_in_classroom.go`:
  `PublishActiveAssignmentsInClassroom` skips assignments only when
  `len(studentData) > maxStudentsAllowedInClassroom` (`200`), without skipping
  assignments that have zero assigned students (`len(studentData) == 0`), even
  though the surrounding comment and log message state `"Skipping assignment with
  zero or more than 200 students"`.
- `assignments/all_assignments/complete.go`: `CompleteWritingCoachAssignment`
  does not return after appending a `missingEssaySessionError` when
  `studentData.TimeStarted.IsZero() || studentData.EssaySessionID == nil`, so a
  completion call on an unstarted Writing Coach assignment both returns a
  validation error and proceeds to mark `TimeCompleted` and publish a
  submission event.
- `assignments/content_assignments/updating.go`: `UpdateAssignments` updates the
  parent `assignments` table (`db.UpdateBaseAssignments`) outside the
  `db.RunReadWriteTransaction` that updates `content_assignments` and
  `assignment_students`, so a failure in the transaction leaves the base
  assignment row modified without rolling back.
- `districts-jobs/khanx/backend/ptree/diffTree.go`: `computeDistrictTransition`
  initializes `nextState` with `RosterSource = RosterSourceTeacherDirected` and
  `CleverID = ""`, and only restores `CleverID = inputD.CleverID` and
  `RosterSource = RosterSourceClever` when `previousState == nil` or
  `previousState.CleverID == ""`; re-promoting an already-centralized Clever
  district (`previousState.CleverID != ""` and `inputD.CleverID != ""`) matches
  neither branch, wiping `CleverID` to `""` and resetting `RosterSource` to
  `TEACHER_DIRECTED`.
- `districts-jobs/khanx/backend/partnershipSpreadsheet/validator.go`: in
  `Validate`, the row column loop chains `hasHeaderCleverId` and
  `!hasHeaderCleverId` with `else if` (so `schoolId` and `schoolName` are never
  read when a `"clever id"` header exists, and a row ending right after
  `schoolName` skips the `languageCode` branch), and the level-4 name check
  tests `ps.hasHeaderLevel3Id` instead of `ps.hasHeaderLevel4Id`.
- `districts-jobs/khanx/backend/partnershipSpreadsheet/generate.go`:
  `getPartnershipTreeForSpreadsheet` only iterates over `schoolsByRosterID` when
  `rootNodeLevelHeight > 1`, omitting any `District` (including a Clever or
  newly created district) that currently has zero `School` records in Datastore,
  so resetting and promoting the spreadsheet soft-deletes school-less districts.
- `districts-jobs/khanx/backend/util/sheets.go`: `ReadSpreadsheet` calls
  `log.Fatalf` when `Spreadsheets.Values.Get(...).Do()` returns an error,
  terminating the entire `khanx` backend process on a Google Sheets API error
  instead of returning the error.

## Housekeeping

- [x] Commit the models, reports, context maps and analysis scripts under
  `~/Documents/agent-orange/write/`. Done 2026-12-01.

## Later, if needed

Progress and mastery, content, recommendations, rewards and community.
These are large parts of webapp but far from the districts code, and no
current finding depends on them.
