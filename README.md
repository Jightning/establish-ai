# establish-ai

Sets up a project's coding-agent environment from the workflow and stack you select.

Plugins are either vendored or come from the marketplace. Vendored plugins are small and stored
locally.

## Running

```sh
establish-ai . # open the setup wizard
establish-ai --dry-run # shows the plan
establish-ai --profile prof . # to reuse a profile
establish-ai --replay ./other-proj # copy another project's profile
establish-ai --validate # check the template registry
establish-ai --doctor . # compares machine-wide and project specific overlap
```

Confirm the project name and pick your assistant first. Press **Ctrl+R** to
review the files with your current settings, or continue through the optional
pages to customize the project. Press Enter in the preview to generate.
The wizard hides settings and pages that have no effect for the selected
assistants. Shared project guidance stays available.

Depending on the selection, the generator adds these files and directories:

```md
WORKFLOW.md
AGENTS.md
.agents/skills/
.claude/CLAUDE.md
.claude/settings.json
.claude/skills/
docs/   
.establish-ai.yaml
```

Open the generated project in your assistant and describe the task. `WORKFLOW.md`
explains the selected preset and links to its upstream material.

The **Design interview** setting controls Matt Pocock's published `grill-me`
skill. Its MIT notice lives beside each installed copy. **Approval** lets you
choose between decisions as needed and approving substantial plans up front.
Verification is a separate setting.

Preview updates with `establish-ai --dry-run --replay .`. Saved Superpowers
profiles now use the design interview, and Autonomous profiles use approval as
needed. Reruns preserve existing files, including already installed skills and
custom policy. Merge policy changes manually when updating an existing project.

### Questions

The wizard shows named options. Saved profiles store project needs as numeric
ratings and store the remaining selections as choices.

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
  - target: AGENTS.md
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
| `skills_target` | install enabled vendored skills under `.agents/skills` for Codex |
| `mirror` | write an already-planned file to a second path |
| `keep` | hold on to a file that would otherwise be dropped once mirrored |
