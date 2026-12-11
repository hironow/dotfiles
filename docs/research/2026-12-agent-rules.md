# AI 向けルール：何を機械に任せ、どの文を削れるか

基準は `fccae84d`。[区画別の分類・根拠・未実装候補](2026-12-agent-rules-evidence.md) と [対象一覧](2026-12-agent-rules-inventory.md) は Markdown 236本と外部 gitlink 32件の全パスを含む。236本がすべて AI 向けという意味ではない。外部リポジトリの内部、同期済みホーム、未追跡の作業記録は対象外。行番号はこのコミットを指す。

## 入口と適用先

|対象|読む契機／扱い|
|---|---|
|`CLAUDE.md` → `AGENTS.md`|このリポジトリの `always`。1行の import は重複ではない。worktree、署名、権限、停止・復旧は残す。|
|`ROOT_AGENTS.md`、`ROOT_CLAUDE.md`、31 spoke|配布元。hub は `always`、spoke は hub のトリガーから読む `task-specific`。dotfiles のテストだけでは利用先のソースを規制できない。|
|`emulator/AGENTS.md`|emulator 内で適用。ADR-0014 により上流ではなくここが正本。root の Python 設定ではなく `emulator/pyproject.toml` を変更する。|
|`plugins/` の25本|14 skills、4 references、3 agent 定義はプラグインの利用時、4 README は発見用。数値集計の実体は各 `scripts/parse-results.py`。数値を解釈して次を提案する指示は別に必要。|
|`agents/test-generator.{md,toml}`、`config/pi/agents/*.md`|ハーネス別の入口。`agent-definitions-in-sync` が Markdown と TOML の本文等を照合する。片方を消すと読み手を失う。ファイルが一致しても権限が等しいとは限らない。|
|`templates/agent-baseline/`|採用先用。`just scaffold-agent-baseline` はコピー、`just sync-agents` は別経路。既存利用先に新しい lint が自動配備されるわけではない。|
|設計資料・運用手順|ADR 102本＋索引は `discoverable` な決定の出典。24計画は当時の手順、12 runbook は診断・復旧時の `task-specific`。古い計画の squash 指示を現行手順に転記しない。現行契約は ADR-0103。過去の意思決定自体は消さない。|

**非 Markdown の確認。** `.cursor/environment.json` と `.cursor/{install,start}.sh` は環境起動用。追跡された `.cursorrules`、`.cursor/rules/`、`.mdc`、Copilot instructions はなし。`.claude/settings*.json` と `.claude/settings.profiles/` は実行設定で、ルール文書の複製ではない。`scripts/jev_core.py` の `SESSION_RULES`・worker prompt・評価項目と `config/pi/extensions/jev-sonnet-fallback.ts` の評価項目は実際の入力。`scripts/jev_{claude,pi,headroom}_verify.py` 内の入力は検査専用。`index.html` は公開説明。`.semgrep/rules/meta/` の Markdown 違反例はテストデータであり、削除しない。

## コードに移した判定

|元の文・対象|実装・検査経路|残す範囲|
|---|---|---|
|`emulator/AGENTS.md:80–81` の3モジュール禁止|`emulator/pyproject.toml` で Ruff `TID251`。`requests`・`httpx`・`anyio` の静的 import を拒否。`just emu-lint` と `.github/workflows/test-emulators.yaml` の Ruff が同じ設定を読む。HTTP の2件には既存のローカル Semgrep 規則もある。|`aiohttp` と `asyncio` を選ぶ方針は残す。依存パッケージ内の使用や動的 import まで禁止できるという意味ではない。|
|同 `:78` の辞書反復|同じ Ruff で `SIM118`。既存の `python-avoid-dict-keys-iteration` に加え、ホスト側の emulator workflow でも検出する。|辞書の keys view が必要な演算までは禁止しない。|
|配布 `python-tooling:135` の関数・メソッド内 import 禁止|雛形の `agentcore-python-function-import`。同梱の正常・違反 fixture を持ち、採用先 `just check` → `just semgrep` が採用先の Python を検査する。|雛形なしの利用先、未更新のコピー、解析対象外は保証しない。配布元の指示は消さない。|
|`emulator/AGENTS.md:79` の多重コンテキスト|Ruff `SIM117` が、途中に処理を挟まず結合できる入れ子を拒否する。|括弧自体を必須にする lint ではない。外側で処理してから内側を開く場合は許可。|
|配布 `go-tooling:33–78` の Go JSON import|雛形の `agentcore-go-json-import`。標準 `encoding/json`、`encoding/json/v2`、`encoding/json/jsontext` の import を検出。|`vendor/` を除外。他の場所にある第三者所有のコードや生成物は、採用先で対象外を指定する。既存 Go モジュールの移行や配布済みの gate 更新を意味しない。|

追加でコード化したローカル要件：

|元の要件|チェックと、確認できる範囲|
|---|---|
|`tests/README.md:13–15` のテスト登録|`test_root_recipes_select_every_top_level_pytest_item_once` が本物の `just test`・`test-install` の pytest 引数を偽 uv で記録。直下の全テストモジュールを指定した `pytest --collect-only` の node ID と、両レシピの引数で実際に選ばれる ID を重複込みで照合。コンテナでのテスト成功とは別。|
|`docs/portless-urls.md:49–53` のポート対応|`emu-api-portless-aliases` が `emu-api` の既定順と base port を alias 登録コマンドに照合。別に使い捨て環境の偽 `bunx` で既定・明示指定の引数を確認。稼動確認や任意のサービス集合に対する alias 登録はしない。|
|`docs/adr/README.md:14–20` と decision queue の参照|`adr-index-and-queue-targets` が追跡 ADR の命名、番号、索引との一対一対応、queue の ADR 行の最終リンクを照合。さらに pending と決定ログを通して同じ ID の二重登録を拒否する。ADR-0051以降と採用後の全 PDR は対応する行を要求する。欠番や導入前の旧 ADR に行を要求しない。決裁の真正性は判定しない。|
|採択済み ADR の本文不変|PR の `just repo-lint --check-adr-parent` はテスト対象 merge commit の第一親と HEAD の Git blob を比較。Accepted・Superseded・Deprecated は status 行だけを変更可能とし、削除・改名による置換も拒否。作業ツリーの未コミット文面の比較ではない。|
|`AGENTS.md:56–57` のテキスト codec|`just meta-semgrep` が既存の `test_text_io_encoding.py` に加え、第一者の追跡 Python を明示指定する。`Path.read_text(encoding=None)`、ファイルのリテラル `cp932`、`subprocess.run(text=True, encoding='cp932')` 等を拒否。ファイル側の UTF-8 BOM・ASCII、bytes の subprocess は妨げない。`python-subprocess-text-errors` はリテラル `text=True` / `universal_newlines=True` の呼出しに `errors="replace"` を要求する。実行時にしか判別できない呼出しは対象外。|
|Jev が送る評価質問|Python の実リクエストと Pi の fetch 引数で同じ `tests/unit/jev_questions.json` の全文・基準の順序を検査。Codex 固有の2問を通常の質問には含めない。評価回答の品質を採点するテストではない。|
|プラグインの GRIT 採点表|`plugins/grilling/scripts/scorecard/` の Go ソースを利用先でビルド。4つの 1–5 の整数のみ受理し、ASCII の図、棒、合計と日本語の凡例を出力。採点と助言は従来どおりスキル側。|

`plugins/autodesign/skills/setup-design/SKILL.md` から使う `eval-composite.sh` は、mikefarah/yq v4 を必須とした。設定の YAML を読めないときに grep/sed で推測しない。セットアップ前の `--check-yq` と実際の評価は同じ版検査を通る。選択した評価器・重み・閾値を全て検証してから起動し、終了失敗・数値欠落時は総合点を出さない。`html-validate` は単体用。この外側の検査だけでは個別評価器がツール失敗を正常な数値に変える誤りは検出できないため、後続の6件で個別評価器も修正した。

型だけで実装したことにはしなかった。これらは値の型ではなく、構文、選択結果や異なるファイル・版の対応に関する規則である。`just` の入口の存在は、実際に既存の外部利用先で必須 CI に設定された証拠にはならない。

## ローカル検証の結果

- `git ls-tree -r fccae84d` と一覧を独立に比較し、Markdown 236パス、gitlink 32パスの欠落・重複なし。
- `cd emulator && ruff check .`：Ruff 0.17.4、対象47ファイル、違反なし。基準版では通った `requests` の別名 import、`from httpx import Client`、`from anyio.lowlevel import checkpoint` の3例は変更後に `TID251`、辞書の `.keys()` を反復する例は `SIM118`。正常対照2例は前後とも通過。
- `just agent-baseline-test`：Semgrep の fixture は3/3成功、雛形の e2e 選択・失敗伝播も通過。別の使い捨て Git リポジトリに雛形をコピーし、`just semgrep` が async メソッド内の import で `agentcore-python-function-import` を出して失敗、同じ import をモジュール先頭に移すと成功した。
- `pytest -q tests/unit/test_autoreview_scripts.py`：13件成功。次の対象選択、上限、停滞、振動による停止を含む。LLM の判断やプラグイン全体の実行を保証するテストではない。
- 独立した計画レビューの指摘は hosted emulator lint の辞書反復チェック漏れ1件。再現して `SIM118` を追加した。GitHub Actions の実行、既存の他リポジトリへの適用、ホーム同期は検証に含めない。

第2段階のローカル検査では、`tools/repo-lint` の `go test ./...` と `just repo-lint` が通過した。文字コードの Semgrep fixture は3/3成功し、同じ3規則で追跡 Python 299ファイルを走査して違反0件。`test_text_io_encoding.py` と `test_podman_recipes.py` の pytest は84件成功した。全 CI の結果ではない。

追加レビューで見つかった反例も、変更中の worktree と使い捨て Git リポジトリで確認した。

- 全モジュールの引数があっても `-k 'not test_devcontainer'` で収集数は131→98（33件消失）。追加テストはパス数ではなく選択された ID を比較する。
- 異常な codec は基準版の AST 検査を通過した。新しい lint に `.semgrepignore` 付きの使い捨て repo で `scripts/`、`tests/unit/`、`emulator/` 内のファイルを実際の gate と同様に明示指定すると、3件すべての `cp932` を拒否した。
- PR 用の差分検査をローカル Git の連続するコミットで実行。status のみの変更は終了0、同時に Decision の1文字も変える場合と旧ファイルの rename はそれぞれ終了1。実際の GitHub PR イベントは未検証。
- 追加の使い捨て Git 履歴テストでは、決裁キューだけから行を削除／他ファイルに付け替え／連絡先や相談 PR を不正にすると親差分 gate が失敗。Proposed の期限を本文だけで変更しても失敗し、キューも更新すると成功。裁定後に索引を Proposed に残した場合も失敗する。旧 ADR に行を要求せず、新規 PDR は低い番号でも対象とする。対象は Git blob で、未コミットの修復で HEAD を正常扱いしない。
- 一時ファイルをテキストモード・`encoding=None` で開く反例を Semgrep に追加。`NamedTemporaryFile` と `TemporaryFile` の負例、UTF-8 と bytes の正常例を含む同設定の fixture は5/5成功。

- 第3段階：追加の `errors` ルールは修正前の299ファイルで17件を検出。診断用15箇所は `replace`、識別子を検証する2箇所は両ストリームを bytes として受け取り strict に復号する処理に移した。不正バイトが stdout・stderr のどちらにあっても拒否し、正常に復号できた非ゼロ終了では診断を保持するテスト3件が通過。
- 第3段階の文字コードの Semgrep fixture は4/4成功。追跡 Python 299ファイルを同じ4規則で走査して違反0件（新規 `errors` 規則は修正前17件）。関連 pytest は186件成功・2件スキップ、Jev の Bun テストは42件成功。スキップ分を成功に含めていない。
- 使い捨てコピーの Jev 評価基準を `Small, well-specified` から `Hard, ill-specified` に変えて件数を維持すると、変更前の Python/Bun テストは両方通過、変更後は両方とも該当の質問の不一致で失敗。ライブモデルへの送信なし。
- GRIT のプラグイン単体を別の場所にコピーし、無関係なディレクトリから `5 3 2 4` を指定して14/20を確認。範囲外の点数は非ゼロ終了・stdout なしで、利用先にファイルは作られない。Go の単体テスト・ローカル lint も通過。公開・配布はしていない。

- autodesign の基準版は yq 不在でも簡易パーサに進み、有効な設定を `eval_target not found` と誤報。変更後は同じ条件で yq v4 が必要と明示し、評価器の起動0回。別のディレクトリにプラグインをコピーして、実際の yq と代替評価器で、空白を含む target が1引数のまま渡り、60点と80点・重み1:3から75.00点、同時に2制約を下回る場合の優先順も確認した。`tests/unit/test_autodesign_composite.py` は16件成功。対象の ShellCheck・Ruff と、変更した Python の linux/win32/darwin 向け ty が通過。Chrome、ネットワーク、パッケージ導入を使った実評価ではない。

- `SIM117`：隣接した入れ子は基準設定で exit 0、変更後は同ルールで exit 1。外側のブロックで内側の context を準備する例と結合済みの例は前後とも成功。実際の emulator ソースも Ruff を通過した。
- `adr-index-and-queue-targets`：正しいリンク付きで同じ ADR を両方の表に載せた fixture は、既存規則では検出できず、新しい重複チェックで検出。旧記録に queue 行を強制していない。

- Go import の通常スキャンでは、`vendor/` 除外前は3ファイル（所有コード、直下 vendor、入れ子の vendor）、除外後は所有コードの1ファイルだけを検出。最終の `just agent-baseline-test` は雛形の4規則の fixture と使い捨て利用先での `just semgrep`・e2e 選択を通過した。同じ作業ツリーで `tools/repo-lint` の `go test ./...` と `just repo-lint` も成功した。

## 削除指示（承認後、元の文書だけを変更）

**新しい lint に移した文：** `emulator/AGENTS.md:78,80–81` は、承認後に「HTTP は aiohttp、並行処理は asyncio。辞書反復と禁止 import は `just emu-lint`（`emulator/pyproject.toml`）で検査する」という1行の案内に置換する。禁止モジュールをもう一度列挙する必要はない。対して、配布用の `python-tooling:135` は、雛形未採用の利用先にとって唯一の案内になり得るため削らない。

`emulator/AGENTS.md:79` は、承認後に「結合は `just emu-lint` の SIM117。複数行では括弧を使う」と短縮できる。括弧の方針まで削らない。配布 `go-tooling` の禁止 import 一覧は、雛形を採用していないリポジトリにも適用されるため残す。

**追加実装後の削除指示：** 承認後に `docs/portless-urls.md:51–52` の括弧内の手書きサービス順を削り、`just emu-api` の既定引数と `emu-api-portless-aliases` を参照する。登録コマンドと「base＋位置」の説明は残す。`tests/README.md:14` は `test_root_recipes_select_every_top_level_pytest_item_once` への案内に短縮できるが、直下と `unit/` の使い分けは残す。ADR 索引の規約は命名理由・後継記録の書き方への唯一の入口でもあるので全文削除しない。

以下は gate がなくても重複を取り除けるもの。行を消す前に右欄の導線が残ることを確認する。基準版に対する予測行数であり、実削除数ではない。

|ファイル・範囲|削除・置換する内容|残す導線と条件|
|---|---|---|
|`ROOT_AGENTS_docs_agents_frontend-ci.md:8–11`（151→147）|共通の p50/p95 目標と before/after 報告の再掲を削除。|直前の `ci-speed.md` への案内と同 spoke 6–9。required checks の前後照合は別要件なので残す。|
|`ROOT_AGENTS_docs_agents_testing.md:107`（153→152）|web/mobile でも e2e に mock を入れない、という繰り返しの1行を削除。|同文書の e2e 定義・禁止事項 58–64、75–84。Python 用 lint が全言語を網羅したからではない。|
|`emulator/AGENTS.md:122–128`（134→127）|TDD の例の最初の7ステップを削除。残すステップの番号を整える。|同文書 10–14、20–26、42–44、70–74、131。`just emu-fmt` / `just emu-lint` とテスト頻度は消さない。|
|`plugins/autoreview/skills/review-loop/SKILL.md:62–65`（基準版）|**削除指示を撤回。** 現行版の「比較結果に従う」を消さない。|別ファイルで同じカテゴリが悪化しても `revert`。集計表で主ファイルだけを見た判断に戻さない。|
|同 `references/decision-logic.md:77–86`（97→90）|停止条件の二重記述を `scripts/next-target.sh` への案内にまとめる。|`skills/review/SKILL.md` からの実行と `tests/unit/test_autoreview_scripts.py`。skip の記録、未訪問ファイルの再探索、逓減と総予算の判断は残す。|
|`emulator/emulate/README.md:20–22`（26→25）|ポート変更時の二重の更新指示だけ削除。|同段落の `docs/portless-urls.md` リンクとリンク先49–53。既定の emulate ポートは `emu-api-portless-aliases` が照合する。他の Compose サービスや現在の登録状態の保証には広げない。|
|`docs/runbook/emudhra.md:18–32,39,55`|手書きの版数表を削り、枝を含む値は incident JSON の `floors`、Rust への助言は `advice` を参照。存在しない `test_ca_version_pins.py` は `ca-incident-floors` への案内にする。|`tools/ca-doctor/incidents/emudhra-2026.json`。Go 側 `tools/repo-lint/internal/rules/ca.go` は pin を検査するが、全アプリの Cargo.lock や実行中の CA ストアを修復しない。|

**重複ではなく誤記なので、削除だけで意味を変えないもの：**

- `templates/agent-baseline/.semgrep/README.md:21–22` と `index.html:255` の「毎 commit、Semgrep を実行」を削除・訂正。実際の `.pre-commit-config.yaml` は root と template で異なる。雛形では `just check` の中で Semgrep が動く。
- `.semgrep/README.md:16–18` の「この repo に e2e はない」を削除。雛形の禁止ルールへのリンクと `emulator/tests/e2e/` の区別を残す。
- `USAGE.md:8` の「install.sh never uses sudo」は zsh 不在時の説明に限定する。`README.md:48–51` の Podman と WSL 例外・スクリプト全体を sudo 実行しない警告は残す。
- `ROOT_AGENTS_docs_agents_rust-tooling.md:59` の shebang を `[script]` に訂正。同じ箇所の `set -euo pipefail` は実行失敗を隠さないために必要。
- `docs/runbook/windows-host.md:144` の消滅したテスト名を `tools/repo-lint/internal/rules/justfile_facts.go` の recipe 検査と Windows workflow への案内に置換。両者の挙動が同じと保証するものではない。

## まだコードで置き換えてはいけない文・次の検査

|対象|次に調べる／実装する検査|今は残す理由|
|---|---|---|
|emulator の関数内 import|`emulator/pyproject.toml` で Ruff `PLC0415` を有効化。26箇所のうち24箇所は先頭に移動。残り2箇所は同一 MLflow テストの任意 SDK で、サービス確認前に import しないための行単位例外。|導入前後の pytest 収集は順序を含め同じ587 ID。別に `test_podman_remediation.py` と `test_podman_support.py` の126件を実行して全件成功。実サービスの動作証明ではない。|
|文書の文字コードと GRIT の重複|承認後は `tests/README.md:75` の二重の列挙を `docs/runbook/windows-host.md` の文字コード節と `just meta-semgrep` への参照に短縮。runbook の「unit のみで enforced」は AST と Semgrep の両検査に訂正する。|ロケールの理由は runbook に残す。`grit-grill/SKILL.md:70–97` の手書き見本は Go 非導入環境のフォールバックでもあるため、Go 必須にしない限り削らない。|
|autoreview の全カテゴリ回帰|実装済み。下表の `scan-iteration.py` が同じファイル・カテゴリ・規則・版で比較し、あるファイルの改善で別ファイルの悪化を相殺しない。|同件数での単純化、spec-review の意味評価は別途判断。|
|plugin の scope、判断、数値計算|`plugins/_shared/check-scope.sh` はサポートする操作に限定。評価設定・スケジューラ・パーサは該当 plugin の入力と出力でテストする。|外側の変更に確認を求めることと書き込み禁止は異なる。実装差がある評価器を prose の削除で正当化しない。|
|agent の権限・レビュー完了|このセッションの Pi `get` と capability 一覧で user の `egm-reviewer`、4 tools、fresh、モデル継承を確認。これは起動後の receipt ではない。dotfiles の Jev は呼出し入力を調整するが、実効 child tool plan と acceptance は外部 `pi-subagents` が生成する。|「独立したレビューをした」「承認を得た」は lint、型、一致する文字列だけでは保証できない。|
|ポートの公開可否、テストの real I/O 性、決裁者の承認|上表の自動検査は手順のうち機械的な部分のみを置き換える。|プロトコルやテスト種別を選ぶ理由、誰が採択したかを示す記録は削除しない。|
|配布先の規則全般|Go の import・TS の e2e・CI の出荷 OS 行列・生成物の再生成差分などは、対象言語・配布物がある採用先の gate に置く。|この repo だけで全適用先、全言語、外部の必須チェック設定まで変更する権限はない。|

**未完了項目の読み分け。** 「まだ実装していない」と「コードだけでは置換できない」は別である。

直前の棚卸しに残った6件の置換先（[基準版での観察](2026-12-agent-rules-evidence.md)）：

| 対象 | 実装した検査 | 承認後に短縮できる部分／残す部分 |
| --- | --- | --- |
| autoreview | `scripts/scan-iteration.py`（plugin 内）。変更予定の全ファイルをカテゴリごとに走査し、同じ対象・規則・版で比較する。対象外のコミット差分や走査失敗なら判定を出さない。`next-target.sh` は crash で直前の測定を上書きしない。 | reviewer の手集計をスクリプト呼出しに置換。横ばいの単純化、定性レビュー、revert の許可は残す。 |
| autodesign | 5つの個別評価器で、評価できなかった結果を正常な数値にしない。Lighthouse は既存 CLI と自分が起動した一時 loopback サーバーだけを使う。 | 自動計算式の重複説明だけ短縮可能。依存ツール、CLI の findings 終了値、採点指標の意味は残す。 |
| Compose | `compose-portless-http-aliases` は明示した HTTP 対象の service・container port とマニフェストの既定 published port を登録コマンドに照合する。 | `docs/portless-urls.md` の手照合指示は lint への案内に置換可。登録コマンド、非 HTTP の除外理由、利用者のポート上書きは残す。 |
| workflow | `workflow-action-pinned-to-a-full-sha` を行正規表現から repo-lint の YAML scalar＋コメント検査に移行。step と再利用 workflow が対象。 | 旧 Semgrep 実装・専用 fixture は置換済み。SHA が実際に版タグを指すか、組織の allowlist は別であり、採択済み ADR は削らない。 |
| 決裁記録 | PR の親版との比較で、新規 ADR/PDR と Proposed からの裁定を検査。必須連絡欄、日付、queue の一意な行・所在・相談 PR・source を照合する。 | 同じフィールドの手照合は短縮可。決裁権やリンク先での同意は証明しない。過去の採択本文を変えない。 |
| 編集 scope | `plugins/_shared/check-scope.sh` と3配布コピー。Edit/Write のパスを config のある作業ディレクトリから解決し、許可リストと照合。ルート直下のログだけを例外にする。 | 曖昧な suffix/basename 説明は廃止。範囲外の ask、jq 等がない場合の既存例外、シェル操作は対象外という説明を残す。 |

独立計画レビューの3指摘は採用した。主ファイルしか比較しない実装では別ファイルの悪化が見えず、従来スケジューラの `$6 + 0` は空の crash 測定を0にした。また ADR ヘッダだけでは決裁キュー未登録を検出できない。使い捨て Git リポジトリで新規 ADR の行なし→exit 1、正しい pending 行→0、Accepted 後に pending のまま→1 を確認した。

`test_plugin_measurements.py`、`test_autoreview_scripts.py`、`test_autodesign_composite.py` は合計43件成功（スキップなし）。同梱スクリプト、代替ツールの失敗・測定値、2ファイルの回帰を検証した。実 Chrome での採点や既存利用先への配布の証拠ではない。

編集範囲フックの関連テストは34件成功。初回の結合検査は Go 2ファイルの `gofumpt` 違反で停止した。整形後に同じ順序で再実行し、34件、`golangci-lint`、workflow の Semgrep fixture 13/13 がすべて通過した。

- 採用先の入力が先に必要なもの：配布先ごとの出荷 OS・CI の必須ジョブ、アプリ固有の real/fake 境界・PII、公開対象の成果物、Go の生成物・外部所有範囲。ここで雛形を直すだけでは既存利用先の CI を変更できない。
- 人の判断として維持するもの：決裁、対象と採点の妥当性、復旧や再試行の許可、レビューの独立性。ルール文を減らすために固定値を返すチェックは作らない。

### 「全件」の範囲と未解決の候補

基準コミットの Git tree と対象一覧をもう一度集合比較した（拡張子の大小を無視）。Markdown 236本＋gitlink 32件で、一覧の欠落・余分・重複はいずれも0。現在の作業ツリーには、この監査自身が追加した Markdown 3本が別にある。これは**パス一覧の網羅性**であって、各段落に対し実用可能な検査をすべて実装したという証拠ではない。[区画別の根拠表](2026-12-agent-rules-evidence.md)は基準版を記録しており、そこで挙げた提案は、上で実装した6件だけではない。

- `just semgrep-test` の guardrails 部分は入力全体の findings が1件以上なら通る。個々の規則の取りこぼしを拒否する検査とは区別する。実際の fixture scan は166 findings・エラー0、宣言116規則のうち発火したのは58規則だった。これは [ADR-0094](../adr/0094-vendor-semgrep-guardrails.md) の採択時に明記された限界であり、壊れた58規則を発見したという意味ではない。陽性・陰性 fixture の拡充は別作業。採択済みの元 fixture は無断で改変しない。
- 配布 `commit-discipline` の `!` と `BREAKING CHANGE:` は、雛形の `tools/commitmarkers` と `quality-gate.yaml` の PR ステップで照合する。対象はイベントの base..head の非 merge コミット。差分が実際に互換性を壊すか、変更が一つの論理単位かは判断しない。独立レビューで Python 製の新規 CLI は言語方針に反すると確認し、Go 標準ライブラリに変更した。利用先で必須 CI に採用されるまでは配布元の指示を削除しない。`draft-ci` は下記の採用先用検査に移した。
- ADR-0103 の GitHub 側 merge 設定のずれはローカルの文書や Git 履歴から判定できない。任意の読み取り専用診断は候補だが、組織設定を照会・変更したとは扱わない。
- 新しい実行検査や雛形がない利用先では、発見の入口を残す。実行可能な検査と、承認・意図・外部権限を必要とする判断を分ける。削除指示表は公表・削除の承認ではない。

### 最終照合で判明した差分（作業ツリー）

- **draft PR:** `templates/agent-baseline/tools/draftci` は `.github/workflows` の `.yml` / `.yaml` を yq で読み、`pull_request.types` の `ready_for_review` と、各ジョブの明示条件または `needs` をたどった暗黙の skip を検査する。`always()`、`failure()`、`!cancelled()` で暗黙の skip が外れる子、fork 条件しかない親、`||` の抜けを失敗例にした。push-only・workflow_call-only と labeled-only CodeQL は別扱い。GitHub 式の完全な評価器ではなく、文書化した形で証明できない条件は通さない。雛形の quality-gate とそのドキュメントに入口を追加した。ローカルで雛形と dotfiles の現物を読ませたが、外部リポジトリに配布したわけではない。`just agent-baseline-test` も終了0。使い捨てコピーで `commitmarkers` と `draftci` の両 Go テスト、Semgrep fixture 4/4、e2e の選択と実行経路が通った。
- **autoreview:** `autoreview-bundled-decision-reference` は、skill の相対リンクと reviewer の `${CLAUDE_PLUGIN_ROOT}` を起点とする読み先が同じ同梱 Markdown に届くことを検査する。独立レビューの指摘1件を採用し、旧削除指示を撤回した。主ファイルが改善しても別ファイルで同じカテゴリが悪化する場合と、別カテゴリが悪化する場合を実コマンド＋代替 scanner で確認（2件とも `revert`）。人による単純化の評価や全プラグインのリンク検査ではない。
- **再照合:** 基準 Git tree の Markdown と gitlink を再抽出して一覧の268行と集合・重複を比較。欠落・余分・重複は各0。作業ツリーの追加 Markdown は監査報告3本。過去の削除指示を現行行番号で機械適用しない。

配布先用 `consumerpolicy layout --root DIR` は、Git index の justfile と Dockerfile の配置を検査する（gitlink は辿らず、`glossary/mod.just` は許容）。`consumerpolicy locks --root DIR BASE HEAD` はコミット済み `uv.lock` の LiteLLM パッケージ、そこへ至る通常・optional・dev 依存と既存版の上限を照合する。初回の依存同期にも `--locked` を指定。独立レビューで指摘された manifest のみの変更は、使い捨てプロジェクトで `uv sync --locked --offline --dry-run` が失敗し、lock を変更しないことを確認した。Docker イメージの中身、他形式の lock、リリース経過日数はこの検査の対象外。必須 TypeScript e2e の retry/mock 検査には、どの suite が必須かという採用先の入力が残る。全候補の出典は[区画別根拠表](2026-12-agent-rules-evidence.md)。

文書ファイルや上記の承認待ちの重複段落は削除していない。利用先の呼出し案内と、yq 必須化で誤りになった依存説明は更新した。特に、決定史、承認・失敗時の停止・復旧手順、配布先ごとの入口は保護する。
