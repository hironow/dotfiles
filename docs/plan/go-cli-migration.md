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
3. Jev の起動と検証。鍵のファイルの権限を、PowerShell を起動せずに Windows の API で読む。いまは、PowerShell の起動が 10 秒を超えると「他人が読める」と答える。CI の `test_windows_acl_check_on_a_real_file` は、これが原因とみられる失敗をした(2026-12-23、#817 の 1 回目の実行)。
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
- **WSL 側は、自分で自分を報告する。** sweep と同じく、Windows は distro の中の Linux の build を `status` で動かし、その出力をそのまま流す。人向けの報告を読み返すことはしない。
- **GitHub に聞く runner は、`disk-gc status --identities` で受け取る。** 片側ずつ `name・url・動いているか・直し方` を 1 行で返す。owner ごとに 1 回だけ聞くのは元と同じである。
- **消えた検査は、Go のテストが持つ。** script を読んでいた repo-lint の fact(hook の判定、拒否の検索、interactive mode、止まった service、trigger の形、`267009` の除外、distro の状態を先に取ること)は、`internal/status` と `status_test.go` のテストに置き換える。

### 所有者の決定: name が複数の image も消す(2026-12-24)

使われていない image は、name が 2 つ以上あっても自動で消す。残る条件は今までどおりで、保存期間より古いこと、どの container も使っていないこと、`keep/` の name が 1 つも無いことである。`keep/` の name が 1 つでもあれば、その image は丸ごと残る。

- **`--force` は使わない。** container ごと消えてしまい、始まったばかりの job に対する最後の守りが無くなる。代わりに、name を 1 つずつ外してから、ID で `rmi --no-prune` する。Podman 自身の拒否が、そのまま最後の守りとして残る。
- **2 回目の確認の位置。** 最後の待ち(job の検査)の後、最初の name を外す直前に、container の一覧と image の name を取り直す。
- **外すのは、見た name だけ。** 「全部」ではなく、2 回目に見た name を 1 つずつ外す。見たときより name が増えていれば(`keep/` が付いたときなど)、1 つも外さずにその image を残す。`AddedName` が core で決める。
- **途中で止まったとき。** image は、外した分だけ name が減って残る。それより悪くはならない。外した name は log に出すので、人が `podman tag` で戻せる。次の掃除は、name が無くなった image をそのまま消し終えられる(`RepoTags` が空の配列になるだけで、読めなくはならない)。
- **Podman 5.7.0 で確かめた事実**(WSL の Ubuntu-26.04 で、`--root`・`--runroot` を分けた storage に `FROM scratch` の image を作って試した。この machine の image には触っていない)。
  - name が 2 つある image を ID で消そうとすると断る: `unable to delete image "<id>" by digest with more than one tag ([...]): please force removal`。
  - `untag <id> <tag>` は通り、その repository の digest 参照(`RepoDigests`)も一緒に消える。
  - digest 参照そのものは外せない。`untag` も `rmi --no-prune` も `<ref>: tag not known` と断る。digest で取った name(`ghcr.io/...@sha256:...`)は `RepoTags` に出ないので、掃除は数えない。name を外した後の `rmi` の答えに従い、断られればその image は残る。
  - name が 1 つだけになった image は、ID の `rmi --no-prune` が通り、その name も一緒に消える。
  - name を全部外した image は `RepoTags: []` になり、次の掃除が続きを終えられる。
- **dry run は、その image を name ごと出す。** `DRY-RUN: podman: would remove image <id>, names ["one:1" "two:2"]`。
- **Podman が断った理由を log に出す。** 標準エラーの 1 行目を、200 文字まで。ポートを広げて、プログラムの苦情を呼び手が読めるようにした。

### PR 6 の分け方(設計)

導入と、task・service・WSL の道具は、`disk-gc` に足さず、**新しい CLI `tools/runner-host`** にする。
理由は仕事が違うからである。`disk-gc` は job の終わりの hook から動くので、machine を変える道は 1 本も持たせたくない。`runner-host` は task と service と systemd を書き換え、昇格もする。2 つに分ければ、hook が動かす binary に machine を変える code が入らない。

| 元 | 行き先 | 理由 |
| --- | --- | --- |
| `install_runner_gc.sh` | `runner-host install`(Linux 側) | 置くもの(program、hook の `.sh`、unit、timer、journald の上限、`.env` の鍵)は決まっている。決めるのは core にできる |
| `install_runner_gc_win.ps1` | `runner-host install`(Windows 側) | 同じ core が、task と `.env` の鍵を決める |
| `install_runner_svc_win.ps1` | `runner-host service install` | `sc` と `.runner` だけで足りる。昇格は下記 |
| `restart_runner_svc_win.ps1` | `runner-host service restart [--force]` | job の最中は断る規則を core に置く |
| `runner_mode_win.ps1` | `runner-host service mode <service\|interactive>` | service と logon task の入れ替えは 1 つの決定である |
| `runner_watchdog_win.ps1` | `runner-host watchdog [--install\|--uninstall]` | 見張りは「listener がいなければ task を起こす」だけ。exe の複製を `%LOCALAPPDATA%` に置くのも同じ |
| `wsl_autostart.ps1` | `runner-host wsl keepalive` | task は `run-hidden.exe` から exe を直接起こせる。hook ではないので拡張子の制約が無い |
| `wsl_compact.sh` | `runner-host wsl slack` | 測って runbook を出すだけ。読むだけ |
| `wsl_fsck.sh` | `runner-host wsl fsck` | 同じく、調べて runbook を出すだけ |
| `wsl_vhdx_lib.sh` | `internal/wsl` の関数 | 2 つの道具が使う共通部分。Lxss の読み方は 1 か所にする |

残す script は 2 つだけである。どちらも runner が hook として受け取る path で、拡張子が要る。

- `scripts/runner_gc_win.ps1`(PR 4 の launcher)
- `/usr/local/bin/runner-gc.sh`(PR 3 で installer が書く hook)

#### 昇格(UAC)

`runner-host` は、変える必要があるときだけ昇格する。先に今の状態を読み、変えるものが無ければ 0 で終わる。
昇格は `shell32.dll` の `ShellExecuteW` を `syscall` から呼ぶ(標準ライブラリだけ、PowerShell を通さない)。子の console は終わると消えるので、親は先に log の path を出し、子はそこに書く。いまの transcript と同じ約束である。

#### 途中で止まったとき

どの導入も、「止まっても job が壊れない順」にする。確かめるのは `just status` である。

- **Linux 側の導入:** program → hook の `.sh` → unit と timer → journald の上限 → `.env` の鍵。`.env` の鍵を最後にするので、途中で止まっても runner は無い payload を指さない。timer だけが先に動くのは安全である(掃除は鍵と job の検査を通る)。
- **Windows 側の導入:** build の確認 → `run-hidden.exe` の複製 → task の登録 → `.env` の鍵。同じ理由で鍵が最後である。
- **service の導入:** 作る → 復旧設定 → 開始。途中で止まると、service が在って止まっている状態が残る。`just status` が FAIL を出す。
- **mode の入れ替え:** job がいれば何もしない。service を止めて無効にする → logon task を登録する → 起こす。途中で止まると runner が落ちたままになりうるので、失敗したら「次に何を実行するか」を出す。見張りは、logon task が登録されていなければ何もしない。
- **keepalive:** わざと終わらない。落ちたら task の結果が残り、`just status` が「keepalive: not attached」を出す。
- **WSL の 2 つの道具:** 読むだけなので、途中で止まっても何も残らない。

#### 元と変えるところ

- **全部に `--dry-run` を付ける。** いまの script には無い。書くもの・登録するものを決めるのは pure な core なので、出すだけにできる。
- **UAC は、変えるものがあるときだけ出す。** いまは先に昇格してから調べている。
- **`reg.exe` の読み方を 1 つにする。** Go は argv をそのまま渡すので、`MSYS_NO_PATHCONV` の工夫が要らない。Lxss から `DistributionName` で引くことは変えない(最初に見つかった vhdx を取ると、別の distro を測る)。
- **見張りが起こす対象は exe の複製にする。** working tree の file を task に指させない規則は、そのまま持ち越す。
- **`wsl_compact.sh` と `wsl_fsck.sh` は、いまと同じく助言だけにする。** `wsl --shutdown` も `e2fsck` も、この CLI は実行しない。

#### 試し方(この machine に触らずに)

- **core(`internal/install`、`internal/service`、`internal/wsl`)は pure にする。** machine が答えた値を受け取り、「書く file の中身」「登録する task の引数」「出す行」を値で返す。テストはその値を見る。
- **shell は fake で動かす。** `schtasks`、`sc`、`wsl.exe`、`reg.exe`、`systemctl` は `fake.Programs` が答える。書き込みは一時フォルダーの本物の file で確かめる(unit、`.env`、payload の複製)。
- **本物の task・service・昇格は、テストで一度も動かさない。** 代わりに、組み立てた引数の一覧を比べる(いまの `runner.LinuxArgs` のテストと同じ形)。
- **root か Administrator が要るテストは、書いて skip し、報告に名前を挙げる。**
- **元との比較は、`--dry-run` の出力と、元の script を読んで作った表で行う。** 元の script は、task も service も本当に作るので、この machine では動かさない。

#### 進め方

1 つの PR を 3 つに分けて積む。どれも、それだけで branch が動く。

1. 掃除の導入(`runner-host install`、両方の OS)。`install_runner_gc*.{sh,ps1}` が消える。
2. Windows の service(`service install|restart|mode`)と見張り。`install_runner_svc_win.ps1`、`restart_runner_svc_win.ps1`、`runner_mode_win.ps1`、`runner_watchdog_win.ps1` が消える。
3. WSL の道具(`wsl keepalive|slack|fsck`)。`wsl_autostart.ps1`、`wsl_compact.sh`、`wsl_fsck.sh`、`wsl_vhdx_lib.sh` が消える。

ADR は足さない。ADR-0106 がこの移行の決定である。ただし ADR 0035 と 0081 の README の「成果物」の欄は、script が消えるときに直す。

### 確かめ方

- PR 2 から 4 は、乱数で作った状態(フォルダー、時刻、image、container、動いている job、読めない答え)を元の実装と Go の両方に通し、消すものの一覧を比べる。上の表の違いのほかに、違いが無いことを見る。
- core `internal/cleanup` は、一覧と時刻と job の有無を受け取り、消すものと残す理由を返す。I/O は shell に置く。core-shell-gate と mutation-sweep を通す。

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
