# The grounded and proven drops of the 2026-12-01 remap

The remap of 2026-12-01 (`remap-2026-12-01.md`) left rules up 2.0 % but
grounded down 1.9 % and proven down 2.6 %, mostly in assignments
(grounded 434 → 401) and districts (714 → 682). This splits the drop by
what happened to each rule. It found that webapp stopped being recognized
as checking secrets, which lost 35 extractor rules, and fixed it.

## Revisions and method

- Outputs: `~/spec-graphs.before-remap-2026-12-01` (the snapshot, webapp
  `c55b04b0090`) and `~/spec-graphs` (webapp `64525a8f4f6`).
- Rules are matched by id. `graph.MatchRules` keeps an id across runs
  when the requirement or the citations match, so a kept id is the same
  rule. Each rule's `grounding`, `crosscheck`, `nature` and digest are read
  from its node file. Proven means grounded with a supported, repaired or
  mechanical verdict, as the corpus counts it.
- No LLM call. The script was a throwaway; the counts follow from the
  node files with the definitions above.

## Where the drop comes from

| output      | kept rules: grounded lost / gained | removed, grounded | added, grounded | grounded share, removed → added |
| ----------- | ---------------------------------- | ----------------: | --------------: | ------------------------------- |
| assignments | 0 / 3                              |                87 |              51 | 17.6 % → 10.2 %                 |
| districts   | 7 / 6                              |               136 |             105 | 14.5 % → 10.2 %                 |

- Kept rules lose almost no grounding. The 7 in districts were all
  reworded, five of them on changed code.
- The drop is turnover: about a fifth of each output's rules were
  replaced (assignments 493 removed and 500 added, districts 936 and
  1,031), and the new rules are grounded less often.
- Grounding only applies to a rule that states a number or quoted string.
  The new rules are not ungrounded (1–2 each), they are `unchecked`: they
  state fewer values.

By kind of rule:

| output      | kind      | removed: n, grounded | added: n, grounded |
| ----------- | --------- | -------------------- | ------------------ |
| assignments | LLM       | 325, 9.8 %           | 332, 6.3 %         |
| assignments | inherited | 149, 24.8 %          | 167, 18.0 %        |
| assignments | extractor | 19, 94.7 %           | 1, 0 %             |
| districts   | LLM       | 770, 10.6 %          | 853, 7.5 %         |
| districts   | inherited | 145, 24.1 %          | 161, 16.1 %        |
| districts   | extractor | 21, 90.5 %           | 17, 88.2 %         |

- Extractor rules are nearly always grounded, so losing them weighs the
  most: assignments lost 19 and gained 1.
- New LLM and inherited rules state values less often than the ones they
  replace: about 3 to 7 points lower in each.

## The extractor rules: a secret read webapp changed

Of assignments' 19 lost extractor rules, the guards of the deleted
`Classroom.assignmentsPageV2` (webapp `77c27bc4546`) are gone with their
code. In districts, 8 of the 21 come back under another id, after moving
to another domain (`Mutation.clearKADEmailRun` is now in `emails`).

The 6 pubsub guards of assignments (`IF
pubsub.DecodeAndValidatePushMsg(ctx, r) fails, THEN …`) are gone though
their code is unchanged. The cause:

- The webapp extractor recognizes an authenticator by its reading a
  secret, `ctx.Secrets().Get(…)` or `secrets.Validate(…)`, itself or
  through one function of its package (`extractors/webapp/authn.go`).
- webapp `b8a2b80e6d7` (2026-11-30, secret rotation) changed both:
  secrets are read with `ctx.Secrets().GetCandidates(…)`, and
  `DecodeAndValidatePushMsg` now reaches it two calls down
  (`DecodeAndValidatePushMsgWithMetadata` → `isValidSignature`).
- So no pubsub push check was recognized anywhere, and every guard on it
  was dropped without a warning.

Fixed: `readsSecret` accepts `GetCandidates`, and `secretReaders` follows
a package's own calls to any depth. The testdata's pubsub package now
mirrors webapp's new chain, which fails the gateway golden without the
fix. The webapp extractor's rules on today's webapp:

| service         | before the fix | after |
| --------------- | -------------: | ----: |
| assignments     |            224 |   230 |
| districts       |            497 |   509 |
| users           |            360 |   364 |
| coaches         |            310 |   323 |
| admin           |            106 |   106 |
| ai-guide        |            341 |   341 |
| graphql-gateway |             30 |    30 |

The outputs get them back on their next run. The rule facts enter the map
prompt as text in `MECHANICAL_RULES`, outside the cache key, so nothing
is re-mapped.

## What is left unexplained

- Why new LLM and inherited rules state fewer values. The nature shift of
  `remap-2026-12-01.md` (December replies label fewer rules business) is
  a candidate, but it points the other way. LLM technical rules are
  grounded about twice as often as business ones (today's districts
  13.2 % against 6.4 %, assignments 10.8 % against 5.8 %), so more
  technical rules would raise grounding. The shift alone doesn't explain
  the drop. A rerun of the old chunks, which costs a
  full map, would separate the replies' date from the code change.

## Limits

- Two outputs. The others moved less (the corpus diff of `8875702`).
- Rule identity rests on `MatchRules`; a reworded rule on moved code may
  count as removed and added.
