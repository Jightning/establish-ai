#!/usr/bin/env python3
"""Regenerate the cost table in docs/whats-included.md from the skills manifest.

Run by `make vendor-skills`, and checked by a test, so the numbers in the
catalogue are always the ones actually measured rather than whatever was true
when someone last typed them by hand.
"""

import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MANIFEST = os.path.join(ROOT, "templates", "skills", "manifest.yaml")
DOC = os.path.join(ROOT, "docs", "whats-included.md")

BEGIN = "<!-- generated: plugin costs. Edited by tools/sync-docs.py, not by hand. -->"
END = "<!-- end generated -->"


def read_manifest():
    """Return {name: (vendored, context_tokens)} from the generated manifest."""
    text = open(MANIFEST, encoding="utf-8").read()
    out = {}
    for name, body in re.findall(r"^  ([\w.-]+):\n((?:    .*\n)+)", text, re.M):
        tokens = re.search(r"^    context_tokens: (\d+)$", body, re.M)
        out[name] = ("path: skills/" in body, int(tokens.group(1)) if tokens else 0)
    return out


def table(plugins):
    rows = ["| plugin | how it arrives | context per request |", "|---|---|---|"]

    def fmt(n):
        return f"~{n:,} tokens" if n else "free until used"

    for name in sorted(plugins, key=lambda n: (-plugins[n][1], n)):
        vendored, tokens = plugins[name]
        rows.append(f"| `{name}` | {'vendored' if vendored else 'fetched'} | {fmt(tokens)} |")

    total = sum(t for _, t in plugins.values())
    rows.append(f"| **all of them at once** | | **~{total:,} tokens** |")
    return "\n".join(rows)


def main():
    plugins = read_manifest()
    doc = open(DOC, encoding="utf-8").read()

    block = f"{BEGIN}\n\n{table(plugins)}\n\n{END}"
    if BEGIN in doc:
        doc = re.sub(re.escape(BEGIN) + r".*?" + re.escape(END), block, doc, flags=re.S)
    else:
        sys.exit(f"{DOC} has no generated block; add the {BEGIN} and {END} markers")

    open(DOC, "w", encoding="utf-8").write(doc)
    print(f"synced {len(plugins)} plugin costs into {os.path.relpath(DOC, ROOT)}")


if __name__ == "__main__":
    main()
