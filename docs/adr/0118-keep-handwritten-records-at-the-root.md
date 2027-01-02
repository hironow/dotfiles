# ADR 0118 — 手書きの判断と作業記録をルート直下の大文字のファイルにそろえる

- **id**: ADR-0118
- **title**: 手書きの判断と作業記録をルート直下の大文字のファイルにそろえる
- **status**: Accepted
- **date**: 2027-01-02
- **decided-date**: 2027-01-02
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Codex (owner session)
- **author-contact**: @hironow
- **supersedes**: [0092](0092-generated-docs-code-as-spec-provable-glossary.md) D4 の意図と引き継ぎのファイル名・配置のみ
- **superseded-by**: none
- **related**: [0117](0117-compare-each-file-with-the-last-synced-content.md)
- **consultation-trace**: [所有者の決定](https://github.com/hironow/dotfiles/issues/928#issuecomment-8304541112)

## やさしい説明

作業の目的と次の一手を、リポジトリを開いたときに見つけられるようにする。
人が決めたことと、コードから生成できる説明を分ける。

## Context

ADR-0092 D4 は手書きの作業記録を生成対象から外し、意図と引き継ぎの例に `docs/` 配下のパスを挙げていた。
共通指示と面談用のスキルもその場所に書くため、生成した説明と同じ場所に作業記録が残る。
場所を変えると、古いパスの除外規則だけでは非公開の内容を守れない。

## Decision

1. 新しい手書きの記録は必要なものだけをルート直下に置く。拡張子を除く名前は大文字にする。
   本人の意図は `INTENT.md`、作業状況と次の一手は `HANDOFF.md` に記す。
2. 手書きは指示、判断、作業記録と README の短い導入に限る。
   利用者、設計、受け入れたリスクの判断を残す場合は、実装の説明を写さない。
   既存の脆弱性報告窓口を上書きしない。
3. 旧ファイルは参照用に残す。旧版を自動で移動、削除、公開しない。
   追跡方針を引き継ぎ、このリポジトリでは新旧の作業記録を Git の対象外にする。
4. ADR、PDR、決定一覧、計画、調査、用語集の検証記録と既存のツール用指示は、それぞれの管理規則と場所を維持する。

## Options considered

- A. 新しい記録をルート直下に統一する。旧記録を照合する負担はあるが、書き先が一つに決まるため採用した。
- B. 旧パスを使い続ける。移行は不要だが、生成対象と手書きの記録を保存場所で区別できないため見送った。
- C. 新旧の両方に書く。古い読者も更新を追えるが、食い違いや非公開情報の混入を招くため見送った。

## Consequences

- Positive — 読む人は作業の意図と引き継ぎを同じ場所で見つけられる。
- Negative — 古い指示を持つ環境との併用中は、再開前に新旧の内容と追跡状態を照合する必要がある。
- Neutral — 説明の生成と検査、作業記録の所有者と承認手順は変わらない。

## Reversal

ADR-0092 D4 の `docs/intent.md` と `docs/handover.md` の配置だけを改める。
戻す場合も双方のローカル記録を保全し、内容と除外規則を確認してから書き先を切り替える。

## Consistency with other decision records

既存の決定を調べ、旧パスを示す ADR-0092 D4 について起票者と決裁者の連絡先である所有者に確認した。
ADR-0092 の生成方針、ADR-0051 の決定記録、ADR-0117 の同期時の編集保護は維持する。

## Decision (2027-01-02)

[所有者が A 案を採択した](https://github.com/hironow/dotfiles/issues/928#issuecomment-8304541112)。
共通指示、記入手順と除外規則を更新し、配布前に差分を確認する。
