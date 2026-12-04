# What is included, and why

Everything `establish-ai` can put in a project, what turns it on, and the reason it
earned a place. If you are wondering why some plugin you like is missing, the
last section probably answers it.

Every plugin below lists what it costs. The wizard shows the running total as
you choose, because the context cost is paid on every request forever and is the
one thing you cannot weigh without a number in front of you.

Two costs run through all of this. **Context cost** is tokens injected into
every request for as long as the plugin is enabled, which is the recurring one
and the reason this list is short. **Repository cost** only applies to vendored
skills, which are committed here and embedded in the binary.

## How things arrive

A plugin reaches your project one of two ways, and it is not a preference.

**Vendored** means the skill files are committed in this repository, embedded in
the binary, and copied into your project. They work with no network, and nothing
upstream can change them until someone runs `make vendor-skills` and reads the
diff. Only cross-cutting process and quality skills are vendored, because those
define how work happens here and should be pinned.

**Declared** means `.claude/settings.json` names the plugin and Claude Code
fetches it. Everything else is declared, for two reasons. Some plugins have no
files to copy at all: an MCP server, a language server, an agent, or a hook is
not markdown. And stack integrations track fast-moving vendor APIs, so a pinned
copy goes stale and starts giving wrong answers, which is worse than the risk
pinning avoids.

Vendoring everything that ships skill files measured 39 MB. The curated set is
720 KB.

**There is no setting for this, and that is deliberate.** Of the 54 plugins the
templates can enable, 23 have no files at all: they are MCP servers, language
servers, agents, commands, and hooks. A "keep everything local" mode was never
available to offer, so offering the switch would have been offering a choice
that did not exist.

**What vendoring actually buys you.** It pins the skills that define how work
happens here, so upstream cannot change your project's standards after the fact.
It does not make a project free of online dependencies, and it was wrong of this
document to imply otherwise. If you enable any plugin outside the vendored four,
that plugin is fetched and can change.

Ten skills are vendored, about 2 MB in total: `superpowers`, `frontend-design`,
`claude-security`, `claude-md-management`, `mcp-server-dev`, `skill-creator`,
`plugin-dev`, `playground`, `session-report`, and `hookify`. The rule is to keep
a skill local wherever that helps, which means anything durable and small enough
to fit the cap.

Stack integrations are excluded even where they would fit. They document
fast-moving vendor APIs, so a pinned copy goes stale and starts giving wrong
answers. That is a worse failure than the supply-chain risk pinning avoids,
which is the one place "prefer local" does not apply.

---

## What every plugin costs

Measured from skill frontmatter, which is the part that is in context on every
request. A plugin with no skills is free until you invoke it.

<!-- generated: plugin costs. Edited by tools/sync-docs.py, not by hand. -->

| plugin | how it arrives | context per request |
|---|---|---|
| `posthog` | fetched | ~22,994 tokens |
| `vercel` | fetched | ~15,895 tokens |
| `azure` | fetched | ~5,985 tokens |
| `aws-core` | fetched | ~3,398 tokens |
| `expo` | fetched | ~3,265 tokens |
| `render` | fetched | ~3,228 tokens |
| `convex` | fetched | ~2,336 tokens |
| `netlify-skills` | fetched | ~2,254 tokens |
| `honeycomb` | fetched | ~2,153 tokens |
| `clickhouse-best-practices` | fetched | ~1,595 tokens |
| `cloudflare` | fetched | ~1,384 tokens |
| `mongodb` | fetched | ~1,232 tokens |
| `redis-development` | fetched | ~1,127 tokens |
| `newrelic` | fetched | ~944 tokens |
| `ui-ux-pro-max` | fetched | ~879 tokens |
| `duckdb-skills` | fetched | ~864 tokens |
| `plugin-dev` | vendored | ~828 tokens |
| `document-skills` | fetched | ~820 tokens |
| `sentry` | fetched | ~787 tokens |
| `superpowers` | vendored | ~615 tokens |
| `modern-web-guidance` | fetched | ~488 tokens |
| `datadog` | fetched | ~470 tokens |
| `mcp-server-dev` | vendored | ~373 tokens |
| `claude-security` | vendored | ~309 tokens |
| `claude-api` | fetched | ~287 tokens |
| `railway` | fetched | ~283 tokens |
| `claude-md-management` | vendored | ~103 tokens |
| `grafana-mcp` | fetched | ~88 tokens |
| `skill-creator` | vendored | ~88 tokens |
| `playground` | vendored | ~75 tokens |
| `frontend-design` | vendored | ~70 tokens |
| `hookify` | vendored | ~62 tokens |
| `build-with-wordpress` | fetched | ~56 tokens |
| `session-report` | vendored | ~47 tokens |
| `anthropic-agent-skills` | fetched | free until used |
| `clangd-lsp` | fetched | free until used |
| `claude-plugins-official` | fetched | free until used |
| `code-review` | fetched | free until used |
| `code-simplifier` | fetched | free until used |
| `commit-commands` | fetched | free until used |
| `context7` | fetched | free until used |
| `csharp-lsp` | fetched | free until used |
| `feature-dev` | fetched | free until used |
| `gopls-lsp` | fetched | free until used |
| `jdtls-lsp` | fetched | free until used |
| `kotlin-lsp` | fetched | free until used |
| `laravel-boost` | fetched | free until used |
| `lua-lsp` | fetched | free until used |
| `php-lsp` | fetched | free until used |
| `playwright` | fetched | free until used |
| `pr-review-toolkit` | fetched | free until used |
| `prisma` | fetched | free until used |
| `pyright-lsp` | fetched | free until used |
| `ruby-lsp` | fetched | free until used |
| `rust-analyzer-lsp` | fetched | free until used |
| `security-guidance` | fetched | free until used |
| `swift-lsp` | fetched | free until used |
| `terraform` | fetched | free until used |
| `typescript-lsp` | fetched | free until used |
| `ui-ux-pro-max-skill` | fetched | free until used |
| **all of them at once** | | **~75,382 tokens** |

<!-- end generated -->

---

## Always on

### `core`

Writes the instruction policy, `WORKFLOW.md`, `.gitignore`, and the `docs/` skeleton.

---

## Which assistant (`assistants`)

Codex reads `AGENTS.md` directly. Claude Code imports the same file, so future
edits to the shared policy apply to both. The other adapters receive a copy of
the policy at generation time.

| Assistant | Instruction entry point |
|---|---|
| Codex and other AGENTS.md-aware tools | `AGENTS.md` |
| Claude Code | `.claude/CLAUDE.md` imports `AGENTS.md` |
| Cursor | `.cursor/rules/project.mdc` |
| GitHub Copilot | `.github/copilot-instructions.md` |
| Gemini CLI | `GEMINI.md` |
| Windsurf | `.windsurf/rules/project.md` |

The generator keeps `AGENTS.md` when no assistant is selected, when the
`AGENTS.md` option is selected, or when Claude Code needs it for the import.

Claude Code marketplace declarations and permissions go in `.claude/settings.json`.
The portable workflow skills are copied into `.agents/skills` for Codex, with a
second copy in `.claude/skills` when Claude Code is selected.

### `claude-settings` (when Claude is selected)

Denies reads of `.env`, `.env.*`, and `secrets/**`. That is a guardrail rather
than a convenience: the most common way an assistant leaks a credential is being
asked to read a file that happens to contain one.

---

## How the assistant works

These write short policy sections and enable no plugins.

### Approval (`autonomy`)

**Approve plans** asks for approval of the approach and acceptance checks before
substantial work. **As needed** handles routine choices and asks when an unresolved
decision changes the outcome, compatibility, or material risk. Saved Autonomous
profiles now use As needed.

### Testing: `Manual` / `Changed only` / `Full`

Manual gives the owner the command and expected result. Changed only runs the
relevant checks and adds an integration or entry-point check for riskier work.
Full also runs broader checks for affected components.

### Design interview (`workflow`)

The default **On** installs Matt Pocock's pinned `grill-me` skill and adds about
60 tokens of skill metadata. **Off** uses the assistant's built-in tools. Saved
Superpowers profiles use the design interview on replay. Existing project files
are preserved. The plugin cost table includes assets available to custom modules.

---

## Quality and review

### `review` (when `tooling` is Review plugins)

Enables `code-review`, `code-simplifier`, `pr-review-toolkit`,
`claude-md-management`, `session-report`, and `hookify`.

**Why these four.** All are agents or commands, meaning they cost nothing until
you run them, which makes them close to free to include. `code-review` and
`pr-review-toolkit` catch defects; `code-simplifier` handles the quality pass
that is easy to skip. `claude-md-management` maintains the very file this tool
generates, which matters because an instruction file that drifts out of date is
worse than a short one. `session-report` shows where a session's tokens actually
went, which is the feedback loop this whole tool is built around. `hookify`
turns a correction you keep repeating into a hook that enforces it.

### `security` (when `auth` is Hardened, or `infra` is Operations)

When Claude Code is selected, this enables `claude-security` (vendored, ~309
tokens) and `security-guidance` (a hook). Operations adds the shared reference
for every assistant, and Hardened appears only when the security tools apply.

**Why it is tied to those two axes.** Code that handles sign-in or ships to real
infrastructure is where a vulnerability actually costs something. A local
scratch project does not need a scanner running over it.

---

## Frontend

| Level | Shared output | Extra with Claude Code |
|---|---|---|
| Functional | No extra design guidance | None |
| Designed | Responsive design reference | `frontend-design` and `playground` (vendored, ~145 tokens) |
| Art-directed | Responsive design reference | Also `ui-ux-pro-max` (declared, ~746 tokens for the combined selection) |

Art-directed appears when Claude Code is selected.

`playground` builds self-contained interactive HTML explorers, which is the
fastest way to try an interaction before committing to building it properly.

**Why two design plugins rather than one.** They are different tools.
`frontend-design` is about deciding an aesthetic direction on purpose instead of
defaulting into a component library's look. `ui-ux-pro-max` is a reference
library: 161 palettes, 57 font pairings, and per-stack component guidance across
ten stacks. If the interface is the product, the second is worth ten times the
context. If you are building an internal dashboard, it is not.

**Why `ui-ux-pro-max` is declared rather than vendored.** It is 8.7 MB, which is
over the 1 MB vendoring cap. It also comes from a different marketplace, so
enabling it declares that marketplace alongside it.

---

## Optional tooling

The wizard shows these integrations when Claude Code is selected. Stack and
Platform pages appear when at least one of their integrations applies.

### Doc lookup (`docs_lookup`)

Enables the Claude Code Context7 plugin for looking up third-party APIs and
examples. It defaults to off. Use it when a task depends on current library
behavior, especially when the installed version matters. Codex users can add
it separately through [Context7's Codex setup](https://context7.com/docs/clients/codex).
Project architecture, decisions, and source are retrieved from the local repo.

### Document generation (`documents`)

Enables `document-skills`, which produces Word, Excel, PowerPoint, and PDF files.

**Why it is a question.** Four skills of always-on context, worth paying only
when the project actually generates documents.

### Browser tests (`e2e_tests`)

Enables `playwright`, which drives a real browser.

**Why it is off by default.** It only pays for itself once there are screens to
click, and it is an MCP server.

---

## Stack

Every entry below turns on one plugin for one technology. They exist so the
assistant has accurate, current guidance for what you actually use, rather than
recalling an older version of an API.

### Languages

Each enables that language's language server.

| value | enables | value | enables |
|---|---|---|---|
| `typescript` | `typescript-lsp` | `python` | `pyright-lsp` |
| `go` | `gopls-lsp` | `rust` | `rust-analyzer-lsp` |
| `java` | `jdtls-lsp` | `kotlin` | `kotlin-lsp` |
| `csharp` | `csharp-lsp` | `ruby` | `ruby-lsp` |
| `php` | `php-lsp` | `swift` | `swift-lsp` |
| `cpp` | `clangd-lsp` | `lua` | `lua-lsp` |

**Why language servers rather than skills.** A language server gives real
go-to-definition, type information, and rename across the project. That is
better than any amount of written guidance, and it costs no context because it
is a server rather than a skill.

### Frameworks

| value | enables | why |
|---|---|---|
| `react` | `modern-web-guidance` | Current web platform practice, from the Google Chrome team. |
| `expo` | `expo` | Expo and React Native build, deploy, and debug workflows. |
| `laravel` | `laravel-boost` | Laravel application conventions. |
| `wordpress` | `build-with-wordpress` | Themes, plugins, and commerce. |
| `mcp-server` | `mcp-server-dev` | For when the project *is* an MCP server. |
| `claude-plugin` | `plugin-dev`, `skill-creator` | For when the project *is* a Claude Code plugin. |
| `claude-api` | `claude-api` | For when the project calls the Claude API: current model ids, pricing, tool use, streaming, caching. |

The last two are there because building AI tooling is a project type like any
other, and it has its own conventions worth getting right.

### Data stores

| value | enables |
|---|---|
| `postgres` | `prisma` |
| `mongodb` | `mongodb` |
| `redis` | `redis-development` |
| `convex` | `convex` |
| `clickhouse` | `clickhouse-best-practices` |
| `duckdb` | `duckdb-skills` |

### Hosting

| value | enables |
|---|---|
| `vercel` | `vercel` |
| `netlify` | `netlify-skills` |
| `cloudflare` | `cloudflare` |
| `railway` | `railway` |
| `render` | `render` |
| `aws` | `aws-core` |
| `azure` | `azure` |
| `terraform` | `terraform` |

### Observability

| value | enables |
|---|---|
| `sentry` | `sentry` |
| `datadog` | `datadog` |
| `posthog` | `posthog` |
| `grafana` | `grafana-mcp` |
| `honeycomb` | `honeycomb` |
| `newrelic` | `newrelic` |

**Why all of these are declared and never vendored.** They are the fastest
moving documentation in the catalogue. A pinned copy of a hosting provider's
deployment guide is a liability within months.

---

## Project references

Selected axes add links to upstream material in `WORKFLOW.md` for use when relevant.

| Axis | At | Reference |
|---|---|---|
| `backend` | Substantial | OpenAPI Specification |
| `auth` | Required | OWASP authentication and authorization cheat sheets |
| `data` | Modeled | Evolutionary Database Design |
| `infra` | Operations | Operational Excellence |
| `frontend` | Designed | Learn Responsive Design |

### Which documents already exist (`idea_exists`, `architecture_exists`)

Tracked separately, because knowing what you are building does not mean you have
decided how. Each is detected from the target directory: a present, non-empty
file switches its flag on, and an empty stub does not count.

These choices seed missing documents. `AGENTS.md` points to a written idea for
product intent. Every project gets a route to local design docs from day one.
For a known topic, search `docs/` by the names used in code and read the relevant
sections. For unfamiliar areas, use `docs/architecture.md` to locate the owning
component, entry points, contracts, and cross-component constraints. Record why
durable decisions were made and their consequences in `docs/decisions.md`.

Start with descriptive headings in one short system map. Move detail into
`docs/architecture/` when it is usually read independently and link it from the
map. Existing architecture files are preserved on normal replay.
[OpenAI's repository knowledge layout](https://openai.com/index/harness-engineering/#we-made-repository-knowledge-the-system-of-record)
· [Architecture decision records](https://www.cognitect.com/blog/2011/11/15/documenting-architecture-decisions)

Repository indexes are worth evaluating when agents repeatedly miss relevant
files or spend several rounds finding them. On nine Kubernetes bugs, mandatory
index-first search averaged 264k processed tokens per task versus 189k for local
search. In a different benchmark, a structural index using code relationships
reduced tokens and increased the solve rate in the same harness. There is no
repository-size cutoff in this setup. Evaluate an index on representative tasks
using successful outcomes, total tokens per success, wall time, and cache usage.
[Kubernetes retrieval benchmark](https://www.cncf.io/blog/2026/05/08/benchmarking-ai-agent-retrieval-strategies-on-kubernetes-bug-fixes/#token-economics)
· [Structural index study](https://arxiv.org/html/2606.22417v1#S6.SS2)

---

## What the instruction document ends up saying

Codex reads `AGENTS.md`. Claude Code imports it, and selected secondary adapters
receive a copy. The default policy covers where to record decisions, what
requires owner approval, and which checks to run and report. The selected
approval rule appears under scope and ownership. Add confirmed project commands
or local conventions when they help the agent act correctly.

The agent checks available evidence before escalating a decision. Its chat
message gives a returning reader the goal, current behavior, practical tradeoffs,
and a recommendation with any uncertainty that matters. The question tool carries
the decision itself. The agent owns routine diagnosis, repairs, and retries. If
only the owner can act, the handoff explains why, what to do, and what that step
unlocks. These rules apply with or without the optional design interview skill.

Custom fragments can still target `Commands`, `Code`, and `Autonomy`. Empty
sections marked `<!-- omit-if-empty -->` disappear from the generated policy.
The `<!-- inline-section -->` marker keeps a section's content while hiding its
heading, including when a custom fragment replaces that content. Source section
fragments are capped at eight lines per module, with a combined 50-line budget.
The preview estimates context from the rendered policy.

The policy favors non-standard rules, relevant checks, and pointers to facts the
agent needs for the task. [Repository context study](https://arxiv.org/abs/2602.11988) · [OpenAI guidance on task-specific context](https://developers.openai.com/blog/rethinking-skills-and-prompts-for-gpt-6-astra#up-to-date-agentsmd)

---

## What `settings.json` ends up saying

- **`permissions.deny`** for `.env`, `.env.*`, and `secrets/**`, always.
- **`enabledPlugins`** for every declared plugin, keyed by its own marketplace.
- **`extraKnownMarketplaces`** for only the marketplaces actually drawn from, so
  a project never carries a source it does not use.

---

## Checking against what you already have

Plugins can be enabled for one project or for every project, and the two are
configured in different places at different times. Enabling a skill machine-wide
and letting a project supply it too means paying for it twice, which is easy to
do and hard to notice.

```sh
establish-ai --doctor .
```

reports what overlaps and what it costs, and reports machine-wide skills this
project never asked for, which are paid in every project including ones with no
use for them. Servers and agents are left out of that: they cost nothing until
invoked, so leaving them on is free.

It only reads. Changing someone's machine-wide settings without asking would be
a surprising thing for a scaffolding tool to do.

## Deliberately left out

Not everything useful belongs in a default set.

- **`claude-code-setup`** recommends Claude Code automations for an existing
  codebase. It overlaps almost entirely with what this tool does, and running
  both would give you two opinions about the same file.
- **`ui-ux-pro-max`** is 8.5 MB, so it is fetched rather than pinned. Its content
  is durable enough to deserve pinning, and this is the one place where size wins
  over that principle: vendoring it would grow the repository fivefold for a
  plugin only reached at the highest frontend level.
- **`example-skills`** bundles twelve skills for about 1,054 tokens, of which
  perhaps four are relevant to a software project. It is all or nothing, and the
  ratio is poor.
- **`code-modernization`** carries eight agents and ten commands aimed at legacy
  migrations. Too specialised to enable by default, and easy to add yourself.
- **Output styles** such as `explanatory-output-style` change how every response
  is written. That is a personal preference, not a project property, and belongs
  in your own settings rather than a scaffolded project's.
- **`project-artifact`** and **`receipts`** are reporting tools rather than
  development ones. `session-report` earned its place because token cost is what
  this tool exists to manage.
- **`math-olympiad`, `cwc-makers`, `example-plugin`** are not general-purpose.

The rule applied throughout: something is included when it changes how the work
goes for a project of that shape, and left out when it is merely nice to have.
Everything included costs context, and the whole point of this tool is that the
cost is chosen rather than accumulated.
