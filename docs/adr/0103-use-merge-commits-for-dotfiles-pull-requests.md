# 0103. dotfiles の PR は merge commit で取り込む

- **ID:** ADR-0103
- **Title:** dotfiles の PR は merge commit で取り込む
- **Status:** Superseded by [ADR-0105](0105-dotfiles-lands-changes-through-a-commit-queue.md)
- **Date:** 2026-12-06
- **Decided-date:** 2026-12-06
- **Decision-maker:** Repository owner
- **Decision-maker-contact:** @hironow
- **Author:** Pi (owner session)
- **Author-contact:** @hironow
- **Supersedes:** none
- **Superseded-by:** none
- **Related:** [PR #758](https://github.com/hironow/dotfiles/pull/758)
- **Consultation-trace:** [相談](https://github.com/hironow/dotfiles/pull/758#issuecomment-7445206143)、[所有者の裁定](https://github.com/hironow/dotfiles/pull/758#issuecomment-7445220086)

## やさしい説明

変更をまとめて取り込んだ後も、レビューした個々の変更を同じ番号でたどれるようにするかを決める。

## Context

`hironow/dotfiles` の [`AGENTS.md`](../../AGENTS.md) は、採択前には作業ブランチの変更を一つの新しい commit にまとめて `main` に取り込む squash merge を指定していた。2026-12-06 に確認した GitHub の設定は merge commit が有効、squash merge と rebase merge が無効だった。[PR #758](https://github.com/hironow/dotfiles/pull/758) は、直前の `main` とレビュー済みブランチの先端の両方を親に持つ [`b294bfa7`](https://github.com/hironow/dotfiles/commit/b294bfa7f81beb5f995b09e353383a7d0103d2c7) として取り込まれた。

## Decision

`hironow/dotfiles` の `main` に PR を取り込むときは、merge commit を使わなければならない（MUST）。Squash merge は使わない。

## Options Considered

- **A. Merge commit で取り込む。** レビュー・CI の対象になった commit の ID が `main` の履歴に残る。一方、一つの PR に含まれる作業途中の commit も残る。
- **B. Squash merge で取り込む。** 一つの PR が一つの commit になり、取り消しや一覧での確認は簡単になる。却下。ブランチ上の commit ID は `main` の祖先にならず、所有者が選んだ履歴の残し方と異なる。

## Consequences

- **Positive:** A では、`git merge-base --is-ancestor` でレビューした版が `main` に取り込まれたことを直接確認できる。
- **Negative:** A で PR 全体を取り消す場合は、merge commit のどちらの親を基準にするかを指定する必要がある。
- **Neutral:** 対象はこのリポジトリの `main` に入る PR のみ。CI、レビュー、マージ権限、既存履歴は変えない。

## 反転記録 (Reversal)

なし。既存 ADR の決定を置き換えるものではない。

## 決定

2026-12-06、所有者（@hironow）が A を採択した。`AGENTS.md` の取り込み手順をこの決定に合わせる。GitHub 設定の変更や、過去に squash で取り込んだ履歴の書き換えは行わない。
