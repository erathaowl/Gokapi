"""Check Italian counterparts, bidirectional navigation and verbatim code examples."""
import re
from pathlib import Path

from publish_wiki import ENGLISH_PAGES, DOCS

ROOT = DOCS.parent
ENGLISH = [ROOT / "README.md", *(DOCS / name for name in ENGLISH_PAGES)]


def code_blocks(text):
    return re.findall(r"^\x60{3}[^\n]*\n[\s\S]*?^\x60{3}$", text, re.MULTILINE)


def check_links(path, text):
    for target in re.findall(r"\]\(([^)\s]+)\)", text):
        if target.startswith(("https:", "http:", "mailto:", "#")):
            continue
        name, _, anchor = target.partition("#")
        destination = path.parent / name
        if not destination.is_file():
            raise ValueError(f"{path}: missing link target {target}")
        if anchor and destination.suffix == ".md":
            headings = re.findall(r"^#+ (.+)$", destination.read_text(encoding="utf-8"), re.MULTILINE)
            slugs = [re.sub(r"[^\w\- ]", "", heading.lower()).replace(" ", "-") for heading in headings]
            if anchor not in slugs:
                raise ValueError(f"{path}: missing anchor {target}")


for english in ENGLISH:
    italian = english.with_name(english.stem + "-it.md")
    source = english.read_text(encoding="utf-8")
    translation = italian.read_text(encoding="utf-8")
    if f"[Italiano]({italian.name})" not in source:
        raise ValueError(f"{english}: missing Italian link")
    if f"[English]({english.name})" not in translation:
        raise ValueError(f"{italian}: missing English link")
    if code_blocks(source) != code_blocks(translation):
        raise ValueError(f"{italian}: code examples differ from English")
    check_links(english, source)
    check_links(italian, translation)

print(f"Validated {len(ENGLISH)} bilingual document pairs.")
