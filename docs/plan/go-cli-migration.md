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
| `scripts/skills_lock.py` | 899 | `tools/doctor/cmd/skills-lock` に移した。doctor の検査が読む所だけが、まだ Python に残っている |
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
3. Jev の起動と検証。鍵のファイルの権限を、PowerShell を起動せずに Windows の API で読む。いまは、PowerShell の起動が 10 秒を超えると「他人が読める」と答える。CI の `test_windows_acl_check_on_a_real_file` は、これが原因とみられる失敗をした(2026-12-23、#817 の 1 回目の実行)。
4. doctor と `skills_lock.py`。`ai_tools_check.py` が Jev を import するので、3 の後にする(下の「段階 3 の 3 つ目: doctor と skills_lock」)。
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

## 段階 3 の 1 つ目: runner と disk の掃除

消すものを間違えると、動いている job か、取り直しの効かないものを壊す。だから ADR-0106 の D5 のとおり、先に provable glossary を作り、壊れ方をモデルで確かめてから移す。

新しい CLI は 1 つ、`tools/disk-gc` にする。どの元も「job が動いているか」を同じ方法で調べ、同じ機体の disk を扱うからである。recipe の名前は変えない。

| PR | 内容 | 消える元 |
| --- | --- | --- |
| 1 | `glossary/`(用語集、モデル、CI の job)。コードは変えない | なし |
| 2 | `disk-gc caches report` と `clean`(`just disk-report`、`just disk-gc`) | `disk_gc.sh` |
| 3 | `disk-gc runner` の Linux 側と、Windows から WSL を呼ぶ部分。`install_runner_gc.sh` が配るものも、同じ PR で Go の binary と短い `.sh` に変える | `runner_gc.sh` |
| 4 | `disk-gc runner` の Windows 側。`install_runner_gc_win.ps1` は同じ path を登録するので、変えるのは exe を build する手順だけ(済) | `runner_gc_win.ps1` の中身 |
| 5 | `disk-gc status`(`just status` の runner の部分)(済) | `gc_status.sh`、`gc_github_status.sh` |
| 6 | 導入と、task・service・WSL の道具(`install_runner_gc*`、`runner_*_win.ps1`、`wsl_*`) | 始めるときに分け方を決める |

3 と 4 は OS ごとに別の実装を 1 つずつ置き換える。いまも OS ごとに 1 つずつあるので、同じ OS の掃除が main に 2 つ並ぶことは無い(ADR-0106 の D3)。

### 元の動きで、写さずに直すもの

コードを読んで見つけた。どれも、用語集の主張(反例と、直した設計の証明)にしてから Go に書く。

| 元の動き | 起きること | Go |
| --- | --- | --- |
| Windows の掃除は、Podman の段では 1 件ごとに job を調べ直すが、workspace の段では調べ直さない。間の Podman の段は、1 回の呼び出しに最長 300 秒待つ | 始めの検査の後に始まった job の checkout が消える。印(最後に使った時刻)は job の終わりにしか付かないので、使用中でも古く見える。runbook は「消す直前に毎回調べる」と書いている | 下の「消す手順」 |
| Linux の掃除は、workspace と toolcache の段の始めに 1 回だけ調べて、まとめて消す | 同じことが、短い間に起きうる | 下の「消す手順」 |
| toolcache の版のフォルダーを直接消す | 途中で止まると、中身が欠けたまま `<arch>.complete` だけが残りうる。runner は「有る」と読む | 下の「消す手順」 |
| `runner_gc.sh` は、job を調べる `pgrep` が失敗しても、無くても、「job は無い」と読む。`runner_gc_win.ps1` も、`Get-Process` の失敗を捨てる(`disk_gc.sh` は「分からない」と読んで止まる) | 調べられないのに消す。runbook は「分からなければ、動いているとみなす」と書いている | 「分からない」を区別し、消さない |
| 保存期間の読み方が 3 つある。workspace の段は、読めない値を 2 時間とみなす。Linux は `90s` も 2 時間とみなし、`08h` ではスクリプトが止まる。大きすぎる値(`1152921504606846976d`)は、桁あふれで 0 分になる | 書き間違えた値で消える | 読み方を 1 つにする。読めない値と大きすぎる値では何も消さず、理由を出す(いまの Podman の段と同じ上限を、全部の段に使う) |
| job の終わりの hook は、別の job がいると、使用の印を付ける前に終わる | 終わったばかりの workspace に古い印が残り、次の掃除が「保存期間より古い」として消す。使用中のものは消えないが、checkout の取り直しになる | hook は、鍵と job の検査より先に印を付ける。印はフォルダーを消さないので、鍵は要らない |
| 毎時の task か timer、job の終わりの hook、人の `just runner-gc` は、別々に始まる。重なりを止めるものは無い(Windows の `IgnoreNew` は、task どうしだけに効く) | 下の「消す手順」でも、2 つ重なると、もう 1 つの掃除がごみ置き場へ移したものを「前の回の残り」とみなして消す。job がそれを開いていれば、中身を失う | 同じごみ置き場を使う掃除を、鍵で 1 つに限る |
| `runner_gc` は、誰が起こしても、先祖の `Runner.Worker` を数えない | job の途中の step から `just runner-gc` を呼ぶと、その job が使っている toolcache の版が消える | 数えないのは、job の終わりの hook が起こしたときだけにする |
| `disk_gc.sh` は、`DISK_GC_ALLOW_BUSY=1` で、job を調べずに全部を消す | 「調べられないときは消さない」という約束の抜け道になる | 廃止する。job の最中に消したければ、先に runner を止める |
| Windows の `-Force` は、始めの検査を飛ばす。workspace の段の検査はそこにしか無いので、job の最中でも消える。Linux では、workspace と toolcache には効かない | 人が Podman の段だけのつもりで付けても、job の checkout が消える | どちらの OS でも、`--force` は Podman の段だけに効かせる |
| Unix の dry run は Podman の段だけ | 残りの段を、消さずに確かめる方法が無い | 全部の段を対象にする |

### 消す手順

検査と削除の間に始まる job は、直前に調べるだけでは防げない(runbook もそう書いている)。だから、workspace、toolcache の版、runner の古い版、開発用の cache(Go の module と build の cache も)のフォルダーは、次の順に消す。

1. 掃除の鍵を取る。同じごみ置き場を使う掃除は、同時に 1 つだけ動く。取れなければ、何も消さず、理由を出して 0 で終わる。鍵は、process が落ちたら OS が外すものにする(Linux と macOS は `flock`、Windows は共有を許さずに開いたファイル)。ファイルが在るかどうかは鍵にしない。掃除が止まった後に残るからである。鍵は、掃除の終わりまで持つ。
2. job が動いているかを調べる。動いていれば、または分からなければ、残す。
3. 同じ disk の中の「ごみ置き場」(`_work/_disk_gc_trash/`。cache は、その親フォルダーの中)へ rename する。できなければ残す。
4. もう一度調べる。job がいるか、分からなければ、元の場所へ戻す。job がもう同じ場所に新しく作っていれば、戻さずにごみ置き場に置いておく。
5. いなければ、ごみ置き場の中を消す。途中で止まったら、残りは次の回が消す。

Go の cache には、`go clean` と同じ扱いが 2 つ要る(Go 1.27.5 のソースで確かめた)。

- **module の cache** は、フォルダーに書き込みの権限が無い(0555)。そのままでは Linux で消せず、ごみ置き場に残り続ける。消す前に、中のフォルダーへ書き込みの権限を付ける。本物の Linux のテストで確かめる。
- **build の cache** は、置き場所そのものを消さない。`go clean -cache` が消すのは、`00` から `ff` までの 2 文字のフォルダーと `log.txt` だけである。人が `GOCACHE` に置いた、ほかのファイルを消さないためである。`disk-gc` は、2 文字のフォルダーだけを上の手順で消す。`GOCACHE=off` なら何もしない。

この手順で満たすことと、残ることを分けておく。

- **満たすこと:** `disk-gc` が自分で消すフォルダーについて、job が使っているファイルの中身を消さない。前提は 2 つある。job の worker が、フォルダーに触る前から process として見えること。同じごみ置き場を使う掃除が、同時に 1 つだけ動くこと。この 2 つの下で、用語集で証明する。
- **残る隙間:** 2 と 3 の間(ごく短い)に始まってフォルダーに触った job は、途中で path を失う。ふつうは手順 4 ですぐ戻る。job が先に同じ path を作り直したときと、掃除が 3 と 4 の間で落ちたときは戻らず、その job は失敗しうる。ファイルの中身はごみ置き場に残る。いまは、フォルダーを消し終わるまでの全部の時間が危なく、中身も失われる。
- 隙間を無くすには、job の始めの hook で待ち合わせる仕組みが要る。それを入れるかは、用語集に問いとして残す。
- 次の回は、ごみ置き場を消す前にも job を調べる。
- **対象の外:** `mise prune` と Podman の削除は、その道具が消すので、直前の検査だけになる(いまと同じ)。Podman は、使用中の container と image の削除を自分で断る。`go clean` は使わない(消す直前の検査を挟めない)。`go env` で cache の場所を聞き、上の手順で消す。

### 守ること

- **hook の path を残す。** runner は、`.sh`、`.ps1`、`.js` で終わる path しか hook と認めない。だから exe は直接登録できず、短い `.sh` と `.ps1` から呼ぶ。Windows の runner の `.env` と task は、いまも checkout の中の `scripts/runner_gc_win.ps1` を指している。このファイルを消すと、`git pull` をした機体で、job の終わりが毎回失敗する。PR 4 では、同じ path に、exe を呼ぶだけの短い `.ps1` を残す。exe がまだ無い機体では、何も消さずに理由を出して 0 で終わる。
- **hook の終了コード。** 0 以外は job の失敗になる。「残した」「飛ばした」「調べられない」は、理由を出して 0 で終える。0 以外にするのは、使い方の誤りと、人が手で動かしたときの失敗だけにする。
- **job の検査。** ふつうは、どの `Runner.Worker` も数える。掃除を起こした job も数えるので、job の途中から呼ばれても、その job が使うものを消さない。例外は、job の終わりの hook だけである。hook の短い `.sh` と `.ps1` が「job の終わり」と伝え(`disk-gc runner --job-end`)、そのときだけ、先祖の `Runner.Worker` を数えない。毎時の掃除、人の `just runner-gc`、`disk-gc caches clean` は、先祖も数える。hook の値には引数を書けないので、`--job-end` はその path のスクリプトがいつも付ける。だから `just runner-gc` は、そのスクリプトを通らず、binary を直接呼ぶ。job の途中から `just runner-gc` を呼ぶ場合を、テストに入れる。毎時の掃除は、先祖に `Runner.Worker` がいないので、同じスクリプトを通ってもよい。どれも、調べられないときは消さない。`--force` は Podman の段だけに効く。Linux の `RUNNER_GC_ROOT` と `RUNNER_GC_ALLOW_BUSY=1` の組は、試験用の例外として残す。
- **持ち主と権限(PR 3)。** 毎時の timer の掃除は root、job の終わりの hook の掃除は runner の user で動く。root が先に `_work/_disk_gc_trash/` や鍵のファイルを作ると、hook の掃除はそこを使えず、何も集めないまま成功する。どちらも、両方の user が使える持ち主と権限にし、テストで確かめる。
- **消し方。** Podman は、いまの条件をそのまま移す([podman-gc.md](podman-gc.md))。強制の削除、親 image の削除、prune、build の cache の削除はしない。フォルダーは Go の `os.RemoveAll` で消す。junction の先に入らないこと、読み取り専用のファイル、260 字を超える path を、本物の Windows のテストで確かめる。
- **試し方。** テストは、作り物の runner のフォルダーと、fake の Podman・プロセス一覧・時計だけを使う。本物の runner がある機体では、確かめるのは dry run までにする。`just runner-gc-install` で本物の runner に入れるのは、所有者に確かめてからにする。

### 用語集(PR 1)

- 場所は `glossary/`。root の `justfile` に `mod glossary` を足す(ADR-0092 の D8)。始点は「コードはあるが、用語集が無い」(B)。
- 題材は、掃除の対象、job の使用、保存期間、残す印、途中で止まった掃除。「止まる場面」は、掃除が途中で止まること(task の 30 分の上限、再起動、`wsl --shutdown`)と、そのとき使用中だった job である。
- いまのコードのとおりの設計は反例を、直した設計は全状態の検査を付ける。業務で決まっていない点は、推測で埋めずに問いとして残す。
- 既存の `scripts/spec/podman_image_gc.qnt` は、PR 3 の後に、それだけの小さな PR で用語集へ移した(`glossary/Spec/podman_image.qnt`)。乱数で一部だけを見る `just spec-check` は消し、`just glossary-check` が全状態を調べる。PowerShell のスクリプトを通すテストは、いつもの `just test-unit` で動く。
- CI の専用の workflow(`glossary.yaml`)で、いつも `just glossary-check` を動かす。`just check` と `just ci` には入れない。dev container と WSL には Lean が無いからである。手元では、`glossary/` か、用語が指すコードを変えたときに動かす。CI では、Lean、Quint、Apalache を、版と SHA-256 を固定して入れる。Java は、GitHub の runner に入っているものを使う。Quint の版は、repo の今の版(0.35.0)にそろえる。

### PR 2 で決めたこと

- **link の cache は触らない。** `~/.cache/uv` などが symlink か junction なら、消さずに `link` と報告する。元のスクリプトは、link だけを外していた。`GOCACHE` だけは例外で、それ自体が link なら、link 先の `00` から `ff` を消す(`go clean -cache` と同じ)。
- **recipe は、build した binary を動かす。** `go run` は使わない。Go の build の cache から動くので、`disk-gc` が自分の実行ファイルを消そうとする。終了コードも、いつも 1 になる。Windows では、WSL で動かす Linux の binary も一緒に作る。
- **鍵は `~/.cache/dotfiles-disk-gc.lock`。** cache の掃除は、人の user だけが動かす。runner の掃除の鍵は別に作る(ごみ置き場が別なので)。
- **使用中の cache は、Windows では丸ごと残る。** 開いているファイルがあると rename が断られる。元のスクリプトは、開いているファイルの周りだけを消していた。

### PR 3 で決めたこと

- **鍵は、runner のフォルダーそのものに掛ける。** 鍵のファイルを作らないので、root の掃除と runner の user の掃除が、同じ鍵を使える。
- **ごみ置き場は、runner のフォルダーと `_work` に 1 つずつ。** `_work` が別の disk でも rename が通る。ごみ置き場は runner の user の持ち物にするので、root が残した分も、次の hook の掃除が消せる。
- **`jq` は要らない。** 元のスクリプトは、`jq` の無い機体では、Podman の段で何も集めずに終わっていた。入れ替えると、そこでたまっていた image と container の掃除が始まる。
- **古さは、そのままの時刻で比べる。** 元は、workspace を分の単位で、診断の記録を日の単位で丸めていた。
- **container は、全部を読んでから消す。** 1 つでも読めなければ、container も image も残す。元は、読めた順に消していた。
- **`_work` の中の link は残す。** `.github` のように `.` で始まる名前の workspace は、元は見ていなかったが、集める。
- **hook の掃除は、job を失敗させない。** 掃除が失敗しても、hook は理由を出して 0 で終わる。

### PR 4 で決めたこと

- **job の一覧は、OS にそのまま聞く。** Windows には `ps` が無い。`tasklist` は親の process を出さないので、`--job-end` の先祖の除外ができない。`CreateToolhelp32Snapshot`(標準ライブラリの `syscall`)で 1 回だけ取る。一覧の終わり以外で止まったら「分からない」と読む。core は、Unix の文字列と Windows の snapshot の両方から同じ `Snapshot` を受け取る。
- **Windows にだけある段を 2 つ足す。** `_work/_temp`(取り消された job の一時ファイル。Linux の runner は disk 上の別の `TMPDIR` を使う)と、bun が名前を変えて残した `%USERPROFILE%\.bun\bin\*.stale-*`(1 日より古いもの)。どちらも元の script にあった。どちらも、ほかの段と同じく job を調べてから消す。フォルダーは消す手順を通り、ファイルは直接消す。
- **Windows も toolcache の段を通る。** 元の script は `_work/_tool` を見ていなかった。同じ core を使うので、系列の規則がそのまま効く。
- **installer の archive は、`.tar.gz` と `.zip` の両方。** 元は OS ごとに片方だけだった。1 つの規則にする。archive は runner の一部ではないので、`bin`・`externals` が link かどうかとは関係なく、1 日たてば消す。link が無い machine(素の install)では version のフォルダーだけが残る。元の Windows の script も、link を見ずに archive を集めていた。
- **`-SkipPodman` は廃止する。** Podman の段は、job が使うものを消さない。残すと、engine が増えるだけである。launcher は、付けられたら理由を出して無視する。
- **launcher は、いつも `--job-end` を付ける。** hook の値には引数を書けないので、hook と毎時の task は同じ path を通る。毎時の task の先祖に `Runner.Worker` はいないので、job の検査では差は出ない。差が出るのは WSL distro の側だけで、毎時の Windows task は distro を掃除しない。distro には自分の timer があるので、これでよい(下の「distro の側は、人が起こした掃除だけ」)。`just runner-gc` は binary を直接呼ぶ。
- **distro の側は、人が起こした掃除だけ。** `Settings.SweepsTheDistro(goos)` が core で決める。条件は Windows であること、`--job-end` でないこと、`RUNNER_GC_ROOT` が無いことの 3 つ。job の終わりごとに distro を起こせば、distro 自身の毎時 timer の横で二重に掃除することになり、`RUNNER_GC_WSL_DISTRO` を持たない runner では毎回失敗を印字する。1 つの install に絞った掃除が、別の machine の runner に手を出すのも誤りである。
- **launcher は、自分より古い build を止める。** 古い build は Windows の側を launcher を起こして掃除するので、印が無ければ launcher と build が互いを起こし続ける(hook に時間の上限は無い)。launcher は `RUNNER_GC_LAUNCHED=1` を環境に置き、すでに在れば理由を印字して 0 で終わる。pull しただけの machine は、`just runner-gc-install` で build し直すまで Windows の側を消さない。
- **exe が無い machine では、何も消さずに 0 で終わる。** `git pull` しただけの machine で、job の終わりが失敗しないため。

### PR 5 で決めたこと

- **status は読むだけで、いつも 0 で終わる。** 直し方を出す報告なので、赤い行があっても終了コードは変えない。使い方の誤りだけが 2 である。
- **判定は core に置く。** `internal/status` は、machine が答えた値を受け取り、`OK`・`WARN`・`FAIL`・事実の行を返す。色を付けるのも core である。shell は、programs を呼んで答えを渡すだけにする。
- **Windows の task と service は、`schtasks` と `sc` に聞く。** PowerShell は通さない。日本語の Windows では、どちらの出力も語が訳されるので、読むのは数だけにする(`START_TYPE : 2`、`Last Result` の列、`267009`=実行中、`267011`=未実行)。task の形(trigger、LogonType、起こす program)は、訳されない XML から読む。
- **task の「実行中」は、語で判定しない。** 元の script は `State -eq 'Running'` を見ていた。訳されるので、二重起動が断られた(`0x800710E0`)ことを OK と読む条件を、「distro が動いている」という効果に変える。
- **WSL 側は、自分で自分を報告する。** sweep と同じく、Windows は distro の中の Linux の build を `status --side` で動かし、その出力をそのまま流す。`--side` は、その側の行だけを出す。見出しと GitHub の欄は、聞いた側が 1 回だけ出す。人向けの報告を読み返すことはしない。
- **GitHub に聞く runner は、`disk-gc status --identities` で受け取る。** 片側ずつ `name・url・動いているか` を 1 行で返す。直し方は、読む人の居る側で変わるので(Windows からは `wsl -d <distro> -u root -e ...`、Linux では `sudo ...`)、読む側が作る。owner ごとに 1 回だけ聞くのは元と同じである。
- **消えた検査は、Go のテストが持つ。** script を読んでいた repo-lint の fact(hook の判定、拒否の検索、interactive mode、止まった service、trigger の形、`267009` の除外、distro の状態を先に取ること)は、`internal/status` と `status_test.go` のテストに置き換える。

### 所有者の決定: name が複数の image も消す(2026-12-24)

使われていない image は、name が 2 つ以上あっても自動で消す。残る条件は今までどおりで、保存期間より古いこと、どの container も使っていないこと、`keep/` の name が 1 つも無いことである。`keep/` の name が 1 つでもあれば、その image は丸ごと残る。

- **`--force` は使わない。** container ごと消えてしまい、始まったばかりの job に対する最後の守りが無くなる。代わりに、最後の 1 つを残して name を 1 つずつ外してから、ID で `rmi --no-prune` する。残した 1 つは image と一緒に消える。Podman 自身の拒否が、そのまま最後の守りとして残る。
- **最後の 1 つを残す理由。** 2 回目の確認の後は、誰も見ない。name が残っていれば、その後に `keep/` が付いた image は name が 2 つになり、Podman が断る。使い始められた image も断られ、name を 1 つは持ったまま残る。はじめは全部外していて、この守りを自分で無くしていた(PR のレビューで見つかった)。
- **2 回目の確認の位置。** 最後の待ち(job の検査)の後、最初の変更の直前に、container の一覧と image の name を取り直す。
- **外すのは、見た name だけ。** 「全部」ではなく、2 回目に見た name を外す。1 回目に見たときより name が増えていれば(`keep/` が付いたときなど)、1 つも外さずにその image を残す。`AddedName` が core で決める。
- **途中で止まったとき。** image は、外した分だけ name が減って残る。それより悪くはならない。外した name は log に出すので、人が `podman tag` で戻せる。次の掃除が続きを終えられる。
- **Podman 5.7.0 で確かめた事実**(WSL の Ubuntu-26.04 で、`--root`・`--runroot` を分けた storage に `FROM scratch` の image を作って試した。この machine の image には触っていない)。
    - name が 2 つある image を ID で消そうとすると断る: `unable to delete image "<id>" by digest with more than one tag ([...]): please force removal`。
    - `untag <id> <tag>` は通り、その repository の digest 参照(`RepoDigests`)も一緒に消える。
    - digest 参照そのものは外せない。`untag` も `rmi --no-prune` も `<ref>: tag not known` と断る。digest で取った name(`ghcr.io/...@sha256:...`)は `RepoTags` に出ないので、掃除は数えない。`rmi` の答えに従い、断られればその image は残る。
    - name が 1 つだけになった image は、ID の `rmi --no-prune` が通り、その name も一緒に消える。
    - name を全部外した image は `RepoTags: []` になり、次の掃除が続きを終えられる。
- **dry run は、その image を name ごと出す。** `DRY-RUN: podman: would remove image <id>, names ["one:1" "two:2"]`。
- **Podman が断った理由を log に出す。** 標準エラーの 1 行目を、200 文字まで。ポートを広げて、プログラムの苦情を呼び手が読めるようにした。

### PR 6(導入と task・service・WSL の道具)

分け方はここでは決めない。移行の決定は ADR-0106 にあり、どの script がどの CLI のどの command になるかは、その PR の branch で決める。

### 確かめ方

- PR 2 から 4 は、乱数で作った状態(フォルダー、時刻、image、container、動いている job、読めない答え)を元の実装と Go の両方に通し、消すものの一覧を比べる。上の表の違いのほかに、違いが無いことを見る。
- core `internal/cleanup` は、一覧と時刻と job の有無を受け取り、消すものと残す理由を返す。I/O は shell に置く。core-shell-gate と mutation-sweep を通す。

## 段階 3 の 3 つ目: doctor と skills_lock

`scripts/doctor.sh` と、そこから呼ばれる Python と shell、それに `scripts/skills_lock.py` を Go にする。行数は 2026-12-23 の main で数えた。doctor は「machine が壊れているときに動く道具」なので、移した後も、Go が無い machine で何を出すかを決めておく。

### 移すもの

| 元 | 行 | 役割 |
| --- | --- | --- |
| `scripts/doctor.sh` | 714 | 本体。道具の有無、PATH、Windows の環境、WSL、子の道具の呼び出しと集計 |
| `scripts/ai_tools_check.py` | 871 | rtk と headroom の検査、Claude home の設定の検査、ほかの checker の呼び出し |
| `scripts/claude_plugins.py` | 592 | Claude の plugin の導入と `--check` |
| `scripts/agent_mcp.py` | 443 | 宣言した MCP server の登録と `--check`(ADR-0087) |
| `scripts/headroom_mcp.py` | 198 | headroom の MCP server の登録と `--check` |
| `scripts/codex_plugin_hooks.py` | 151 | Windows。窓を開く Codex の plugin hook |
| `scripts/codex_agy_plugins.py` | 236 | Codex と Antigravity の plugin(EGM)の導入と `--check` |
| `scripts/claude_homes.py` | 130 | Claude home の一覧、home ごとの CLI 実行、報告の形 |
| `scripts/claude_git_bash.py` | 110 | Windows。Claude Code が使う Git Bash の決まり |
| `scripts/windows_env.py` | 39 | Windows の registry(User と Machine)の読み取り |
| `scripts/doctor_lines.py` | 42 | 行の書式(`LEVEL name - detail`)と読み取り |
| `scripts/doctor_output.py` | 10 | 行の出力 |
| `scripts/rogue_npm_globals.sh` | 166 | mise の AI CLI を隠す npm global の検出と削除 |
| `scripts/retired_python_tools.sh` | 134 | ADR-0044 で退けた Python の道具の検出と削除 |
| `scripts/skills_lock.py` | 899 | skill の宣言、store の復元、consumer home への配置 |
| テスト | 約 4,200 | 上の 13 本の unit テスト(`tests/unit/test_*`)と `_doctor_sandbox.py` |

合わせて約 5,700 行(テストを除く)。

仕事は全部 Go へ移るが、**ファイルが 2 つだけ残る**。`claude_homes.py` と `doctor_lines.py` は、同期側の `agent_hook_doctor.py` と `codex_hooks_trust.py` がまだ import している。最後の import 元を消すのは agent home の移植なので、そのときに消える(下の「commit の順番」)。

### 移さないもの、ほかのまとまりのもの

- `scripts/ps_profile_lib.sh`(159 行): `deploy.sh` と `clean` が書き込みに使う。下の「隣との境」を見る。
- `scripts/dump_host.sh`(142 行): `just dump` と `add-scoop` などが使う。doctor は `resolve-restore` を 1 回呼ぶだけなので、このまとまりでは移さない。shell のまま残す。
- `scripts/agent_hook_doctor.py`、`scripts/codex_hooks_trust.py`、`scripts/codex_sandbox_tools.py`(167 行): 隣(同期と hook の登録)のもの。doctor は子として呼び続ける。
- `scripts/ollama_host.py --check`: 段階 3 の最後。doctor は子として呼び続ける。
- `tools/ca-doctor`、`tools/crypto-doctor`、`tools/kernel-doctor`: そのまま。doctor は今までどおり別の process として動かし、行を数える。
- `just status` の runner の部分(`gc_status.sh`)は、1 つ目の掃除の PR 5 が `disk-gc status` にする。doctor は触らない。

### 検査の一覧

答えの欄は、いま出る行の種類である。「直す」は、`--check` を付けずに動かしたときに書き込むかどうか。

**検査は 1 つも書き込まない。**`just doctor` が動かすのは検査だけで、読むことしかしない。書き込む(正しくは消す)のは subcommand が 1 つ、`doctor npm-rogue --prune` だけで、これは `just prune-rogue-npm-globals` が明示的に呼んだときにしか動かない。

#### doctor.sh が自分で見るもの

| 名前 | 見るもの | OS | 答え | 直す | Go で変えること |
| --- | --- | --- | --- | --- | --- |
| `bash`、`git` | PATH と `--version` | 全部 | OK / ERR | しない | なし |
| `podman` | CLI の version、選んだ engine の version、Windows の machine の一覧 | 全部 | OK / INFO / WARN / ERR | しない | version の読み取りを 1 つの関数にする。いまは `BASH_REMATCH` を分岐をまたいで使い回している |
| `podman-compose` | `--version` が動くか | 全部 | OK / ERR | しない | なし |
| `just`、`uv`、`mise` | PATH と `--version` | 全部 | OK / WARN | しない | なし |
| `brew` | PATH と `--version` | macOS は WARN、Linux は INFO、Windows は行なし | OK / WARN / INFO | しない | なし(ADR-0066 の 5) |
| `brew-docker` | `brew list --formula` と `--cask` | macOS | OK / WARN | しない | 禁止する名前の一覧は `repo-lint` の規則(`brewfile-docker-free`)と同じ値を使う。いまは doctor.sh の文字列と規則が別々に持っている |
| `gcloud` | PATH、WSL なら `/mnt/<drive>` の Cloud SDK | 全部 | OK / INFO / WARN | しない | なし |
| `pnpm` | PATH | Windows 以外 | OK / WARN | しない | なし |
| `npm`、`rustc` | PATH | 全部 | OK / WARN | しない | なし |
| `PATH` | `just validate-path-duplicates` の終了コード | 全部 | OK / WARN | しない | recipe を呼ばず、同じ判定を core でする。いまは nested `just` の `error:` 行を grep で落としており、別の理由で失敗した行も落ちる |
| `PATH-windows` | `just validate-path-windows` | WSL | OK / WARN | しない | 同上 |
| `zsh` | PATH と `$SHELL` | Linux | OK / WARN | しない | なし |
| `wsl-clipboard` | `wl-copy`/`wl-paste`、Wayland の socket | WSL | OK / WARN | しない | なし |
| `npm-rogue` | node の install ごとの npm global | 全部 | OK / WARN | しない(削除は `just prune-rogue-npm-globals`) | 検出と削除を `doctor npm-rogue --prune` の 1 本にまとめる |
| `python-retired` | mypy/pyright の実行ファイル、`uv tool`、brew、mise の孤児、VS Code 拡張 | 全部 | OK / WARN | しない(削除は別 recipe) | **元の誤り**: `mise ls` や `brew list` が失敗しても 0 で終わるので「何も無い」と出る。Go は「調べられなかった」を分けて出す |
| `dump-host` | `dump_host.sh resolve-restore` | 全部 | OK / WARN | しない | なし。shell をそのまま呼ぶ |
| `win-machine-path` | registry の Machine PATH に System32 があるか | Windows | OK / WARN | しない | PowerShell を起動せず registry を直接読む |
| `win-cygpath` | 永続 PATH が `Git\usr\bin` に届くか | Windows | OK / WARN | しない | 同上 |
| `win-git-cmd` | 永続 PATH が `Git\cmd` に届くか | Windows | OK / WARN | しない | 同上 |
| `win-bash-shadow` | Machine PATH で `Git\bin` が System32 より前か | Windows | OK / WARN | しない | 同上。path の正規化を core でする |
| `wsl-ext4-<distro>` | 動いている distro の `/` の fstype と option | Windows | OK / WARN / INFO | しない | **元の誤り**: ext4 でも overlay でも tmpfs でもない答え(例: `btrfs rw`)のとき、行を 1 つも出さない。Go は実際の値を INFO で出す。`set -- $_wroot` の単語分割もやめる |
| `win-deploy` | PowerShell profile の管理ブロック 3 つ、`config/mise/config.toml` との差 | Windows | OK / WARN | しない | 下の「隣との境」。mise の config の比較は `mise-config` と 1 つにまとめる |
| `win-profile-mise-unclosed` | mise のブロックに終わりの印が無い | Windows | WARN だけ | しない | 健全なときも OK を出さず黙るのは今のまま(ADR-0066) |
| `win-profile-legacy` | 旧 Documents の profile に管理ブロックが残っている | Windows | WARN だけ | しない | 同上 |
| `win-uv-hardening` | `%APPDATA%\uv\uv.toml` があるか | Windows | OK / WARN | しない | なし |
| `win-clis` | `jq` と `shellcheck` | Windows | OK / WARN | しない | なし |
| `winget-shadow` | `WinGet/Links` に mise が持つ CLI の複製があるか | Windows | OK / WARN | しない | 対象の CLI の一覧を 1 か所に置く |

#### 子の道具を呼ぶもの

| 名前 | 呼ぶもの | OS | 答え | Go で変えること |
| --- | --- | --- | --- | --- |
| `ca-*` | `output/ca-doctor/ca-doctor --source --summary` | 全部 | 子の行をそのまま。壊れていれば `ca-build` / `ca-check` の WARN | 集計の決まり(終了コードと行数の整合)を 1 つの core に置き、3 つの子で同じものを使う。いまは同じ 30 行が 3 回書いてある |
| `crypto-*` | `crypto-doctor` | 全部 | 同上 | 同上 |
| `kernel-*` | `kernel-doctor` | 全部 | 同上(ERR は出さない。ADR-0065) | 同上 |
| `ai-tools` | `ai_tools_check.py` | 全部 | 子の行。0 行か非 0 終了なら WARN | Go の中の関数になる(別 process ではなくなる) |
| `agent-hook` | `agent_hook_doctor.py` | 全部 | 同上 | 隣のものなので、子として呼び続ける |
| `ollama-inspection` | `ollama_host.py --check` | 全部 | 同上。出力なしの exit 3 は対象外として黙る | 段階 3 の最後まで子として呼び続ける |

**元の誤り(3 つの子に共通)**: `ai-tools`、`agent-hook`、`ollama-inspection` は、OK/WARN/ERR/INFO で始まらない行を黙って捨てる。子が traceback を出しても、最後の 1 行しか見えない。Go は、読めない行の数を数え、1 つでもあれば「子の出力に読めない行がある」と WARN で出す(`ca-*` と同じ扱いにそろえる)。

#### ai_tools_check が出すもの

| 名前 | 見るもの | OS | 答え | Go で変えること |
| --- | --- | --- | --- | --- |
| `mise-config` | 生きている `config.toml` と `origin/main` の差、symlink 先 | 全部 | OK×2 / WARN×3 | `win-deploy` の mise の比較と 1 つにまとめる |
| `rtk`、`headroom` | PATH 上の全部の複製、mise の install | 全部 | OK / WARN×3 | なし |
| `rtk-pi-extension` | `config/pi/extensions/rtk.ts` の由来と installed の version | 全部 | OK / WARN | **元の誤り**: ファイルが無いと `gather()` ごと落ち、doctor は「ai-tools が動かなかった」としか言わない。Go は 1 行の WARN にして、残りの検査は続ける |
| `telemetry` | この shell、各 Claude home、Windows の User env の 3 つの切り | 全部 | OK / WARN | なし |
| `rtk-telemetry` | `rtk telemetry status` | rtk があるとき | OK / WARN×3 | なし |
| `headroom-telemetry` | `headroom telemetry --json` | headroom があるとき | OK / WARN×2 | なし |
| `rtk-guard` | `rtk --help` の subcommand と command guard の分類 | rtk があるとき | OK / WARN×2 | **分類の出どころを変える**。いまは Python の hook を import している。下の「隣との境」 |
| `headroom-cli` | `headroom proxy --help` と `jev_headroom.proxy_command` の flag | headroom があるとき | OK / WARN | Jev の Go 化を待つ |
| `claude-rtk-hook` | 各 home の `settings.json` の hook | 全部 | OK / WARN | **元の誤り**: Claude home が 1 つも無い machine でも `OK - in 0 Claude home(s)` と出る(2026-12-24 に実際に見た)。Go は「この machine に Claude home が無い」と INFO で出す。当面 doctor が持つ(D-D)。**Windows の `.exe` も見分ける**(下の「隣との境」の rtk の hook の行) |
| `pi-extensions` | Pi の extension が置かれているか | 全部 | OK / WARN | なし |
| `skills-store` | 宣言と store の照合 | 全部 | OK / WARN×2 | `skills-lock` と同じ core を使う |
| `headroom-proxy` | 記録した port と `/health` | 全部 | OK×3 / WARN | Jev の Go 化を待つ |
| `headroom-routing` | 各 home の `settings.json` と `~/.codex` の印 | 全部 | OK / WARN | なし |
| `claude-git-bash` | `CLAUDE_CODE_GIT_BASH_PATH` と Claude Code の探し方 | Windows | OK / WARN×2 | なし |
| `jev-key` | 鍵の置き場所、権限、`TYPESAFE_API_KEY` の有無 | 全部 | OK / WARN×4 | Jev の Go 化を待つ |
| `claude-plugins` | home ごとの marketplace と plugin、LSP の command | 全部 | OK / WARN(home ごと) | `--check` は読むだけ。導入は `doctor` ではなく `agent-plugins` 側の binary が持つ(下の「移し先」)。home が 0 のときは `claude-rtk-hook` と同じく INFO にする |
| `headroom-mcp` | home ごとの `.claude.json` の登録 | 全部 | OK / WARN | 同上 |
| `codex-sandbox`、`codex-sandbox-secrets`、`codex-sandbox-git` | mise の data dir と `~/.env` の ACL、sandbox の group | Windows | OK / WARN | **この移植では変えない**。`codex_sandbox_tools.py` は同期のもの(下の「codex_sandbox_tools は同期のもの」)。doctor は今までどおり `--check` で子として起動する |
| `codex-plugin-hooks` | 有効な Codex plugin の `hooks.json` | Windows | OK / WARN / INFO | **元の誤り**: 読めない `hooks.json` を黙って飛ばす。Go は WARN で名前を出す |
| `codex-hooks` / `claude-plugins`(道具が無いとき) | `codex` / `claude` が PATH にあるか | 全部 | OK | 子が 0 行で 0 終了したときも「合格」になる。Go は、その OS で話すはずの検査が 1 行も出さなければ WARN にする |

#### 終了コード

| 道具 | 今 | Go |
| --- | --- | --- |
| `doctor` | ERR が 1 つでもあれば 1、なければ 0 | 変えない |
| 各 checker(`--check`) | WARN か ERR があれば 1、なければ 0、引数の誤りは 2 | 変えない |
| `ollama_host.py --check` | 対象外の machine は出力なしで 3 | 変えない |
| `skills_lock` | 解決しない配置か失敗があれば 1 | 変えない |

### 移し先

ADR-0106 の D2 の順で当てると、どれも「リポジトリのファイルだけを見る検査」ではなく、既存の Go の CLI と同じ対象でもない。だから新しい CLI を作る。対象は 2 つに分かれる。

1. **この machine を読んで報告する**(doctor 本体と `ai_tools_check` の判定)。検査は書き込まない(消すのは `npm-rogue --prune` だけ。上の「検査の一覧」)。
2. **agent home に書き込む**(plugin、MCP、skill の配置)。`--check` で読むだけにもできる。

この 2 つを 1 つの binary にすると、「doctor は読むだけ」という約束が binary の中で崩れる。だから **module は 1 つ、binary は 3 つ**にする。module が 1 つなのは、宣言の読み取り、home の一覧、行の書式を 1 か所に置くためである(`tools/` の Go は module ごとに独立していて、module をまたいだ import は 1 件も無い。2026-12-24 に `tools/*/go.mod` 22 本を確かめた)。

```
tools/doctor/                      module github.com/hironow/dotfiles/tools/doctor
  main.go                          binary doctor      (読むだけ)
  cmd/agent-plugins/               binary agent-plugins (plugin と MCP を書く)
  cmd/skills-lock/                 binary skills-lock   (store と配置を書く)
  internal/report/                 core: 行の書式、水準、集計、終了コード
  internal/machine/                core: 道具の有無と version、PATH、OS ごとの判定
  internal/winhost/                core: 永続 PATH、profile の状態、WinGet の重なり
  internal/aitools/                core: rtk と headroom の判定
  internal/homes/                  core: home の一覧と、home ごとの報告の形
  internal/plugins/                core: marketplace と plugin の手順
  internal/mcp/                    core: MCP の registry の手順
  internal/skills/                 core: 宣言、store、配置の手順
  port/ と fake/                   port(下の表)と、その in-memory の実装
```

`cmd/` を使うのは `tools/agent-hooks`(`cmd/hooklatency`)と同じやり方である。

#### port と fake

| port | 何をするか | 本物の adapter | fake |
| --- | --- | --- | --- |
| `Commands` | PATH を引く、version をたずねる、子の道具を動かす | `exec.LookPath` と `exec.CommandContext` | 名前ごとに決めた出力と終了コードを返す |
| `Files` | ファイルとフォルダーを読む | `os` | memfs |
| `PersistedEnv` | Windows の User と Machine の環境変数 | `golang.org/x/sys/windows/registry`(Windows のみ build) | 表を返す |
| `Acl` | `icacls` と `net localgroup` の答え | Windows の `exec` | 文字列を返す |
| `Wsl` | 動いている distro、distro の中の 1 コマンド | `wsl.exe` | 一覧と答えを返す |
| `Clock` | 時刻と締め切り | `time` | 進めたい分だけ進む |
| `AgentCli` | `claude` / `codex` / `pi` / `antigravity` の呼び出し | `exec`(home ごとの環境) | 呼ばれた argv を記録し、決めた答えを返す |
| `Http` | headroom の `/health` | `net/http` | 決めた JSON を返す |

`internal/*` は値だけを受け取り、行と手順を返す。I/O は `main.go` と `cmd/*/main.go` に置く。

JSON は `github.com/goccy/go-json`。TOML は `~/.codex/config.toml` の `[mcp_servers]` を読むのに要る。標準ライブラリに読み取り器は無いので、この PR で選んで理由を書く(いまの候補は `github.com/BurntSushi/toml`。`repo-lint` のように yq を挟む手は、doctor が yq の有無に依存してしまうので採らない)。

#### 呼び出し元の変わり方

| いま | これから |
| --- | --- |
| `just doctor` → `bash scripts/doctor.sh` | `bash scripts/doctor.sh`(中身は起動だけ、約 30 行) |
| `just status` → `gc_status.sh` + `ai_tools_check.py` | `disk-gc status` + `doctor --only ai-tools` |
| `just claude-plugins-install [--check]` | `agent-plugins claude [--check]` |
| `just codex-agy-plugins-install [--check]` | `agent-plugins codex-agy [--check]` |
| `just headroom-mcp-register [--check]` | `agent-plugins headroom-mcp [--check]` |
| `just agent-mcp-install [--check]` | `agent-plugins mcp [--check]` |
| `just dump-skills-lock` ほか 5 本 | `skills-lock dump` ほか |
| `just skills-lock-check` | `skills-lock check` |
| `scripts/deploy.sh` の `AGENT_STEPS` | `agent-plugins` の 4 つの subcommand |
| `scripts/harden_env.sh` の `claude_git_bash.py --to-set` | `doctor git-bash --to-set`(binary が無ければ、いまと同じく黙って飛ばす) |
| `.cursor/install.sh` の `sed` で `SKILLS_CLI_VERSION` を取る | 同じ値を `dump/harness/skills-cli-version.txt` に置き、両方がそれを読む |
| `repo-lint` の規則 `doctor-facts` と `justfile-facts` の doctor の行 | 消す。同じ内容は Go のテストになる(ADR-0093: テストはファイルの文言を読まない) |

recipe の名前は変えない。`just doctor-build` を足し、`output/doctor/` に 3 つの binary を作る。

#### build が無い machine(所有者の決定 D-A)

**compile はしない。`go run` も使わない。** `scripts/doctor.sh` の「診断の副作用で compile も取得もしない」はそのまま残す。そのうえで、**何も調べなかった doctor を合格にしない**。`scripts/doctor.sh` は残すが、中身は起動だけ(約 40 行)にする。

1. `output/doctor/doctor`(Windows は `.exe`)があれば、`--source tools/doctor` を付けて動かす。source と合わなければ、doctor は今までどおり自分で `WARN doctor-build - 古い build` を 1 行足して、残りの検査を続ける。
2. 無ければ、起動側が次を出して **1 で終わる**。

```
ERR  doctor-build - この machine に doctor の build が無い -- run: just doctor-build
INFO doctor-launcher - mise: 有り / go: 有り(mise exec -- go 1.27.5)
INFO doctor-launcher - checkout: /home/x/dotfiles
Doctor summary: ok=0 warn=0 err=1 info=2
```

起動側が build 無しで出せる事実は、次の 3 つだけにする。どれも PATH を引くか、文字列を見るだけで、子を動かさない(`mise where go` は mise を動かすので、`command -v` だけにする)。

| 事実 | 出し方 | 次の一手が分かるか |
| --- | --- | --- |
| `mise` が PATH にあるか | `command -v mise` | 無ければ `install.sh` / `bootstrap.ps1` から |
| `go` が PATH か mise の install にあるか | `command -v go`、無ければ `$MISE_DATA_DIR/installs/go` の有無 | 無ければ `mise install go` |
| checkout の場所 | `scripts/doctor.sh` の位置から | 別の checkout を見ていないか分かる |

ERR にすると exit 1 になるので、doctor の 0 を期待している場所を全部直す。調べた結果は次のとおり。

| 場所 | いま | 直すこと |
| --- | --- | --- |
| `bootstrap.ps1:289` `Invoke-Just 'doctor' -WarnOnly` | doctor の失敗は bootstrap の終了コードを決めない | その前に `just doctor-build` を足す。warn 扱いはそのまま |
| `just self-check` | `just doctor` の 0 を要求し、0 以外で `step_err` | `self-check` の先頭に `just doctor-build` を足す |
| `tests/test_just_sandbox.py` の `just doctor` 3 件と `just self-check` 1 件 | container の中で 0 を期待 | 各 case の script の先頭に `just doctor-build` を足す。container には mise 経由の Go がある(`config/mise/config.toml` の `go = "latest"`、`.devcontainer/post-create.sh` の `mise install`) |
| `.devcontainer/post-create.sh` | Go の install だけ | `just doctor-build` を足し、image に binary を焼く |
| `install.sh`、`scripts/deploy.sh`、`.cursor/install.sh` | doctor を呼んでいない(確かめた) | 最後に `just doctor-build` を足す。どれも Go より前に動くので、build は mise の install の後に置く |

`just doctor-build` は、ほかの doctor と同じ形にする(`cd tools/doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/doctor/ ./...`)。取得はしない。

### skills_lock

skill の仕組みは 3 つの場所からなる。

| 場所 | 形 | 誰が書くか |
| --- | --- | --- |
| 宣言 `dump/harness/skill-lock.json` | `{"version":1,"skills":[{installed_dir, upstream_name, lock_key, source, skill_path, skill_folder_hash, resolved_by}]}` | `skills-lock dump`(commit する) |
| store `~/.agents/skills/<name>/` と `~/.agents/.skill-lock.json` | bunx の skills CLI のもの | CLI だけ。`skills-lock` は `-a universal` で store にしか書かせない |
| consumer home `<home>/skills/<name>` | store への相対 symlink、または複製 | `skills-lock place` |

`place` の決まりは次のとおりで、これは変えない。

- symlink が作れる machine では、`<home>/skills/<name>` を `../../.agents/skills/<name>` への相対 symlink にする。
- 作れない machine では複製を置き、`<home>/skills/.skills-lock-state.json` に `{"<name>": {"mode":"copy","fingerprint":"<sha256>"}}` を記録する。記録と中身が一致する間は、次の回が複製を更新する。
- 実体が同じ(store そのものを link 越しに見ている)ときは、何もしない。
- 人が直した複製は残し、`kept` として報告する。`--force` のときだけ置き換える。
- 1 件の置き換えは、まず一時名で作り、古いものを退避名に rename し、一時名を本名に rename し、最後に退避を消す。途中で失敗したら古いものを戻す。**ただし名前は固定にしない**(下の「名前を毎回変える」)。

**途中で止まったとき**に何が残るかを、はっきりさせる。元の誤りの行番号は、`ae0b559e` のものである。

- **元の誤り(中身が消える)**: `_swap_in`(`scripts/skills_lock.py:433`)は、古いものを `.<name>.skills-lock-old` へ rename してから、新しいものを本名へ rename する。**この 2 つの rename の間で止まると、本名が無い**。そして次の回は、置き換えを始める前に `tmp` と `backup` を**両方とも消す**(`scripts/skills_lock.py:428`)。人が直した複製がそこにあったなら、その直しは誰にも戻せない。store から作り直せるのは、store と同じ中身のときだけである。
- 宣言から外れた skill は、次の回のどの繰り返しにも入らないので、本名が無いまま `.<name>.skills-lock-old` だけが残り続ける。その home は、その skill を黙って失う。
- **Go の直し方(復旧の手順)**。home ごとの鍵を取った直後、どの配置よりも先に、`<home>/skills/` の**フォルダー全体**を見る。宣言の 1 件ずつではなく、残っている名前から見る。宣言から外れた skill も拾うためである。
- **名前を毎回変える(固定名をやめる)。** いまの Python は `.<name>.skills-lock-tmp` と `.<name>.skills-lock-old` という**決まった名前**を使う。決まっているから、人が同じ名前のファイルを置けば、こちらの残りものと見分けがつかない。**止まる場所しだいで、人のファイルが backup と取り違えられて消える**: 人が `.notes.skills-lock-old` を持っているところへ `notes` の置き換えが来て、記録(`next`)を書いた直後、最初の rename より前に止まると、次の回はその名前を「自分の backup」として扱う。
- だから Go は、**1 回の置き換えごとに、一時名と退避名をその場で作る**(`.<name>.skills-lock-<16 桁の乱数>.tmp` と `....old`)。そして**その 2 つの名前を、一時名を作る前に記録の項目へそのまま書く**。復旧は、**記録の項目に書いてある名前にしか触らない**。名前の形だけで判断することは、どこでもしない。
- **いまの Python の固定名は、Go にとって意味を持たない。** `.<name>.skills-lock-tmp` と `.<name>.skills-lock-old` が残っていても、記録に名前が無い以上、Go は消しも rename もしない。1 行で報告するだけにする。移植の前に止まった Python の残りものも、人のファイルも、同じ扱いになる。

記録の項目は、最初の rename の前にこうなる。

```json
{"<name>": {"mode": "copy", "fingerprint": "<前に置いたもの。無いこともある>", "next": "<これから置く>",
            "tmp": ".<name>.skills-lock-7f3a....tmp", "backup": ".<name>.skills-lock-7f3a....old"}}
```

| 見つけたもの | 記録の項目 | 本名 | すること |
| --- | --- | --- | --- |
| 項目の `backup` と同じ名前 | 有る | 無い | backup を本名へ戻す。止まったのは 2 つの rename の間だった |
| 項目の `backup` と同じ名前 | 有る | 有る | 置き換えは終わっていたので、backup を消す |
| 項目の `tmp` と同じ名前 | 有る | どちらでも | 消す。本名に入る前のものなので、失うものは無い |
| 記録のどの項目にも無い名前 | 無い | どちらでも | **触らない**。1 行だけ出す: `⚠️ 身に覚えの無い置き換えの残り: <home>/skills/<その名前>`(固定名の `.skills-lock-tmp` と `.skills-lock-old` も、ここに入る) |

宣言から外れていても、記録の項目があれば戻す。戻した件は `recovered` として報告する。本名に在るものが `next` と同じなら、置き終えていたので、`next` を `fingerprint` にする。復旧が終わってから、いつもの配置に進む。置き換えが終わったら、`tmp` と `backup` は `next` といっしょに記録から消す。

- **記録そのものが読めないとき**は、**何も戻さず、何も消さず、その home には 1 つも配置しない**。`⚠️ <home>/skills/.skills-lock-state.json が読めないので、この home は触らない` と出し、ほかの home へ進む。`place` 全体は解決しない件があるとして 1 で終わる。記録が読めないまま置き換えると、人の複製を自分のものと間違えるおそれがあるので、安全側に倒す。

- **元の誤り(印が合わなくなる)**: 記録(`.skills-lock-state.json`)は、全部の home を回り終えてから 1 回だけ書く(`scripts/skills_lock.py:526`)。複製を置いた直後に止まると、記録には**前の fingerprint** が残る。home ごとに書いても、複製と記録の間に隙間がある限り同じことが起きる。その後に store が変われば、次の回は「記録とも store とも違う」として、自分で置いた複製を人のものと見なし、以後ずっと `kept` にして触らない。
- **Go の直し方(先に書く)**。最初の rename の前に、**これから置く fingerprint を `next` として足すだけ**にする。`next` は、store からではなく、一時名へ写し終えたものから計算する(写している間に store が変わりうる)。`fingerprint`(この道具が前に置いたもの)は、そこに在るものをそのまま残し、無ければ無いままにする。置き換えの後に、`next` を `fingerprint` にして `next` を消す。

```json
前:   {"<name>": {"mode": "copy", "fingerprint": "<前に置いたもの。無いこともある>", "next": "<これから置く>"}}
後:   {"<name>": {"mode": "copy", "fingerprint": "<いま置いたもの>"}}
```

- **`fingerprint` に、いま目の前にあるものを書いてはいけない。** `--force` で人が直した複製を置き換えるとき、置き換えの前にその複製の fingerprint を書くと、次の回は `--force` が無くてもそれを「自分の複製」と読み、人の直しを黙って消す。`fingerprint` は、**この道具が置いたものについて、この道具が書いた値**だけにする。
- 複製が「自分のもの」かどうかは、`fingerprint` か `next` の**どちらかに一致するか**で決める。`next` を見るのは、置いた直後に止まった複製を自分のものと認めるためである。
- 記録そのものは、一時ファイルに書いてから rename で置き換える(途中で止まっても、古い記録か新しい記録のどちらかが残る)。
- **元の誤り**: `machine_hash()` と `_load_machine_sources()` は、machine lock の JSON に `skills` が無いと例外で落ちる。Go は「machine lock が読めない」と出して、その回の復元だけをやめる。
- `restore` が途中で止まっても、store に入った分はそのまま残る。もう一度動かせば続きから終わる。宣言は書き換えない。
- `update --only <name>` は、CLI が成功して新しい hash が読めたときだけ宣言を書き換える。配置に失敗しても hash は戻さない(ADR-0074 の D5)。これも変えない。

### 隣との境

同期と hook の登録(`sync_agents.py`、`agent_hook_*.py`、`codex_shells.py`、`check_effective_settings.py`)を移す人と、次のものを共有している。どちらが Go で持つかを先に決める。

| 共有しているもの | いまの場所 | doctor 側の使い方 | 同期側の使い方 | 持ち主の案 |
| --- | --- | --- | --- | --- |
| 行の書式 `LEVEL name - detail` と水準 | `doctor_lines.py` | 書く・読む・数える | `agent_hook_doctor`、`codex_hooks_trust` が書く | **doctor が持つ**。`internal/report` に、書式・水準・集計・終了コードの決まりを置く。同期側の module は書式の 10 行だけ自分で持つ(module をまたいだ import ができないため)。読み取りと集計は doctor にしか無い。**`scripts/doctor_lines.py` はこの PR では消えない**(同期側の 2 本がまだ import する)。消すのは agent home の移植。`cli_boundary.PYTHON_TESTS` の行もそのときまで残る |
| agent home の一覧 | `claude_homes.NAMES` と `sync_agents.AGENTS` と `skills_lock.CONSUMER_HOMES` の 3 か所 | 存在する home を回る | home を作り、設定を書く | **data file 1 つにする**(D-C)。下の「agent home の宣言」 |
| home ごとの CLI の呼び方(`CLAUDE_CONFIG_DIR`、cwd、締め切り) | `claude_homes.runner` | plugin と MCP の読み書き | 使わない | **doctor が持つ**。ただし `scripts/claude_homes.py` はこの PR では消えない(`agent_hook_doctor` がまだ import する)。消すのは agent home の移植 |
| PowerShell profile の管理ブロックの本文と、その状態の判定 | `ps_profile_lib.sh` | `win-deploy` が「古い/閉じていない」を見る | `deploy` と `clean` が書く | **ブロックの本文を data にする**(`config/powershell/*.ps1`)。同期側が書き、doctor はその data と profile を比べるだけにする。こうすれば判定の知識が 2 か所に増えない。決めごとは無いが、両方の PR で同じファイルを触るので順番を決める |
| `config/mise/config.toml` と生きている config の比較 | doctor.sh の `win-deploy` と `ai_tools_check` の `mise-config` の 2 か所 | 両方 | `deploy` が書く | **doctor が持つ**。2 つの検査を 1 つにする |
| `<home>/settings.json` の形(`env` の telemetry、`hooks` の rtk) | 同期が書き、doctor が読む | `telemetry`、`claude-rtk-hook`、`headroom-routing` | 書く | **同期が書式を持つ**。doctor は読むだけ |
| rtk の hook が登録されているかの判定(`agent-hook` の argv `["claude","pre","--hook","rtk"]`) | `ai_tools_check.AGENT_HOOK_RTK_ARGS` | `claude-rtk-hook` | `agent_hook_wiring` が書く | **当面は doctor が持つ**(D-D)。Python に足すと新しい Python が増えるからである。同期の CLI が登録の一覧を出せるようになったら、doctor はそれを読む。あとの段で直す |
| hook の command が rtk の `agent-hook` かどうかの見分け | `ai_tools_check.py:317` の `command.endswith("/agent-hook")` | `claude-rtk-hook` | 同期が `settings.json` へ書く | **Go は初めから両方を見分ける**。Windows の登録は `...\agent-hook.exe`(Bun と Node は拡張子の無い名前を起動できない)なので、いまの Python は配線済みの Windows の home を消えない WARN にする(2026-12-24、lead が code で確かめた)。区切りは `/` と `\` の両方、名前は Windows なら `agent-hook.exe`、ほかは `agent-hook`、argv は今と同じ。テストの入力に Windows の形を足す。**Python 側は直さない**(agent home の hooks の Windows PR(W1)が直す) |
| rtk の subcommand の分類 | `ROOT_AGENTS_hooks_block-prohibited-commands.py` の `RTK_RUN_SUBCOMMANDS` と `RTK_FILTER_SUBCOMMANDS` | `rtk-guard` が import している | guard は RUN だけを使う | **分ける**(D-G)。下の「rtk の subcommand の分類」 |
| `~/.codex/config.toml` と `hooks.json` | Codex のもの | `headroom-routing` と MCP の registry を読む | `codex_hooks_trust` が trust を書く | 読むだけなので、両方が読んでよい。書くのは同期側だけ |
| Codex と Antigravity の plugin(EGM)の導入 | `codex_agy_plugins.py` | `--check` | 使わない | **doctor 側(`agent-plugins`)が持つ**。ただし `install_pi_extensions.py`(Jev)から EGM の version を取るので、Jev の後 |
| `dump/harness/*.json` の 3 つの宣言 | `claude-plugins.json`、`mcp-servers.json`、`skill-lock.json` | 読み書き | 使わない | **doctor 側が持つ** |

#### agent home の宣言(D-C)

`dump/harness/agent-homes.json` を作り、3 か所の一覧をそこに 1 つにする。この PR の 1 つの commit で、3 つとも切り替える。片方だけ残すことはしない。

```json
{"version": 1, "homes": [
  {"key": "claude",  "dir": ".claude",        "kind": "claude", "skills": true},
  {"key": "work-a",  "dir": ".claude-work-a", "kind": "claude", "skills": true},
  {"key": "codex",   "dir": ".codex",         "kind": "codex",  "skills": true},
  {"key": "gemini",  "dir": ".gemini",        "kind": "gemini", "skills": true}
]}
```

入れるのは、3 か所が共有している 4 つだけにする。`sync_agents.AgentTarget` のほかの欄(`label`、`main_file`、`overlay_main`、`base_secondary`、`is_import_source`、`receives_hooks`、`receives_codex_hooks`)は同期だけの知識なので、Python に残す。読む側は 3 つ。

| 読む側 | いま | これから |
| --- | --- | --- |
| `claude_homes.NAMES` | 文字列 5 個 | `kind == "claude"` の `dir` を順に |
| `skills_lock.CONSUMER_HOMES` | 文字列 7 個 | `skills == true` の `dir` を順に |
| `sync_agents.AGENTS` | `Path.home() / ...` を書いた list | 同じ list を、宣言の順と `dir` から組み立てる |

**import のときに読むことになる点に気をつける。** `sync_agents.AGENTS` は module の読み込み時に `Path.home()` を使って作られ、`agent_hook_doctor.py`、`check_effective_settings.py`、`tests/unit/test_agent_hook_doctor.py:1429`、`tests/unit/test_agent_hook_wiring.py:1340` が module の属性として読んでいる(2026-12-24 に確かめた)。だから次を守る。

- 宣言は commit 済みのファイルで、repo の中の決まった場所から読む(`Path(__file__).parents[1]`)。`HOME` には依存しない。
- 読めない、形が違うときは、import の時点で理由のはっきりした例外にする。黙って空の一覧にすると、同期が「home が 1 つも無い」として何もしない。
- `Path.home()` を import の時点で固定するのは今と同じにする(テストの前提を変えない)。
- 既存の unit テストは、`AGENTS` の中身(名前と順)を見ているだけなので、宣言の順をいまの順(`claude`、`work-a`〜`d`、`gemini`、`codex`)にそろえれば通る。`skills_lock` の順(`.claude`、`.claude-work-*`、`.codex`、`.gemini`)とは違うので、宣言には**同期の順**を入れ、`skills-lock` 側は `skills == true` を拾った順で回る。この順の違いが配置の結果を変えないことを、テストで見る。

repo-lint に規則を 1 つ足し、宣言に無い home 名が Python と Go のどこにも書かれていないことを見る。

#### rtk の subcommand の分類(D-G)

配られている guard に flag は足さない。全部の home の hook が変わってしまうからである。代わりに、2 つの一覧を持ち主ごとに分ける。

| 一覧 | 誰が使うか | 行き先 |
| --- | --- | --- |
| `RTK_FILTER_SUBCOMMANDS`(固定の道具を代理する、見直し済みの 50 個ほど) | **doctor だけ**。guard は読まない(guard 自身のコメントにそう書いてある。使っているのは `ai_tools_check.py:719` と `tests/unit/test_ai_tools_check.py` だけであることを確かめた) | **doctor の core へ移す**。Python の guard からは消す |
| `RTK_RUN_SUBCOMMANDS`(操作対象を自分で動かす 7 個) | guard の判定そのもの。`ROOT_AGENTS_hooks_block-prohibited-commands.py:88` と `tools/agent-hooks/internal/commandguard/walk.go:107` の 2 か所に同じ値がある | guard に残す。doctor も同じ値が要る |

RUN の値が 3 か所に並ぶので、ずれたときに気づく仕組みを足す。**binary を増やさずに済む方法を採る**: `repo-lint` の規則 `rtk-run-verbs` で、3 か所の literal が同じ集合であることを見る。ファイルについての決まりは lint の規則にする(ADR-0093 の D2)という今の決まりにそのまま合う。

- 見るもの: Python の `RTK_RUN_SUBCOMMANDS = {...}`、`walk.go` の `[]string{...}`、Go の doctor の同じ定数。
- 違えば違反にする。どれかの literal が読めなくても違反にする(黙って通さない)。
- `rtk-guard` の検査そのものは変わらない。`rtk --help` の subcommand から RUN ∪ FILTER を引き、残りがあれば WARN を出す。文面の案内先は、FILTER が doctor に移った後の場所に直す。

[agent-hooks-go](agent-hooks-go.md) の PR 5 は「doctor の rtk-guard が Python の guard を読んでいる」を片付ける段としてこれを数えている。その PR と、この PR のどちらが先でもよいように、FILTER を移す commit は Python の guard から 1 つの定数を消すだけにする。

#### `codex_sandbox_tools` は同期のもの

`scripts/codex_sandbox_tools.py` は、この移植では**触らない**。ACL を書く道具であり、`sync_agents.py:2258` の `CODEX_STEPS` が Codex の段として起動する。doctor は、`codex_hooks_trust.py` と同じく `--check` で子として起動し続ける(ファイルも recipe も `just codex-sandbox-tools` のまま)。これで、doctor の検査は 1 つも書き込まないままになる(消すのは `npm-rogue --prune` だけ)。

読んだときに見つけた偽の合格を、同期の設計へ渡す。文面はそのまま使えるようにしておく。

> **`codex_sandbox_tools.py` の偽の合格 2 件(Windows)。**
> `_acl()`(`scripts/codex_sandbox_tools.py:125`)は `icacls` の終了コードを見ず、失敗しても空の文字列を返す。`_group_exists()`(`:135`)は `OSError` を `False` にする。その結果、
>
> 1. `icacls ~/.env` が失敗すると、`secrets_message("")` は `SANDBOX_GROUP` を見つけられず、`OK ~/.env is not readable in Codex's sandbox` を出す。読めるかどうかは**調べられていない**。
> 2. `net localgroup` が動かない(PATH に無い、権限が足りない)と、`state(False, ...)` が `absent` になり、`OK Codex's elevated sandbox is not set up; nothing to reach` を出す。sandbox が有るかどうかは**調べられていない**。
>
> どちらも ADR-0066 の「未確認のものを OK にしてはならない」に反する。Go に移すときは、`icacls` と `net localgroup` の終了コードを事実として受け取り、読めなかったときは `WARN ... 調べられなかった(icacls が <code> で終了)` を出すのがよい。`--check` の終了コードの約束(WARN があれば 1)は変えないので、doctor 側の扱いは変わらない。

#### `dotfiles-mcp` の worktree について

`feat/declared-mcp-servers` の中身は、すでに main に入っている。`scripts/agent_mcp.py`、`dump/harness/mcp-servers.json`、ADR-0087 は main の `origin/main` に有り、branch のほうは squash で入ったため ancestor ではないだけである(2026-12-24 に確かめた)。worktree に未 commit の変更も無い。**だから仕事の順番に影響は無い**。この設計は、main にある `agent_mcp.py` を前提にする。あの worktree は触らない。

### Jev に依存しない部分

先に動かせるものと、待つものを分ける。

commit でいうと、1 から 5 と 7、8、10 は Jev を待たない。6 は EGM の version の取り方だけを待つ。`jev facts --json` を要るのは 9 だけである。

**PR が 1 本になったので、6 と 9 も Jev の merge は待たない**(2026-12-24、lead)。disk-gc(Windows)、Jev、doctor の 3 つを 1 本の PR にまとめると決まった。Jev 側がその 2 つの事実を出す commit の番号を知らせたら、`feat/jev-go` をこの branch に merge してから 6 と 9 を進める。それまでは、ほかの commit を先に進める。

| 待たないもの | 理由 |
| --- | --- |
| doctor.sh の全部の検査(道具、PATH、Windows、WSL、brew、npm-rogue、python-retired、dump-host) | Python を 1 つも import しない |
| 子の binary の呼び出しと集計(ca、crypto、kernel) | 同上 |
| `claude_homes`、`windows_env`、`claude_git_bash`、`doctor_lines`、`doctor_output` | 標準ライブラリだけ |
| `headroom_mcp`、`agent_mcp`、`codex_plugin_hooks` | 同上 |
| `skills_lock` | `gh` と `bunx` を呼ぶだけ |

| 待つもの | 何を待つか |
| --- | --- |
| `ai_tools_check` の `headroom-proxy`、`headroom-cli`、`jev-key`、`rtk-pi-extension` | Jev の `jev facts --json`。鍵の在りかと権限、proxy の port と `/health` の答え、Pi の extension の由来を、Jev 側が事実として出す。doctor はそれを読んで判定だけをする(判定は doctor の core に置く) |
| `claude_plugins` と `codex_agy_plugins` の EGM の version | `install_pi_extensions.py` |
| `rtk_pi_refresh.py` | `ai_tools_check.vendored_version` を import している。逆向きの依存なので、`ai_tools_check` を消す commit と同じ commit で直す |
| `ollama-inspection` | `ollama_host.py`(段階 3 の最後) |

### 用語集(ADR-0106 の D5)

**作る。題材は 2 つ。** doctor の検査は状態を持たず、読むだけなので、D5 の「状態を持つまとまり」に当たらない。当たるのは、書き込む 3 つである。D5 は MUST なので、状態を持つものを外さない。

| 書き込むもの | 状態 | 止まったら | 用語集 |
| --- | --- | --- | --- |
| `skills-lock place` | consumer のファイルと `.skills-lock-state.json` | 人が直さないと戻らない | **作る**(下の「本 1」) |
| `agent-plugins` の移行の記録 | home ごとの `claude-plugins.sync-state.json` | 人が直さないと戻らない | **作る**(下の「本 2」) |
| MCP の registry | agent の CLI が持つファイル | 次の回が直す | 作らない(下の 1 文) |

場所は既存の `glossary/`(runner と disk の掃除と同じ module)。名前を `Glossary/AgentHomeWrites.lean` と `Spec/agent_home_writes.qnt` にして、2 つの本をそこに入れる。

**MCP の remove してから add。** 2 つの間で止まると server は消えるが、次の回は registry を読み、`drift()` が「無い」と見て `plan()` が add だけを返すので、自分で直る(`scripts/agent_mcp.py:195,215`)。だから用語集は作らず、Go のテスト 1 件で押さえる: `TestReconcileAddsBackAfterAnInterruptedReplace`(remove まで実行した registry を fake に入れ、次の reconcile が add を 1 回だけ出し、読み直して問題なしになること)。

#### 本 1: skill の配置

| 言葉 | 意味 |
| --- | --- |
| 宣言 | `dump/harness/skill-lock.json` の 1 件。commit されている |
| store | `~/.agents/skills/<name>`。CLI だけが書く |
| consumer | `<home>/skills/<name>`。link、複製、人のもの、無し、の 4 つの状態を取る |
| 置き換え | 一時名で作り、退避し、rename し、退避を消す 4 つの段 |
| 置き換えの名前 | その 1 回のために作る一時名と退避名。記録の項目に書く。復旧はこの名前にしか触らない |
| 印 | `.skills-lock-state.json` の 1 件。複製が「この道具が置いたもの」であることを示す |
| 停止 | 置き換えの 4 つの段のどこか、または home と home の間で止まること |
| 鍵 | 同じ home に対する `place` を 1 つに限るもの。process が落ちたら OS が外す |

**鍵を足す**(D-F)。いまの `place` には鍵が無く、2 つ同時に走ると、片方の一時名と退避名をもう片方が「前の回の残り」として消す。下の主張は、そのとき 3 つとも破れる。鍵は `tools/disk-gc` の掃除の鍵と同じ作りにする: Linux と macOS は `flock`、Windows は共有を許さずに開いたファイル。ファイルが在ることを鍵にはしない(止まった後に残るから)。鍵は `<home>/skills/.skills-lock.lock` に置き、home ごとに取る。取れなければ、その home には何も書かず、`⚠️ 別の place が動いている` と理由を出して、ほかの home へ進む。`place` 全体の終了コードは、解決しない配置があるかで決める(いまと同じ)。

| 主張 | 期待 |
| --- | --- |
| 「本名が無く、退避がある」状態から、復旧の手順は必ず元の中身に戻す | 直した設計の証明。**いまの設計(次の回が退避を消す)は反例**: 人が直した複製が消える |
| 宣言から外れた skill の退避も、フォルダー全体を見るので戻る | 直した設計の証明。宣言ごとに回るいまの設計は反例 |
| 記録に項目の無い残りものは、消されも rename もされない | 証明。人が置いた `.x.skills-lock-tmp` を状態に入れて見る |
| 人が、こちらの退避名に見えるファイル(`.<name>.skills-lock-old`)を持っている home で、記録を書いた直後(最初の rename の前)に止めても、そのファイルは消えも rename もされない | 直した設計(名前を毎回変え、その名前を記録に書く)の証明。**固定名のいまの設計は反例**: 次の回がそれを自分の backup として扱う |
| 記録が読めない home では、1 つも置き換えない | 証明 |
| どこで止まっても、復旧の手順を通った後の consumer は、古いものか新しいもののどちらかである | 証明 |
| 人が直した複製は、`--force` が無ければ、どの経路でも置き換えられない | 証明 |
| `--force` で人の複製を置き換える途中(置き換えの前)で止まっても、次の回は `--force` 無しにそれを置き換えない | 直した設計(`fingerprint` を足さない)の証明。**「いまの fingerprint も先に書く」案は反例**: 人の複製が自分のものに見える |
| 2 つの rename の間で止まり、復旧で戻した後も、その複製は人のものとして扱われる | 証明 |
| `next` を先に書けば、複製を置いた直後に止まっても、次の回は自分の複製と認める | 直した設計の証明。**いまの設計(後から 1 回書く)は反例**。home ごとに書くだけでは直らない |
| その停止の後に人が直した複製は、`fingerprint` とも `next` とも違うので `kept` になる | 証明 |
| store そのものを link 越しに見ている consumer は、決して触らない | 証明 |
| 鍵が無いと、人が直した複製が `--force` 無しに置き換わり、自分の複製を取り違え、退避が戻らないことがある | `place` を 2 つにしたモデルで反例 |
| 鍵があると、上の全部が成り立つ | 全状態の検査(209,952 状態) |
| `next` を store から計算するか、復旧で `next` を `fingerprint` にしないと、自分の複製を人のものと取り違える | 反例(2026-12-25、commit 5 のモデルで見つけ、設計に足した) |

#### 本 2: plugin の移行の記録

`visit_home`(`scripts/claude_plugins.py:468`)は、「移行の plugin を全部止めた」と確かめた後に、`claude-plugins.sync-state.json` を `write_text` で直接書く。

| 言葉 | 意味 |
| --- | --- |
| 移行 | `retired` の 1 件。plugin をひとそろい止める |
| 確認 | その plugin が user の scope で全部 off だと、一覧を読み直して確かめること |
| 記録 | `claude-plugins.sync-state.json` の `retired` の 1 件。この home ではもう済んだという印 |
| 選択 | 人が、止めた plugin をもう一度 on にすること |
| 停止 | 確認の前、確認と記録の間、記録の書き込みの最中 |

| 主張 | 期待 |
| --- | --- |
| 記録の書き込みの最中に止まっても、記録は前のものか新しいもののどちらかである | 直した設計(一時ファイル + rename)の証明。**いまの設計(`write_text` で直書き)は反例**: 壊れた記録は `read_state` が None にし、以後その home では移行を 1 つも走らせず、直しもしない(`scripts/claude_plugins.py:411,446`)。人が消すまで戻らない |
| 一度記録された移行は、人の選択を上書きしない | 証明 |
| 確認と記録の間で止まると、次の回が同じ移行をやり直す | **いまの設計の反例**。その間に人が on にした plugin は、黙ってまた off になる。docstring の「a plugin the user enables later stays on」が破れる |
| 確認と記録の順を入れ替えても、隙間は消えない | 証明(先に記録すると、止まったときに「止めていないのに済み」になる) |
| 隙間を無くす順番 | **未決**。1 回の書き込みで「確認した」と「止めた」を同時に残せないため。問いとして残す。当面の案は、記録に確認した時刻と plugin の一覧を入れ、次の回が「記録より後に on になったもの」を見分けられるようにすること |

ほかの検査には作らない。理由をここに書いておく: 値を受け取って行を返すだけで、途中で止まっても何も残らないからである。

### commit の順番

**1 本の PR にする。** 1 から 4 と用語集(5)は Jev に依らないので、先に進められる。`ai_tools_check` を置き換える 9 だけが `jev facts --json` を待つ。

**Python を消す commit の決まり**: ある `.py` は、**最後の使い手を消す commit で**消す。使い手は 2 種類あり、どちらも数える。

- **import 元**: 消すと、残った Python が import で落ちる。
- **子として起動する側**: 消すと、残った Python が「動かなかった」と報告し続ける。`ai_tools_check.py:61-67` は 5 本のファイルを名前で持ち、`:815` が `sys.executable <ROOT>/scripts/<name> --check` で起動する。

repo 全体を調べた(2026-12-24、`justfile`、`scripts/`、`.github/workflows/`、`.devcontainer/`、`.cursor/`、`*.ps1`、`*.md`)。

| ファイル | import している側 | 子として起動する側 | 最後の使い手 | 消える commit |
| --- | --- | --- | --- | --- |
| `claude_homes` | `agent_hook_doctor`、`agent_mcp`、`ai_tools_check`、`claude_plugins`、`headroom_mcp` | なし | `agent_hook_doctor`(同期側) | **この PR では消さない**。agent home の移植が消す |
| `doctor_lines` | 上の 5 本と `claude_homes`、`codex_hooks_trust`、`codex_plugin_hooks`、`doctor_output` | なし | `agent_hook_doctor`、`codex_hooks_trust`(同期側) | **この PR では消さない**。同上 |
| `doctor_output` | `ai_tools_check` | なし | `ai_tools_check` | 9(`cli_boundary.PYTHON_ADAPTERS` の行も) |
| `skills_lock` | `ai_tools_check` | なし(`justfile` の 6 本、`.cursor/install.sh` は version を `sed` で読む) | `ai_tools_check` | 9 |
| `windows_env` | `ai_tools_check`、`claude_git_bash` | なし | `ai_tools_check` | 9 |
| `claude_git_bash` | `ai_tools_check` | なし(`harden_env.sh:133` が `--to-set` で起動) | `ai_tools_check` | 9 |
| `claude_plugins` | なし | **`ai_tools_check`**、`justfile:413`、`deploy.sh:25` | `ai_tools_check`(6 で `CHECKERS` が Go を向く) | 6。下の決まりに従い、同じ commit で向け直す |
| `headroom_mcp` | なし | **`ai_tools_check`**、`justfile:432`、`deploy.sh:26` | 同上 | 6。同上 |
| `codex_plugin_hooks` | なし | **`ai_tools_check` だけ**(recipe も無い) | `ai_tools_check`(8 で `CHECKERS` が Go を向く) | 8。同上 |
| `agent_mcp` | なし | `justfile:442`、`deploy.sh:27` | `deploy.sh` | 6 |
| `codex_agy_plugins` | なし | `justfile:423`、`deploy.sh:24` | `deploy.sh` | 6 |
| `codex_sandbox_tools` | なし | `ai_tools_check`、`justfile:2487`、`sync_agents.py:2258`(`CODEX_STEPS`) | 同期側 | **消さない**。下の「codex_sandbox_tools は同期のもの」 |
| `codex_hooks_trust` | なし | `ai_tools_check`、`justfile:2478`、`sync_agents.py:2253` | 同期側 | **消さない**(はじめから同期側のもの) |

**子を Go に替える commit は、`ai_tools_check.py` の `CHECKERS` も同じ commit で向け直す。** 新しい binary を、同じ行と同じ終了コードで呼ぶ。そうしないと、6 で 2 本、8 で 1 本が消えたまま、`just doctor` と `just status` が 9 までそれを呼び続ける。Go 側の `--check` は、元と同じ `LEVEL name - detail` を出し、WARN か ERR があれば 1、なければ 0 で終わる(すでに決めた契約)。

| # | 種類 | 内容 | 消える元 | Jev |
| --- | --- | --- | --- | --- |
| 1 | 構造 | `dump/harness/agent-homes.json` を作り、`claude_homes.NAMES`、`skills_lock.CONSUMER_HOMES`、`sync_agents.AGENTS` の 3 つをそこから作る。振る舞いは変えない | 3 つの一覧 | 不要 |
| 2 | 足場 | module `tools/doctor`、`internal/report`、port と fake、`just doctor-build`。`bootstrap.ps1`、`self-check`、container の 4 件、`post-create.sh`、`install.sh`、`deploy.sh`、`.cursor/install.sh` に build を足す | なし | 不要 |
| 3 | 移植 | `internal/machine` と `internal/winhost`。元のテストの表を Go のテストにする | なし | 不要 |
| 4 | 切り替え | `doctor` binary が doctor.sh と同じ行を出す。`scripts/doctor.sh` を起動だけにする。`repo-lint` の `doctor-facts` と `justfile-facts` の doctor の行を消す | `doctor.sh` の中身、`tests/unit/test_doctor_{ai_tools,ca,crypto,kernel,os_gating,wsl_probe}.py`(1,078 行。どれも doctor.sh の本文を切り出して動かしている) | 不要 |
| 5 | 用語集 | 本 1(skill の配置)と本 2(plugin の移行の記録)。`Glossary/AgentHomeWrites.lean`、`Spec/agent_home_writes.qnt`。コードは変えない | なし | 不要 |
| 6 | 移植+切り替え | `internal/homes`、`internal/plugins`、`internal/mcp` と binary `agent-plugins`(本 2 の直した設計を含む)。recipe、`deploy.sh`、**`ai_tools_check.CHECKERS`** を同じ commit で切り替える | `claude_plugins.py`、`headroom_mcp.py`、`agent_mcp.py`、`codex_agy_plugins.py` とそのテスト | EGM の version だけ待つ |
| 7(済) | 移植+切り替え | `internal/skills` と binary `skills-lock`(鍵、復旧の手順、先に書く印)。6 つの recipe と `.cursor/install.sh` を切り替える | なし(`skills_lock.py` は `ai_tools_check` がまだ import する) | 不要 |
| 8(済) | 移植+切り替え | `codex-plugin-hooks` を doctor の中に入れ(`internal/codexhooks`、`doctor --only codex-plugin-hooks`)、`CHECKERS` を Go に向ける | `codex_plugin_hooks.py` とそのテスト | 不要 |
| 9 | 移植+切り替え | `internal/aitools`。`RTK_FILTER_SUBCOMMANDS` を doctor へ移す。`repo-lint` に `rtk-run-verbs` を足す。`just status` と doctor を切り替え、`rtk_pi_refresh.py` の import を直す | `ai_tools_check.py`、`doctor_output.py`、`skills_lock.py`、`windows_env.py`、`claude_git_bash.py` とそのテスト、Python の guard の `RTK_FILTER_SUBCOMMANDS` | **要る** |
| 10(済) | 後始末 | `doctor npm-rogue --prune` と `doctor python-retired --prune` を足し、`just prune-rogue-npm-globals` と `just prune-retired-python-tools` をその binary に向ける。`repo-lint` の `justfile` の規則もそこへ向け直す。`cli_boundary.py` の `TARGETS` に載せ、`shell-decisions.txt` と `mutation-survivors.txt` を書き、`tools/README.md` と runbook を直す | `rogue_npm_globals.sh`、`retired_python_tools.sh` とそのテスト(`tests/unit/test_{rogue_npm_globals,retired_python_tools}.py`) | 不要 |

10 の結果: 検査に載せると、doctor の shell に業務の判断が 160 か所残っていた。読んだ答え(`machine.Answer`)をそのまま core に渡す形に直し、残った 25 か所には理由を書いた。引数、検査の順番、子の checker の起動のしかた、報告の文は `internal/diagnosis` が決める。

9 を 2 つに割らないのは、割っても得が無いからである。`internal/aitools` は `jev facts --json` を要るので、どちらの半分も Jev を待つ。`RTK_FILTER_SUBCOMMANDS` の削除も、同じ 9 に入れる。`ai_tools_check.py:717` が毎回この定数を読むので、先に消すと doctor の `rtk-guard` が落ちる。9 の中では、定数が Go と Python に 1 commit だけ並ぶ。`rtk-run-verbs` の規則は RUN の 3 か所だけを見るので、FILTER のこの重なりには触れない。

6 と 8 で `CHECKERS` を Go の binary に向けると、`ai_tools_check` はその binary を子として起動する。binary が build されていなければ「動かなかった」と WARN が出る。D-A で doctor の build を全部の経路に足すので、これは build を忘れた machine でだけ起きる。

構造の変更(1)と振る舞いの変更は commit を分ける(Tidy First)。用語集(5)は、本 1 を使う 7 と本 2 を使う 6 より先に置く。

**`rogue_npm_globals.sh` と `retired_python_tools.sh` を 10 まで残す理由。** 4 の時点では、Go の doctor が `bash scripts/<name>.sh detect` を呼んで検出だけを使い、削除は `just prune-*` の recipe が同じ script に任せている。この 2 本を 4 で消すと、削除の口が無くなる。かといって残したままにすると、検出の知識が shell に、呼び出しが Go にと分かれたままになる。だから 10 で `--prune` を Go に入れ、recipe と `repo-lint` の規則を向け直してから消す。それまでの間、doctor の検出は shell を呼び続ける。

**「どの commit で止めても main は動く」を、述べるだけにしない。** import を見るだけでは足りない。子として起動する相手も、実行時に読む属性も、import では通ってしまう(上の 2 種類の使い手は、どちらもそこをすり抜ける)。だから、**残るものを実際に動かす**。commit ごとに次の 2 つを動かし、通ってから次へ進む。

1. **残った doctor の道具を、捨ててよい home で動かす。** `HOME`、`USERPROFILE`、`CODEX_HOME`、`PI_CODING_AGENT_DIR`、`SKILLS_LOCK_HOME` を一時フォルダーに向ける。**動かすものは commit で変わる**。9 が `ai_tools_check.py` を消すので、そこから先は同じことを Go の道具で見る。

| commit | 動かすもの |
| --- | --- |
| 1 から 8 | `uv run --frozen scripts/ai_tools_check.py` |
| 9 と 10 | `output/doctor/doctor --only ai-tools` と `just status` |

どちらの側でも、捨ててよい home は同じで、合格の条件も同じ 3 つにする。

- 終了コードが 0。
- 行が 1 つ以上。
- **`CHECKERS` の子が全部、起動して答えた。**期待する子の名前を数え、出た行の名前と照らす。数が合わなければ不合格にする。

**3 つ目を肯定の形にする理由。** 「`failed to run` の行が 1 つも無い」では足りない。`ai_tools_check.py:813-823` は、`claude` も `codex` も PATH に無い machine では子を 1 つも起動しないので、**binary の path が間違っていても、この条件は成り立ってしまう**。だから捨ててよい home の PATH に、**`claude` と `codex` の身代わり**(0 で終わり、決めた文字列を返す短い script)を置き、子が本当に起動したことを数で見る。

**わざと誤った path で落ちることを 1 回見せる。** 6 の子(`agent-plugins` の 2 本)と 8 の子(`codex-plugin-hooks`)の両方で、`CHECKERS` の path を 1 文字変えた状態を 1 回動かし、この条件が不合格になることを記録する。

2. **その commit で消したものに触れる unit テスト。** `just test-unit -k "ai_tools_check or claude_homes or doctor_lines or skills_lock or agent_hook_doctor or codex_hooks_trust"`。

この 1 を、設計を書いた時点で 1 回動かして確かめた(2026-12-24、この machine、読むだけ、本物の home には触れていない)。このときの条件はまだ古い形(`failed to run` の行が無いこと)だった。身代わりを置く形と、子を数える条件は、まだ動かしていない。

| 試したこと | 結果 |
| --- | --- |
| そのまま | `exit=0 lines=22 failed-to-run=0` → 合格 |
| `scripts/codex_plugin_hooks.py` を一時的に退かした(commit 8 で消す相手) | `exit=0 lines=22 failed-to-run=1`、`WARN codex - codex_plugin_hooks.py --check failed to run` → **不合格**。退かしたファイルはすぐ戻し、`git status` が空であることを見た |

つまり、この検査は「子が消えた」を捕まえる。`ai_tools_check.py` 自身の終了コードは、どちらも 0 だった。捕まえられないのは「子は在るが起動されなかった」で、それを埋めるのが上の身代わりと数である。

8 では、`claude` と `codex` の身代わりを置き、答えた子を数える形で動かした(2026-12-25、Windows、捨ててよい home)。

| 試したこと | 結果 |
| --- | --- |
| そのまま | 5 本のうち 5 本が答えた。`WARN codex-plugin-hooks - warp@mk ...` → 合格 |
| `CHECKERS` の名前を 1 文字変えた | 5 本のうち 4 本。`WARN codex - codex-plugin-hookz failed to run -- run: just doctor-build` → **不合格** |
| `output/doctor` の binary を退かした | 5 本のうち 4 本。`WARN codex - codex-plugin-hooks failed to run -- run: just doctor-build` → **不合格** |

同じ日に、乱数で作った 500 件の plugin を元の Python と Go の両方に通した。警告は 223 件で、どちらも同じだった。Go はそのほかに、読めない `hooks.json` 42 件を名指しした(元は黙って飛ばす)。

同じ 1 回の実行で分かったこと: Claude home が 1 つも無い一時 home では、`claude-plugins` が `OK - 40 plugin(s) in 0 Claude home(s)`、`claude-rtk-hook` が `OK - in 0 Claude home(s)` を出す。数えるものが無いのに合格に見えるので、Go では「この machine に Claude home が無い」と INFO で出す(下の「元の誤り」に足した)。

`sync_agents.py` の Codex の段は、この PR では触らないので、動かすのは `just test-unit -k codex_hooks_trust` に任せる。この手順は recipe にしない(移植の間だけのものなので)。

### 元との比べ方と、確かめ方

この PC の設定は一切触らない。全部、作り物の home と fake の port で動かす。

- **元のテストの表を写す。** 13 本の unit テスト(約 4,200 行)の場合を Go のテストの表にする。`tests/unit/_doctor_sandbox.py` が作る作り物の home は、Go の fake に写す。
- **行の比較。** 作り物の `HOME` と `PATH` を 1 つ作り、Python の doctor(`SKILLS_LOCK_HOME`、`CLAUDE_CONFIG_DIR`、`MISE_DATA_DIR`、`CODEX_HOME`、`PI_CODING_AGENT_DIR`、`UV_TOOL_DIR`、`DOTFILES_DUMP_DIR` で向きを変えられる)と Go の両方に通し、出た行を並べて比べる。
- **乱数で作った machine。** 次を乱数で作り、500 件ほど両方に通す: `settings.json` の形(壊れた JSON、`env` が配列、`hooks` が空)、PATH 上の複製の並び、`.claude.json` の MCP の登録、`skill-lock.json` と machine lock の食い違い、`icacls` の出力、`wsl -l --running` の答え、`findmnt` の答え、永続 PATH の文字列(cp932 の byte を含むもの)。違いは、上の「元の誤り」の表にあるものだけであることを見る。
- **doctor.sh との突き合わせ。** 4 の commit では、この PC で `bash scripts/doctor.sh`(移す前の version)と `doctor` を両方動かし、行を比べる。どちらも読むだけなので安全である。`--fix` は動かさない。
- **build が無いときの道。** `output/doctor/` を空にした作り物の checkout で起動側を動かし、`ERR doctor-build` と exit 1 を見る。`just self-check` と container の 4 件は、build を足した後に 0 で終わることを見る。
- **止めてみる。** `place` を、記録を書いた直後(最初の rename の前。人が `.<name>.skills-lock-old` を持っている home で)、2 つの rename の間、複製を置いた直後、記録を書いている最中の 4 か所で止め(テストから port に失敗を注入する)、もう一度動かして、人が直した複製が戻ること、自分の複製が `kept` にならないことを見る。宣言から外した skill の退避が戻ることも、同じやり方で見る。plugin の移行の記録も、確認の後・記録の前で止めて、同じように見る。
- **commit ごとに、残っている Python が起動することを見る**(上の「commit の順番」の手順)。
- **Windows の本物での確認。** registry の読み取り、`icacls`、`wsl.exe -l --running`、`WinGet/Links` の有無は、読むだけの呼び出しなので、この PC で確かめる。この移植には、この machine へ書き込む検査は 1 つも無い。
- **root が要るもの。** 無い。WSL の中で動かす検査も、`findmnt` を読むだけである。
- core-shell-gate と mutation-sweep を `internal/*` の全部に通す。`shell-decisions.txt` には、shell が分岐してよい理由を 1 行ずつ書く。

### 決めたこと(2026-12-24)

| 記号 | 決めたこと |
| --- | --- |
| D-A | `go run` は使わない。build が無ければ `ERR doctor-build` を出して 1 で終わる。起動側は、mise と Go の有無と checkout の場所だけを INFO で出す。doctor を呼ぶ経路は全部、先に build する |
| D-B | 宣言した MCP server を doctor に出すのは**しない**。頼まれていない新しい振る舞いだから。下の「気づいたが手を付けないこと」に移した |
| D-C | `dump/harness/agent-homes.json` を 1 つ作り、同じ commit で 3 か所とも切り替える |
| D-D | `claude-rtk-hook` は当面 doctor に残す。Python を増やさないため。同期の CLI が登録を報告できるようになったら読み替える |
| D-E | binary の名前は `agent-plugins` でよい |
| D-F | `place` の本を作る。あわせて `place` に鍵を足し、鍵が無いと主張が破れることをモデルで示す |
| D-G | 配られている guard に flag は足さない。`RTK_FILTER_SUBCOMMANDS` は doctor の core へ移し、`RTK_RUN_SUBCOMMANDS` の 3 か所のずれは `repo-lint` の規則で見る |

### 気づいたが手を付けないこと

- 宣言した MCP server(ADR-0087)は、doctor では見ていない。`just deploy` か `just agent-mcp-install --check` のときだけ分かる。D-B で、この移植には入れないと決めた。
- `scripts/dump_host.sh` と `scripts/ps_profile_lib.sh` は、dump と deploy も使うので shell のまま残る。
- `just status` の runner の部分(`gc_status.sh`)は、1 つ目の掃除の PR 5 が引き取る。
- `claude-rtk-hook` を同期側へ渡すのは、あとの段(D-D)。
- `codex_sandbox_tools.py` の偽の合格 2 件は、同期の設計へ文面ごと渡した(上の節)。この移植では直さない。

### まだ確かめていないこと

- `claude plugin list --json`、`codex plugin list --json`、`antigravity plugin list --json` の出力は、この PC で動かしていない。Go の fake は、いまの Python のテストが使っている形をそのまま写す。
- container の中で `just doctor-build` が通るかは試していない。Go は mise 経由で入る(`config/mise/config.toml` の `go = "latest"`、`.devcontainer/post-create.sh` と feature の `mise install`)ことまでを確かめた。
- `tools/disk-gc` の鍵は、まだ main に入っていない(1 つ目の掃除の PR 2 で入る)。`place` の鍵は、その作りに合わせる。
- TOML の読み取り器は、まだ選んでいない。PR で version と理由を書く。
- `golang.org/x/sys/windows/registry` は、この repo の Go の CLI でまだ使っていない(`tools/dns-records` の `golang.org/x/net` だけが `golang.org/x` の例である)。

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

runner と disk の掃除の節(2026-12-23、Codex、別の 3 回)。1 回目は 4 件、2 回目は 2 件、3 回目は 2 件で、全部採った。3 回目の 2 件は、下のとおり直した。4 回目は頼まず、本物のファイルのテストで確かめる。

| 3 回目の指摘 | 対応 |
| --- | --- |
| Go の module の cache は書き込みの権限が無いので、Linux ではごみ置き場から消せず、disk を 2 倍使い続ける | 消す前に書き込みの権限を付ける |
| `GOCACHE` を丸ごと消すと、`go clean -cache` が残すファイルまで消える | 2 文字のフォルダーだけを消す |

同じ節について、PR #820 でもう一度レビューを受けた(2026-12-23、所有者と Codex)。指摘は全部採った。

| 指摘 | 対応 |
| --- | --- |
| 掃除が 2 つ重なると、「消す手順」の約束が 3 つとも破れる | 手順の最初に鍵を足した。掃除を 2 つにしたモデルで、鍵が無いときの反例と、有るときの証明を付けた |
| `disk-gc runner` が先祖の job を数えないと、job の途中から呼ばれたときに、その job のものを消す | 数えないのは、job の終わりの hook が起こしたときだけにした |
| `DISK_GC_ALLOW_BUSY=1` の扱いが無い | 廃止すると決め、違いの表に足した |
| 保存期間の主張に上限が要る。Java は固定していない。「runner の古い版」は OS で違う | 文を直した |
| root と runner の user で、ごみ置き場と鍵の持ち主が食い違う | PR 3 で守ることに足した |
| 2 回目: hook と `just runner-gc` が同じスクリプトを通ると、`--job-end` が付いてしまう | `just runner-gc` は binary を直接呼ぶ、と足した |
| 2 回目: hook が、別の job がいるときに使用の印を付けない | 印を先に付ける、と違いの表に足した |
| 2 回目: 大きすぎる保存期間は、桁あふれで消す側に倒れる | 上限の検査を全部の段に使う、と違いの表に足した |
