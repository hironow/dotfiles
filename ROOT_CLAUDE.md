@AGENTS.md

# CLAUDE.md (Claude-specific overlay)

Everything in AGENTS.md applies. The rules below apply only to Claude Code.

## Updates while you work

Before you start, say in a sentence or two what you plan to do. While you work,
give a short update when you start a major new part of the work, change your
plan, or launch something slow. These notes are not plans that need a review.

## Plan review (before you show a plan to the human)

Every plan that changes behavior (code, config, dependencies, infrastructure, or
the rules in these instructions) gets an independent review **before** you show
it. A plan that only fixes typos, comments, or formatting needs none. Never skip
a required review, and never review a plan in the context that wrote it: use
Codex, or a fresh subagent when Codex is unavailable. Read
docs/agents/plan-review.md first. It has the commands, what to tell the
reviewer, which findings to accept, and the three-round limit.

## ASCII diagrams in answers

Use only single-byte ASCII inside a diagram; multi-byte characters break
monospace alignment. Always add a legend directly below it with Japanese
glosses (`English term: 日本語`), unless told otherwise.
