# Architecture

Implementation design for `establish-ai`. Read `idea.md` first for the product intent.

---

## 1. Design rules

Four rules drive every decision below. Where a choice looks over-engineered, it is paying one of these.

| Rule | How it is enforced |
|---|---|
| **Zero maintenance** | Go, static binary, ≤4 pinned + vendored dependencies, no runtime, no network, no auto-update. |
| **Scalable by data, not code** | Adding a template, an axis, or an output file is a YAML/filesystem change. Code changes only for genuinely new *kinds* of behaviour. |
| **One responsibility per file/function** | Every package has a one-sentence purpose. Every file has one type or one job. |
| **DRY** | One mechanism per concept. Preview and apply share a single code path. Fragments, prompts, and docs all use the same three verbs. |

The single most important structural decision: **the pipeline is a pure function producing a `Plan`
value, and only one package writes to disk.** Preview, dry-run, and apply are the same computation;
they differ only in whether the last stage runs.

---

## 2. Stack and dependency budget

| Concern | Choice | Why |
|---|---|---|
| Language | Go 1.23 | Single static binary; `go:embed` for templates; stdlib covers files, templates, testing. |
| TUI | `bubbletea` v1.2.4 + `lipgloss` v1.0.0 | Elm-style `Model`/`Update`/`View` — screens are pure functions, testable without a terminal. |
| Manifests | `gopkg.in/yaml.v3` v3.0.1 | Human-authorable manifests. YAML is authored by hand far more than it is parsed. |
| Everything else | stdlib | `text/template`, `io/fs`, `embed`, `path/filepath`, `testing`. |

**Dependency policy.** Three direct dependencies, hard cap of four. All pinned in `go.mod` and
committed under `vendor/`, so `go build -mod=vendor` works on a machine that has never seen the
internet, in five years, unchanged. No dependency is permitted in `internal/` packages other than
`tui` and the manifest parser — the core pipeline is stdlib-only.

**Offline enforcement.** A test asserts the import graph contains no networking package:

```go
// internal/policy/offline_test.go — fails the build if a net import ever appears
func TestBinaryHasNoNetworkImports(t *testing.T) {
    deps := goListDeps("./cmd/establish-ai") // go list -deps ./cmd/establish-ai
    for _, banned := range []string{"net", "net/http", "net/url", "os/exec"} {
        assert.NotContains(t, deps, banned)
    }
}
```

`os/exec` is banned alongside the network packages: the tool writes files and does nothing else.

TUI libraries occasionally pull one of these in transitively for terminal capability detection. If
that happens, the fix is an explicit allowlist in this test naming the offending package *and the
dependency that pulls it in* — never a blanket exemption. A surprise here is information, not an
obstacle: it is the signal to reconsider the dependency.

---

## 3. Core model

Five types carry the whole system. They are defined once and flow through every stage.

```go
// internal/axis — one rating dimension
type Axis struct {
    ID      string // "frontend"
    Label   string // "Frontend polish"
    Help    string
    Default int    // 0..10, defaults to 5
}

// internal/module — one template unit, parsed from module.yaml
type Module struct {
    ID          string
    Name        string
    Description string
    When        expr.Node // parsed condition; nil means "always"
    Priority    int       // ordering; ties broken by ID for determinism
    Requires    []string  // module IDs that must also match
    Conflicts   []string  // module IDs that must not match
    Copy        []CopyRule
    Render      []RenderRule
    Fragments   []FragmentRule
    Root        fs.FS     // payload files, rooted at the module directory
}

// internal/rating — the user's answers
type Ratings map[string]int // axis ID -> 0..10

// internal/choice — the answers a rating cannot express
type Choice struct {
    ID     string
    Label  string
    Kind   Kind     // bool | enum | multi
    Values []string // enum and multi
}
type Selections map[string]any // choice ID -> bool | string | []string

// internal/plan — the fully resolved, inspectable output
type Plan struct {
    Target  string
    Modules []string // matched module IDs, in application order
    Actions []Action
}

type Action struct {
    Path   string  // repo-relative target path
    Source Source  // how to produce the bytes
    Status Status  // Create | SkipExisting | Overwrite | Conflict
    Owners []string // module IDs contributing to this path
}
```

`Source` is the extension point that keeps `apply` from ever growing:

```go
type Source interface {
    Content(ctx render.Context) ([]byte, error)
}
```

with four implementations today — `LiteralSource` (verbatim bytes), `TemplateSource`
(`text/template`), `AssembledSource` (a base document plus ordered fragments), and
`MergedJSONSource` (settings deep-merged from every module). A future output kind is a new `Source`,
and no other file changes. `MergedJSONSource` is what that extension point looked like when it was
finally used: JSON objects do not concatenate, so settings could not reuse the fragment mechanism.

---

## 4. The pipeline

```
                    embedded FS ──┐
                                  ├─► [registry] ─► Registry{Axes, Modules}
              overlay directory ──┘                        │
                                                           ▼
   Ratings (TUI / profile / replay) ──────────► [selection] ─► []Module
                                                           │
                                                           ▼
                                              [plan.Build] ─► Plan   ← pure, no I/O
                                                           │
                                          ┌────────────────┴────────────────┐
                                          ▼                                 ▼
                              [tui preview / --dry-run]              [plan.Validate]
                                   render the Plan                          │
                                                                            ▼
                                                                       [apply] ─► disk
```

Stages 1–3 are pure and deterministic: same registry + same ratings ⇒ byte-identical plan. Stage 4
(`Validate`) is the only read of the target directory. Stage 5 (`apply`) is the only write.

### 4.1 Registry load

`registry.Load(embedded fs.FS, overlayDir string) (*Registry, error)`

1. Parse `axes.yaml` from the embedded FS.
2. Walk embedded `templates/*/module.yaml`; parse each into a `Module`.
3. If the overlay directory exists (`$ESTABLISH_AI_TEMPLATES`, else `~/.config/establish-ai/templates`),
   walk it the same way.
4. **Merge by ID: an overlay module with the same ID replaces the embedded one entirely.** No partial
   merging — a template is understood by reading one directory, never two.
5. Overlay `axes.yaml`, if present, appends axes (and may override defaults by ID).
6. Validate the whole registry (§4.6) and fail loudly on any problem.

Overlay-replaces-embedded is deliberate: it makes "customise the shipped `core` template" a
copy-then-edit operation with no inheritance rules to reason about.

### 4.2 Condition evaluation — `internal/expr`

A frozen micro-language, ~200 lines across three files, no dependency:

```
expr       := or
or         := and ( "or" and )*
and        := unary ( "and" unary )*
unary      := "not" unary | primary
primary    := "(" expr ")" | comparison
comparison := IDENT ( ">=" | "<=" | ">" | "<" | "==" | "!=" ) NUMBER
            | IDENT ( "==" | "!=" ) STRING
            | STRING "in" IDENT
            | IDENT
```

Identifiers are axis or choice IDs. Examples: `frontend >= 6`, `workflow == "superpowers"`,
`"postgres" in datastores`, `docs_exist`, `not (frontend < 3)`.

Evaluation goes through an `Env` interface (`Number`, `String`, `Bool`, `Has`) so ratings and
choices reach a condition by one path and cannot drift apart. Identifier *types* are checked at
registry load: comparing a bool choice against a number is an error there, not a condition that
silently reads false and never matches.

Deliberately not a general expression language. It cannot call functions, index, or produce anything
but a bool. That is what makes it safe to freeze and forget. Unknown identifiers are caught at
registry-load time by checking every parsed condition's identifiers against the axis set — so a typo
in a manifest is a startup error, never a silently-never-matching template.

Files: `lexer.go` (text → tokens), `parser.go` (tokens → AST), `eval.go` (AST + Ratings → bool),
`idents.go` (AST → identifier set, for validation).

### 4.3 Selection — `internal/selection`

`Resolve(mods []module.Module, env expr.Env) ([]Module, error)`

1. Keep every module whose `When` evaluates true (nil condition ⇒ always).
2. Pull in `Requires` transitively; error if a required ID is unknown.
3. Error if any two selected modules list each other in `Conflicts`.
4. Sort by `(Priority asc, ID asc)`.

Deterministic ordering matters: it is what makes fragment assembly and the preview stable.

### 4.4 Plan building — `internal/plan`

`Build(mods []Module, meta render.Context) (Plan, error)` — pure, touches no filesystem.

For each module in order, expand its three verbs:

| Verb | Produces | Source impl |
|---|---|---|
| `copy` | one action per file (directories walked recursively) | `LiteralSource` |
| `render` | one action, run through `text/template` | `TemplateSource` |
| `fragment` | a *contribution* to a shared target path, optionally to one named section | `AssembledSource` |
| `settings` | a JSON object merged into `.claude/settings.json` | `MergedJSONSource` |
| `enables` | a Claude Code plugin, copied or declared per the generated skills manifest | `LiteralSource` or `MergedJSONSource` |

Fragments are grouped by target path and sorted by `(order, module priority, module ID)`, then
collapsed into a single `AssembledSource` per path.

**`copy` and `render` are separate on purpose.** Skills and config files frequently contain `{{ }}`
that must survive verbatim; running everything through the template engine would corrupt them.
Opt-in templating is the safe default.

**`PROMPTS.md` is not a special case.** It is an ordinary fragment target. So are `CLAUDE.md`,
`docs/decisions.md`, and anything else composed from multiple modules. One mechanism, no per-file
code. This is the main DRY win in the design.

Conflict detection: two `copy`/`render` actions targeting the same path is a `Conflict` status — the
plan is still built and shown, but `apply` refuses. Fragments targeting the same path is the normal,
intended case.

### 4.5 Validation and apply

`plan.Validate(p *Plan, force bool) error` stats each target path and sets `Status`:

- path free → `Create`
- path exists, `force` off → `SkipExisting`
- path exists, `force` on → `Overwrite`
- two owners claiming a non-fragment path → `Conflict` (hard error)

`apply.Execute(p *Plan, target string) (Result, error)` writes with a staged commit:

1. Materialise every action into a sibling temp directory (`.establish-ai-staging-*`).
2. If every action succeeded, move files into place.
3. Remove the staging directory.

A failure halfway through leaves the target untouched. On success, `.establish-ai.yaml` is written last,
recording axes, ratings, matched module IDs, and the binary version.

`apply` is roughly thirty lines and is designed never to grow — new behaviour arrives as new `Source`
implementations, not new branches here.

### 4.6 Registry validation

`--validate` runs the same checks the loader runs, and exits. Checked: unique module IDs; conditions
parse; every identifier is a known axis; `requires`/`conflicts` reference real IDs; every `copy`,
`render`, and `fragment` source path exists inside the module; every `render` template parses; no
target path escapes the project root (`..`, absolute paths rejected).

---

## 5. Template authoring

A module is one directory. This is the entire contract.

```
~/.config/establish-ai/templates/auth/
├── module.yaml
├── fragments/
│   ├── claude-auth.md
│   └── prompt-auth.md
├── skills/
│   └── auth-flows/
│       └── SKILL.md
└── docs/
    └── auth-notes.md.tmpl
```

```yaml
# module.yaml
id: auth
name: Authentication
description: Sign-in flows, session handling, and the skills to build them.
when: auth >= 4
priority: 400

requires: [core]

copy:
  - source: skills/auth-flows
    target: .claude/skills/auth-flows

render:
  - source: docs/auth-notes.md.tmpl
    target: docs/auth-notes.md

fragments:
  - target: CLAUDE.md
    source: fragments/claude-auth.md
    order: 400
  - target: PROMPTS.md
    source: fragments/prompt-auth.md
    order: 40
```

### Template render context

Fixed, small, and documented — templates get exactly this and nothing more:

```go
type Context struct {
    ProjectName string         // directory base name, editable in the TUI
    Target      string         // absolute target directory
    Ratings     map[string]int // axis ID -> value
    Modules     []string       // matched module IDs
    Date        string         // YYYY-MM-DD
    Version     string         // establish-ai version
}
```

Usage: `{{ .ProjectName }}`, `{{ if ge (index .Ratings "frontend") 6 }}…{{ end }}`.

### Shipped default modules

`core` (always; base `CLAUDE.md`, `.gitignore`, `docs/` skeleton, base prompts), `web-frontend`,
`backend`, `auth`, `data`, `cli-tool`, `library`. These are content, not code — the binary works
identically with all of them deleted and replaced.

---

## 6. TUI

Bubble Tea, four screens, one file each. A screen is a small interface so adding one is additive:

```go
type Screen interface {
    Update(tea.Msg) (Screen, tea.Cmd) // returns the next screen (possibly itself)
    View(width, height int) string
    Title() string
}
```

| File | Screen | Responsibility |
|---|---|---|
| `tui/app.go` | — | Routing between screens, global keys (`ctrl+c`, `esc`), window sizing. |
| `tui/screen_project.go` | Project | Name and target directory. Pre-filled from `cwd`. |
| `tui/screen_ratings.go` | Ratings | One selector per axis over its derived levels, generated from `Registry.Axes`. |
| `tui/screen_choices.go` | Choices | Bool, enum, and multi choices, paged by their declared group. |
| `tui/layout.go` | — | Two-column split, wrapping, and overflow truncation. |
| `tui/screenshot.go` | — | Renders screens to text so layout is testable without a terminal. |
| `tui/screen_preview.go` | Preview | Renders the `Plan` as a status-coloured file tree. |
| `tui/screen_result.go` | Result | What was written, what was skipped, what to do next. |
| `tui/theme.go` | — | All lipgloss styles. The only file with colours in it. |
| `tui/planview.go` | — | `Plan` → string. Shared by the preview screen and `--dry-run`. |

The ratings screen contains **no knowledge of any specific axis.** It iterates `Registry.Axes`. Adding
"observability" as an axis is a three-line YAML edit and requires no recompile of anything but the
embedded defaults.

`planview.go` is what makes preview and `--dry-run` the same code. `--dry-run` builds the plan,
validates it, prints `planview.Render(plan)`, and exits — sharing every line with the TUI pane except
colour.

Because Bubble Tea models are pure, screens are tested by feeding `tea.KeyMsg` values and asserting on
the returned model. No terminal, no snapshots, no flakiness.

---

## 7. CLI surface

```
establish-ai [dir]              interactive; dir defaults to cwd
  --profile <name>           non-interactive, from ~/.config/establish-ai/profiles/<name>.yaml
  --replay <path>            non-interactive, from an existing project's .establish-ai.yaml
  --save-profile <name>      write the run's ratings as a named profile
  --dry-run                  build, validate, print the plan; write nothing
  --force                    overwrite existing files instead of skipping
  --templates <dir>          override the overlay directory
  --validate                 validate the registry and exit
  --version
```

Exit codes: `0` success · `1` usage error · `2` registry invalid · `3` plan conflict · `4` write
failure · `130` user cancelled.

`cmd/establish-ai/main.go` parses flags, wires packages, maps errors to exit codes, and contains no
business logic.

---

## 8. Package layout

Each package has exactly one reason to change.

```
cmd/establish-ai/main.go        Flag parsing and exit codes. No logic.
cmd/establish-ai/run.go         Command flows: interactive, headless, dry-run, validate.
embed.go                     go:embed of templates/ (module root; go:embed cannot reach upward).

internal/axis/               Axis and Ratings types; parse axes.yaml; merge/normalise.
internal/choice/             Choice and Selections types; parse choices.yaml; merge/normalise.
internal/skills/             Reads the generated record of which plugins ship skill files.
internal/doctor/             Compares a project with this machine's assistant settings.
internal/module/             Module manifest type; parse + structurally validate module.yaml.
internal/registry/           Merge embedded + overlay into a validated Registry.
internal/expr/               Condition language: lexer, parser, eval, ident extraction.
internal/selection/          Ratings + Registry -> ordered []Module.
internal/render/             Render Context; text/template execution and parse-checking.
internal/assemble/           Ordered fragments -> single byte stream.
internal/plan/               Action/Source/Status types; Build (pure); Validate (reads target).
internal/apply/              Plan -> filesystem, via staged commit.
internal/session/            One run's state; the shared driver for both entry points.
internal/planview/           Plan -> text. Shared by --dry-run and the preview pane.
internal/profile/            Read/write .establish-ai.yaml and named profiles.
internal/safepath/           Path containment. Every generated path passes through it.
internal/yamlstrict/         Strict YAML decoding for all manifests.
internal/buildinfo/          Version and command name.
internal/policy/             Offline/no-exec import-graph assertion (test-only, no prod code).
internal/tui/                Screens and theme.

templates/                   Embedded default registry. Content, not code.
docs/                        idea.md, architecture.md.
```

Dependency direction is strictly downward: `tui` → `session` → `plan` → `selection` →
`expr`/`module` → `axis`. Nothing imports `tui`; nothing below `plan` knows a filesystem target
exists.

Three packages were added during implementation and are worth naming:

- **`session`** is the shared driver. Without it, the wizard and the flag-driven path would each
  assemble the pipeline themselves and could drift. Both now call `session.Plan()` and
  `session.Apply()`.
- **`planview`** was pulled out of `tui` so `--dry-run` renders a plan without linking the terminal
  UI, and so the two renderings cannot disagree. `tui` supplies a `Styler` to add colour.
- **`safepath`** exists because target paths come from hand-edited manifests, which makes them
  untrusted input. Concentrating containment in one tested package is what makes that defensible.

`Ratings` lives in `axis` rather than a package of its own — a rating is a value of an axis, and the
extra package earned nothing.

---

## 9. Extending it

The scalability claim, made concrete. Left column is the overwhelmingly common case.

| To add… | Do this | Code changed |
|---|---|---|
| A new template / skill bundle | Create a directory with `module.yaml` in the overlay dir | none |
| A new rating axis | Add an entry to `axes.yaml`, and a module that references it | none |
| A new choice, or a value for one | Add it to `choices.yaml`, and a module that tests it | none |
| A new enabled plugin | Add it to a module's `enables`, run `make vendor-skills` | none |
| A new settings key | Add it to a module's `settings` block | none |
| A new file in an existing template | Add a `copy`/`render`/`fragment` entry | none |
| A new composed file (e.g. `AGENTS.md`) | Point fragments at that target | none |
| A saved project shape | `--save-profile` | none |
| A new *kind* of output | Implement `Source`; register in `plan.Build` | 1 new file + 1 line |
| A new condition operator | `internal/expr` only | 1 package |
| A new wizard screen | New `screen_*.go` + one line in `app.go` | 1 new file + 1 line |

---

## 10. Testing

Testing is deliberately concentrated on the places where a defect is silent or destructive. Coverage
elsewhere is left to manual verification rather than written speculatively.

**Written:**

| Layer | Approach |
|---|---|
| `safepath` | Traversal, absolute paths, NUL bytes, containment after join. The security boundary. |
| `expr` | Table tests per operator, precedence, malformed input, plus a `FuzzParse` target. |
| `apply` | Temp directories: create, skip-existing, force-overwrite, conflict refusal, and mid-write failure leaving the target clean. |
| `session` | End-to-end against the real embedded templates: default scaffold, template substitution, ratings changing selection, and a re-run being a no-op. |
| `policy` | Import-graph test banning `net`, `net/http`, `net/url`, `os/exec`. |
| `expr` (choices) | Each new production, type mismatches, and a String round trip. |
| `registry` | Derived levels, inert axes and choice values, labels for unreachable levels. |
| `plan` | JSON merge: recursion, array union, identical scalars collapsing, differing scalars conflicting, byte stability. |
| `assemble` | Section append and replace, unknown sections, order following the base. |
| `session` | `docs_exist` both ways, multi-choice selection, skill-bearing plugins copied while server-backed ones are declared, and the instruction file staying near-constant as the selection grows. |

**Deliberately not written** — these are verifiable by running the tool, and tests here would mostly
restate the implementation:

- `selection` and `plan.Build` unit tests. The end-to-end `session` tests exercise both through the
  real registry, which is the behaviour that actually matters.
- Golden output trees. They would freeze template prose, making every content edit a test update.
- TUI model tests. The wizard is verified by using it.

If template authoring becomes a frequent activity, golden trees are the first thing worth adding —
they are what would catch a manifest edit that silently stops matching.

---

## 11. Decisions worth remembering

| Decision | Rejected alternative | Reason |
|---|---|---|
| Go static binary | Node/TS, Python | No runtime to install, no dependency tree to maintain. Directly serves "zero maintenance". |
| Embedded defaults + overlay dir | Embedded-only, or external-only | Works on a fresh install with nothing configured; extensible without a rebuild. |
| Ratings + declarative `when` | Tag checkboxes, fixed presets | Templates own their own selection logic, so the engine never grows as templates multiply. |
| Fragments compose shared files | One template per combination | Avoids combinatorial explosion of `CLAUDE.md` variants. |
| Hand-rolled `expr` | A general expression library | ~200 frozen lines beats a dependency that will want updating; the grammar can never grow attack surface. |
| `copy` and `render` separate | Template everything | Skills contain literal `{{ }}` that must survive. |
| Plan as a value | Write while walking templates | Preview, dry-run, and apply become one code path. Also makes the core testable without a filesystem. |
| Staged write then commit | Write in place | A partial failure never leaves a half-scaffolded project. |
| Skip existing files by default | Refuse, or overwrite | Makes `establish-ai .` in a live project safe and additive. |
| Every level and choice explains itself | Labels alone | A name says what an option is called, not what picking it does. The wizard is the only place that knowledge can arrive. |
| Choices paged by declared group | One long list | Stack lists are long and meaningless before a stack is chosen. Groups are data, so a new page is a YAML edit. |
| Detectors seed choices from the target | Asking, or inferring during selection | Seeding an input keeps stages 1 to 3 pure, and the user can still override. |
| Teal accent | Green, or the original purple | Green, amber, red and grey already carry plan status meanings. Teal measures 9.68 contrast on dark against purple's 6.14. |
| No command execution | A `next-steps` script hook | Keeps the tool auditable and removes the whole class of "it ran something I didn't expect". |
| Overlay replaces by ID | Deep-merge overlay onto embedded | One directory is one template. No inheritance rules to debug. |
| Choices alongside ratings | Encoding booleans and sets as 0..10 axes | A boolean wearing a slider costume offers ten positions that change nothing. |
| Axis levels derived from thresholds | Trusting the authored 0..10 range | Measured: every shipped axis had one threshold, so eleven positions encoded two outcomes. |
| Inert options are a load error | A warning, or silence | An option nothing consumes asks a question whose answer is discarded. |
| CLAUDE.md budgeted and capped | Letting it grow per module | Every line is re-read on every request, so growth is a recurring tax. |
| Skill payload discovered, not authored | Each module stating whether its plugin ships skills | Upstream owns that fact. Stating it in a manifest goes stale silently, and two of the first guesses were already wrong. |
| One document, mirrored per assistant | A separate template per assistant | Assistants disagree about the filename, not the content. Mirrors share their source, so copies cannot drift. |
| Plugin modules name Claude in their own condition | A flag in the engine | Plugins are a Claude Code mechanism. Saying so in the data keeps the engine free of assistant names and lets `--validate` reason about it. |
| Marketplaces resolved per plugin | One hardcoded marketplace | Plugins are not all published in one place, and a declared plugin is useless without the entry saying where to find it. |
| No setting for vendored versus fetched | An enum the user picks | 23 of 54 enabled plugins have no files to copy, so a local-only mode never existed. The switch offered a decision that was not available. |
| Only process skills vendored | Vendoring everything that ships skills | Measured 39 MB versus 704 KB. Stack integrations track fast-moving APIs, so a pinned copy gives stale guidance, which is worse than the risk pinning avoids. |
