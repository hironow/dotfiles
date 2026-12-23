# 独自ツールを Go の CLI へ移す

- **起票:** 2026-12-23
- **状態:** 段階 1 と 2 は移植が済み(`ollama_host.py` だけ、いちばん最後に回す)。次は段階 3
- **決定記録:** [ADR-0106](../adr/0106-move-the-repository-tools-to-go.md)

## 依頼

> あなたの進めやすい進め方で GoCLI への移行をしてほしいです。その際、コアシェル分離証明可能な用語集ミューテーションスイープなど使えるスキルはふんだんに使ってくれて構いません。また、一気に全部を仕上げるのではなく、仕上げやすいところから仕上げていって、最終的に GoCLI にできることがいいと思います。また、GoCLI にやるにあたっては、GoC、Go、JSON や GoC、Go、YAML などのライブラリーも使うことを考えてください。

「GoC、Go、JSON」は `github.com/goccy/go-json`、「GoC、Go、YAML」は `github.com/goccy/go-yaml` と読む。

完了の条件:

- 下の「移すもの」が全部 Go になり、元のファイルとそのテストが無い。
- 移した判定は、値だけを扱う core にある。core-shell-gate と mutation-sweep が通る。
- どの段階で止めても、main は動く。同じ仕事をする実装が main に 2 つ並ばない。

## 移し先の決め方

上から順に当てはめる。

1. リポジトリのファイルだけを見る検査は、`tools/repo-lint` の規則にする。
2. 既存の Go の CLI と同じ対象を扱うものは、その CLI に足す。
3. どちらでもないものだけ、`tools/<名前>/` に新しい CLI を作る。

## 1 件の移し方

1 件を 1 本の PR にする。大きいときは、足場、移植、切り替えの commit に分ける。

1. 元のテストの表を、Go の core のテストに書き写す。失敗することを見る。
2. core(判定)を書いて通す。I/O は shell に置き、fake で試す。
3. 今の入力と、わざと壊した入力を、元の実装と Go の両方に通す。判定が同じことを確かめ、違いは PR に書く。
4. 呼び出し元(justfile、hook、workflow、文書)を切り替える。
5. 元のファイルとテストを消す。
6. `scripts/cli_boundary.py` の一覧に載せ、core-shell-gate と mutation-sweep を通す。
7. `just ci` を 1 回通してから、PR を ready にする。

## 段階

行数は 2026-12-23 の main のもの。

### 段階 1: 状態を持たない検査と報告

| 元 | 行 | 移し先 |
| --- | --- | --- |
| `scripts/check_mcp_node_runner.py` | 184 | `repo-lint` の規則 |
| `scripts/check_uv_exclude_newer.py` | 163 | `repo-lint` の既存の規則に足す。今の時刻は shell が渡す |
| `scripts/instruction_budget.py` | 85 | `repo-lint` の規則 |
| `scripts/check_storage_bounds.py` | 761 | `repo-lint` の規則 `storage-bounds`(下の「段階 1 の 2 本目」) |
| `scripts/summarize_tofu_plan.py` | 341 | 新しい CLI |
| `scripts/check_agent_home_refs.py` | 120 | 新しい CLI。段階 3 の同期の CLI ができたら、そこへ入れる |
| `scripts/check_forbidden_tokens.py` | 763 | 新しい CLI。commit のたびに動くので、速さも測る |

### 段階 2: 外部を呼ぶ、単独の道具

| 元 | 行 | 移し先 |
| --- | --- | --- |
| `scripts/bump_tool.py` | 147 | 新しい CLI `tools/bump-tool` |
| `scripts/generate_changelog.py` | 408 | 移さずに消す(下の「段階 2 で決めたこと」) |
| `tools/dig-all.sh`、`tools/dns-migration-check.sh` | 551 | 新しい CLI `tools/dns-records` |
| `scripts/gcp_cost_audit.py` | 626 | 新しい CLI。`gcloud` は port の後ろに置く |
| `emulator/scripts/check-gcloud-auth.sh` | 494 | 新しい CLI |
| `scripts/skills_lock.py` | 899 | 段階 3 の doctor と一緒に移す(下の「段階 2 で決めたこと」) |
| `scripts/ollama_host.py` | 1,669 | 新しい CLI `tools/ollama-host`。段階 3 の後、いちばん最後に移す(下の「段階 2 で決めたこと」) |

上から順に進める。ほかから import されず、状態を持たないものを先にした。

### 段階 3: 状態を持ち、まとめて移すもの

ここは、移す前に provable glossary を作る。途中で止まったときに何が残るかが難所で、用語集とモデルが効く。

| まとまり | 主なファイル | 行 |
| --- | --- | --- |
| agent home への同期と hook の登録 | `sync_agents.py`、`agent_hook_*.py`、`codex_shells.py`、`check_effective_settings.py` | 約 6,400 |
| doctor | `doctor.sh`、`ai_tools_check.py`、`claude_plugins.py`、`codex_*.py`、`agent_mcp.py`、`headroom_mcp.py`、`claude_*.py`、`windows_env.py` ほか | 約 4,900 |
| Jev の起動と検証 | `jev_*.py`、`install_pi_extensions.py`、`rtk_pi_refresh.py` | 約 3,000 |
| runner と disk の掃除 | `runner_gc*`、`install_runner_gc*`、`gc_*.sh`、`disk_gc.sh`、`wsl_*.sh`、`runner_*_win.ps1` ほか | 約 3,900 |

### 段階 3 の順番

ほかと切れているものから進める。`ollama_host.py` は、所有者の決定(2026-12-23)で最後にする。

1. `headroom_compress_measure.py`: 状態を持たず、ほかから使われないので、先に移した。
2. runner と disk の掃除: ほかの Python から使われない。消す道具なので、先に用語集とモデルを作る。
3. Jev の起動と検証。
4. doctor と `skills_lock.py`。`ai_tools_check.py` が Jev を import するので、3 の後にする。
5. agent home への同期と hook の登録。いちばん大きく、全部の機体の設定を書くので、段階 3 の最後にする。
6. `ollama_host.py`: 中継を残すかどうかも、このときに決める(下の「段階 2 で決めたこと」)。

区切りは、それぞれを始めるときに、この計画を直して決める。

### 移さないもの

- Go が入る前に動くもの: `install.sh`、`bootstrap.ps1`、`deploy.sh`、`harden_env.sh`、`restore_machine_path.ps1`、`.devcontainer/`、`.cursor/`。
- 移植せずに消える見込みのもの: `ROOT_AGENTS_hooks_*`、`*_corpus.py`、`old_script_fixes.py`([agent-hooks-go.md](agent-hooks-go.md) が扱う)。
- Python の library に依存するもの: `tools/rttm/`。
- Pi の拡張(TypeScript)、`plugins/` の小さな評価用スクリプト、emulator の起動用の短い shell。
- `scripts/cli_boundary.py`: Python の core が無くなった後に、もう一度考える。

## library

- JSON は `github.com/goccy/go-json`。
- YAML を自分で読み書きする CLI は `github.com/goccy/go-yaml` を使う。入れるのは、最初に必要になった PR で、版と理由をそこに書く。段階 1 と 2 の元のコードに、YAML を読むものは無い。
- `repo-lint` の TOML と YAML は、これまでどおり yq で読む。
- 標準ライブラリに TOML の読み取り器は無い。`repo-lint` の外で TOML が要るときは、その PR で選ぶ。

## 確かめた事実

- `repo-lint` は、yq で TOML を JSON にして読む。規則は値だけを受け取る。だから TOML を読む検査は、library を足さずに移せる。
- yq 4.55.1 の HCL の読み取りは、同じ名前のブロックを 1 つに潰す。`cleanup_policies` を 2 つ書いた例で、1 つ目の `id` と `action` が消えた。保存先の上限の検査では見逃しになるので、使わない。
- `just check` と CI の `check-except-go` は `just repo-lint` を走らせる。規則にした検査は、そのまま必須の gate に入る。

## 段階 1 の最初の PR

`check_mcp_node_runner.py`、`check_uv_exclude_newer.py`、`instruction_budget.py` の 3 つを `repo-lint` の規則にする。まとめるのは、同じ gate の行を 1 度だけ直すため。

- `mcp-node-runner`: 対象の 5 ファイルと判定は同じ。元は、無いファイルと壊れたファイルを黙って飛ばす。規則では、`repo-lint` のほかの規則と同じく、読めない入力として exit 2 にする。5 ファイルは、いま全部ある。
- 期限切れの検査は、既存の規則 `dependency-age-policy` に入れる。この規則は、Git が追跡する `**/*pyproject.toml` の全部に `exclude-newer = "7 days"` を求めている。だから期間は 7 日と決まり、期間の書き方を読む部品は要らない。今の時刻は `main` が読んで渡す。
- 引数の一覧が無くなるので、一覧の漏れを見る規則 `justfile-uv-quarantine-coverage` は消す。この規則は、`lint` と `check-except-go` が検査を呼ぶことも見ていた。その分は `justfile-gate-legs` に `@just repo-lint` の行を足して引き継ぐ。
- `instruction-budget`: `ROOT_AGENTS.md` と `ROOT_CLAUDE.md` の箇条書きの合計を 40 以下に保つ。上限は規則の中の定数にする。
- recipe の `check-uv-exclude-newer`、`check-mcp-node-runner`、`instruction-budget` は消す。`lint` と `check-except-go` からも外し、`lint` には `just repo-lint` を足す。`ci` と `unit-test.yaml` の `instruction-budget` も外す。`check.yaml` の `check-except-go` が同じ検査を走らせる。
- `AGENTS.md` の `just instruction-budget` の案内を直す。

確かめ方: 元の 3 つのテストの場合を Go の表に移す。壊した入力を両方の実装に通して、判定を比べる。

## 段階 1 の 2 本目: 保存先の上限

`check_storage_bounds.py` を規則 `storage-bounds` にする。元は、判定ごとに正規表現で文字列を走査していた。それを写さずに、HCL のブロックと属性を木にする小さな core `internal/hclblocks` を作り、規則はその木を見る。

- yq は同じ名前のブロックを潰すので使えない(上の「確かめた事実」)。
- 読めない `.tf` は、黙って飛ばさず違反として報告する。
- 確かめ方: 乱数で作った構成 20,000 件を、元の実装と Go の両方に通し、違反の一覧を比べる。

## 段階 1 の 3 本目: tofu の plan の要約

`summarize_tofu_plan.py` を新しい CLI `tools/tofu-plan-summary` にする。plan には project の番号やメールアドレスが入っているので、住所と操作だけを出し、属性の値は決して出さない。

- core `internal/planreview`: 並べ替え、印、期待する変更の一覧の読み取り、3 つの検査(`--creates-only`、`--expect-prefix`、`--expect-changes`)、表示する行。
- shell `main.go`: 引数、標準入力、期待する変更のファイル。JSON は `github.com/goccy/go-json` で読む。読み込む型は `address` と `actions` だけを持つので、属性の値はプログラムの変数に入らない。
- JSON を読めないときは、決まった文だけを出す。decoder のエラーは入力の一部を含むことがあるので、出さない。
- 元との違い: 元は、形の違う `resource_changes` の要素を黙って飛ばす。Go は入力エラーとして止める。見落としたまま「問題なし」と言わないため。`null` や配列の plan も同じ。
- `just tailnet-plan-summary` の使い方は変えない。期待する変更のファイルは、これまでどおり `tofu/tailnet` からの相対パスで渡す。

## 段階 2 で決めたこと

### `generate_changelog.py` は移さずに消す

- どの recipe、hook、workflow、文書からも呼ばれていない。テストも無い。
- 書き込み先の `docs/changelogs.md` は、いまは skill `update-submodule-changelog` の手順で手入れしている 4,193 行の記録である。このスクリプトを動かすと、その記録を短い自動生成の文で上書きする。
- 移すと、使われない危ない道具が 1 つ増える。必要になれば Git の履歴から戻せる。

### DNS の 2 本は、`dig` を使わずに直接問い合わせる

- `dig` は、いまの Windows にも WSL にも入っていない。だから 4 つの recipe(`dns-lookup`、`dns-compare`、`dns-migrate-check`、`dns-propagation`)はそこでは動かない。
- 標準ライブラリの `net.Resolver` は、TTL と SOA を返さない。DNS の message の読み書きに `golang.org/x/net/dns/dnsmessage` を使う。Go の開発元が保守し、標準ライブラリの `net` も同じコードを使っている。
- core `internal/dnsreport`: 答えの比較、判定、表示する文。shell: UDP と TCP の問い合わせ(TCP は、答えが切れていたとき)、引数。問い合わせは port の後ろに置き、テストは fake と、loopback で動かす小さな DNS サーバーで行う。
- 既定のサーバーは、OS の設定から読む。

元の誤りは写さずに直す。

| 元の動き | Go |
| --- | --- |
| 比較の 1 台目が「記録なし」だと、2 台目に値があっても「一致」と出る | 違いとして出す |
| 記録が 1 つも無いドメインの移行の確認が「移行準備完了」になる | 「比べる記録が無い」と出す |
| 応答しないサーバーを「記録なし」「欠落」と出す | 「応答なし」と分けて出し、一致とは言わない |

### `skills_lock.py` は段階 3 に回す

- `scripts/ai_tools_check.py`(doctor)が import している。先に移すと、宣言の読み取りと store の照合が Python と Go の 2 か所に並ぶ。
- `place` は agent home に symlink とコピーを作り、状態を持つ。段階 3 の「agent home への同期」と同じ用語集で扱う。
- `tools/skills-doctor` は、公開された攻撃の記録と store を照合する読み取り専用の道具で、書き込む仕事は入れない。

### `ollama_host.py`(いちばん最後)

段階 3 の後に、新しい CLI `tools/ollama-host` にする。始める前に、人が 1 つ決める。

**決めること: NAT の WSL 用のブリッジを残すか。** `.wslconfig` が `networkingMode=mirrored` の機体では使わない。NAT の機体が無ければ要らない。元のコードの約 3 割(約 460 行: 常駐、1 接続ごとの中継、systemd の unit、Windows の Python の検査)がこのためにある。

- 残す: 中継を Go の Windows 用 exe に変える。Windows の Python は要らなくなる。確かめるには NAT の機体が要る。
- 残さない: NAT の WSL では `check` が「mirrored に変える」と案内し、`setup` は何も書かずに止まる。ADR-0062 と ADR-0064 を直す ADR を先に書く。古い unit は、`setup` も `check` も消さず、止めるコマンドを案内する。

どちらでも、次は同じ。

- 使い方と報告の文は変えない。`check` の終了コードも変えない。ERR が無ければ(WARN だけでも)0、有れば 1、対象でない機体では**何も出力せずに** 3。`doctor.sh` は、出力のある 3 を異常とみなす。
- NAT か mirrored かは、いまと同じく WSL の中の `wslinfo --networking-mode` で決める(ADR-0064)。`.wslconfig` は読まない。
- mirrored の WSL で `check` が `127.0.0.1:11434` へ通信してよいのは 1 回だけで、次が全部そろったとき。mirrored だと分かった。WSL の待受の一覧が読めた。11434 に待受が無い。Windows の正規のプロセスが port を持っている。1 つでも欠けたら通信しない。mirrored の WSL の中で動く `inspect-local` は通信しない。NAT では、いまと同じく、ブリッジの所有と loopback だけの待受を確かめた後に、版を 1 回たずねる。
- mirrored の `setup` は、次のどれかなら、1 つのファイルも書かずに止まる。11434 に待受がある。ブリッジの unit が有効か動いている。ブリッジのプロセスがある。このどれかを調べられない。無効で止まっている unit のファイルが残っているだけなら、止まらない。
- Windows の `check` は、どの distro も起動しない(ADR-0077)。先に稼働中の一覧を取り、稼働中の distro でだけ検査用の binary を動かす。止まっている distro は、残すと宣言してあれば INFO、無ければ WARN。`docker-desktop` はいつも INFO で、調べない。
- PowerShell は事実を集めるだけにする。Tailscale の転送を認めるかの判定(いまは PowerShell の関数)は core に移す。署名の検査は Windows の API が要るので PowerShell に残し、結果を事実として受け取る。
- Tailscale の service が検査の途中で変わったら、転送を認めない。いまと同じく、PowerShell が全部の事実を集めた後に、service をもう一度読む。Go は、2 回の値が違えば断る。
- `check` と `setup` は、doctor のほかの道具と同じく、先に build した `output/ollama-host/` の binary で動かす。`just ollama-host-build` が作る。Windows では、WSL の中を調べる Linux 用の binary も作り、`/mnt/c` から起動する。distro の中の Python は要らなくなる。
- build が無いか古いときは、doctor が WARN で build のコマンドを出す。古いかどうかは、`crypto-doctor` と同じ `--source` で見る。
- WSL に置くのは、静的な Linux binary `~/.local/lib/dotfiles/ollama-host` と、shim `~/.local/bin/ollama`。

**配備の順番と、途中で止まったとき。** いまの規則(記録した hash か、これから書く hash のファイルだけを置き換える。知らないファイル、直されたファイル、symlink には触らない)を保つ。順番は、全部のファイルの検査、新しい binary、shim、記録、古い `ollama_host.py` の削除。shim は、いつもある binary を指す。途中で止まっても、もう一度 `setup` を動かせば続きから終わる。古い `ollama_host.py` は、記録した hash と同じで、しかも古い unit のファイルが無いときだけ消す。古い unit は `ollama_host.py --serve` を起動するので、unit がある機体で消すと、次に WSL を起動したときブリッジが上がらない。

**移すまでの間。** 新しい `check` は、Python の `setup` がまだ受け持つ機体では、古い配備を正しいものとして認める(mirrored は PR 1 の間、NAT は PR 1 と 2 の間)。Go の `setup` が受け持った後は、古い配備を ERR にして `setup` を案内する。自動では直さない。

**PR の分け方は、始める前に決め直す。** 下の 3 つに分ける案は、ADR-0106 の D3(同じ仕事をする実装を main に 2 つ置かない)と合わない。2 の後に、`setup` が Go(mirrored)と Python(NAT)に並ぶからである。直し方は、中継の答えで変わる。

- 残さない: 1 つ目で `check`、2 つ目で `setup` と shim を移す。それぞれの PR で、置き換えた Python とそのテストも消す。
- 残す: 2 つ目に NAT の分も入れるか、この移植だけの例外を ADR に書く。

いまの案:

1. core と `check`。doctor を切り替える。`setup` と shim は Python のまま。
2. `setup` と shim(`cli`)。mirrored の機体だけを切り替え、古い配備を引き継ぐ。NAT の機体の `setup` は、まだ Python のまま動かす。
3. NAT の機体。残すと決めたときは、新しい binary と unit を書いてから古い unit を置き換え、そのあとで `ollama_host.py` を消す。残さないと決めたときは、上の案内に変える。最後に Python とそのテストを消す。

確かめ方: 元のテスト(2,119 行)の場合を Go の表に移す。serve の設定を乱数で作り、元の PowerShell の関数と Go の判定を Windows で比べる。mirrored の機体で、`setup`、`check`、shim を実際に動かす。

## レビューの記録

1 回目(2026-12-23、Codex)。指摘は 3 件で、全部採った。

| 指摘 | 対応 |
| --- | --- |
| 対象を `pyproject.toml` と書くと、`nested/alternate.pyproject.toml` のような別名を見逃す | 既存の規則と同じ `**/*pyproject.toml` にした |
| `justfile-uv-quarantine-coverage` を消すと、`lint` から検査が外れても気づけない | `justfile-gate-legs` に `lint` と `check-except-go` の `@just repo-lint` を足した |
| 決裁待ちの行に PR の URL が無い | PR を作った後に URL を入れた |

2 回目(2026-12-23、Codex)。変えた部分だけを見てもらった。指摘は 2 件。

| 指摘 | 対応 |
| --- | --- |
| `locals { 名前 = "logs" }` のような正しい HCL を、`storage-bounds` が「読めない」と報告する | 採った。HCL と同じく、Unicode の識別子を読むようにした |
| `retention_duration_seconds = 00` を、元は 0 と読み、Go は違反にする | 採らない。規則は `0` と書くことを求めていて、メッセージにもそう出る。違いとして PR に書く |

3 回目(2026-12-23、Codex)。段階 2 で決めたことを見てもらった。指摘なし。

`ollama_host.py` の節と段階 3 の順番(2026-12-23、Codex、別の 3 回)。1 回目は 4 件、2 回目は 3 件で、全部採った。3 回目は指摘なし。

| 指摘 | 対応 |
| --- | --- |
| NAT の機体で `ollama_host.py` を先に消すと、古い unit が起動できない | 古い unit のファイルがある間は消さない |
| mirrored で通信と書き込みを許す条件が無い | ADR-0064 の条件を書いた |
| どの distro で検査用の binary を動かしてよいかが無い | ADR-0077 の条件を書いた |
| 終了コードの約束が足りない | WARN だけなら 0、対象外は出力なしの 3 と書いた |
| PR 2 の間、NAT の機体の ERR が消せない | Python の `setup` が受け持つ間は、古い配備を認める |
| NAT で版をたずねないと、正常なブリッジを障害と報告する | 通信しないのは mirrored だけにした |
| 無効で止まっている unit のファイルだけでも `setup` が止まる | 有効か動いているときだけ止まる |
