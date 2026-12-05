"""Retired stack paths stay absent; the shared environment stays present."""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def test_what_survives_is_still_here() -> None:
    """The counterweight. Every check above removes; this one states what the
    retirement must NOT have taken with it, because "scrub every mention" would
    have deleted the record of why any of it happened."""
    for kept in (
        "docs/adr",
        "tofu/tailnet",
        # Kept independently of any one model: the formal-methods policy applies
        # to every scaffolded repo and now also to the local runner-GC model.
        # Retiring the exe models must not retire that shared guidance.
        "ROOT_AGENTS_docs_agents_formal-methods.md",
        # The docstring above has always named both generic spokes as kept, but
        # only formal-methods was asserted. This one arrived on main with #439,
        # after this branch forked, which is why it is added here at the merge
        # rather than in the retirement commits.
        "ROOT_AGENTS_docs_agents_gcp-cost-guardrails.md",
    ):
        assert (ROOT / kept).exists(), f"{kept} is not residue and must stay"
