#!/usr/bin/env python3
"""Pull skill files for every plugin the templates enable, and record what was found.

Run with `make vendor-skills`. This is a development-time tool: it uses the
network, the binary never does. Skills are committed so a scaffolded project
works offline and cannot change underneath its owner. Refreshing them is a
deliberate act whose diff is reviewable.

The wanted list comes from the templates, so it is never maintained twice.
"""

import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from datetime import date

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TEMPLATES = os.path.join(ROOT, "templates")
SKILLS_DIR = os.path.join(TEMPLATES, "skills")
# Marketplaces are searched in order for each plugin a template enables.
# Plugins are not all published in one place, so a project enabling one from
# elsewhere needs that marketplace declared alongside it.
MARKETPLACES = [
    ("claude-plugins-official", "github", "anthropics/claude-plugins-official"),
    ("ui-ux-pro-max-skill", "github", "nextlevelbuilder/ui-ux-pro-max-skill"),
    ("anthropic-agent-skills", "github", "anthropics/skills"),
]

# Where a plugin keeps its skills. Both layouts are in active use upstream.
SKILL_DIRS = ("skills", ".claude/skills")

# Skills that are copied into this repository instead of being fetched.
#
# The test is whether the content is durable. These describe how work is done,
# which changes on the scale of years, so pinning them costs almost nothing and
# means upstream cannot alter a project's standards after the fact.
#
# Stack integrations are excluded even where they would fit under the cap. They
# document fast-moving vendor APIs, so a pinned copy goes stale and starts
# giving wrong answers. That is a worse failure than the supply-chain risk
# pinning avoids, which is why "prefer local" does not extend to them.
#
# Hand-picked. Nothing is vendored by accident, and the total is about 1.1 MB
# against 39 MB for everything that merely ships skill files.
VENDOR = {
    # How work is done here. Durable, and exactly what upstream should not be
    # able to change after the fact.
    "superpowers",            # planning, TDD, systematic debugging, verification
    "frontend-design",        # deciding an aesthetic direction on purpose
    "claude-security",        # reviewing your own code for vulnerabilities
    "claude-md-management",   # keeping the instruction document accurate

    # Building AI tooling. Tied to formats that move slowly, and small enough
    # that fetching them buys nothing.
    "mcp-server-dev",
    "skill-creator",
    "plugin-dev",

    # Local tooling. Small, and about this machine rather than any vendor API.
    "playground",             # interactive HTML explorers for trying an idea
    "session-report",         # where a session's tokens actually went
    "hookify",                # turning a repeated correction into a hook
}

# An alarm, not a filter. Everything in VENDOR was picked deliberately, so this
# only fires when one of those picks has grown far past what it was when the
# choice was made. That is a signal to re-decide, not something to route around.
MAX_VENDORED_KB = 1024


def run(*args, cwd=None):
    subprocess.run(args, cwd=cwd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)


def wanted_plugins():
    """Collect every plugin named by an `enables:` list in a module manifest."""
    names = set()
    for entry in sorted(os.listdir(TEMPLATES)):
        manifest = os.path.join(TEMPLATES, entry, "module.yaml")
        if not os.path.isfile(manifest):
            continue
        with open(manifest, encoding="utf-8") as fh:
            block = False
            for line in fh:
                if re.match(r"^enables:\s*$", line):
                    block = True
                    continue
                if block:
                    item = re.match(r"^\s+-\s+(\S+)\s*$", line)
                    if item:
                        names.add(item.group(1))
                        continue
                    block = False
    return sorted(names)


def clone(url, dest, ref=None):
    if ref:
        run("git", "clone", "--quiet", url, dest)
        run("git", "checkout", "--quiet", ref, cwd=dest)
    else:
        run("git", "clone", "--quiet", "--depth", "1", url, dest)


def marketplace_entries(checkout):
    with open(os.path.join(checkout, ".claude-plugin", "marketplace.json"), encoding="utf-8") as fh:
        data = json.load(fh)
    return {p["name"]: p for p in data.get("plugins", [])}


def find_skills_dir(plugin_dir):
    """Return the plugin's skills tree, whichever layout it uses."""
    for rel in SKILL_DIRS:
        candidate = os.path.join(plugin_dir, rel)
        if os.path.isdir(candidate) and any(
                f == "SKILL.md" for _, _, files in os.walk(candidate) for f in files):
            return candidate
    return None


def listed_skill_dirs(entry, plugin_dir):
    """Skill directories a marketplace entry names explicitly.

    Some repositories hold many skills and slice them into plugins with a
    `skills` array rather than one directory per plugin. Without this, every
    such plugin would resolve to the whole repository.
    """
    out = []
    for rel in entry.get("skills") or []:
        path = os.path.normpath(os.path.join(plugin_dir, rel))
        if os.path.isdir(path):
            out.append(path)
    return out


def context_tokens(paths):
    """Rough tokens of frontmatter these skills inject on every request.

    Only the frontmatter counts: a skill's name and description are always in
    context, while its body is read on demand. Measured here so the wizard can
    show a real number instead of an guess that would go stale.
    """
    chars = 0
    for base in paths:
        for root, _, files in os.walk(base):
            for f in files:
                if f != "SKILL.md":
                    continue
                text = open(os.path.join(root, f), encoding="utf-8", errors="ignore").read(8000)
                m = re.search(r"^---(.*?)^---", text, re.S | re.M)
                if m:
                    chars += len(m.group(1))
    return chars // 4


def resolve(name, entry, checkout, workdir, market_url):
    """Return (plugin directory, source url, ref) for one marketplace entry."""
    source = entry.get("source")

    if isinstance(source, str):
        return os.path.join(checkout, source), market_url, "HEAD"

    if isinstance(source, dict) and source.get("source") in ("url", "git-subdir"):
        url = source["url"]
        ref = source.get("sha") or source.get("ref")
        dest = os.path.join(workdir, name)
        if not os.path.isdir(dest):
            clone(url, dest, source.get("sha"))
        sub = source.get("path") or source.get("subdir")
        return (os.path.join(dest, sub) if sub else dest), url, ref or "HEAD"

    return None, None, None


def tree_size_kb(path):
    """Total size of a directory tree, in KB."""
    total = sum(os.path.getsize(os.path.join(r, f))
                for r, _, files in os.walk(path) for f in files)
    return total // 1024


def copy_skills(src, dest):
    """Copy a plugin's skills tree, returning how many SKILL.md files it holds."""
    if os.path.exists(dest):
        shutil.rmtree(dest)
    shutil.copytree(src, dest, ignore=shutil.ignore_patterns(".git", ".github", "*.pyc", "__pycache__"))
    return sum(1 for _, _, files in os.walk(dest) for f in files if f == "SKILL.md")


def write_manifest(plugins):
    lines = [
        "# Generated by `make vendor-skills`. Do not edit.",
        "#",
        "# Records what each enabled plugin actually contains. A plugin with no",
        "# SKILL.md payload is an MCP server, agent, command, or hook: there is no",
        "# file to copy, so it can only be declared in settings.",
        "version: 1",
        f"generated_at: {date.today().isoformat()}",
        "marketplaces:",
    ]
    used = sorted({info["marketplace"] for info in plugins.values()})
    for market in used:
        source, repo = next((s, r) for i, s, r in MARKETPLACES if i == market)
        lines.append(f"  {market}:")
        lines.append(f"    source: {source}")
        lines.append(f"    repo: {repo}")

    lines.append("plugins:")
    for name in sorted(plugins):
        info = plugins[name]
        lines.append(f"  {name}:")
        lines.append(f"    marketplace: {info['marketplace']}")
        lines.append(f"    payload: {info['payload']}")
        lines.append(f"    files: {info['files']}")
        lines.append(f"    context_tokens: {info.get('context_tokens', 0)}")
        # A path is written only when the tree was actually vendored. Skills
        # recorded without one are declared instead, which is what the binary
        # reads to decide between copying and enabling.
        if info.get("path"):
            lines.append(f"    path: {info['path']}")
        lines.append(f"    source: {info['source']}")
        lines.append(f"    ref: {info['ref']}")
    os.makedirs(SKILLS_DIR, exist_ok=True)
    with open(os.path.join(SKILLS_DIR, "manifest.yaml"), "w", encoding="utf-8") as fh:
        fh.write("\n".join(lines) + "\n")


def main():
    names = wanted_plugins()
    if not names:
        sys.exit("no module enables any plugin; nothing to vendor")
    print(f"vendoring {len(names)} plugins named by templates")

    with tempfile.TemporaryDirectory() as workdir:
        # Clone every marketplace once, then resolve each plugin against them
        # in order. First match wins, so the official marketplace takes
        # precedence over a third-party one publishing the same name.
        catalogs = []
        for market, _, repo in MARKETPLACES:
            checkout = os.path.join(workdir, "market-" + market)
            url = "https://github.com/" + repo
            clone(url, checkout)
            catalogs.append((market, url, checkout, marketplace_entries(checkout)))

        plugins = {}
        for name in names:
            found = None
            for market, url, checkout, entries in catalogs:
                if name in entries:
                    found = (market, url, checkout, entries[name])
                    break
            if found is None:
                sys.exit(f"plugin {name!r} is in none of the configured marketplaces")

            market, market_url, checkout, entry = found
            plugin_dir, url, ref = resolve(name, entry, checkout, workdir, market_url)
            if plugin_dir is None or not os.path.isdir(plugin_dir):
                sys.exit(f"plugin {name!r} has an unsupported source: {entry.get('source')!r}")

            base = {"marketplace": market, "source": url, "ref": ref}

            # A marketplace entry may name its skill directories outright, which
            # is how one repository publishes several plugins from one tree.
            listed = listed_skill_dirs(entry, plugin_dir)
            if listed:
                roots = listed
            else:
                found = find_skills_dir(plugin_dir)
                roots = [found] if found else []

            # Only a single tree can be vendored, whichever way it was found.
            src = roots[0] if len(roots) == 1 else None

            if not roots:
                plugins[name] = {**base, "payload": "none", "files": 0, "context_tokens": 0}
                print(f"  {name:24} no skill payload, declared")
                continue

            base["context_tokens"] = context_tokens(roots)

            if name not in VENDOR:
                count = sum(1 for r in roots for _, _, fs_ in os.walk(r) for f in fs_ if f == "SKILL.md")
                # Recorded truthfully as shipping skills, but with no path, which
                # is what tells the binary to declare it instead of copying.
                plugins[name] = {**base, "payload": "skills", "files": count}
                print(f"  {name:24} {count} skills, declared (not in VENDOR)")
                continue

            if src is None:
                sys.exit(f"{name} spreads its skills across {len(roots)} directories; "
                         f"vendoring that shape is not supported. Drop it from VENDOR.")

            # Measured before copying. Copying first and deleting on failure
            # would touch the working tree for a plugin that was never going to
            # be kept.
            size_kb = tree_size_kb(src)
            if size_kb > MAX_VENDORED_KB:
                sys.exit(f"{name} would vendor {size_kb} KB, over the {MAX_VENDORED_KB} KB alarm.\n"
                         f"It is in VENDOR, so this is a deliberate pick that has grown. "
                         f"Either accept the size by raising MAX_VENDORED_KB, or drop it from "
                         f"VENDOR and let it be fetched instead.")

            dest = os.path.join(SKILLS_DIR, name)
            count = copy_skills(src, dest)
            plugins[name] = {**base, "payload": "skills", "files": count, "path": f"skills/{name}"}
            print(f"  {name:24} {count} skills, vendored ({size_kb} KB)")

    # Drop trees for plugins no template enables any more.
    for stale in sorted(os.listdir(SKILLS_DIR)) if os.path.isdir(SKILLS_DIR) else []:
        path = os.path.join(SKILLS_DIR, stale)
        if os.path.isdir(path) and stale not in plugins:
            shutil.rmtree(path)
            print(f"  removed stale {stale}")

    write_manifest(plugins)
    print(f"wrote {os.path.relpath(os.path.join(SKILLS_DIR, 'manifest.yaml'), ROOT)}")

    # Keep the catalogue's numbers the ones actually measured.
    subprocess.run([sys.executable, os.path.join(ROOT, "tools", "sync-docs.py")], check=True)


if __name__ == "__main__":
    main()
