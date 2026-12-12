# AI 向けルールの監査メモ（基準版）

`fccae84d` に対する8区画の静的照合。以下は**実装前の所見**で、個々の検査を実行した結果ではない。表の短縮案は作業指示ではなく候補。[採用した変更と削除指示](2026-12-agent-rules.md)、[重複のないパス一覧](2026-12-agent-rules-inventory.md) を参照。ファイル全域を同じ扱いにできるものはまとめた。

以下は `fccae84d` 時点の調査記録。「未実装」は基準版に対する判定。追試・実装後の状態（テスト選択、portless、ADR、Python codec を含む）と削除の可否は [最新の対応表](2026-12-agent-rules.md#コードに移した判定) を参照。

## 配布の入口と前半の spoke

**fccae84d／配布文書17件。今すぐ削れるのは frontend-ci の4行。** それ以外で「dotfiles の CI が通るから全利用先でも不要」と言える規則はない。行数は原文→削除案を適用した場合の予測。spoke のファイル名は `ROOT_AGENTS_docs_agents_<名>.md`。常＝always、作＝task-specific、参＝discoverable、保＝承認・復旧等を保護。各行の範囲はファイル全体。

|配布元・範囲（元→後）|分類|既存の証拠・限界／置換するなら何をどこで試すか|
|---|---|---|
|`ROOT_AGENTS.md` 1–233（233→233）|常・保|9–19の信頼境界、優先順位、人への停止報告、193–227の導線、229–233の迂回禁止は残す。`tools/agent-hooks/manifest.json:3–7` の command/files/secrets-guard は pre event 用、rtk は fail-open、formatter は未登録。全ホスト・全書込経路・全規則の強制ではない。23–24の包括的な断言は対象を限定して訂正。|
|`ROOT_CLAUDE.md` 1–28（28→28）|常・保|`@AGENTS.md` は Claude の入口。答案・レビューの独立性は repo lint では観測できない。出力書式の例外、他レビュアーへの切替・回数上限を残す。|
|bun-test-migration 1–75（75→75）|作|54–75は採用先の移行 CI へ：実 import から葉を一度だけ分類し旧新ランナーと TS program の包含関係を照合。コメント中の import、両 runner に入る葉、型エラーなのにテストは green を反例にする。件数一致だけでは等価でない。|
|ci-speed 1–169（169→169）|作・保|`tools/ci-audit/internal/{jobaudit,shardcheck}/` と `just ci-audit` / `ci-shard-check` は dotfiles で使えるが SaaS の必須チェック設定ではない。各採用先の最終 gate で独立収集した期待 ID と実行 ID を多重集合比較。空 shard、同数の重複＋欠落を拒否。予算・請求承認を機械判断にしない。|
|cli-tools 1–132（132→132）|参・作|操作例、互換性、終了状態の診断。個々の grep/find 使用を全 repo で拒否する根拠にはならない。`witr` の警告・不明・Windows 差異（92–122）は復旧資料。|
|commit-discipline 1–66（66→66）|作|19–34のメッセージ形は共有 commit-msg checker＋採用 repo の PR commit-range 検査へ。`feat!:` で footer なし、本文にだけ `BREAKING CHANGE:` を含む例を拒否。命令形や変更の論理的一体性は人が判断。commit hook を全件テストにしない。|
|core-shell-ports 1–161（161→161）|作・保|148–161は各サービスの起動 config 型と接続前 validation、採用先の実 wiring テストに直結。production+fake／local+本番 credential／選択矛盾で外部呼出しゼロを検証。語彙境界・改名承認は残す。|
|dependency-policy 1–107（107→107）|作・保|93–107の LiteLLM は配布対象全体。各 repo の変更前後で lock の正規化名・推移依存・イメージを検査する共有 checker が候補。新規導入・既存利用の拡張を拒否し削除を許可、既存上限と cooldown も確認。イメージ中身不明を clean 扱いしない。CLI 専用環境の免除を repo lock に流用しない。|
|docs-discipline 1–185（185→185）|作・参・保|24–49の生成同値は各採用先で再生成 diff（手編集、未追跡の新生成物も検出）。91–94の Accepted ADR は merge-base 側 status を読み削除・rename＋本文変更を拒否、所定の supersession のみ許容。既存 ADR を書き換えない。意図・引継・承認は差分検査で代替不可。|
|draft-ci 1–30（30→30）|作|採用先の workflow lint にイベント別 DAG 検査を置く。draft で親 skip でも `always()` 子が走る、`ready_for_review` 欠落、push-only 正常、fork gate だけの偽陽性が fixture。`tests/unit/test_workflow_gates.py:21–24,44–64` は dotfiles の列挙済み needs の集約を扱い、全配布先や draft 到達性の証明ではない。|
|egm 1–92（92→92）|作・保|`config/pi/agents/egm-reviewer.md` は宣言であって実効プロファイルでない。Pi dispatch で context=fresh、実効 tools、extension、完了 receipt を照合。プロジェクト上書きで write が追加、receipt 不明なら停止する fixture。異なる host の隔離・承認に一般化しない。|
|enforcement 1–84（84→84）|参・作・保|24–26の `quality-gate.yaml` は `templates/agent-baseline/.github/workflows/quality-gate.yaml`、配布 hook と違い採用先限定。39–64の一覧は manifest と登録先から生成できるが、failure mode、迂回禁止、人への依頼、復旧経路を落とさない。登録 disabled を enabled と表示する負例を配布ビルドへ。|
|formal-methods 1–46（46→46）|作・保|人が適用対象を宣言してから対象 repo の `just spec-check` に全 spec と seeded replay を接続。先頭モデル失敗・末尾成功でも gate が失敗する fixture。モデルが実装と同じ事象を表すか、受容リスクと補償は lint 不可。|
|frontend-ci 1–151（151→147）|作・参|**8–11を削除**（目標＋空行）。4–5が `ci-speed` を参照し、同 spoke 6–9に同一 p50/p95 と変更前後の PR 記載が残る。これは文章の重複除去であり強制済みだからではない。測定入口 `just ci-audit` は利用先で要導入。12–14の required checks 前後列挙は残す。採用先の TS gate には同名 package script が常に成功＋型違反の fixture、選択 gate には動的 fixture 変更で全 suite を実行する負例。|
|gcp-cost-guardrails 1–94（94→94）|作・保|81–94 が明示する `scripts/check_storage_bounds.py` / `just check` は dotfiles の宣言検査、`just gcp-cost-audit` は引数・資格情報つき実環境調査。全 GCP repo をカバーしない。採用先 plan-policy で KEEP のみ、dry-run、snapshot bucket の delete を拒否。用途を人が宣言し孤児回収は手動 dry-run、識別子は非公開。|
|go-tooling 1–171（171→171）|作・参・保|33–78は Go AST の import path 検査または depguard を各 first-party module の全 build tags 対象に導入。`.golangci.yaml:11–26` の enable に depguard はない。alias/blank import・Windows-only ファイルを拒否、外部 gitlink/vendor は不変更。型互換性・全 OS build、移行不能時停止・本番再起動禁止を残す。|
|headroom 1–21（21→21）|参・作・保|`scripts/jev_headroom.py`、`scripts/headroom_mcp.py`、`tests/unit/test_jev_headroom.py` は launcher/MCP 単位。doctor の事後警告は予防でない。対応 host の `command-guard` に `headroom init`／`wrap claude` と wrapper 経由の fixture、正常な `mcp serve` は許可。fail-open・Remote Control の復旧経路は残す。|

**適用順：** 文面だけの重複削除と、仕組みを導入してから行う削除を別に扱う。上記の新規候補は未実装提案であって全ホストで検証済みとはしない。共有 checker を作っただけ、scaffold に追加しただけでは既存 repo に届かない。配布対象・導入実績・必須 gate・陰性対照がそろうまでは spoke の指示を維持。担当17件に未調査ファイルなし。配布済みホーム、他 repo の branch protection、外部パッケージ・gitlink の中身は未調査。ゲート実行・デプロイ・repo 変更なし。

## 後半の spoke

16 ファイル・1,380 行を全読。以下の短名はすべて `ROOT_AGENTS_docs_agents_<短名>.md`。数字は元行数→提案後（対象は各ファイル L1–元行数）。T=task-specific、D=discoverable、A=常時適用する規範、P=承認・復旧等を保護。常時ロードするファイルはこの区画にはない。`scripts/sync_agents.py:699–710,1518` は参照先を配布先に合わせるが、利用先プロジェクトの CI は導入しない。dotfiles のテストや scaffold が緑でも全配布先で強制されるわけではない。

|短名・行数|分類|現状・処置（「候補」は未実装の提案）|
|---|---|---|
|hunk-review 20→20|T|6–20 レビュー対象の選択と案内順は人の判断。連番・ファイル行対応のみ出力ツールで検証可能。|
|iac-drift-policy 69→69|T/P|`ROOT_AGENTS_hooks_block-prohibited-commands.py:222–238` は一部 gcloud 文字列を拒否するだけ。67–69 は対象サービスを明示して訂正したい。console、kubectl、所有権、incident、同一セッション内の復旧 PR まで証明しない。26–47,57–65 を残す。PR の通常の plan の差分は意図した変更でも生じ、drift の証拠ではない。|
|naming 138→138|A/T/P|10–22 は framework/protocol の例外付き。70–87,100–123 は人の同意、既存 API、コメント削除前の主張移管を保護。候補: glossary を持つ利用先でコード anchor を構文解析し、識別子がコメントにしかない fixture を拒否。新語の妥当性は判定しない。|
|observability 75→75|T/D/P|`telemetry/compose.yaml:7–20` は受信基盤でありアプリの span/PII 検査ではない。利用先 integration gate に fake OTLP collector で伝播、親 ID、canary secret 非流出を検証（エラー応答でも検査）。未知の PII、backend の ADR、二重起動禁止 67–69 は残す。|
|performance 42→42|T|13–24 は利用先ベンチで AB 交互・同数を検査可能（最終 B 欠落を拒否）。閾値決定、比較条件、未確認の改善を採らない判断、入力契約は保持。|
|plain-language 64→64|A/P|42 は日本語 Markdown prose のみで AST lint 候補（句点2個の同一行は負、コード・引用内の句点は除外）。読みやすさ・意味保持は長さでは判定不可。回答・PR に repo lint は届かない。|
|plan-review 111→111|T/P|6–8,16–59,80–111 独立性・見解採否・fallback は保持。分散先の任意 harness の実行を dotfiles CI は観測しない。review runner を導入する場合は別 context ID・4回目拒否・書込み禁止を負例でテスト。prompt に書くだけでは制限にならない。|
|project-structure 83→83|T/D|31–61 dotfiles の `tools/repo-lint/internal/rules/justfile.go:273–301,359–410` → `justfile:1121–1122` はローカルのみ。利用先にも独立した checker を配るまでは削除不可。候補: tracked paths の重複 justfile、2個目 Dockerfile、glossary/mod.just と外部 gitlink の許容を scaffold fixture で確認。idempotence は対象操作を隔離して2回実行。|
|python-tooling 144→144|T/D/P|18–85: `justfile:1109–1113,1124–1131` は dotfiles の例外・対象プロジェクトに対するもの。実行 OS を自動推定しない。87–131 の canonical ANN は dotfiles root と異なる。候補: 利用先 lint で TOML を解析し Ruff/ty exact pin、抑制理由、ruff `PLC0415`/`SIM118` 等を規則ごとに確認（関数内 import、`.keys()` 呼出と値取得の対照例）。全て canonical で既に有効とは扱わない。82–90 の停止・承認は残す。|
|rtk 63→63|T/D/P|`ROOT_AGENTS_hooks_rtk-hook-claude.py:34,61` と Codex 版は別実装。`tests/unit/test_rtk_hook_wrapper.py` 等→unit。Pi/手動 agent、誤った同名 CLI、worktree 復旧手順、fail-open ≠ auto-approve は残す。|
|rust-tooling 106→106|T/D/P|59 の「shebang を保つ」は例65–71 の `[script]` と project-structure:52–55 に矛盾。**shebang の語のみ `[script]` に訂正**、中間 target の失敗を隠さない `set -euo pipefail` は残す。利用先 clippy に `undocumented_unsafe_blocks`, `unwrap_used`, `expect_used` を設定・例外範囲を検証（production helper の unwrap は失敗・test は許可）。全 release target と lint target の一致も検査。言語選択・SAFETY 理由の正しさは人。|
|semgrep 68→68|T/D|17–28 は scaffold の分離配置、dotfiles は併置も使用。`justfile:101–143` で native Windows skip、guardrails は合計 findings>0（全 rule の有効性ではない）。候補: 利用先 per-rule で ID・basename、ruleid/ok 双方と実際の scan 結果を照合。別 rule だけ発火しても欠落 rule は失敗。必要性判断 57–68 は残す。|
|skills-maintenance 115→115|T/D/P|`scripts/skills_lock.py:651–686,801–805`→dump/skills-lock-check は private/unknown と衝突等の一部。外部 hironow/skills の provenance gate、配布済み bytes はここで証明不能。19–22,58–79 の private・削除順・self-drop 制約と routing/fidelity の判断を維持。|
|tdd-workflow 36→36|T|8–31 は順序・失敗の意味が中心。green の CI だけから Red が先だったとは言えない。欠陥時の API と根因の両テストは保持。|
|testing 153→152|T/P|**107 の同一規則の言い直しだけ削除**。同じ配布ファイル 58–64,75–84 が例外なしで e2e に適用され、94–100 が web/mobile を e2e と指定する。入口 `ROOT_AGENTS.md:213`。`templates/agent-baseline/.semgrep/rules/testing/agentcore-testing-no-mock-in-e2e.yaml:1–24`→利用先 `just semgrep`、scaffold 自体は `justfile:131–180`。これは Python/path/列挙 API のみ。TS や自作 fake まで検出するから削るのではない。候補: 必須 TS e2e suite の AST lint で `describe` 側の retries>0 と agent.assert 等を拒否（別名 import と任意 exploratory suite も fixture）。118–129 の課金制限・credential・送信先の判断は別。|
|web-ui 93→93|T/D/P|`tests/unit/test_site_vendor.py:44–79`→dotfiles unit は自サイトの配布物の全件 digest/同梱物、他サイトや CDN・年齢を保証しない。利用先に manifest 検査を移植し未記載 chunk 追加・1 byte 変更を失敗させる。credential/コマンド掲載ページの self-host 義務、54–55 の版限定承認、実画面の色・キーボードは残す。|

直ちに安全な純削除は **1 行**（合計 1,380→1,379）。残りは利用先自身の gate の採用・負例確認が先。対象 spoke の未読なし。外部 skills・gitlink の中身、実際の配布先 CI・設定は未検査。ADR は変更対象外。検査は静的、gate 実行なし。

## ローカル指示・雛形・ハーネス

数は物理行（現状→今すぐ安全に整理した場合）。**常時**＝そのスコープの入口、**個別**＝タスク/エージェント指定時、**参照**＝discoverable、**保護**＝短縮で失ってはならない境界。静的確認のみ。リポジトリは未変更。

|ファイル・行|分類・行数|削除指示／残る入口と根拠|
|---|---|---|
|`AGENTS.md` 1–36,37–52,53–60,61–73,74–95,96–112,113–125|常時、運用境界は保護。125→125|配布元と実行先、worktree/main、sandbox socket、復旧・署名・PR承認・Windows固有条件は維持。レシピの列挙は参照化候補だが例外・trust decisionを含むので表ごとの削除不可。45の「0 targets」は実測扱いしない（下記）。56–57の全文削除は不可。`tests/unit/test_text_io_encoding.py:19–24,47–70` は一部ディレクトリとAPIを走査し、encodingキーワードがあれば値にもerrorsにも触れず通す。ローカルunit gateで `encoding='cp932'`、`text=True, encoding='utf-8'`（errorsなし）をNG、binary modeをOKにする。意図的な他encoding・strict decodeを棚卸ししてから強化。|
|`CLAUDE.md` 1|常時・保護、1→1|内容は `@AGENTS.md`。同一本文の二重保持ではない。消すとClaudeの入口が切れる。|
|`emulator/AGENTS.md` 1–75,83–103,105–134|サブツリー常時、134→127|**122–128だけ削除**。Red/Green/Refactor・最小変更・分離コミットは同ファイル10–14,20–25,42–44,70–74,131に残る。規則ID/ゲートなし：同一入口内の文章重複の除去でありCIでTDD順序を証明したわけではない。129のコマンド、132の頻度と26のdefect二層テストは別要件。脚本の冪等性は対象ごとの二回実行・状態比較、意図・小ささ・意味ある名前・過大mock・現実的シナリオはレビュー。111–117は追跡 `emulator/tests/runn/` が空、Inspector health/buildはJSON-RPC適合の証明ではない；廃止をownerが確認するまで別扱い。|
|同 76–81,104,107（上記行数に含む）|個別・**部分実装**|77の `os.path is deprecated` は誤った理由なので訂正。`emulator/pyproject.toml:47–72` PTHと `.semgrep/rules/python/python-custom.yaml:68–77,101–112,124–135,180–190` の `python-avoid-dict-keys-iteration`, `python-no-httpx`, `python-no-requests`, `use-pathlib-instead-of-os-path` に直接対応するが、包括的path操作やaiohttp選好は証明しない。`justfile:2765–2780` は `cd emulator` 後にscan、root `.semgrepignore` は `/emulator` を除外。実効対象が0か非0か未実測、fixtureの成功を製品scanの証拠にしない。`.github/workflows` のemulator lint stepはruff/ty側。下記の実走ゲートができるまで削除しない。|
|`agents/test-generator.md` 1–62 ／ `agents/test-generator.toml` 1–59|配布・個別、62→62／59→59|TOMLをparseして `developer_instructions.strip()` とMD frontmatter後が一致。だがMarkdownだけに `tools: [Read,Grep,Glob,Write]` があり、TOMLの「Bashを省く」は能力設定ではない。`scripts/sync_agents.py:158,443–489` はディレクトリを列挙。片方の形式を消さず、共通本文から生成＋受取側形式のparse/equality unit（片側だけ1語変更で失敗）。書込可能パスを `tests/` に限るのはどちらも文言だけ：対応する各harnessで実パス検査＋変更操作の許可リストを適用し `tests/../src`、外部へのsymlink、Codex shellでの書込を拒否するfixtureを先に。能力を確認できない形式は制限済みと表示しない。|
|`config/pi/agents/codex-jev.md` 1–15、`codex-jev-writer.md` 1–16、`egm-reviewer.md` 1–25|配布・個別・保護、15/16/25→同数|前二者は `--sandbox read-only/workspace-write`、EGMは4読取tool＋fresh＋非継承。installer `scripts/install_pi_extensions.py:478–490`, `tests/unit/test_install_pi_extensions.py:63–75,125–143`。拡張不可・読了・漏洩報告・未完了≠指摘0は別要件。freshはファイルアクセス制限ではない。EGMに明示リスト外の実在ファイルを読ませる負例・読めなかった標準の完了拒否をランナー境界に入れるまでは消さない。|
|`templates/agent-baseline/README-agents-setup.md` 1–91／`.semgrep/README.md`（同template内）1–38|配布先の参照・setupは保護、91→91／38→37|後者21–22の「pre-commitでもSemgrep」を削除し1行に整理。残る入口は同前半のCI説明と `templates/agent-baseline/justfile:31,78–86` (`check: lint semgrep test`)、`.pre-commit-config.yaml` はSemgrepなし。fixtureは配布元 `justfile:129–134` → `just agent-baseline-test`。repo本体に `agentcore-testing-no-mock-in-e2e` を無条件適用しない。配布先overwrite/required-check設定/退避条件は残す。|
|`.semgrep/README.md` 1–32、`.semgrep/rules/meta/compose-v1-filename-must-be-sentineled.md` 1–30|参照／実行fixture（保護）、32/30→同数|後者はinstructionではなく `meta-compose-v1-filename-must-be-sentineled` の3 ok/5 ruleidケース。`justfile:93–100,107–129` のscanとfixtureを区別。READMEは追加方法・適用先の入口。guardrailsのfixture陽性件数>0は全ruleの個別coverageではない。|
|`.cursor/environment.json` 1–5、`install.sh` 1–101、`start.sh` 1–44、`.codex/config.toml` 1、`.gemini/settings.json` 1–3|参照・実行設定（保護）、全て不変|Cursorはbootstrapとrootless Podman起動、rulesではない。追跡 `.cursor/rules/`, `.mdc`, `.cursorrules`, Copilot instructionsなし。Codex/Geminiは空MCP設定相当。外部gitlink32件（gcloud13/payments6/protocols12/tools1）は内部未調査。|
|`.claude/settings.json` 1–91、`settings.hooks.json` 1–26、`settings.shared.json` 1–38、`settings.shared.macos.json` 1–5、`settings.profiles/{claude,work-a}.json` 各1–13、`{work-b,work-c,work-d}.json` 各1–8|適用先別の機械設定（保護）、全て不変|プロジェクトのallow/ask・`claudeMdExcludes`と、home配布のhooks/shared/profileは異なる。有効値の検証入口 `just lint-claude`、設定の採用可否・承認権はlintで代替しない。|

**emulatorで先にコード化する項目（未実装、削除の前提）**

1. Linux `just emu-lint` とPRのemulator workflowで同一scanを実行し、実製品の追跡ファイルがscanned pathsに含まれることをassert。使い捨てcheckoutの同位置で `for k in d.keys()`／`import requests as r` を注入して非zeroとrule IDを確認、正常例も確認。陽性fixture単独・全除外でexit 0では不十分。
2. 76/81はemulatorのruffで `PLC0415` と `TID251` banned-api `anyio`（必要なら `requests/httpx` も）を設定。関数内の `from x import y`、`from anyio import sleep as s` をNG、top-levelの `import asyncio` をOK。現に `emulator/tests/test_podman_support.py:397` にlocal importあり、一律有効化前に循環import等を確認。79は独立したネストwithに限り `SIM117` を試す；並列化不可/意味のあるネストまで平坦化しない。括弧を必須とするかは別判断。
3. 104はunit test関数内の `ast.Try/TryStar` **かつhandlersあり** をfirst-party ASTで検知。負例：ネストした `except*`、正例：`pytest.raises`、`try/finally`のみ、E2Eやcleanup helper。107は「他テストからhelperを借りない」の意味かを明確化してから、`from .test_other import helper`／aliasをNG、`tests.utils.*`、stdlib、SUTはOKに。ローカル `tests/unit/` にcheckerのfixtureを置き `just emu-lint` から製品走査。実行順序やモックの大小をASTで断言しない。

担当の追跡ルール本文に未読なし。外部gitlink、実際の各home、現物のsandbox/有効scan結果は未検証。歴史ADRは変更しない。

## プラグイン

第一者 Markdown **25件＝14 skills＋4 references＋3 agents＋4 README**。未調査の対象ファイルなし。対象内 gitlink なし。常時ロード文書はない。README＝発見用(D)、他＝配布プラグインのタスク時(T、skill の description は発見用)、P＝削除から保護。実行・リポジトリ変更なし。以下 `Dg/Rs/Rv/G` は `plugins/{autodesign,autoresearch,autoreview,grilling}/`、`S(x)` は `skills/x/SKILL.md`。数値 N は元の全範囲 1–N → N 行（変更なし）。

|対象（列挙順に対応）|元→推奨行数|分類・根拠|
|---|---|---|
|Dg,Rs,Rv,G 各 `README.md`|64,53,42,21|D。利用者の入口、前提、関連フロー。コマンドと重なるが別契約。Dg:46–64 は下記の実装差を訂正すべき。|
|Dg/S(design), Rs/S(research), Rv/S(review)|91,68,98|T/P。設定の有無で setup または再開、`Agent` で名前空間付き designer/researcher/reviewer を1反復ずつ起動する**指示**。自動ドライバではない。Rv:54–75 はスケジューラへの生きた経路。|
|Dg/S(setup-design), Rs/S(setup-experiment), Rv/S(setup-review)|189,128,142|T/P。設定作成・依存・TSVヘッダは検証可能。baseline/generation の条件、対象合意、jq 不在の明示受容、開始確認は削除不可。Rv は `scripts/resolve-guardrails.sh` を呼ぶ。|
|Dg/agents/designer.md, Rs/agents/researcher.md, Rv/agents/reviewer.md|186,163,188|T/P。各反復の実行契約。ブランチ・dirty tree・記録済み baseline・復旧を保護。共通風でも対象・指標・ログ・判定は異なる。|
|Dg/S(design-loop), Rs/S(research-loop)|137,100|T/P。方法・仮説・探索・復旧。Dg は制約優先、Rs は方向付き計量。実行 agent と同一入口でない。|
|Dg/skills/design-loop/references/decision-logic.md, Rs/skills/research-loop/references/decision-logic.md|149,140|T/P。判定例・簡潔さ・安全な復旧。Dg/scripts/eval-composite.sh:87–188 は数値と違反名を出すだけで keep/revert は実行しない。|
|Dg,Rs,Rv 各 S(analyze-results)|31,57,67|T。各 `scripts/parse-results.py` を実際に呼ぶ指示、集計済み数値→失敗の解釈と次の案。Rv の統計は tests/unit/test_autoreview_scripts.py:206–246、一方で説明・出力形式は別契約。|
|Rv/S(review-loop)|87→84|T。**62–65 の4行を1行の参照に置換**：「判定は `references/decision-logic.md`（両モード・例外・停止条件）に従う」。現行要約は同数なら revert とし、参照先:7–26 の簡素化 keep を落とす。残存経路 reviewer.md:118–128 も参照を読む。これは矛盾した要約の整理であり、判定の自動化ではない。ゲートは参照先同梱・相対リンク解決テストを追加推奨。|
|Rv/skills/review-loop/references/decision-logic.md|97→90|T/P。**77–86 の10行を3行**（next-target.sh が進行・stall・上限・直近3回の交替を判定する旨、空行、以後は判断事項）に。スクリプト:139–145,176–238 と tests/unit/test_autoreview_scripts.py:121–170（keep/revert/keep で DONE）。ゲート `just test-unit`。実行経路 Rv/S(review):54–58、reviewer.md:62–76。70–73 の skip の記録、87–97 の逓減・予算は残す。|
|Rv/S(distill-rule), Rv/skills/distill-rule/references/rule-templates.md|188,202|T。生成手順＋パターン見本。前者:139–163 は生成先で構文・fixture・実コード FP を確認。`just semgrep-test` は dotfiles の既存ルール用で、利用先の生成物や適切な例外を保証しない。|
|G/S(grit-grill)|144|T/P。得点の根拠・質問・最弱軸への助言は判断。104–115 の場所確認・書込前の明示承認・既存内容との差・チャット限定は保護。|

**未実装の直接置換**（先に利用先で呼び、反例を unit gate に入れてから文章を短縮。ホストの lint だけでは不可）:

- **GRITの描画**：G/S(grit-grill):61–66,70–97 → 同梱 renderer の呼出し。4整数 1–5 のみを受け、ASCII 本体・バー・合計・直後の日本語凡例を生成。`[5,3,2,4]` の14点、0/6/不足/全角文字を検証。68 の助言は残す。
- **評価設定の実効性**：Dg/S(setup-design):50–80 の inline map を入力に、yq 有無いずれでも同じ評価対象・重み・閾値を得るテスト、または yq 必須として起動前に明示停止。Dg/scripts/eval-composite.sh:20–35 は `.eval_target` を grep にも渡し通常の `eval_target:` に一致しない。:87–188 は4評価だけ。README:57 の html-validate は単体スクリプトで総合経路に分岐なし。対応するか単体専用と明記。重み0・未知の evaluator・数値欠落で正常スコアを出さない fixture を対象ランナーに。
- **scope の部分保証**：3プラグインの `hooks/hooks.json` → 配布コピー `hooks/scripts/check-scope.sh`（正本 `plugins/_shared/check-scope.sh:43–76,85–100,118–127`）。Edit|Write のみ、外側は deny でなく ask、jq/入力/設定なしは通る。正規化は実パス照合でなく suffix/segment、ログ名は basename。`tests/unit/test_plugin_check_scope.py` は現行動作・コピー整合用。利用先 repo root で解決したパスを照合し、`../`、外部 symlink、別ディレクトリ同名ターゲット/ログを ask にする fixture を追加。shell 経由の変更は commit 前の変更一覧検証も別途必要。承認経路を消さない。
- **レビュー回帰の見落とし**：Rv/agents/reviewer.md:78–96,114–128 は同一カテゴリの前後スキャンに対し、参照:23–24 は別カテゴリ悪化時 revert を要求。利用先で全有効カテゴリの before/after を比較する helper を接続し、A が2件減・B が1件増でも keep 不可、スキャンエラー≠0件を fixture 化。spec-review の意味評価には流用しない。

以上の削除提案は2件・計10行。その他は削除ではなく、配布時の実行契約の確立が先。`just lint-claude` の manifest 検証は実ランタイムの agent 選択・評価成功・復旧を証明しない。この表は静的な照合結果。

## ADR 0001–0052

**対象51件、6,369→6,369行。削除指示なし。** 全件 discoverable / (protected)：索引から必要時だけ読む決定史。現行実装と同じ記述でも ADR 本文はその決定の出典であり、常時配布する命令とは異なる。`0046` は追跡ファイルなし。外部 gitlink は対象内になし。以下 `ID:N` は `docs/adr/<ID>-*.md` の **1–N行 → 同じ範囲**（IDごとに一意）。「実装」は強制ゲートの証明ではない。

|対象|状態・現在の経路／強制の限界|
|---|---|
|0001:172、0005:374、0006:270|採択・部分置換（0067／0067／0060）。devcontainer feature 信頼境界・導入・版の由来。現行 `.devcontainer/`、repo-lint `devcontainer-feature-facts`、mise 宣言。古い Docker・全件固定版の記述を現行 lint にしない。|
|0002:120、0004:134、0007:155、0008:239、0009:146、0010:203、0011:193、0012:138、0034:112|0045で廃止。0008の timer は先に0009で撤回。Coder、VM、SQL、actor、休眠設定の旧仕様を配布しない。|
|0013:124、0045:106|0013は未採択・撤回（現行の承認ポリシーではない）。0045は採択。廃止状態は `retired-stack-index-paths`、`retired-stack-operational-facts`（repo-lint）、`workflow-no-retired-coder-stack`（just check）、`tests/unit/test_no_exe_residue.py`。破壊の explicit GO・復旧履歴はテストで代替不可。|
|0003:94|採択。`workflow-action-pinned-to-a-full-sha`（`.semgrep/rules/workflow/workflow-policy.yaml:2–9`、`justfile:1107–1108`）は一部のみ。組織側 allowlist は別権限。下記の直接置換案あり。|
|0014:46、0015:42、0016:43|部分置換0072／0054／0055。現行 `emulator/`、`telemetry/compose.yaml`、`docs/portless-urls.md`、`just emu-api`。旧 telemetry vendoring、alias YAML、npx を強制しない。HTTP UI を公開するかは運用判断。|
|0017:123、0027:131、0036:83、0040:60|採択。0017の agent 向け carve-out は0027、Windows は0070。0027の設定所有者は0037。0036の bun 選定は残るが npm_args 根拠は0040で訂正。`config/mise/config.toml` は機械の設定、`tools/agent-hooks/internal/commandguard/` と `guardcorpus/command-guard.jsonl`（go-test）は配布フックの制御。全 agent のシェルを実際に遮断した証明ではない。|
|0018:151、0019:145、0030:124、0031:94、0032:55、0033:57、0039:95|採択。0018 の bootstrap 除外は0039、0019 の固定場所・record-only は0030/0032で解除。`scripts/dump_host.sh`＋`tests/unit/test_dump_host.py`、`bootstrap.ps1`＋repo-lint `bootstrap-facts`＋`tests/unit/test_bootstrap_ps1.py`。restore先の選択・失敗時の回復を自動承認しない。Windows corepack は現在の0070を優先。|
|0020:121、0050:117|採択。`.gitattributes:9–22` と `tests/unit/test_gitattributes_eol.py`（unit）。実際の checkout の属性と既存 checkout の手動復旧は別。強制 checkout を自動化しない。|
|0021:121、0022:134、0023:143、0024:128、0025:154|採択（0024 の順序・更新は0086）。`config/git/`、`scripts/deploy.sh`、justfile がそれぞれ共有設定、profile、ツール起動の実装。個人認証情報を移さない境界は残す。全シェル・全レシピの PATH が正しいという証明にはならない。|
|0026:71、0037:126、0038:65、0043:81|採択。0026 は0087で MCP の登録のみ例外。0038 の技能の置き場所・別配布は0043で置換。`scripts/sync_agents.py`／`tests/test_sync_agents.py`（sandbox）、`scripts/skills_lock.py`／`tests/unit/test_skills_lock.py`、`just skills-lock-check`。機械設定・第三者ファイルへの非干渉は重要な境界であり削らない。|
|0028:91、0029:113、0041:59|0028は0053で全置換。0029の第三者 lint は0041で廃止。`just lint-claude`、`.github/workflows/claude-lint.yaml`、`scripts/check_effective_settings.py`、`workflow-no-third-party-claudelint`。設定の合成と外部 CLI 検証は別。信頼の採否を再自動化しない。|
|0035:350、0042:61|採択。0035の未証明 cache 自動削除は0067で非継承。`tests/unit/test_runner_gc{,_job_guard}.py`、`tools/repo-lint/internal/rules/scriptfacts_windows_host_test.go:143–149` は kill、二重起動等を負例化。実機のジョブ不在、削除の安全性、復旧の可否は静的判定できない。|
|0044:65、0052:91|採択・部分置換（0069、0061/0093/0085）。Python trio と OS 別 ty は justfile、雛形は `templates/agent-baseline/justfile`。0052の配布経路 `ROOT_AGENTS_docs_agents_core-shell-ports.md`。Go/Rust適合性、明瞭な命名、設計単純性は人の判断。fake の接続安全性は下記参照。|
|0047:145、0048:61、0049:163|採択。0047の応答解釈は0049で訂正、0048の tag pin は0056で一部置換。`rtk-managed-settings-policy`＋`tests/unit/test_rtk_permission_policy_locked.py`、`tests/unit/test_claude_plugins.py`、`tests/unit/test_headroom_mcp.py`。登録・権限の意図をテストできても、実 home の login、通信の許可、canary 本採用の承認を代替しない。|
|0051:80|採択。39–42行が決裁記録の整合条件。現存経路 `docs/decision-queue.md`、`docs/adr/README.md`。必須欄と相互参照は検査可能だが、相談先が公開可能か・決裁が真正かは人に残す。|

### 次に実装できる制御（今回は提案のみ）

|適用先|実行可能な置換・負例・ゲート|
|---|---|
|ローカル workflow（0003）|既存 regex は SHA の後の `# v`＋数字一文字までしか保証せず、`uses: "owner/action@main"` など YAML 表現にも依存する。特に `uses: 'owner/action@<40hex>' # v1.2.3` は引用符で誤検知し得る。実 YAML の scalar＋行末コメントを判定する repo-lint に移し、引用済み正例、`@main`、`# v1junk`、フロー記法内で可変 tag、ローカル action の各 fixture を `go-test`／`just repo-lint` で検証。org 設定へ書き込まない。|
|ローカル決裁（0051）|今回調べた justfile・scripts・repo-lint・unit に queue ↔ ADR/PDR ↔ 索引の結合検査を確認できず。差分対象の新規記録だけに ID・リンク先・期限・連絡欄・状態と所在の一意性を検査。負例＝Pending と log に同じID、別ADRに向く source、欠落PR。新規 proposal と Accepted 移行を別fixtureにし、旧49件を遡及しない。repo-lint + go-test/PR。承認そのもの、私的連絡先の同定はしない。|
|配布先サービス（0052:55–56）|`templates/agent-baseline/` の既存 e2e mock 検査は起動時の adapter 選択の証明ではない。サービスを持つ採用先の composition root で environment × adapter を型付きにし、production+fake と local+production endpoint を起動前エラーにする。異常系は fake connector を注入し接続呼出し0件を検証、同じ契約表を fake と隔離した real adapter に適用。対象サービスの unit/integration CI に置き、dotfiles 固有 lint や全 scaffold 一律のディレクトリ検査にしない。|

担当範囲で未確認の追跡ADRなし。現行ホスト／組織設定、全 gate の実行・通過は未確認。上記は本体・宣言・検査が存在することと、その検査が保証する範囲を区別した棚卸し。

## ADR 0053–0103 と索引

**削除指示：この区画からは削除しない。** 51 件とも Accepted。本文は決定理由・例外・所有者裁定の出典で、同じ仕様がコードにあっても重複した実行指示ではない。索引 L18–20 は変更時に新 ADR と旧 status 更新を要求する。全52ファイル **4,949→4,949 行**。全て discoverable / protected、always は 0。下の番号は `docs/adr/<番号>-*.md`（各1ファイル）、括弧の N は **L1–N → L1–N**。矢印の後継番号は全面失効ではなく該当部分のみ。L=repo/管理ホスト限定、D=配布指示、S=雛形。検査名は適用経路であり、この監査での実行結果ではない。

|対象（全範囲）|適用・後継|現行の参照先／機械化の限界|
|---|---|---|
|README.md (258)|L・索引|L1–24 目的・不変条件、25–131 索引、132–155 読み順・関連、156–258 裁定履歴。新旧の矛盾は削除ではなく status と裁定日で解決。|
|0053 (80), 0054 (71), 0055 (73)|L・ミラー廃止、portless 直接、emulate は bunx|`install.sh`, `docs/portless-urls.md`, `justfile`。`tools/repo-lint/internal/rules/justfile.go:466` の `justfile-bun-only` は recipe の検査で、機体の registry や手入力まで保証しない。|
|0056 (109), 0057 (106), 0073 (88), 0082 (60), 0096 (61)|L・Claude 配置。56→57/73/74/82、57→96、73→74|`dump/harness/claude-plugins.json`、`scripts/claude_plugins.py`、`tests/unit/test_claude_plugins.py`。`claude-plugins-pinned` (`plugins.go:58`、repo-lint) は pin 用、home 個別設定不要の判定・新規 marketplace 早期採用の**承認**を代替しない。96 は hookify 退役。|
|0058 (79), 0059 (68), 0099 (81)|L・Pi。58の検索・導入→62/99、計測停止は別|`dump/harness/pi-packages.json`, `scripts/install_pi_extensions.py`, `tests/unit/test_install_pi_extensions.py`。59 の host 提供依存 vendor 禁止と99 の web-access 復帰を区別。Ollama を検索のため新規導入しない。|
|0060 (84), 0061 (109), 0068 (97)|L・60の生成言語→61、image の mise→68|`config/mise/image-tools.toml` → `tools/mise-versions/` → `.devcontainer/features/dotfiles-tools/install.sh`、`justfile:1397` mise-versions-check と `tests/unit/test_mise_versions.py`。生成 drift と tarball の署名検証は別。署名失効・期限切れを許可しない。|
|0062 (85), 0063 (84), 0064 (78), 0077 (98)|L・Windows/WSL 診断|`scripts/ollama_host.py`, `tests/unit/test_ollama_host.py`, `scripts/doctor.sh`。所有者確認後の共有 loopback、宣言ホストだけの tailnet 例外（Funnel不可）、停止宣言 distro の非起動は運用境界。実機と unit は別。|
|0065 (140), 0066 (105)|L・診断のみ／重要度|`tools/kernel-doctor/`, `tests/unit/test_doctor_kernel.py`, `scripts/doctor_lines.py`。未知≠修正済み、kernel は自動変更しない。WARN/INFO/ERR 集計は検査可能、「行動すべきか」は個別判断。|
|0067 (100), 0070 (94), 0072 (94)|L・Podman、native Windows の pnpm 廃止、LGTM|`install.sh`, `scripts/doctor.sh`, `telemetry/compose.yaml`。LGTM は `telemetry-one-pinned-lgtm` 等 (`tools/repo-lint/internal/rules/telemetry.go:33–222`)。GC で保持期限が不明な cache を自動削除しない。|
|0069 (87), 0071 (84)|D/S（ローカル適用は別）・ty/Go は対象OS、clippy は出荷 target|`templates/agent-baseline/justfile`, `justfile:1127`、`ROOT_AGENTS_docs_agents_{python,go,rust}-tooling.md`。dotfiles の check-ty は他 repo の CI ではない。Rust の native library を要す target は対象 OS で。|
|0074 (97), 0075 (87)|L・宣言済みのみ、74の dirty/rollback 条件→75|`tools/agent-bump/checkout.go`, `checkout_test.go`, `contract_test.go`（Go test）。未 commit は拒否理由にせず、途中の他者編集を巻き戻さない。新規依存の承認まで一般化不可。|
|0076 (107)|D/L・browser UI|`ROOT_AGENTS_docs_agents_web-ui.md`, `site/`, `index.html`。依存の pin と「標準 API では足りない」の設計判断を分離。後者を全面禁止 lint にしない。|
|0078 (104), 0079 (115), 0088 (115), 0089 (132)|78 D→88/92、79 L、88 D、89 L の例外|`.github/workflows/{frontend-ci,unit-test,test-just,check}.yaml`, `justfile:374` shard 完全性、`.semgrep/rules/workflow/workflow-sandbox-paths.yaml`。`js-type-check-not-weakened`, `oxlint-strict` (`js.go:139,193`)。89 は「全 PR で sandbox なし」ではなく paths-ignore。2分は測定目標、テスト削減の根拠ではない。|
|0080 (106), 0092 (100), 0100 (119)|D・80→92/93、92→93。100 は glossary がある時|`ROOT_AGENTS_docs_agents_{naming,docs-discipline,core-shell-ports}.md`。`named-skills-installed` (`plugins.go:171`) は存在のみで用語の妥当性を証明しない。用語を人に相談する経路、隠れた状態と業務判断の所在のレビューを残す。|
|0081 (100), 0086 (95)|L・Windows launcher、Actions で mise 非 activate|`tools/run-hidden/`, `scripts/run_hidden_win.ps1`, `tests/unit/test_run_hidden_install.py`、`scripts/mise_block.awk`, `tests/unit/test_ps_profile_mise_block.py`。導入テストと実機の task 起動は別。|
|0083 (96), 0084 (101), 0085 (137)|D/S 83→84、85 L|`tools/repo-lint/internal/rules/prek.go:156–322`: `prek-confidentiality-guards`, `prek-check-only-hooks`, `template-prek-check-only`。雛形と root 別。pre-push でのデータ移送は検査 hook ではない。既存の全配布先まで enforcement は届かない。|
|0087 (98), 0101 (62)|L・配備、101 は OAuth endpoint 追加|`dump/harness/mcp-servers.json`, `scripts/agent_mcp.py`, `tests/unit/test_agent_mcp.py`。登録≠認証。秘密が必要なら手順を示し自動投入しない。|
|0090 (69)|L＋D・単一 justfile、92 の glossary 例外|`justfile`, `ROOT_AGENTS_docs_agents_project-structure.md`。単純な全 `mod` 禁止は誤り。|
|0091 (85)|D・要求に対し最大3回 review|`ROOT_AGENTS_docs_agents_plan-review.md`, `ROOT_CLAUDE.md`。ラウンド数は制御可能、何が要件違反か・指摘なしが妥当かは人／レビュアー。歴史上の `tests/unit/test_review_rules.py` を現行 gate と数えない。|
|0093 (72), 0094 (66)|93 D/L・file policy は fixture 付き lint、94 L・vendoring|`tools/repo-lint/internal/rules/`, `.semgrep/rules/{test-source,guardrails}/`, `justfile:107` semgrep-test。ルール fixture の pass と製品ファイルへのスキャンは別。全言語の file-text assertion を検出済みとは言えない。|
|0095 (63)|L→配布設定・登録なし hook|`tools/agent-hooks/manifest.json`, `tools/agent-hooks/internal/registration/{registration.go,registration_test.go}`, `.claude/settings.hooks.json`。formatter の存在と実際の登録は別。|
|0097 (124), 0098 (108), 0102 (72)|L・read-only、97接続先の一部→102|`tools/crypto-doctor/`, `scripts/doctor.sh`、`crypto-anchors` (`tools/repo-lint/internal/rules/crypto.go:41–43`) は記録と pin の照合。operator 指定先だけの probe と修復しない境界を保存。|
|0103 (46)|L・main の PR のみ|本文 L22–46 は採択時の GitHub 設定と理由。`AGENTS.md` → ADR は現役の入口。外部の現在設定は未検証。履歴書換え・マージ権限変更の許可ではない。|

**未実装候補（履歴を削らず、該当する運用面だけを置換）**

- **索引／採択本文の保護**：`docs/adr/README.md:12–23` のうち、ファイル名・重複 ID・リンク先・Accepted 本文の変更は決定者の判断なしで機械検査可能。ローカル first-party の PR 差分 lint に親版と提案版を渡し、旧 status メタデータ変更＋新後継は通し、同じ status 更新に紛れた Decision 一文字変更、rename による本文すり替えは落とす。現行の同等 gate は未確認。所有者の裁定・理由の妥当性は検査対象外。
- **0103 設定 drift**：`.github/`, `scripts/`, `tools/`, `tofu/` の merge 設定名の検索で継続照合を特定できず。管理者用の任意 read-only doctor に、設定 JSON が merge=true / squash=false / rebase=false のときのみ確認済み、とする純粋関数を置く案。fixture: merge=true でも squash=true は不一致、403/欠落は「未確認」。通常 PR CI に管理権限やネットワークを要求せず、是正や過去の書換えはしない。
- **0069/0071 配布先**：出荷 target を既に宣言しているプロジェクトだけ、雛形の CI で出荷行列と実行済み lint target を集合比較する案。Linux だけの成功で Windows も検査済みにした report を落とし、明示した native Windows CI の report は通す。出荷対象の決定は人。dotfiles 内の固定テストを追加しても配布先の保証にはならない。

未点検の割当ファイルなし。実行証明ではなく source 監査。一部の索引「関連ファイル」は当時の経路であり、現存・内容を確認できないテストは根拠にしなかった。外部パッケージ、ホスト状態、remote 設定は対象外。

## 計画・運用手順

**削除推奨は eMudhra の手書き数値表11行。残すべきなのは検査方法の入口、実機でしか分からない条件、復旧・承認・判定不能時の手順。** `docs/plan` は配布ハブでも scaffold でもない。計画当時の「実行せよ」を現在の全エージェントに適用しない。以下 D=discoverable（資料・履歴）、T=task-specific、P=protected。always は該当なし。表の数字 n は各ファイルの全域 **1–n、n→n**（指定時を除く）。パスは見出しディレクトリ相対、拡張子 `.md`。ゲート名は接続の確認であり実行結果ではない。

|docs/（全域）|分類|判定・残る経路|
|---|---|---|
|agent-sync 254|T/P|`scripts/sync_agents.py`、`tests/unit/test_agent_hook_plan.py:26–43`（第三者ブロックを保つ）、`test_sync_keeps_third_party_hooks.py`、`test_sync_ignores_skills.py` → `just test-unit`。ローカル実装を検査、実際の home の trust・復旧・上書き承認は別。AGENTS.md の必読リンクを残す。|
|cli-tools 142|T/D|恒久 CLI の待機は `tests/unit/test_cli_release_age_policy.py`、`test_cli_release_age_resolvers.py`。131–142 は README から人も読む入口、配布先は `ROOT_AGENTS_docs_agents_cli-tools.md`。CLI 選定、provenance、実機可用性は同一検査で保証できない。|
|decision-queue 71|D/P|7–18 は未決・既決のスキーマ、19–71 は個別の決裁記録。ADR-0051 以前を遡及検査しない。記録や approver を機械生成・削除しない。|

|docs/plan/（全域）|分類|実行可能部分と履歴の区別|
|---|---|---|
|agent-hooks-go-contracts 192、agent-hooks-go 745、agent-hooks-windows 104|D/T/P|契約スナップショットと移行計画。`tools/agent-hooks` → `just go-test`、`tests/unit/test_agent_hook_wiring_windows.py` → Windows unit。Windows 計画102–104の実測欄は空。CI は稼働中 exe の切替・実 home の DACL/trust の受入証跡ではない。`docs/agent-sync.md:41,88` から計画に参照あり。|
|bun-minimum-release-age-seconds 68、dependabot-private-submodule 93、dependabot-skip-all-submodules 80|D|単位変換・clone 挙動と SaaS 実行を分離。`tests/unit/test_cli_release_age_policy.py`、`test_dependabot_submodule_clone.py` → unit。private-only は後者の計画が明示的に置換。実 Dependabot 全 job 成功は別。gitlink 内部の規則を所有しない。|
|ca-control-ipv4 149、doctor-os-aware-warn 149、doctor-windows-wsl-warn 167、kernel-cve-evidence 260|D/P|`tests/unit/test_doctor_ca.py`、`test_doctor_os_gating.py`、`test_doctor_kernel.py` → unit。ADR-0065/0066 と CA/kernel runbook に卒業。通信失敗は安全の証拠ではなく、ベンダーのバックポート・OS 再検証・ロールバックを保護。|
|disk-gc-job-guard 74、podman-gc 201、wsl-compact-sparse-acl 96、windows-headless-tasks 162|D/T/P|`tests/unit/test_disk_gc_job_guard.py`、`test_podman_gc_simulation.py`、`test_wsl_compact.py`、`test_run_hidden_install.py`。Podman 計画187–201 がモデル外（時点検査≠ロック、実機 timeout 等）を明示。削除・昇格・UAC の判断を CI に移さない。|
|egm-integration 172、j-cc-resume-without-worker-hook 44|D/T|移行経緯。`docs/runbook/egm.md`、`jev-launchers.md` が現行入口。`tests/unit/test_egm_integration.py` は隔離継続や実アカウントの認可までは保証しない。|
|gcp-cost-guardrails-rollout 116|T/P|現役のプロジェクト別手順。`scripts/gcp_cost_audit.py:573–616`、`tests/unit/test_gcp_cost_audit.py` → unit。未指定の region/account は未検証、請求判断・変更順序・receipt をローカルに保つことは CI で代替不可。|
|mise-version-ssot 204、mise-versions-go 167、playwright-cli-in-setup 97、rttm-python-tooling 44、ty-cf-update 94|D|ロールアウト履歴。`tools/mise-versions`、`just mise-versions-check`、`tests/unit/test_mise_versions.py`、`config/mise/config.toml`、`tools/rttm/README.md` が現行経路。過去のツール版・例外を新たな制約にしない。|
|ollama-tailnet-forward-and-mirrored-wsl 98、terminal-keys 286|D/P|現行入口 `docs/runbook/ollama-windows-wsl.md`、`USAGE.md`。`tests/unit/test_ollama_host.py`、`test_terminal_word_movement.py` → unit は構成部分のみ。ACL 公開範囲、GUI の実測・承認を保持。|

|docs/runbook/（全域）|分類|検査／残す理由|
|---|---|---|
|brotli-doctor 136、ca-doctor 216、kernel-doctor 160|T/P|診断結果の読み方・OS別限界・人手の更新。`tests/unit/test_doctor_ca.py`、`test_doctor_kernel.py` 等の検出テストは資産全体の修復を保証しない。|
|emudhra **57→46**|T/P|**18–28 を削除**。29–32 は表でなく JSON 内の枝を指す表現にする。`tools/ca-doctor/incidents/emudhra-2026.json:25–34` が全数値と枝を保持。`tools/repo-lint/internal/rules/ca.go:25–58,82–132` の `ca-incident-floors`、同 `ca_test.go:33`、`just repo-lint` → `just check`（justfile:1121–1122,1401–1404）。39 の消滅済み `test_ca_version_pins.py` はこの lint 名に置換。**55 の Rust roots 1.0.10 は JSON:48 の 1.0.11 より古い**。数値を JSON 内の remediation への案内に置換。後者は助言であって全 Cargo.lock の自動検査ではない。|
|egm 112、jev-launchers 407|T/P|宣言・配布と実セッションの選択・隔離・障害切替を区別。`test_egm_integration.py` はインストーラのテスト、実レビューの独立性を証明しない。|
|gcloud 53、wsl-distro-move 108、wsl-runner-ubuntu-upgrade 35|T/P|対象所有者・virtualenv の限定、export の回復性、runner 再登録前後・rollback は人手。自動修復にしない。|
|ollama-windows-wsl 174、runner-disk-gc 156|T/P|`test_ollama_host.py`、`test_runner_gc.py`、`test_runner_gc_job_guard.py` → unit。実ホスト状態、GC の不可逆性、明示 override、WSL 側経路の理解を残す。|
|windows-host 161|T/P|126 の「enforced」は部分的（下記）。144 の存在しない `test_cross_platform_gates.py` を `justfile-recipe-facts`（`tools/repo-lint/internal/rules/justfile_facts.go:143–145,232–305`）と `.github/workflows/unit-test.yaml:311–447,476` への案内に置換。前者が証明するのは recipe 側、全 workflow の同値な検査とは断定しない。|

**追加する直接制御（未実装案、いずれも dotfiles ローカルのみ）**

- **cp932:** `tests/unit/test_text_io_encoding.py:45–64` は `encoding` キーワードの存在だけで早期 continue。`read_text(encoding=None)`、`subprocess.run(...,text=True,encoding='cp932')`、UTF-8 でも `errors` 欠落は通る。まず既存例外・動的指定を棚卸しし、第一者の Python ソースを対象に AST lint または Semgrep の独立規則へ。上記3件を失敗、`capture_output=True` のバイナリと UTF-8/replace のテキスト呼出を成功 fixture にする。fixture のテストだけでなく実ソースの走査を `just check` に接続。移行後も cp932 の理由と実機 stdio は残す。
- **決裁キューの参照整合:** 認可判断ではなく、`tools/repo-lint` にローカル規則を追加する案。ファイル列の相対 Markdown リンクを正規化し、同じ ID の二重登録、存在しない／別 ID の ADR を拒否。`adr/...` と既存の `docs/adr/...` の混在、古い49件、未決欄が空の正常例を fixture にする。古い記録の表記を勝手に書き換えない。`just repo-lint` → `just check`。誰が本当に承認したかは検査外。
- **古いマージ指示を再利用しない:** `agent-hooks-go:517,555`、`dependabot-private-submodule:66`、`egm-integration:21`、`doctor-os-aware-warn:107,118`、`ca-control-ipv4:107,119`、`doctor-windows-wsl-warn:133`、`rttm-python-tooling:26`、`ty-cf-update:56`、`kernel-cve-evidence:260`、`terminal-keys:257` は当時の指示。現行運用の説明としてコピーされる箇所から **squash の指示だけ除外**。過去の合意、停止条件、復旧コマンドを削除しない。正本 `docs/adr/0103-use-merge-commits-for-dotfiles-pull-requests.md:23–27` と repo `AGENTS.md`。GitHub 側の許可設定は ADR 当時の記録のみであり、現状態は未確認。

担当パスの未列挙ファイルなし（計画24、runbook12、その他3）。外部 gitlink 内部・ライブホスト・ネットワークの検証なし。テスト／デプロイ／repo 書き込みなし。

## README・埋め込み prompt・公開資料

**結論：常時配布するルール文書の追加はない。一方、Jev が実際に注入する Python のプロンプトがある。** 人向けの入口は lint の存在を理由に消さない。すぐ消せる誤記と、先にテストを要する義務を分ける。以下の N はファイル全体 1–N、`=` は元→変更後同数。D＝discoverable、T＝task-specific、P＝保護。ゲート名は呼出しの静的確認であって実行結果ではない。

|パス・行数（元→提案）|分類・処置／根拠・残す入口|
|---|---|
|`README.md` 294=、`USAGE.md` 71=|D。前者は構造・導入・運用の入口。後者 L8 の「install.sh never uses sudo」を削り **zsh 不在時の挙動だけ**に限定。`install.sh:154–158,542–546` は `sudo -n` を使う。`README.md:46–51` に Linux/WSL の例外・全体を sudo 実行しない警告を残し、L48 の “only” も L51 と整合させる。これは静的禁止を増やす案件ではない。|
|`.devcontainer/README.md` 187=、`emulator/README.md` 318=、`telemetry/README.md` 100=|T/P。構築・実体確認・復旧を記述。`just test` (`justfile:895`)、`emulator/tests/e2e/test_telemetry_lgtm_e2e.py` は実動作の一部。実ソケットの権限、manifest と exact ID、停止前の削除禁止、負の health check、旧 volume を捨てる判断は残す。telemetry L57–66 の attestation は手動、Dependabot の経過日数や OTLP テストでは代替不可。|
|`emulator/elasticsearch-cli/README.md` 40=、`emulator/emulate/README.md` 26→25|D/T。前者は対話構文。後者 L20–22 のリンクを残し “If you change … update those ports too” を削除。正本 `docs/portless-urls.md:49–53` に同じ指示が生きる。これは重複削除であって自動化済みではない。|
|`docs/portless-urls.md` 69=|T。証明書 trust・HTTP のみ・MCP Inspector 例外・解除は保持。下記 alias テスト成立後のみ L49–53 の手動追随指示を短縮。|
|`tests/README.md` 82=|T/P。L13–15 にテスト未配線問題、L75 に明白な検査漏れ（下記）。L34–53,59–69 の復旧・skip 禁止は別義務で削除しない。何を real I/O とするか、Windows が表現できないかは要判断。|
|`tofu/README.md` 34=、`tofu/tailnet/README.md` 63=|T/P。`scripts/check_storage_bounds.py:49–61,77` はローカル `.tf` 限定、remote module / `.tf.json` は保証外。`justfile:1118`、`test-iac:1603` および `tofu/tailnet/tests/acl.tofutest.hcl` は operator-only apply、秘密・state 回復、移管後 no-changes の確認の代用ではない。|
|`tools/README.md` 15=、`tools/mise-versions/README.md` 55=、`tools/rttm/README.md` 30=、`tools/simple-server/README.md` 27=、`tools/tmux/CHEATSHEET.md` 91=|D/T。索引・CLI の拒否理由・使用例・キー早見表。mise drift は `.pre-commit-config.yaml:103–109` に実装済みだが利用者向け仕様の置換ではない。RTTM の開発ゲートは `just rttm-check`。|
|`tools/agent-hooks/harnesses/README.md` 58=|T/P。実装者向けデータ契約・採取履歴。`tools/agent-hooks/harnesses/{agy,claude,codex,pi}/harness.json`、同 `*.schema.json` と `fixtures/`、`internal/conformance/` が構造/既知の劣化を検証。実測・構築 fixture・未確認 tool の区別、fail-open/closed 境界を消さない。|
|`.semgrep/README.md` 32→31、`.semgrep/rules/meta/compose-v1-filename-must-be-sentineled.md` 30=|D／後者は実行用 fixture(P)。前者 L16–18 の「この repo に e2e はない」は削除し、scaffold にあるルールへのリンクを2行で残す。反証 `emulator/tests/e2e/`、経路 `tests/README.md:13–15`。`agentcore-testing-no-mock-in-e2e` は **scaffold** のもの（`templates/agent-baseline/.semgrep/rules/testing/`）、親 repo を禁止するゲートではない。後者の違反例は `meta-compose-v1-filename-must-be-sentineled` の入力でルール文ではない。`justfile:107–130` は native Windows skip・guardrails 集約検査などの例外あり。|
|`docs/changelogs.md` 4193=、`docs/research/2026-11-redb-sqlite.md` 112=|D/P。日付付き submodule 比較・ベンチの適用範囲。現行ルールや再現保証に昇格させない。|
|`docs/wow/README.md` 98=、`docs/wow/fact-check.md` 128=、`docs/wow/{01-pubsub-ai-inference-smt,02-pubsub-bigtable-subscriptions,03-bigquery-continuous-queries-stateful,04-dataflow-streaming-agents}/README.md` 順に199/158/217/190=|D。外部 GCP 仕様の出典・時点・事例・制限。自 repo の型制約ではない。課金・IAM を伴う実演をローカル gate にしない。|
|`index.html` 347→346、`site/copy.js` 95=、`site/package.json` 5=|D。公開ページ L255 の「毎 commit format, lint, semgrep」は古いので該当行を削除。実体 `.pre-commit-config.yaml:58–109`、残す導線 README と `just check`。L284 の every agent home も配布先別に限定し `docs/agent-sync.md` にリンク。L292–301 GRIT は価値判断。`tests/unit/test_pages_site.py:65–92` は SDK パスと JS 対象のみで、文意の正しさは検査しない。`site/vendor/` は外部。|
|`.cursor/environment.json` 5=、`.cursor/install.sh` 101=、`.cursor/start.sh` 44=、`.codex/config.toml` 1=、`.gemini/settings.json` 3=、`.zed/settings.json` 3=|D（設定/実装で指示ではない）。Cursor は JSON→bootstrap/start のみ。tracked `.cursorrules`, `.cursor/rules/*.mdc`, Copilot instructions, `llms.txt` はなし。後3者は MCP/context server 設定。Firebase `firestore.rules` / `storage.rules` はアクセス制御で AI prompt ではない。|
|`scripts/jev_core.py:30–55,155–190,259–275`、`config/pi/extensions/jev-sonnet-fallback.ts:127–150` 各=|Jev セッション内のみ always / ルーティング時 T/P。`--append-system-prompt` に `SESSION_RULES`、worker 定義に `_WORKER_PROMPT`、評価器に `QUESTIONS`。`tests/unit/test_jev_core.py:140–158,187–195,226–246` は argv・rewrites・permission 非介入を確認するが、独立レビューが行われたかや evidence の質は保証しない。承認境界とレビュー指示を保持。|
|`scripts/jev_{claude,pi,headroom}_verify.py` の probe (`27–36`,`30`以降,`57–68` および各 caller `433`,`216`,`282/324/366`) 各=|T。実機検査用 prompt。一般指示に昇格・重複削除しない。`agents/test-generator.toml` は別担当の真正な `developer_instructions`。|

### 実装可能だが、現状では削除の根拠にできない制御

|対象・適用先|実装と破壊 fixture／残す判断|
|---|---|
|`tests/README.md:75`、repo-local `tests/unit/test_text_io_encoding.py:45–63,84–103`|**穴を実例で確認**：任意の `encoding=` がある呼出しを即スキップし、fixture も `text=True, encoding='utf-8'`（errors なし）を許可する。`encoding='cp932'`、`errors='strict'`、`errors` なしを負例、UTF-8＋replace と binary を正例に、既存 AST 検査を拡張。判別不能なオブジェクト・動的値は別扱い。Linux/Windows `just test-unit`、`.github/workflows/unit-test.yaml`。成立後に L75 を checker リンクへ短縮。|
|`docs/portless-urls.md:19–41,49–65` と `justfile:2788–2793`|repo-local unit：既定 service 列＋base に対する alias の一対一対応を検査。fixture は google/slack を交換、欠落、重複、raw gRPC 追加、host/container port 混同。Compose の HTTP 適格性は明示した小さな許可表と published port を照合する（開いている port なら全部可、は不可）。trust/install・例外理由は保持。|
|`tests/README.md:13–15`|repo-local unit：tracked `tests/test_*.py` と test/test-install の実効 pytest 選択を照合。`justfile:895` は列挙式、unit shard は `tests/unit/` のみ。`tests/test_unwired.py` 追加を fail、コメントや `test-mark` のみに名がある場合も fail、正規 `test-install` 経由は pass。コンテナが本当に必要かは人が分類する。|
|Jev の Python/Pi が同じ問いを送る契約|Python `QUESTIONS` と TS `QUESTIONS` の実リクエスト JSON を共有 golden と完全比較。既存 `tests/unit/test_jev_core.py:65` と `tests/unit/jev_sonnet_fallback.test.ts:333` の件数では、1基準の意味を逆転しても同数。逆転/並べ替えを負例、Codex 専用追加質問は別枠。既存 Jev Python/Bun ジョブへ。配布される TS 単独ロードを壊す安易な相対 import は不可。|

範囲：割当 Markdown 27件を commit blob から行数・節・指示語で点検。別担当の hub/spoke、ADR、plans/runbooks、plugin、scaffold、agent 定義・ローカル `emulator/AGENTS.md` は横取りしない。gitlink 32件（`gcloud/*` 13、`payments/*` 6、`protocols/*` 12、`tools/tmux/plugins/tmux-resurrect` 1）はパスのみ。外部 skill 本体、vendor 内容・live 配布先・ネット上の独立仕様は未点検。リポジトリの変更・ゲート実行なし。
