"""Paths shared with the retired stacks must survive their removal (ADR-0045)."""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def test_what_survives_is_still_here() -> None:
    for kept in (
        "docs/adr",
        "tofu/tailnet",
        "ROOT_AGENTS_docs_agents_formal-methods.md",
        "ROOT_AGENTS_docs_agents_gcp-cost-guardrails.md",
    ):
        assert (ROOT / kept).exists(), f"{kept} is not residue and must stay"
