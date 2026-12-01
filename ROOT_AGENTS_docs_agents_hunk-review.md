# Hunk reviews

Read this when you show the maintainer code to review with `hunk`, or when
you annotate a hunk review.

Show the maintainer only the code worth reviewing: core data layouts and
non-trivial algorithms. Leave out tests, constructors and `#[must_use]`
accessors, conversions between crates, small helpers, and generated files such
as `Cargo.lock`. Summarize the manifest changes you leave out in your reply
instead: dependencies, and any lint, feature, target or workspace changes.
Narrow to the files that matter with a pathspec (`hunk diff <range> -- <paths>`).
When a file mixes both, review a curated patch with `hunk patch <file>`.
Diff a copy of the file with the chosen items removed against the file itself
(`git diff --no-index`), and name both sides after the real path. Only those
items then show as changes, at their real line numbers.

Annotate it as a guided tour. Leave one note per stop and prefix each summary
with its place in the reading order, `3/22: …`: data layouts first, then the
flow through the algorithms. Hunk's next-comment key follows file order, so
the numbers carry the path; list each number's file and line in your reply.
