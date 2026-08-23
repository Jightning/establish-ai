# establish-ai

Plugins are great, but they tend to become redundant depending on the project, on the other hand,
manually adjusting the plugins for each project can be quite tedious. This tool
quickly skips the manual setup of finding the needed plugins, and automatically establishes
everything you need depending on your current setup without wasting a single token.

Sets up a new project's agentic environment. This project acts as a compilation of
plugins and prompts that are automatically established given the project specs.

Plugins are either vendored or come from the marketplace. Vendored plugins are small and stored
locally.

## Running

```sh
establish-ai --dry-run # shows the plan, and writes nothing
establish-ai --profile prof . # to reuse a profile
establish-ai --replay ./other-proj # copy another project's profile
establish-ai --validate # check the template registry
establish-ai --doctor . # compares machine-wide and project specific overlap
```

After answering all the questions in the wizard, whatever is needed of the following is added:

```md
PROMPTS.md
AGENTS.md
.claude/CLAUDE.md
.claude/settings.json
.claude/skills/
docs/   
.establish-ai.yaml
```

### Questions

There are two types of questions, **ratings**, and **choices**.

Ratings are all on a scale from 0-10, but
are shown to the user as a selection (for example, one option would be a rating of `>= 6`).

## Build

```sh
make build # ./bin/establish-ai
make install # $GOBIN
make screens # print the wizard as text without the terminal access
```

## Development

### Templates

These determine what happens when certain options are chosen.
Drop a directory into `/templates/`, or point `ESTABLISH_AI_TEMPLATES` elsewhere:

```yaml
# module.yaml
id: my-module
name: My module
when: frontend >= 6 and "typescript" in languages
priority: 250
requires: [core]

enables:
  - typescript-lsp

settings:
  permissions:
    allow: ["Bash(npm run test:*)"]

fragments:
  - target: CLAUDE.md
    section: Code
    mode: replace
    source: fragments/claude.md
    order: 250
```

| verb | what it does |
| --- | --- |
| `copy` | put a file in the project |
| `render` | run a file through Go's template engine first |
| `fragment` | contribute to a shared file |
| `settings` | merge a JSON object into `.claude/settings.json` |
| `enables` | turn on a plugin |
| `mirror` | write an already-planned file to a second path |
| `keep` | hold on to a file that would otherwise be dropped once mirrored |
