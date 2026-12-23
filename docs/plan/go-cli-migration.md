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
| 4 | `disk-gc runner` の Windows 側。`install_runner_gc_win.ps1` は同じ path を登録するので、変えるのは exe を build する手順だけ | `runner_gc_win.ps1` の中身 |
| 5 | `disk-gc status`(`just status` の runner の部分) | `gc_status.sh`、`gc_github_status.sh` |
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
- 既存の `scripts/spec/podman_image_gc.qnt` は、PR 3 で用語集へ移す。それまでは `just spec-check` が今までどおり動かす。
- CI の専用の workflow(`glossary.yaml`)で、いつも `just glossary-check` を動かす。`just check` と `just ci` には入れない。dev container と WSL には Lean が無いからである。手元では、`glossary/` か、用語が指すコードを変えたときに動かす。CI では、Lean、Quint、Apalache を、版と SHA-256 を固定して入れる。Java は、GitHub の runner に入っているものを使う。Quint の版は、repo の今の版(0.35.0)にそろえる。

### PR 2 で決めたこと

- **link の cache は触らない。** `~/.cache/uv` などが symlink か junction なら、消さずに `link` と報告する。元のスクリプトは、link だけを外していた。`GOCACHE` だけは例外で、それ自体が link なら、link 先の `00` から `ff` を消す(`go clean -cache` と同じ)。
- **recipe は、build した binary を動かす。** `go run` は使わない。Go の build の cache から動くので、`disk-gc` が自分の実行ファイルを消そうとする。終了コードも、いつも 1 になる。Windows では、WSL で動かす Linux の binary も一緒に作る。
- **鍵は `~/.cache/dotfiles-disk-gc.lock`。** cache の掃除は、人の user だけが動かす。runner の掃除の鍵は別に作る(ごみ置き場が別なので)。
- **使用中の cache は、Windows では丸ごと残る。** 開いているファイルがあると rename が断られる。元のスクリプトは、開いているファイルの周りだけを消していた。

### 確かめ方

- PR 2 から 4 は、乱数で作った状態(フォルダー、時刻、image、container、動いている job、読めない答え)を元の実装と Go の両方に通し、消すものの一覧を比べる。上の表の違いのほかに、違いが無いことを見る。
- core `internal/cleanup` は、一覧と時刻と job の有無を受け取り、消すものと残す理由を返す。I/O は shell に置く。core-shell-gate と mutation-sweep を通す。

## 段階 3 の 3 つ目: doctor と skills_lock

`scripts/doctor.sh` と、そこから呼ばれる Python と shell、それに `scripts/skills_lock.py` を Go にする。行数は 2026-12-23 の main で数えた。doctor は「機体が壊れているときに動く道具」なので、移した後も、Go が無い機体で何を出すかを決めておく。

### 移すもの

| 元 | 行 | 役割 |
| --- | --- | --- |
| `scripts/doctor.sh` | 714 | 本体。道具の有無、PATH、Windows の環境、WSL、子の道具の呼び出しと集計 |
| `scripts/ai_tools_check.py` | 871 | rtk と headroom の検査、Claude home の設定の検査、ほかの checker の呼び出し |
| `scripts/claude_plugins.py` | 592 | Claude の plugin の導入と `--check` |
| `scripts/agent_mcp.py` | 443 | 宣言した MCP server の登録と `--check`(ADR-0087) |
| `scripts/headroom_mcp.py` | 198 | headroom の MCP server の登録と `--check` |
| `scripts/codex_sandbox_tools.py` | 167 | Windows。Codex の sandbox が mise の道具を読めるか |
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

合わせて約 5,900 行(テストを除く)。

### 移さないもの、ほかのまとまりのもの

- `scripts/ps_profile_lib.sh`(159 行): `deploy.sh` と `clean` が書き込みに使う。下の「隣との境」を見る。
- `scripts/dump_host.sh`(142 行): `just dump` と `add-scoop` などが使う。doctor は `resolve-restore` を 1 回呼ぶだけなので、このまとまりでは移さない。shell のまま残す。
- `scripts/agent_hook_doctor.py`、`scripts/codex_hooks_trust.py`: 隣(同期と hook の登録)のもの。doctor は子として呼び続ける。
- `scripts/ollama_host.py --check`: 段階 3 の最後。doctor は子として呼び続ける。
- `tools/ca-doctor`、`tools/crypto-doctor`、`tools/kernel-doctor`: そのまま。doctor は今までどおり別の process として動かし、行を数える。
- `just status` の runner の部分(`gc_status.sh`)は、1 つ目の掃除の PR 5 が `disk-gc status` にする。doctor は触らない。

### 検査の一覧

答えの欄は、いま出る行の種類である。「直す」は、`--check` を付けずに動かしたときに書き込むかどうか。doctor 本体は書き込まない(読むだけ)。

#### doctor.sh が自分で見るもの

| 名前 | 見るもの | OS | 答え | 直す | Go で変えること |
| --- | --- | --- | --- | --- | --- |
| `bash`、`git` | PATH と `--version` | 全部 | OK / ERR | しない | なし |
| `podman` | CLI の版、選んだ engine の版、Windows の machine の一覧 | 全部 | OK / INFO / WARN / ERR | しない | 版の読み取りを 1 つの関数にする。いまは `BASH_REMATCH` を分岐をまたいで使い回している |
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
| `rtk-pi-extension` | `config/pi/extensions/rtk.ts` の由来と installed の版 | 全部 | OK / WARN | **元の誤り**: ファイルが無いと `gather()` ごと落ち、doctor は「ai-tools が動かなかった」としか言わない。Go は 1 行の WARN にして、残りの検査は続ける |
| `telemetry` | この shell、各 Claude home、Windows の User env の 3 つの切り | 全部 | OK / WARN | なし |
| `rtk-telemetry` | `rtk telemetry status` | rtk があるとき | OK / WARN×3 | なし |
| `headroom-telemetry` | `headroom telemetry --json` | headroom があるとき | OK / WARN×2 | なし |
| `rtk-guard` | `rtk --help` の subcommand と command guard の分類 | rtk があるとき | OK / WARN×2 | **分類の出どころを変える**。いまは Python の hook を import している。下の「隣との境」 |
| `headroom-cli` | `headroom proxy --help` と `jev_headroom.proxy_command` の flag | headroom があるとき | OK / WARN | Jev の Go 化を待つ |
| `claude-rtk-hook` | 各 home の `settings.json` の hook | 全部 | OK / WARN | 隣に渡す案(下の D-D) |
| `pi-extensions` | Pi の extension が置かれているか | 全部 | OK / WARN | なし |
| `skills-store` | 宣言と store の照合 | 全部 | OK / WARN×2 | `skills-lock` と同じ core を使う |
| `headroom-proxy` | 記録した port と `/health` | 全部 | OK×3 / WARN | Jev の Go 化を待つ |
| `headroom-routing` | 各 home の `settings.json` と `~/.codex` の印 | 全部 | OK / WARN | なし |
| `claude-git-bash` | `CLAUDE_CODE_GIT_BASH_PATH` と Claude Code の探し方 | Windows | OK / WARN×2 | なし |
| `jev-key` | 鍵の置き場所、権限、`TYPESAFE_API_KEY` の有無 | 全部 | OK / WARN×4 | Jev の Go 化を待つ |
| `claude-plugins` | home ごとの marketplace と plugin、LSP の command | 全部 | OK / WARN(home ごと) | `--check` は読むだけ。導入は `doctor` ではなく `agent-plugins` 側の binary が持つ(下の「移し先」) |
| `headroom-mcp` | home ごとの `.claude.json` の登録 | 全部 | OK / WARN | 同上 |
| `codex-sandbox`、`codex-sandbox-secrets`、`codex-sandbox-git` | mise の data dir と `~/.env` の ACL、sandbox の group | Windows | OK / WARN | **元の誤り**: `icacls` と `net localgroup` が失敗しても、空の答えとして読む。`~/.env` は「sandbox から読めない」と OK が出て、group が無いと「sandbox は未設定」と OK が出る。どちらも偽の合格。Go は「調べられなかった」を分けて出す |
| `codex-plugin-hooks` | 有効な Codex plugin の `hooks.json` | Windows | OK / WARN / INFO | **元の誤り**: 読めない `hooks.json` を黙って飛ばす。Go は WARN で名前を出す |
| `codex-hooks` / `claude-plugins`(道具が無いとき) | `codex` / `claude` が PATH にあるか | 全部 | OK | 子が 0 行で 0 終了したときも「合格」になる。Go は、その OS で話すはずの検査が 1 行も出さなければ WARN にする |

#### 終了コード

| 道具 | 今 | Go |
| --- | --- | --- |
| `doctor` | ERR が 1 つでもあれば 1、なければ 0 | 変えない |
| 各 checker(`--check`) | WARN か ERR があれば 1、なければ 0、引数の誤りは 2 | 変えない |
| `ollama_host.py --check` | 対象外の機体は出力なしで 3 | 変えない |
| `skills_lock` | 解決しない配置か失敗があれば 1 | 変えない |

### 移し先

ADR-0106 の D2 の順で当てると、どれも「リポジトリのファイルだけを見る検査」ではなく、既存の Go の CLI と同じ対象でもない。だから新しい CLI を作る。対象は 2 つに分かれる。

1. **この機体を読んで報告する**(doctor 本体と `ai_tools_check` の判定)。書き込まない。
2. **agent home に書き込む**(plugin、MCP、skill の配置)。`--check` で読むだけにもできる。

この 2 つを 1 つの binary にすると、「doctor は読むだけ」という約束が binary の中で崩れる。だから **module は 1 つ、binary は 3 つ**にする。module が 1 つなのは、宣言の読み取り、home の一覧、行の書式を 1 か所に置くためである(`tools/` の Go は module ごとに独立していて、module をまたいだ import は 1 件も無い。2026-12-24 に `tools/*/go.mod` 22 本を確かめた)。

```
tools/doctor/                      module github.com/hironow/dotfiles/tools/doctor
  main.go                          binary doctor      (読むだけ)
  cmd/agent-plugins/               binary agent-plugins (plugin と MCP を書く)
  cmd/skills-lock/                 binary skills-lock   (store と配置を書く)
  internal/report/                 core: 行の書式、水準、集計、終了コード
  internal/machine/                core: 道具の有無と版、PATH、OS ごとの判定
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
| `Commands` | PATH を引く、版をたずねる、子の道具を動かす | `exec.LookPath` と `exec.CommandContext` | 名前ごとに決めた出力と終了コードを返す |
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
| `just codex-sandbox-tools [--check]` | `doctor codex-sandbox [--fix]`(唯一、doctor が書く道具。別 subcommand にして、既定は読むだけ) |
| `just dump-skills-lock` ほか 5 本 | `skills-lock dump` ほか |
| `just skills-lock-check` | `skills-lock check` |
| `scripts/deploy.sh` の `AGENT_STEPS` | `agent-plugins` の 4 つの subcommand |
| `scripts/harden_env.sh` の `claude_git_bash.py --to-set` | `doctor git-bash --to-set`(binary が無ければ、いまと同じく黙って飛ばす) |
| `.cursor/install.sh` の `sed` で `SKILLS_CLI_VERSION` を取る | 同じ値を `dump/harness/skills-cli-version.txt` に置き、両方がそれを読む |
| `repo-lint` の規則 `doctor-facts` と `justfile-facts` の doctor の行 | 消す。同じ内容は Go のテストになる(ADR-0093: テストはファイルの文言を読まない) |

recipe の名前は変えない。`just doctor-build` を足し、`output/doctor/` に 3 つの binary を作る。

#### Go も binary も無い機体

doctor は、壊れた機体で最初に動く道具なので、ここを決めておく。`scripts/doctor.sh` は残すが、中身は起動だけにする。

1. `output/doctor/doctor` があり、`--source tools/doctor` が通れば、それを動かす。
2. 無ければ、checkout の中に Go があるかを見て、あれば `GOTOOLCHAIN=local GOFLAGS=-mod=readonly` で `go run ./tools/doctor` を動かし、`INFO doctor-build - ソースから動かした(遅い)` を 1 行足す。
3. どちらも無ければ、次の 2 行だけを出して 0 で終わる。

```
WARN doctor-build - この機体に doctor の build が無い -- run: just doctor-build(mise の Go が要る)
Doctor summary: ok=0 warn=1 err=0 info=0
```

2 を入れるかは所有者の決めごと(下の D-A)。`go run` は Go の module cache が要り、その cache は `just disk-gc` が消す対象でもある。終了コード 0 を保つのは、`just self-check` が doctor の 0 を要求するからである。`install.sh` と `deploy.sh` は Go より前に動くので移さないが、どちらも最後に `just doctor-build` を足す。

### skills_lock

skill の仕組みは 3 つの場所からなる。

| 場所 | 形 | 誰が書くか |
| --- | --- | --- |
| 宣言 `dump/harness/skill-lock.json` | `{"version":1,"skills":[{installed_dir, upstream_name, lock_key, source, skill_path, skill_folder_hash, resolved_by}]}` | `skills-lock dump`(commit する) |
| store `~/.agents/skills/<name>/` と `~/.agents/.skill-lock.json` | bunx の skills CLI のもの | CLI だけ。`skills-lock` は `-a universal` で store にしか書かせない |
| consumer home `<home>/skills/<name>` | store への相対 symlink、または複製 | `skills-lock place` |

`place` の決まりは次のとおりで、これは変えない。

- symlink が作れる機体では、`<home>/skills/<name>` を `../../.agents/skills/<name>` への相対 symlink にする。
- 作れない機体では複製を置き、`<home>/skills/.skills-lock-state.json` に `{"<name>": {"mode":"copy","fingerprint":"<sha256>"}}` を記録する。記録と中身が一致する間は、次の回が複製を更新する。
- 実体が同じ(store そのものを link 越しに見ている)ときは、何もしない。
- 人が直した複製は残し、`kept` として報告する。`--force` のときだけ置き換える。
- 1 件の置き換えは、まず一時名で作り、古いものを退避名に rename し、一時名を本名に rename し、最後に退避を消す。途中で失敗したら古いものを戻す。

**途中で止まったとき**に何が残るかを、はっきりさせる。

- 1 件の置き換えの途中で止まると、`<home>/skills/.<name>.skills-lock-tmp` か `.<name>.skills-lock-old` が残る。本名は、古いものか新しいもののどちらかで、欠けた状態にはならない。次の回は、この 2 つを先に消す。
- **元の誤り**: 記録(`.skills-lock-state.json`)は、全部の home を回り終えてから 1 回だけ書く。途中で止まると、置いた複製が記録に残らない。次の回は、その複製を「人が置いたもの」として扱う。中身が store と同じなら更新するが、同じでなければ `kept` にして止まる。Go は、home ごとに置き換えが終わった直後に記録を書く。
- **元の誤り**: `machine_hash()` と `_load_machine_sources()` は、machine lock の JSON に `skills` が無いと例外で落ちる。Go は「machine lock が読めない」と出して、その回の復元だけをやめる。
- `restore` が途中で止まっても、store に入った分はそのまま残る。もう一度動かせば続きから終わる。宣言は書き換えない。
- `update --only <name>` は、CLI が成功して新しい hash が読めたときだけ宣言を書き換える。配置に失敗しても hash は戻さない(ADR-0074 の D5)。これも変えない。

### 隣との境

同期と hook の登録(`sync_agents.py`、`agent_hook_*.py`、`codex_shells.py`、`check_effective_settings.py`)を移す人と、次のものを共有している。どちらが Go で持つかを先に決める。

| 共有しているもの | いまの場所 | doctor 側の使い方 | 同期側の使い方 | 持ち主の案 |
| --- | --- | --- | --- | --- |
| 行の書式 `LEVEL name - detail` と水準 | `doctor_lines.py` | 書く・読む・数える | `agent_hook_doctor`、`codex_hooks_trust` が書く | **doctor が持つ**。`internal/report` に、書式・水準・集計・終了コードの決まりを置く。同期側の module は書式の 10 行だけ自分で持つ(module をまたいだ import ができないため)。読み取りと集計は doctor にしか無い |
| Claude home の一覧(`.claude`、`.claude-work-a`〜`d`) | `claude_homes.NAMES` と `sync_agents.AGENTS` と `skills_lock.CONSUMER_HOMES` の 3 か所 | 存在する home を回る | home を作り、設定を書く | **同期が持つ**。いま既に 3 か所にあるので、1 つの宣言(`.claude/settings.profiles/*.json` の名前、または新しい `dump/harness/agent-homes.json`)にまとめ、doctor と `skills-lock` はそれを読む。決めごと D-C |
| home ごとの CLI の呼び方(`CLAUDE_CONFIG_DIR`、cwd、締め切り) | `claude_homes.runner` | plugin と MCP の読み書き | 使わない | **doctor が持つ** |
| PowerShell profile の管理ブロックの本文と、その状態の判定 | `ps_profile_lib.sh` | `win-deploy` が「古い/閉じていない」を見る | `deploy` と `clean` が書く | **ブロックの本文を data にする**(`config/powershell/*.ps1`)。同期側が書き、doctor はその data と profile を比べるだけにする。こうすれば判定の知識が 2 か所に増えない。決めごとは無いが、両方の PR で同じファイルを触るので順番を決める |
| `config/mise/config.toml` と生きている config の比較 | doctor.sh の `win-deploy` と `ai_tools_check` の `mise-config` の 2 か所 | 両方 | `deploy` が書く | **doctor が持つ**。2 つの検査を 1 つにする |
| `<home>/settings.json` の形(`env` の telemetry、`hooks` の rtk) | 同期が書き、doctor が読む | `telemetry`、`claude-rtk-hook`、`headroom-routing` | 書く | **同期が書式を持つ**。doctor は読むだけ |
| rtk の hook が登録されているかの判定(`agent-hook` の argv `["claude","pre","--hook","rtk"]`) | `ai_tools_check.AGENT_HOOK_RTK_ARGS` | `claude-rtk-hook` | `agent_hook_wiring` が書く | **同期に渡す**案。hook の登録は同期の仕事なので、この検査ごと `agent-hook doctor` に移す。決めごと D-D |
| rtk の subcommand の分類(`RTK_RUN_SUBCOMMANDS`、`RTK_FILTER_SUBCOMMANDS`) | `ROOT_AGENTS_hooks_block-prohibited-commands.py` | `rtk-guard` が import している | hook 本体が使う | **hook が持つ**。[agent-hooks-go](agent-hooks-go.md) が `internal/commandguard` に移す。doctor は `agent-hook` に一覧をたずねる(`agent-hook guard rtk-subcommands`)。それができるまでは、Python の guard に一覧を出す flag を 1 つ足して呼ぶ。決めごと D-G |
| `~/.codex/config.toml` と `hooks.json` | Codex のもの | `headroom-routing` と MCP の registry を読む | `codex_hooks_trust` が trust を書く | 読むだけなので、両方が読んでよい。書くのは同期側だけ |
| Codex と Antigravity の plugin(EGM)の導入 | `codex_agy_plugins.py` | `--check` | 使わない | **doctor 側(`agent-plugins`)が持つ**。ただし `install_pi_extensions.py`(Jev)から EGM の版を取るので、Jev の後 |
| `dump/harness/*.json` の 3 つの宣言 | `claude-plugins.json`、`mcp-servers.json`、`skill-lock.json` | 読み書き | 使わない | **doctor 側が持つ** |

#### `dotfiles-mcp` の worktree について

`feat/declared-mcp-servers` の中身は、すでに main に入っている。`scripts/agent_mcp.py`、`dump/harness/mcp-servers.json`、ADR-0087 は main の `origin/main` に有り、branch のほうは squash で入ったため ancestor ではないだけである(2026-12-24 に確かめた)。worktree に未 commit の変更も無い。**だから仕事の順番に影響は無い**。この設計は、main にある `agent_mcp.py` を前提にする。あの worktree は触らない。

### Jev に依存しない部分

先に動かせるものと、待つものを分ける。

| 待たないもの | 理由 |
| --- | --- |
| doctor.sh の全部の検査(道具、PATH、Windows、WSL、brew、npm-rogue、python-retired、dump-host) | Python を 1 つも import しない |
| 子の binary の呼び出しと集計(ca、crypto、kernel) | 同上 |
| `claude_homes`、`windows_env`、`claude_git_bash`、`doctor_lines`、`doctor_output` | 標準ライブラリだけ |
| `headroom_mcp`、`agent_mcp`、`codex_sandbox_tools`、`codex_plugin_hooks` | 同上 |
| `skills_lock` | `gh` と `bunx` を呼ぶだけ |

| 待つもの | 何を待つか |
| --- | --- |
| `ai_tools_check` の `headroom-proxy`、`headroom-cli`、`jev-key` | `jev_headroom.py`、`jev_launch.py` |
| `claude_plugins` と `codex_agy_plugins` の EGM の版 | `install_pi_extensions.py` |
| `rtk_pi_refresh.py` | `ai_tools_check.vendored_version` を import している。逆向きの依存なので、`ai_tools_check` を消す commit と同じ commit で直す |
| `ollama-inspection` | `ollama_host.py`(段階 3 の最後) |

### 用語集(ADR-0106 の D5)

**作る。ただし 1 つの題材だけにする。** doctor の検査は状態を持たず、読むだけなので、D5 の「状態を持つまとまり」に当たらない。当たるのは、書き込む 3 つである。

- `skills-lock place`: consumer home のファイルを置き換える。途中で止まりうる。
- `agent-plugins` の reconcile: home ごとの `claude-plugins.sync-state.json` に、済んだ移行と schema の cache を記録する。
- MCP の registry: 書くのは agent の CLI なので、こちらは手順(remove してから add)だけを持つ。

このうち、途中で止まったときに**人が直さないと戻らない**のは `place` だけである。だから、用語集の題材は `place` に絞る。場所は既存の `glossary/`(runner と disk の掃除と同じ module)に、`Glossary/SkillPlacement.lean` と `Spec/skill_placement.qnt` を足す。

| 言葉 | 意味 |
| --- | --- |
| 宣言 | `dump/harness/skill-lock.json` の 1 件。commit されている |
| store | `~/.agents/skills/<name>`。CLI だけが書く |
| consumer | `<home>/skills/<name>`。link、複製、人のもの、無し、の 4 つの状態を取る |
| 置き換え | 一時名で作り、退避し、rename し、退避を消す 4 つの段 |
| 印 | `.skills-lock-state.json` の 1 件。複製が「この道具が置いたもの」であることを示す |
| 停止 | 置き換えの 4 つの段のどこか、または home と home の間で止まること |

| 主張 | 期待 |
| --- | --- |
| どこで止まっても、consumer は古いものか新しいもののどちらかであり、欠けた中身にはならない | 証明 |
| 人が直した複製は、`--force` が無ければ、どの経路でも置き換えられない | 証明 |
| 印が中身と合っている複製だけを更新する | 証明 |
| 印を home ごとに書けば、止まった後の回も複製を自分のものと認める | 直した設計の証明。いまの設計(最後に 1 回書く)は反例 |
| store そのものを link 越しに見ている consumer は、決して触らない | 証明 |
| 同じ home に `place` が 2 つ同時に走ったとき | **未決**。いまは鍵が無い。所有者への問いとして残す |

ほかの検査には作らない。理由をここに書いておく: 値を受け取って行を返すだけで、途中で止まっても何も残らないからである。

### commit の順番

**1 本の PR にする。** 分けるのは、Jev がまだ Go になっていないときだけで、そのときは下の 7 を 2 本目にする(`ai_tools_check.py` を消せないため)。1 本目が終わった時点でも、`ai_tools_check.py` は「doctor が呼ぶ子の道具」として残るだけで、同じ仕事をする実装が 2 つ並ぶことは無い(ADR-0106 の D3)。

| # | 種類 | 内容 | 消える元 |
| --- | --- | --- | --- |
| 1 | 足場 | module `tools/doctor`、`internal/report`、port と fake、`just doctor-build` | なし |
| 2 | 移植 | `internal/machine` と `internal/winhost`。元のテストの表を Go のテストにする | なし |
| 3 | 切り替え | `doctor` binary が doctor.sh と同じ行を出す。`scripts/doctor.sh` を起動だけにする。`repo-lint` の `doctor-facts` と `justfile-facts` の doctor の行を消す | `doctor.sh` の中身、`rogue_npm_globals.sh`、`retired_python_tools.sh` とそのテスト |
| 4 | 移植+切り替え | `internal/homes`、`internal/plugins`、`internal/mcp` と binary `agent-plugins`。recipe と `deploy.sh` を切り替える | `claude_homes.py`、`claude_plugins.py`、`headroom_mcp.py`、`agent_mcp.py`、`codex_agy_plugins.py` とそのテスト |
| 5 | 移植+切り替え | `internal/skills` と binary `skills-lock`。6 つの recipe と `.cursor/install.sh` を切り替える | `skills_lock.py` とそのテスト |
| 6 | 移植+切り替え | `codex-sandbox` と `codex-plugin-hooks` を doctor の中に入れる | `codex_sandbox_tools.py`、`codex_plugin_hooks.py`、`windows_env.py`、`claude_git_bash.py` とそのテスト |
| 7 | 移植+切り替え | `internal/aitools`。`just status` を切り替える。`rtk_pi_refresh.py` の import を直す | `ai_tools_check.py`、`doctor_lines.py`、`doctor_output.py` とそのテスト |
| 8 | 後始末 | `cli_boundary.py` の `TARGETS` に載せ、`shell-decisions.txt` と `mutation-survivors.txt` を書き、`tools/README.md` と runbook を直す | なし |

用語集(`place` の本)は、5 の前に 1 つの commit として入れる。構造の変更と振る舞いの変更は commit を分ける(Tidy First)。

どの commit で止めても main は動く。3 の後は doctor が Go、子の Python はそのまま。4 と 5 と 6 は、それぞれ別の道具なので、途中で止めても残りは Python のまま動く。

### 元との比べ方と、確かめ方

この PC の設定は一切触らない。全部、作り物の home と fake の port で動かす。

- **元のテストの表を写す。** 13 本の unit テスト(約 4,200 行)の場合を Go のテストの表にする。`tests/unit/_doctor_sandbox.py` が作る作り物の home は、Go の fake に写す。
- **行の比較。** 作り物の `HOME` と `PATH` を 1 つ作り、Python 版(`SKILLS_LOCK_HOME`、`CLAUDE_CONFIG_DIR`、`MISE_DATA_DIR`、`CODEX_HOME`、`PI_CODING_AGENT_DIR`、`UV_TOOL_DIR`、`DOTFILES_DUMP_DIR` で向きを変えられる)と Go の両方に通し、出た行を並べて比べる。
- **乱数で作った機体。** 次を乱数で作り、500 件ほど両方に通す: `settings.json` の形(壊れた JSON、`env` が配列、`hooks` が空)、PATH 上の複製の並び、`.claude.json` の MCP の登録、`skill-lock.json` と machine lock の食い違い、`icacls` の出力、`wsl -l --running` の答え、`findmnt` の答え、永続 PATH の文字列(cp932 の byte を含むもの)。違いは、上の「元の誤り」の表にあるものだけであることを見る。
- **doctor.sh との突き合わせ。** 3 の commit では、この PC で `bash scripts/doctor.sh`(移す前の版)と `doctor` を両方動かし、行を比べる。どちらも読むだけなので安全である。`--fix` は動かさない。
- **Windows の本物での確認。** registry の読み取り、`icacls`、`wsl.exe -l --running`、`WinGet/Links` の有無は、読むだけの呼び出しなので、この PC で確かめる。書き込む検査(`codex-sandbox --fix`)は、作り物のフォルダーでだけ動かす。
- **root が要るもの。** 無い。WSL の中で動かす検査も、`findmnt` を読むだけである。
- core-shell-gate と mutation-sweep を `internal/*` の全部に通す。`shell-decisions.txt` には、shell が分岐してよい理由を 1 行ずつ書く。

### 所有者に決めてもらうこと

| 記号 | 決めること | 案 |
| --- | --- | --- |
| D-A | build の無い機体で、doctor が `go run` で動いてよいか | **動いてよい**。checkout の中だけの道具なので ADR-0106 の D7 に合う。`GOTOOLCHAIN=local`、取得はしない。できなければ WARN 1 行で 0 で終わる。「診断の副作用で compile しない」という今の方針を緩めることになるので、所有者に聞く |
| D-B | 宣言した MCP server(ADR-0087)を doctor が見るようにするか | **見る**。いま `agent_mcp.py --check` は doctor から呼ばれておらず、`just deploy` のときしか分からない。1 行増える |
| D-C | agent home の一覧を、どの宣言に 1 つにまとめるか | `.claude/settings.profiles/*.json` の名前から導くか、`dump/harness/agent-homes.json` を作るか。同期を移す人と一緒に決める |
| D-D | `claude-rtk-hook` の検査を同期側(`agent-hook doctor`)に渡すか | **渡す**。hook の登録は同期の仕事で、判定の知識もそちらにある |
| D-E | `agent-plugins` という名前でよいか(plugin と MCP の両方を書く binary) | よい。`deploy` の 4 つの段を 1 本にまとめる |
| D-F | `place` の用語集を作ることを認めるか(Lean と Quint の時間がかかる) | 作る。途中で止まったときに人が直すのは、ここだけだから |
| D-G | Python の command guard に、rtk の subcommand を出す flag を 1 つ足してよいか | 足す。[agent-hooks-go](agent-hooks-go.md) が hook を Go にしたら、`agent-hook` にたずねる形へ移す |

### まだ確かめていないこと

- `claude plugin list --json`、`codex plugin list --json`、`antigravity plugin list --json` の出力は、この PC で動かしていない。Go の fake は、いまの Python のテストが使っている形をそのまま写す。
- `go run ./tools/doctor` が、この PC で module cache 無しに動くかは試していない(D-A の前提)。
- TOML の読み取り器は、まだ選んでいない。PR で版と理由を書く。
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
