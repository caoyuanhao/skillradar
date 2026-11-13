"""Read-only view of data/skills/taxonomy.yaml for mapping free-text skill
names (as an LLM writes them) onto taxonomy ids."""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from pathlib import Path

import yaml

_KEEP = re.compile(r"[^a-z0-9+#.]")
_PAREN = re.compile(r"\s*\(.*?\)\s*")
_SUFFIXES = (
    " programming language",
    " language",
    " framework",
    " library",
    " platform",
    " database",
    " tools",
    " tool",
    " sdk",
)


def normalize(term: str) -> str:
    """Lower-case and drop everything except letters, digits, '+', '#', '.'
    ("Node.js" -> "node.js", "CI / CD" -> "ci/cd" -> "cicd")."""
    t = _KEEP.sub("", term.strip().lower())
    return t.rstrip(".")


@dataclass
class Taxonomy:
    path: Path
    names: dict[str, str] = field(default_factory=dict)  # id -> display name
    categories: dict[str, str] = field(default_factory=dict)  # id -> category
    lookup: dict[str, str] = field(default_factory=dict)  # normalized term -> id

    @classmethod
    def load(cls, path: str | Path) -> Taxonomy:
        p = Path(path)
        doc = yaml.safe_load(p.read_text(encoding="utf-8"))
        t = cls(path=p)
        for s in doc["skills"]:
            sid = s["id"]
            t.names[sid] = s["name"]
            t.categories[sid] = s["cat"]
            terms = [s["name"], sid, *s.get("aliases", []), *s.get("case", []), *s.get("ctx", [])]
            for term in terms:
                key = normalize(str(term))
                if key:
                    t.lookup.setdefault(key, sid)
        return t

    def match(self, name: str) -> str | None:
        """Map an LLM-reported name to a taxonomy id, trying a few
        conservative variants (no parentheses, plural, generic suffixes)."""
        variants = [name, _PAREN.sub(" ", name)]
        low = name.lower()
        for suf in _SUFFIXES:
            if low.endswith(suf):
                variants.append(name[: -len(suf)])
        for v in variants:
            key = normalize(v)
            if not key:
                continue
            if key in self.lookup:
                return self.lookup[key]
            if key.endswith("s") and key[:-1] in self.lookup:
                return self.lookup[key[:-1]]
        return None
