# ADR 0116 — アカウント別の設定フォルダには、名前を指定した時だけ共通のガードを配る

- **id**: ADR-0116
- **title**: アカウント別の設定フォルダには、名前を指定した時だけ共通のガードを配る
- **status**: Accepted
- **date**: 2026-12-30
- **deadline**: 2027-01-13
- **decided-date**: 2027-01-02
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code and Codex (owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [0037](0037-layered-claude-settings-fragments.md)
- **consultation-trace**: [Issue #917](https://github.com/hironow/dotfiles/issues/917)、[所有者の決定](https://github.com/hironow/dotfiles/issues/917#issuecomment-8287764883)

## やさしい説明

アカウントごとの設定フォルダには、利用者が名前を指定した時だけ、禁止する操作のチェックと共通の指示書を入れる。
表示やモデルの好みは変えない。チェックを使えない時は、どこにも配らずに止まる。

## Context

`CLAUDE_CONFIG_DIR` で Claude の設定フォルダを分けられる。
従来の同期先は `dump/harness/agent-homes.json` に宣言したホームだけだった。
公開リポジトリに機械ごとの名前を書くと、利用者のアカウントが分かることがある。
既存ホームと同じ配り方では、利用者の環境変数やモデルも変わる。

## Decision

1. `~/.claude-accounts/` 直下に実在するフォルダを `account-<名前>` で選ぶ。名前には小文字の英数字とハイフンを使う。引数なしと `all` で配る先は変えない。
2. `agent-hook` の登録、`permissions.deny`、`permissions.defaultMode`、`skipAutoPermissionPrompt`、`CLAUDE.md`、`AGENTS.md`、`docs/agents/` に限る。禁止項目は既存の一覧に追加し、権限モードは既存値を優先する。
3. 名前が見つからない、リンクを経由する、利用者の指示書を上書きする、ガードを登録できない、または Windows で実行する場合は、理由を示して全ホームの変更前に止める。
4. 初回の設定を退避する。同期したものを見分けられるようにし、取り消す時に利用者のファイルを消さない。

## Options considered

| 案 | 利点 | 負担と判断 |
| --- | --- | --- |
| A. 名前で指定する | 対象を限定でき、名前を公開せずに済む | 指定し忘れると更新されない。利用者の選択を優先して採用 |
| B. 全フォルダを自動で探す | 配り忘れを減らせる | フォルダを作っただけで配布対象になるので不採用 |
| C. 共通設定にリンクする | 配布処理が少ない | 複数のアカウントの設定が一体になり、既存値を守れないので不採用 |

## Consequences

- Positive — 指定したアカウントに限ってガードを使える。
- Negative — 更新には毎回名前が必要になる。共通の禁止項目を削除しても、利用者が追加した行と区別できないので自動では消さない。
- Neutral — `just doctor` の対象は増やさない。個別の確認には `just sync-agents-preview account-<名前>` を使う。

## Reversal

初回の設定に戻す前に、後から加えた編集を別に保存する。同期で追加した指示書を退避し、利用者が置いたファイルは残す。

## Consistency with other decision records

ADR-0037 の設定の重ね方は宣言済みホームに引き続き適用する。明示的に選ぶアカウントのフォルダだけを今回の対象とする。既存の決定の置き換えはない。

## Decision (2027-01-02)

- [x] Accept (A 案) / [ ] Accept with changes / [ ] Reject / [ ] Defer
- Hiroto N. (@hironow) が 2027-01-02 に A 案を採択した。[決定の記録](https://github.com/hironow/dotfiles/issues/917#issuecomment-8287764883) に基づく。
- 次に #917 で配布・取り消しの手順と、隔離した設定でのガードの動作を検証する。
