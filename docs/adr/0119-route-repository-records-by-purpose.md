# ADR 0119 — リポジトリの文書を生成文書・手書き記録・意思決定に分ける

- **id**: ADR-0119
- **title**: リポジトリの文書を生成文書・手書き記録・意思決定に分ける
- **status**: Accepted
- **date**: 2027-01-02
- **decided-date**: 2027-01-02
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Codex (owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [0051](0051-adopt-decision-queue-for-new-records.md), [0118](0118-keep-handwritten-records-at-the-root.md)
- **consultation-trace**: [所有者の裁定](https://github.com/hironow/dotfiles/issues/929#issuecomment-8306546980)

## やさしい説明

今の動作は実装から生成する。作業の目的や引き継ぎは人の言葉で残す。
選んだ理由と選ばなかった理由は、誰がいつ決めたかと一緒にたどれるようにする。

## Context

ADR-0118 は手書き記録の置き場所を定めた。
共通ガイドには技術と製品の決定が別に載っており、生成する一覧と決裁の記録の使い分けが明記されていない。
このリポジトリでは既存の決定記録と一覧を検査が読み取る。

## Decision

1. リポジトリの文書は生成文書、手書き記録、意思決定のいずれかに振り分ける。記事と書籍は対象外とする。
2. 技術と製品の決定には共通の手順を使う。提案と人の裁定を区別し、決定の根拠と変更範囲を残す。
3. 既存の技術決定記録（ADR）、製品決定記録（PDR）、索引、決裁待ち一覧については、参照元と検査が移行するまで従来の配置と承認手順を守る。

## Options considered

- A. 用途を統一して既存の形式を読み続ける。移行中は複数の形式を扱うが、履歴と参照を保てるので採択した。
- B. 種類ごとに別の手順を維持する。切り替えは不要だが、同じ判断を複数の場所に書く恐れが残るため見送った。
- C. 全記録を一括で変換する。形式を早くそろえられるが、参照切れや決裁履歴の欠落を検知する前に旧記録を失うため見送った。

## Consequences

- Positive — 採択の根拠と生成した説明を区別できる。
- Negative — 新しい環境では必要なスキルを個別に導入し、既存の記録を読む仕組みも点検する必要がある。
- Neutral — 過去の裁定、公開範囲、既存の検査は変えない。

## Consistency with other decision records

既存記録を照合した。ADR-0051 の決裁手順、ADR-0092 の生成方針と ADR-0118 の配置を維持する。
この決定は記録の選び方を補う。既存の決定を置き換えない。

## Decision (2027-01-02)

[所有者が A 案を採択した](https://github.com/hironow/dotfiles/issues/929#issuecomment-8306546980)。共通指示と復元リストを調整し、配布前に検証する。
