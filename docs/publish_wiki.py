"""Publish the curated fork Markdown guides to an existing wiki checkout."""
import re
import sys
from pathlib import Path
from urllib.parse import quote

DOCS = Path(__file__).resolve().parent
REPO = "https://github.com/erathaowl/Gokapi"
PAGES = {
    "fork.md": "Fork-Guide",
    "fork-deployment.md": "Fork-Deployment",
    "uploads.md": "Fork-Uploads-and-Previews",
    "encryption-policy.md": "Fork-Encryption",
    "totp.md": "Fork-TOTP",
    "passkeys.md": "Fork-Passkeys",
    "themes.md": "Fork-Themes",
    "custom-release-automation.md": "Fork-Release-Automation",
    "README.md": "Fork-Documentation-Maintenance",
}
ENGLISH_PAGES = PAGES.copy()
ITALIAN_PAGES = {
    source.removesuffix(".md") + "-it.md": page + "-it"
    for source, page in ENGLISH_PAGES.items()
}
PAGES.update(ITALIAN_PAGES)
START = "<!-- gokapi-fork-docs:start -->"
END = "<!-- gokapi-fork-docs:end -->"


def convert_link(match):
    target = match.group(1)
    if target.startswith(("#", "https:", "http:", "mailto:")):
        return match.group(0)
    path, separator, anchor = target.partition("#")
    suffix = separator + anchor
    if path in PAGES:
        return "](" + REPO + "/wiki/" + PAGES[path] + suffix + ")"
    source = (DOCS / path).resolve()
    relative = source.relative_to(DOCS.parent)
    if not source.is_file():
        raise ValueError(f"Broken documentation link: {target}")
    return "](" + REPO + "/blob/master/" + quote(relative.as_posix(), safe="/") + suffix + ")"


def publish(wiki):
    if not (wiki / ".git").exists():
        raise SystemExit("Pass an existing Git wiki checkout.")
    for source, page in PAGES.items():
        content = (DOCS / source).read_text(encoding="utf-8")
        content = re.sub(r"\]\(([^)\s]+)\)", convert_link, content)
        if source in ITALIAN_PAGES:
            content += "\n\n[Torna alla guida del fork](" + REPO + "/wiki/Fork-Guide-it) · [Modifica sorgente](" + REPO + "/blob/master/docs/" + source + ")\n"
        else:
            content += "\n\n[Back to fork guide](" + REPO + "/wiki/Fork-Guide) · [Edit source](" + REPO + "/blob/master/docs/" + source + ")\n"
        (wiki / (page + ".md")).write_text(content, encoding="utf-8")
    home = wiki / "Home.md"
    current = home.read_text(encoding="utf-8") if home.exists() else "# Gokapi\n"
    section = START + "\n\n## Fork documentation\n\n"
    section += "See the [complete fork guide](" + REPO + "/wiki/Fork-Guide) for setup, all extension features, configuration and recovery.\n\n"
    for source, page in ENGLISH_PAGES.items():
        if source != "fork.md":
            title = (DOCS / source).read_text(encoding="utf-8").splitlines()[0].lstrip("# ")
            section += "- [" + title + "](" + REPO + "/wiki/" + page + ")\n"
    section += "\n## Documentazione in italiano\n\n"
    section += "Consulta la [guida completa del fork in italiano](" + REPO + "/wiki/Fork-Guide-it) per installazione, funzionalità, configurazione e recupero.\n\n"
    for source, page in ITALIAN_PAGES.items():
        if source != "fork-it.md":
            title = (DOCS / source).read_text(encoding="utf-8").splitlines()[0].lstrip("# ")
            section += "- [" + title + "](" + REPO + "/wiki/" + page + ")\n"
    section += "\n" + END
    if START in current or END in current:
        if current.count(START) != 1 or current.count(END) != 1 or current.index(START) > current.index(END):
            raise SystemExit("Invalid managed Home section; review it manually.")
        current = current[:current.index(START)] + section + current[current.index(END) + len(END):]
    else:
        current = current.rstrip() + "\n\n" + section + "\n"
    home.write_text(current, encoding="utf-8")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python3 docs/publish_wiki.py <wiki-checkout>")
    publish(Path(sys.argv[1]).resolve())
