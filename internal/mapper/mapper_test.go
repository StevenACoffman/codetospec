package mapper_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/StevenACoffman/codetospec/internal/ears"
	"github.com/StevenACoffman/codetospec/internal/llm"
	"github.com/StevenACoffman/codetospec/internal/mapper"
	"github.com/StevenACoffman/codetospec/internal/sitter"
)

// The test chunk's file and language.
const (
	chunkPath = "app/X.php"
	langPHP   = "php"
)

// The entity and endpoint ids these tests allow.
const (
	invoices = "entity.invoices"
	users    = "entity.users"
	activate = "endpoint.post-api-activate"
)

// chatFunc adapts a function to the llm.Chatter interface.
type chatFunc func(ctx context.Context, msgs []llm.Message) (string, llm.Usage, error)

func (f chatFunc) Chat(ctx context.Context, msgs []llm.Message) (string, llm.Usage, error) {
	return f(ctx, msgs)
}

func testChunk() sitter.Chunk {
	return sitter.Chunk{
		ID:        "abcdef0123456789",
		Path:      chunkPath,
		StartLine: 10,
		EndLine:   20,
		Language:  langPHP,
		Namespace: `App\X`,
		Domain:    "x",
		Content:   "class X {}",
	}
}

func newMapper(t *testing.T, chat llm.Chatter) *mapper.Mapper {
	t.Helper()
	return &mapper.Mapper{
		Log:          slog.New(slog.NewTextHandler(t.Output(), nil)),
		LLM:          chat,
		Lang:         "fr",
		Workers:      2,
		OutDir:       t.TempDir(),
		Entities:     []string{invoices},
		EndpointsFor: func(string) []string { return []string{activate} },
	}
}

const validMapReply = `{"chunk_summary": "un calcul", "rules": [{"title": "T",
"ears": {"when": "x", "shall": [{"text": "y", "action": "y"}]},
"citations": [{"path": "app/X.php", "lines": "12-15"}],
"entities": ["entity.invoices"], "endpoints": [], "nature": "business", "origin": "explicit", "confidence": 0.9}]}`

func TestMapNominal(t *testing.T) {
	calls := 0
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			calls++
			if len(msgs) != 2 || msgs[0].Role != "system" {
				t.Errorf("unexpected conversation shape: %d messages", len(msgs))
			}
			if !strings.Contains(msgs[1].Content, "FILE: app/X.php (lines 10-20)") {
				t.Errorf("user prompt missing file header:\n%s", msgs[1].Content)
			}
			return validMapReply, llm.Usage{PromptTokens: 10, CompletionTokens: 5}, nil
		}),
	)

	outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 || len(outputs) != 1 {
		t.Fatalf("calls=%d outputs=%d, want 1/1", calls, len(outputs))
	}
	if outputs[0].Failed || len(outputs[0].Rules) != 1 {
		t.Fatalf("output = %+v", outputs[0])
	}
	if _, statErr := os.Stat(filepath.Join(m.OutDir, "abcdef0123456789.json")); statErr != nil {
		t.Fatalf("map output file not written: %v", statErr)
	}
}

// TestMapDerivesText: the model writes components, slips included; the
// kind and sentence are derived, the same from a cached output, which
// stores the components only.
func TestMapDerivesText(t *testing.T) {
	calls := 0
	m := newMapper(t, chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		calls++
		return strings.ReplaceAll(
			validMapReply,
			`{"when": "x", "shall": [{"text": "y", "action": "y"}]}`,
			`{"when": "QUAND x,", "shall": [{"text": "le système doit y.", "action": "y"}]}`,
		), llm.Usage{}, nil
	}))
	const want = "QUAND x, le système doit y."
	for run := range 2 {
		outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		rule := outputs[0].Rules[0]
		if rule.Requirement != want || rule.EarsKind != ears.Event || calls != 1 {
			t.Fatalf("run %d: requirement %q, kind %q, calls %d; want %q, event, 1",
				run, rule.Requirement, rule.EarsKind, calls, want)
		}
	}
	data, err := os.ReadFile(filepath.Join(m.OutDir, "abcdef0123456789.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"requirement"`) {
		t.Errorf("cache stores the derived sentence:\n%s", data)
	}
}

// planner is the actor TestMapActors lists.
const planner = "le planificateur"

// TestMapActors: a reply naming an actor by an alias states its listed
// name, without a correction; a cached rule follows a rename that keeps
// the old name as an alias, and states the system once the glossary
// drops the actor — without a new call.
func TestMapActors(t *testing.T) {
	calls := 0
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			calls++
			if !strings.Contains(msgs[1].Content, `ALLOWED_ACTORS: ["`+planner+`"]`) {
				t.Errorf("prompt does not list the actors (names only):\n%s", msgs[1].Content)
			}
			return strings.ReplaceAll(validMapReply, `"when": "x"`,
				`"when": "x", "system": "le minuteur"`), llm.Usage{}, nil
		}),
	)
	for _, tc := range []struct {
		name   string
		actors mapper.Actors
		want   string
	}{
		{"alias in the reply", mapper.Actors{
			Names:   []string{planner},
			Aliases: map[string]string{"le minuteur": planner},
		}, "QUAND x, le planificateur doit y."},
		{"renamed", mapper.Actors{
			Names:   []string{"l'ordonnanceur"},
			Aliases: map[string]string{planner: "l'ordonnanceur"},
		}, "QUAND x, l'ordonnanceur doit y."},
		{"dropped", mapper.Actors{}, "QUAND x, le système doit y."},
	} {
		m.Actors = tc.actors
		outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
		if err != nil {
			t.Fatal(err)
		}
		if got := outputs[0].Rules[0].Requirement; got != tc.want || calls != 1 {
			t.Errorf("%s: requirement %q (calls %d), want %q", tc.name, got, calls, tc.want)
		}
	}
}

func TestMapRejectionThenCorrection(t *testing.T) {
	calls := 0
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			calls++
			if calls == 1 {
				// Citation outside the chunk bounds: must be rejected.
				return strings.ReplaceAll(validMapReply, "12-15", "1-5"), llm.Usage{}, nil
			}
			last := msgs[len(msgs)-1]
			if last.Role != "user" || !strings.HasPrefix(last.Content, "output rejected:") ||
				!strings.HasSuffix(last.Content, "resend the full corrected JSON only") {
				t.Errorf("correction message malformed: %q", last.Content)
			}
			return validMapReply, llm.Usage{}, nil
		}),
	)

	outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if outputs[0].Failed {
		t.Fatalf("output should succeed after correction: %+v", outputs[0])
	}
}

func TestMapDoubleFailureMarksChunkFailed(t *testing.T) {
	calls := 0
	m := newMapper(t, chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		calls++
		return "not json at all", llm.Usage{}, nil
	}))

	outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
	if err != nil {
		t.Fatalf("Run should continue on chunk failure, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3 (initial + 2 corrections)", calls)
	}
	if !outputs[0].Failed || outputs[0].Error == "" {
		t.Fatalf("output should be failed: %+v", outputs[0])
	}
}

func TestMapResumeSkipsCachedChunks(t *testing.T) {
	m := newMapper(t, chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		return validMapReply, llm.Usage{}, nil
	}))
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	m.LLM = chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		t.Fatal("cached chunk must not trigger an LLM call")
		return "", llm.Usage{}, nil
	})
	outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if len(outputs) != 1 || len(outputs[0].Rules) != 1 {
		t.Fatalf("cached output = %+v", outputs)
	}
}

func TestMapInjectsPreciseSymbols(t *testing.T) {
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			user := msgs[1].Content
			if !strings.Contains(user, "PRECISE_SYMBOLS") {
				t.Errorf("prompt missing PRECISE_SYMBOLS section:\n%s", user)
			}
			// The overlapping symbol is present with its span and signature.
			if !strings.Contains(user, "calculate (method) lines 12-18: func calculate() float64") {
				t.Errorf("prompt missing overlapping symbol:\n%s", user)
			}
			// A symbol outside the chunk range must not be injected.
			if strings.Contains(user, "unrelated") {
				t.Errorf("prompt injected a non-overlapping symbol:\n%s", user)
			}
			return validMapReply, llm.Usage{}, nil
		}),
	)
	m.SymbolsFor = func(path string) []mapper.SymbolContext {
		if path != chunkPath {
			return nil
		}
		return []mapper.SymbolContext{
			{
				Name:      "calculate",
				StartLine: 12,
				EndLine:   18,
				Kind:      "method",
				Signature: "func calculate() float64",
			},
			{Name: "unrelated", StartLine: 100, EndLine: 120, Kind: "method"},
		}
	}
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestMapNoSymbolsSectionWhenAbsent(t *testing.T) {
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			if strings.Contains(msgs[1].Content, "PRECISE_SYMBOLS") {
				t.Error("PRECISE_SYMBOLS must be absent when no SCIP index is provided")
			}
			return validMapReply, llm.Usage{}, nil
		}),
	)
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestMapPromptNumbersCodeLines(t *testing.T) {
	chunk := sitter.Chunk{
		ID: "n0", Path: chunkPath, StartLine: 659, EndLine: 661, Language: "php", Domain: "x",
		Content: "function a() {\n    return 1;\n}",
	}
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			user := msgs[1].Content
			// Each code line must carry its absolute number, starting at 659.
			if !strings.Contains(user, "659\tfunction a() {") ||
				!strings.Contains(user, "660\t    return 1;") ||
				!strings.Contains(user, "661\t}") {
				t.Errorf("code lines not numbered from the absolute start:\n%s", user)
			}
			if !strings.Contains(msgs[0].Content, "absolute line number") {
				t.Error("system prompt must instruct to copy the shown line numbers")
			}
			return `{"chunk_summary": "s", "rules": [{"title": "T",
"ears": {"when": "x", "shall": [{"text": "y", "action": "y"}]}, "citations": [{"path": "app/X.php", "lines": "659-661"}],
"entities": [], "endpoints": [], "nature": "business", "origin": "explicit", "confidence": 0.9}]}`, llm.Usage{}, nil
		}),
	)
	if _, err := m.Run(context.Background(), []sitter.Chunk{chunk}); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

// TestMapValidationRejectsBadValues: a reply breaking the contract is sent
// back for correction; one that never complies fails the chunk.
func TestMapValidationRejectsBadValues(t *testing.T) {
	cases := map[string]struct {
		reply   string
		wantErr string
	}{
		"no response": {
			strings.ReplaceAll(validMapReply, `[{"text": "y", "action": "y"}]`, `[]`), "ears.shall",
		},
		"unlisted actor": {
			strings.ReplaceAll(
				validMapReply,
				`"when": "x"`,
				`"when": "x", "system": "le planificateur"`,
			),
			"ALLOWED_ACTORS",
		},
		"actor without article": {
			strings.ReplaceAll(validMapReply, `"when": "x"`, `"when": "x", "system": "logiciel"`),
			"ears.system",
		},
		"two clauses in one": {
			strings.ReplaceAll(validMapReply, `"when": "x"`, `"when": "x, if z"`), "ears.when",
		},
		"foreign path": {
			strings.ReplaceAll(validMapReply, chunkPath, "other.php"), "cites path",
		},
		"unknown entity": {
			strings.ReplaceAll(
				validMapReply,
				"entity.invoices",
				"entity.ghosts",
			),
			"ALLOWED_ENTITIES",
		},
		"confidence out": {
			strings.ReplaceAll(validMapReply, "0.9", "1.7"), "confidence",
		},
		"missing citations": {
			strings.ReplaceAll(validMapReply, `[{"path": "app/X.php", "lines": "12-15"}]`, "[]"),
			"no citation",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMapper(
				t,
				chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
					return tc.reply, llm.Usage{}, nil
				}),
			)
			outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
			if err != nil {
				t.Fatal(err)
			}
			if !outputs[0].Failed || !strings.Contains(outputs[0].Error, tc.wantErr) {
				t.Errorf("output = %+v, want a failure naming %q", outputs[0], tc.wantErr)
			}
		})
	}
}

func TestMapCacheKeyedByModelAndPrompt(t *testing.T) {
	cases := map[string]struct {
		change    func(m *mapper.Mapper)
		wantCalls int
	}{
		"unchanged":   {change: func(*mapper.Mapper) {}, wantCalls: 0},
		"other model": {change: func(m *mapper.Mapper) { m.Model = "model-b" }, wantCalls: 1},
		"other lang":  {change: func(m *mapper.Mapper) { m.Lang = "en" }, wantCalls: 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMapper(
				t,
				chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
					return validMapReply, llm.Usage{}, nil
				}),
			)
			m.Model = "model-a"
			if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
				t.Fatalf("first Run: %v", err)
			}

			calls := 0
			m.LLM = chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
				calls++
				return validMapReply, llm.Usage{}, nil
			})
			tc.change(m)
			if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
				t.Fatalf("second Run: %v", err)
			}
			if calls != tc.wantCalls {
				t.Fatalf("second Run made %d LLM calls, want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestMapPromptUsesLanguageEARSTemplate(t *testing.T) {
	cases := map[string]struct {
		lang, want, notWant string
	}{
		"french":  {lang: "fr", want: "QUAND <when>", notWant: "WHEN <when>"},
		"english": {lang: "en", want: "WHEN <when>", notWant: "QUAND <when>"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var system string
			m := newMapper(
				t,
				chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
					system = msgs[0].Content
					return validMapReply, llm.Usage{}, nil
				}),
			)
			m.Lang = tc.lang
			if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if !strings.Contains(system, tc.want) || strings.Contains(system, tc.notWant) {
				t.Fatalf(
					"system prompt should contain %q and not %q:\n%s",
					tc.want,
					tc.notWant,
					system,
				)
			}
		})
	}
}

func TestMapCacheReuseTakesCurrentDomain(t *testing.T) {
	m := newMapper(t, chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		return validMapReply, llm.Usage{}, nil
	}))
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	m.LLM = chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		t.Fatal("a domain change alone must not re-map the chunk")
		return "", llm.Usage{}, nil
	})
	moved := testChunk()
	moved.Domain = "elsewhere"
	outputs, err := m.Run(context.Background(), []sitter.Chunk{moved})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if outputs[0].Domain != "elsewhere" {
		t.Fatalf("cached output domain = %q, want the chunk's current domain", outputs[0].Domain)
	}
}

func TestKeepAllowed(t *testing.T) {
	allowed := &mapper.Allowed{
		Entities:  []string{invoices, users},
		Endpoints: []string{activate},
		Actors:    mapper.Actors{Names: []string{planner}},
	}
	cases := map[string]struct {
		system, wantSystem       string
		entities, wantEntities   []string
		endpoints, wantEndpoints []string
		wantStale                mapper.Stale
	}{
		"all allowed": {
			system: planner, wantSystem: planner,
			entities: []string{invoices}, wantEntities: []string{invoices},
			endpoints: []string{activate}, wantEndpoints: []string{activate},
		},
		"no labels": {},
		"deleted entity": {
			entities:     []string{"entity.uniqueusername", users},
			wantEntities: []string{users},
			wantStale:    mapper.Stale{Labels: 1},
		},
		"deleted endpoint": {
			endpoints:     []string{"endpoint.get-old"},
			wantEndpoints: []string{},
			wantStale:     mapper.Stale{Labels: 1},
		},
		"unlisted actor": {
			system:    "le minuteur",
			wantStale: mapper.Stale{Actors: 1},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := mapper.Labels{
				EARS: &ears.Components{
					System: tc.system,
					Shall:  []ears.Response{{Text: "y", Action: "y"}},
				},
				Nature:    "business",
				Entities:  slices.Clone(tc.entities),
				Endpoints: slices.Clone(tc.endpoints),
			}
			before := mapper.Labels{
				Entities:  slices.Clone(in.Entities),
				Endpoints: slices.Clone(in.Endpoints),
			}

			got, stale := mapper.KeepAllowed(&in, allowed)
			if got.EARS.System != tc.wantSystem ||
				!slices.Equal(got.Entities, tc.wantEntities) ||
				!slices.Equal(got.Endpoints, tc.wantEndpoints) ||
				(got.Endpoints == nil) != (tc.wantEndpoints == nil) ||
				got.Nature != in.Nature || stale != tc.wantStale {
				t.Fatalf("KeepAllowed = %q %v %v %+v (nature %q), want %q %v %v %+v",
					got.EARS.System, got.Entities, got.Endpoints, stale, got.Nature,
					tc.wantSystem, tc.wantEntities, tc.wantEndpoints, tc.wantStale)
			}
			if !slices.Equal(in.Entities, before.Entities) ||
				!slices.Equal(in.Endpoints, before.Endpoints) || in.EARS.System != tc.system {
				t.Fatalf("input changed: %v %v, system %q",
					in.Entities, in.Endpoints, in.EARS.System)
			}
			again, againStale := mapper.KeepAllowed(&got, allowed)
			if againStale != (mapper.Stale{}) ||
				!slices.Equal(again.Entities, got.Entities) ||
				!slices.Equal(again.Endpoints, got.Endpoints) {
				t.Fatalf("second KeepAllowed changed %+v: %v %v",
					againStale, again.Entities, again.Endpoints)
			}
		})
	}
}

func TestMapCacheKeepsAllowedLabels(t *testing.T) {
	m := newMapper(t, chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		return strings.ReplaceAll(validMapReply, `"endpoints": []`,
			`"endpoints": ["endpoint.post-api-activate"]`), llm.Usage{}, nil
	}))
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	// The entity and the endpoint were deleted from the code: the lists,
	// outside the cache key, no longer hold them.
	m.LLM = chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		t.Fatal("a shorter list alone must not re-map the chunk")
		return "", llm.Usage{}, nil
	})
	m.Entities = nil
	m.EndpointsFor = func(string) []string { return nil }
	outputs, err := m.Run(context.Background(), []sitter.Chunk{testChunk()})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if rule := outputs[0].Rules[0]; len(rule.Entities) != 0 || len(rule.Endpoints) != 0 {
		t.Fatalf("cached rule keeps entities %v, endpoints %v; want none",
			rule.Entities, rule.Endpoints)
	}
}

// mechanicalReq is the requirement of the mechanical rules in these tests.
const mechanicalReq = "IF x, THEN y."

func TestMapPromptListsMechanicalRules(t *testing.T) {
	cases := map[string]struct {
		rule        mapper.Note
		wantSection bool
	}{
		"rule inside the chunk": {
			mapper.Note{StartLine: 12, EndLine: 14, Text: mechanicalReq},
			true,
		},
		"rule outside the chunk": {
			mapper.Note{StartLine: 40, EndLine: 41, Text: mechanicalReq},
			false,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var user string
			m := newMapper(
				t,
				chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
					user = msgs[1].Content
					return validMapReply, llm.Usage{}, nil
				}),
			)
			m.RulesFor = func(string) []mapper.Note { return []mapper.Note{tc.rule} }
			if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := strings.Contains(user, "MECHANICAL_RULES"); got != tc.wantSection {
				t.Fatalf("MECHANICAL_RULES present = %v, want %v:\n%s", got, tc.wantSection, user)
			}
		})
	}
}

// TestMapCacheKeyedByMechanicalRules: the mechanical rules shown to the model
// shape its reply, so a change to them re-maps the chunk.
func TestMapCacheKeyedByMechanicalRules(t *testing.T) {
	m := newMapper(t, chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		return validMapReply, llm.Usage{}, nil
	}))
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	calls := 0
	m.LLM = chatFunc(func(context.Context, []llm.Message) (string, llm.Usage, error) {
		calls++
		return validMapReply, llm.Usage{}, nil
	})
	m.RulesFor = func(string) []mapper.Note {
		return []mapper.Note{{StartLine: 12, EndLine: 14, Text: mechanicalReq}}
	}
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if calls != 1 {
		t.Fatalf("second Run made %d calls, want 1 (new mechanical rule in the prompt)", calls)
	}
}

func TestMapPromptShowsSchemaDocs(t *testing.T) {
	var user string
	m := newMapper(
		t,
		chatFunc(func(_ context.Context, msgs []llm.Message) (string, llm.Usage, error) {
			user = msgs[1].Content
			return validMapReply, llm.Usage{}, nil
		}),
	)
	m.DocsFor = func(string) []mapper.Note {
		return []mapper.Note{
			{
				StartLine: 11,
				EndLine:   18,
				Text:      "Mutation.addAuthEmail: attach an auth email (service admins only).",
			},
			{StartLine: 90, EndLine: 95, Text: "out of range note"},
		}
	}
	if _, err := m.Run(context.Background(), []sitter.Chunk{testChunk()}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(user, "SCHEMA_DOCS") || !strings.Contains(user, "service admins only") {
		t.Fatalf("prompt lacks the overlapping doc:\n%s", user)
	}
	if strings.Contains(user, "out of range note") {
		t.Fatalf("prompt shows a doc outside the chunk:\n%s", user)
	}
}
