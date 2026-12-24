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
3. Jev の起動と検証(下の「段階 3 の 2 つ目」)。鍵のファイルの権限を、PowerShell を起動せずに Windows の API で読む。いまは、PowerShell の起動が 10 秒を超えると「他人が読める」と答える。CI の `test_windows_acl_check_on_a_real_file` は、これが原因とみられる失敗をした(2026-12-23、#817 の 1 回目の実行)。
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
- 既存の `scripts/spec/podman_image_gc.qnt` は、PR 3 の後に、それだけの小さな PR で用語集へ移す(PR 3 は大きいので分けた)。それまでは `just spec-check` が今までどおり動かす。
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

### 確かめ方

- PR 2 から 4 は、乱数で作った状態(フォルダー、時刻、image、container、動いている job、読めない答え)を元の実装と Go の両方に通し、消すものの一覧を比べる。上の表の違いのほかに、違いが無いことを見る。
- core `internal/cleanup` は、一覧と時刻と job の有無を受け取り、消すものと残す理由を返す。I/O は shell に置く。core-shell-gate と mutation-sweep を通す。

## 段階 3 の 2 つ目: Jev の起動と検証

新しい CLI は 1 つ、`tools/jev` にする。どの元も「Jev に聞いて、Claude Code・Pi・Codex の起動を決める」という同じ仕事の部分で、同じ判定(鍵の読み取り、effort の決め方、拡張が置けているか)を共有しているからである。recipe と shell の関数の名前は変えない。

### いまの姿

| 元 | 行 | 仕事 | 呼ぶ人 |
| --- | --- | --- | --- |
| `jev_core.py` | 494 | 判定だけ。引数の読み取り、effort と Codex の model の決め方、hook の書き換え、鍵ファイルの読み取り、Windows の ACL の判定 | 下の全部 |
| `jev_launch.py` | 302 | `j-cc` / `j-pi` の本体。鍵を読み、Jev に 1 回聞き、host を起動する | `.zshrc` の `j-cc`/`j-pi`、`$PROFILE` の同名の関数(`deploy.sh` が書く) |
| `jev_headroom.py` | 342 | headroom の proxy を使い回すか、新しく起こす。`dashboard` の subcommand | `jev_launch.py`、`jev_codex_exec.py`、`ai_tools_check.py`、`just headroom-dashboard` |
| `jev_claude_hook.py` | 64 | Claude Code の PreToolUse hook。worker の launch を `worker-<effort>` に、`codex:codex-rescue` を model と effort 付きに書き換える | `j-cc` が `--settings` で差し込む |
| `jev_codex_exec.py` | 84 | Pi の `codex-jev` / `codex-jev-writer` が呼ぶ runner。`codex exec` を model と effort 付きで動かす | `~/.pi/agent/agents/*.md`(`install_pi_extensions.py` が書く) |
| `jev_claude_verify.py` | 481 | Claude の worker hook の実地の検査 | `just jev-claude-verify` |
| `jev_pi_verify.py` | 241 | Pi の worker の effort の実地の検査 | `just jev-pi-verify` |
| `jev_headroom_verify.py` | 431 | j-cc の session・worker・Codex・rtk が proxy を通るかの実地の検査 | `just jev-headroom-verify` |
| `install_pi_extensions.py` | 562 | Pi の package、拡張、agent、EGM の deploy | `just pi-extensions-install`、`deploy.sh` |
| `rtk_pi_refresh.py` | 71 | rtk の Pi 拡張を、入っている rtk から取り直す | `just rtk-pi-refresh` |

ほかに `scripts/ai_tools_check.py`(doctor)が `jev_launch`(`KEY_FILES`、`env_file_is_private`、`key_in`)と `jev_headroom`(`state_path`、`read_state`、`probe`、`is_headroom`、`proxy_command`)を import し、`jev-key`、`headroom-proxy`、`headroom-cli`、`pi-extensions` の 4 行を出している。`rtk_pi_refresh.py` は `ai_tools_check.vendored_version` と `install_pi_extensions.VENDORED_SENTINEL` を import する。この 10 本は、たがいに import し合っているので、まとめて移す。

**読む状態、変える状態。**

- `~/.config/jev/env`(無ければ `~/.env`)の `TYPESAFE_API_KEY`。読むだけ。権限が条件に合わなければ使わない。
- `~/.cache/jev/headroom.json`(proxy の port)と `~/.cache/jev/headroom-proxy.log`。書く。`JEV_HEADROOM_STATE_DIR` で移せる。
- headroom の proxy の process。起こす。launch より長く生き、次の launch が使い回す。
- `~/.pi/agent/`(`PI_CODING_AGENT_DIR`)の `settings.json`、`extensions/*.ts`、`agents/*.md`、`npm/node_modules/`、EGM の git の checkout、`AGENTS.md` の印で囲んだ段落、`docs/agents/egm.md`。書く。
- `config/pi/extensions/rtk.ts`(repo の中)。`rtk-pi-refresh` が書き換える。
- `JEV_HOOK_LOG` が指す記録。hook と Codex の runner が 1 行ずつ足す。検査が読む。
- 子の環境変数: `TYPESAFE_API_KEY` と `TYPESAFE_AI_API_KEY` を外し、Pi には `JEV_ROUTED_SESSION`、`JEV_KEY_HANDOFF`、`JEV_CODEX_AGENTS`、Claude には `RUNOPS_ACTOR_TYPE` と `ANTHROPIC_BASE_URL`、`ENABLE_TOOL_SEARCH` を足す。

### 移し先

`tools/jev`、subcommand は次のとおり。

| subcommand | 元 | 呼ぶ人 |
| --- | --- | --- |
| `jev launch claude\|pi [...]` | `jev_launch.py` | `j-cc` / `j-pi` |
| `jev hook agent` | `jev_claude_hook.py` | Claude Code の PreToolUse |
| `jev codex-exec [--sandbox ...]` | `jev_codex_exec.py` | Pi の `codex-jev` / `codex-jev-writer` |
| `jev headroom dashboard` | `jev_headroom.py dashboard` | `just headroom-dashboard` |
| `jev verify claude\|pi\|headroom [...]` | 検査の 3 本 | `just jev-claude-verify` ほか 2 つ |
| `jev pi install [--egm-only]` | `install_pi_extensions.py` | `just pi-extensions-install`、`deploy.sh` |
| `jev pi verify-egm <dir>` | `verify_egm` | `codex_agy_plugins.py` |
| `jev pi egm-release --json` | `egm_release` / `deploy_egm_release` | `claude_plugins.py`、`codex_agy_plugins.py` |
| `jev pi egm-required-paths` | `--egm-required-paths` | `just agent-bump egm` |
| `jev pi refresh-rtk` | `rtk_pi_refresh.py` | `just rtk-pi-refresh` |
| `jev facts --json` | doctor が import していた部分 | `ai_tools_check.py` |

**Jev の外から import している人。** `install_pi_extensions.py` を消すと止まるものを、もう一度全部探した。4 つある。

- `scripts/claude_plugins.py:56` が `deploy_egm_release` を、`scripts/codex_agy_plugins.py:24` が `EGM_RELATIVE`、`egm_release`、`verify_egm` を import している。この 2 本は doctor の PR まで Python のままなので、`jev pi egm-release --json`(環境変数の上書きと書式の検査込みで、解決した tag と commit と相対 path を返す)と `jev pi verify-egm <dir>` を呼ぶように変える。判定は Go の 1 か所だけに置き、Python 側には写さない。
- `tools/agent-bump` が `scripts/install_pi_extensions.py` の `EGM_SOURCE` と `EGM_COMMIT` の行を正規表現で書き換えている(`internal/bump/core.go` の `PiInstaller`)。version の固定は Go の定数 `tools/jev/internal/piagent/egm.go` に移し、`agent-bump` の path と正規表現をそこへ向ける。`--egm-required-paths` も `jev` の subcommand になる。
  **書き換えの行だけでは足りない。** `tools/agent-bump/host.go` の `CheckEGMBundle` と `InstallPi` も、同じ `PiInstaller` の path を `uv` で動かしている。定数を Go の source に向けただけだと、この 2 本は Go のファイルを Python として実行し、EGM の検証と Pi の配備がその場で失敗する。だから 3 か所を一度に動かす: 行の書き換えは Go の定数へ、`CheckEGMBundle` は `jev pi verify-egm`、`InstallPi` は `jev pi install` へ向ける。ADR-0106 の D3 が言う「呼び出し元を切り替えるところまで入れる」は、この 3 本目までを指す。
- テストの `test_codex_agy_plugins.py` と `test_egm_integration.py` が installer を import し、`test_deploy_pi_extensions.py` が `deploy.sh` の step の名前を見ている。前の 2 つは Go の CLI を動かす形に書き換える。3 つ目は、新しい step の名前に合わせるだけでは済まない。このテストは `deploy.sh` の代入文を文字列として切り出し、そこで得た recipe の名前が `justfile` にあるかを正規表現で調べている。これは AGENTS.md が禁じるファイルの文面の検査(ADR-0093)なので、名前を書き換えると、同じ検査が新しい配備の経路に引き継がれるだけである。テストは `just` に step をたずねる形にし、文面は読まない。
- `scripts/deploy.sh` の `AGENT_STEPS`(23 行目)と、その名前での分岐(41 行目)、223 行目の直接の呼び出し。

**binary が無いときの、この 2 本。** `claude_plugins.py` と `codex_agy_plugins.py` は、`output/jev/jev` が無ければ `just jev-build` を案内する 1 行を出す。deploy のときはその step だけが失敗し(`deploy.sh` はほかの step を続ける)、`--check` のときは WARN の行を返す。判定を Python に写して動かし続けることはしない。

**doctor の答えの出どころ。** `ai_tools_check.py` は Python のまま残る(doctor は別の agent が別に移す)。import を消し、`jev facts --json` を 1 回呼んで、鍵の出どころ(`environment` / ファイル名 / 無し、他人に読めるか、`TYPESAFE_API_KEY=` の行が有るか。鍵そのものは出さない)、記録された proxy の port と `/health` の答え、`proxy` に渡す flag の一覧、拡張が置けているかを受け取る。判定の文は、いままでどおり `ai_tools_check.py` が組み立てる。こうすれば、同じ判定が Python と Go に並ばない。doctor を Go に移す agent は、この `facts` をそのまま呼ぶか、`internal/` の core を import すればよい。

**core(値だけ、I/O 無し)。**

- `internal/effort`: 質問の組み立て、`effort_from_answers`、`codex_from_answers`、閾値。
- `internal/launch`: 引数の読み取り(`parse_args`)、host の argv、子の環境、worker の定義と settings、hook の書き換えの判定。
- `internal/keyfile`: `key_in`、POSIX の権限の判定、Windows の ACL の判定(事実を受け取る)。
- `internal/proxy`: state の読み書きの中身、`/health` の形の判定、使い回すか起こすかの筋道、dashboard の案内。
- `internal/piagent`: 拡張を置くか・拒むか・引き取るか、退役の判定、npm の名前と置き換え、telemetry の書き換え、EGM の印の差し替えと必要なファイルの一覧、agent の描き出し、rtk の取り直しの header。
- `internal/verdict`: 検査 3 本の判定(`analyze`、`analyze_codex`、`analyze_rtk`、worker と codex の判定、companion の引数の読み取り)。

**port と fake。** `fake/` に in-memory version を全部置き、テストと手元の実行はこちらを既定にする。

| port | 役目 | 本物の adapter |
| --- | --- | --- |
| `Oracle` | Jev に 1 回たずねる | HTTPS。5 秒で切る。本文の大きさに上限を付ける |
| `FileAccess` | ファイルの持ち主と権限の事実 | POSIX は `stat`、Windows は ACL の API |
| `Host` | Claude・Pi・Codex・rtk・pi・git を動かす | Unix は `syscall.Exec`(launch のみ)、ほかは子 process |
| `ProxyHost` | headroom を見つける、空き port、離して起こす、`/health`、鍵 | OS ごと |
| `AgentHome` | Pi の home の読み書き(拡張、agent、settings、リンク) | OS ごと(symlink と copy) |
| `Browser` | dashboard を開く | OS ごと |
| `Clock` | 待ち時間 | 実時間 |

**OS ごとの adapter。**

- Windows: 鍵ファイルの ACL を `GetNamedSecurityInfo`(`SE_FILE_OBJECT`、所有者 + DACL)で読み、ACE を 1 つずつ見る。PowerShell は起こさない。proxy は `DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP`(可能なら `CREATE_BREAKAWAY_FROM_JOB`)で起こし、job object に入れる。起動に失敗したときだけ job ごと止め、成功したら handle を閉じて proxy を残す。拡張は copy(symlink には開発者モードが要る)。
- Linux と macOS: `stat` と `getuid`。proxy は `Setsid`。拡張は symlink。
- WSL: dashboard は `explorer.exe`。画面の無い Linux では開かない。

**Windows で host を起こすとき。** Go と Python で違うので、2 つ書いておく。どちらも Go 1.27.5 の `src/os/exec/exec.go` と、この PC の `PATHEXT` で確かめた。

- **`.cmd` の shim に prompt を渡さない。** `claude` と `pi` は、この PC では mise か npm の `.cmd` の shim である。Go の `exec.Command` は、`CommandLineToArgvW` の規則で引数を 1 本の command line に組み立てる。`cmd.exe`(つまり全部の batch file)は別の規則で読み戻すので、prompt の中の `&`、`|`、`^`、`%名前%`、引用符が、本文ではなく `cmd.exe` への指示として読まれうる。Go の注釈も、この場合は自分で組み立てて `SysProcAttr.CmdLine` に渡せと書いている。そこで `jev launch` は、まず shim の先の本物(`mise which`、shim の隣の `.exe`)を探し、見つからず `.cmd` か `.bat` しか無いときだけ、`cmd.exe` の規則で自分で組み立てて `CmdLine` に渡す。改行は `cmd.exe` の command line に入れられないので、そのときだけは mangle した command を動かさず、1 行の理由を出して止める(prompt が壊れて伝わるより良い)。batch の shim に `& | ^ % " ' 改行 日本語` を含む prompt を渡すテストを、Windows の CI に入れる。`.ps1` の shim は、この PC の `PATHEXT`(`.COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC;.PY;.PYW;.CPL`)に入っていないので、素の名前では Python でも Go でも解決されない。扱わない。
- **Ctrl-C と終了コード。** Unix は `syscall.Exec` で自分を host に置き換えるので、親はいなくなり、いままでと同じになる。Windows には置き換えが無いので、`jev` が親のまま残る。Ctrl-C の console の event は、その console につながった process 全部に届く。`jev` 側は `os/signal` で割り込みを無視し、host が受け取って自分で終わるのを待ち、host の終了コードでそのまま終わる。`jev` が先に死ぬと、shell が host より先に戻ってしまう。いまの Python が Ctrl-C でどう見えるかは確かめていない。

**library。** JSON は `github.com/goccy/go-json`。Windows の ACL と job object に `golang.org/x/sys/windows` を足す(理由は PR に書く。標準ライブラリに `GetNamedSecurityInfo` の宣言が無く、`syscall.NewLazyDLL` で自前に宣言するより、Go の開発元が保守する宣言を使うほうが安全。`tools/dns-records` の `golang.org/x/net` と同じ扱い)。YAML は足さない。Pi の agent の template は `@PYTHON@` と `@SCRIPT@` を文字列として差し替えているだけで、YAML として読み書きしていない。

### 元の動きで、写さずに直すもの

コードを読んで見つけた。どれも、先に失敗するテストを書いてから直す。

| 元の動き | 起きること | Go |
| --- | --- | --- |
| 鍵ファイルの権限を PowerShell で読む。10 秒を超える、または起動に失敗すると「他人が読める」と答える | machine が重いだけで、Jev の経路が黙って止まり、doctor は「他人に読める」と誤って言う。CI の `test_windows_acl_check_on_a_real_file` は、これが原因とみられる失敗をした(2026-12-23、#817 の 1 回目) | Windows の API で直接読む。process を起こさないので、時間切れが無い |
| PowerShell の出力を空白で切り、1 つ目を利用者、2 つ目を持ち主、残りを ACE として位置で読む。「読めなかった」と「読めて、他人がいない」を区別できない | 読めなかったときに鍵を捨て、理由も分からない | 型のある値で受け取る。「読めなかった」は別の答えにし、理由を 1 行出す |
| DACL が NULL(= 全員にフル権限)のファイルは、ACE が 0 件に見えるので「他人は読めない」と読む(コードと Windows の仕様からの推定。NULL の DACL のファイルは作らずに確かめていない) | 誰でも読み書きできる鍵ファイルを受け入れる | DACL が無いときと、NULL のときと、空のときを分ける。NULL は他人が読めるとして断る |
| POSIX で `path.stat()` が失敗すると、例外がそのまま上がる | 読めない鍵ファイルがあると、`j-cc` が traceback で止まる。runbook は「`~/.env` には落ちない」としか書いていない | 鍵の読み取りの失敗は、どれも「鍵無しで起動する」。launch を止めない |
| 拡張が有るかを、path に file が有るかだけで見て、`JEV_KEY_HANDOFF` に鍵を渡す | `~/.pi/agent/extensions/jev-sonnet-fallback.ts` に別人が置いた TypeScript に、API の鍵を渡す | 鍵を渡すのは、置き場所が**この checkout の source への link**か、**source と 1 バイトも違わないコピー**のときだけにする。1 行目の印だけでは足りない。印を残して中身だけ書き換えたコピーに、鍵が渡ってしまう |
| 外部の program を素の名前で起こす(`pi`、`git`、`rtk`、`claude`、`codex`)。Windows の `CreateProcess` は、現在のディレクトリの `<名前>.exe` を PATH より先に探す(Microsoft の仕様。この PC では `.cmd` が見つからないことだけ確かめた) | 作業中の checkout に置かれた exe が動きうる | `exec.LookPath` で PATH から解決する。Go は現在のディレクトリを使わない |
| proxy を起こす所に鍵が無い。state は当たりでしかない | ほぼ同時に 2 つ起動すると proxy が 2 つ残り、state が指さないほうは誰も止めないまま port を持ち続ける | 「確かめる・起こす・記録する」を鍵で 1 つに限る。鍵は process が落ちたら OS が外すもの。取れなければ、待たずに proxy 無しで起動する |
| proxy が起きたか確かめる間、process が死んでも最大 60 秒(検査では 90 秒)待つ | headroom がすぐ落ちる machine で、毎回 1 分待たされる | process の終わりを見張り、終わったら待つのをやめる |
| Windows で proxy を止めるとき、記録した PID に `taskkill /T /F` を打つ | PID が別の process に回っていると、関係のない木を強制終了する | 起動のときに作った job object を終わらせる。handle は回らない |
| hook は、どんな例外も黙って飲み、何も書かずに終わる | Jev の経路が何週間も死んでいても、誰も気づかない | 起動を止めないのは同じ。ただし理由を `JEV_HOOK_LOG` に書き、doctor が見られるようにする。prompt と鍵は書かない |
| 検査は `JEV_HOOK_LOG` の各行を、例外を受けずに JSON として読む | 途中で止まって切れた行が 1 行あると、検査が traceback で落ちる | 読めない行は飛ばす。書くほうは 1 行を 1 回の書き込みにする |
| Jev の答えを大きさの上限なしに読む | 壊れた応答で、いくらでもメモリを使う | 読む量に上限を付け、超えたら「使える答えが無い」とする |
| `rtk-pi-refresh` は、header の `Vendored from rtk X.Y.Z` が無くても黙って通す。書き込みは切り詰めてから書く | version の記録が古いまま body だけ新しくなる。途中で止まると、repo の中の source が切れたまま残る | version の行がちょうど 1 つ無ければ止める。同じフォルダーの一時ファイルに書いてから rename する |
| Codex の検査は、runner の人向けの stderr に `127.0.0.1:<port>` が出るかで判定する | 文言を変えると検査が壊れる | proxy の記録だけで判定する |
| Pi の検査は、一時フォルダーの名前が session のフォルダー名に「含まれるか」で選ぶ。しかも worker の記録は祖父、transcript は親と、見る深さが違う | 名前が部分一致する別の session の記録を数えうる | この回の cwd から決まる名前と、ちょうど一致するものだけを見る |

### 書いたあとに出た、計画との差

実装して分かった差を、ここに残す。

- **`AgentHome` は作らず、`FileAccess` に畳んだ。** 持ち主と権限を読む port と、Pi の home を
  読み書きする port が、同じ「ファイルの事実」を扱っていて、adapter も 1 つで済んだ。port は
  `Link`、`Copy`、`IsDir`、`MkdirAll` を足した `FileAccess` 1 つである。
- **Pi の agent のファイルが link のときは、追って読まずに断る。** 元は link をたどって中身を
  読み、我々のものと見ていた。link の先は人が差し替えられるので、`jev pi install` は link を
  「人のファイル」として扱い、理由を 1 行出して次へ進む。
- **batch の shim に渡せない文字を増やした。** 改行だけでなく、`%`、`!`、`^`、`"`、`<`、`>`、
  `&`、`|`、`(`、`)`、復帰も断る。`cmd.exe` の規則では、どれも本文として渡しきれない。
- **`jev pi install` の出力は、command ごとにまとめて出す。** 元は子の出力をそのまま流していた。
  並ぶ順を決めるため、1 つの command が終わってからまとめて出す。
- **`settings.json` の key の並びが変わる。** Go の JSON は key を並べ替えて書く。値は変えない。

### 途中で止まったとき

- **launch。** 残るのは、起こした proxy と `headroom.json` だけ。鍵を取って「確かめる・起こす・記録する」をまとめ、さらに**起こす前に、使うつもりの port を記録に書く**。こうすると、記録を書いた後に落ちても、残った proxy が用意できてさえいれば、次の launch が `/health` で見つけて使い回す。記録は当たりでしかなく、毎回 `/health` の形で確かめ直すので、proxy が結局起きなかった port が記録に残っていても、次の launch は別の port で起こし直して記録を上書きするだけである。**隙間は残る。** モデルで確かめたところ(下の「用語集」)、落ちた後の proxy がまだ用意中だと、次の launch はそれを「いない」と読んで別の port で起こし、前の 1 本は誰にも見つけられないまま生き続ける。これを無くすには、記録に proxy の素性まで書く設計が要る。素性は書かないと決めた(下の「決めたこと」)。代わりに記録へ起動の時刻を書き、port が答えず記録がまだ若いときは、別の port を選ばずにその port を残り時間だけ待つ。これで、いちばん多い「用意中に Ctrl-C」は片付く。待ち時間を過ぎた記録は死んだものとして扱う。
- **hook と Codex の runner。** 残るのは `JEV_HOOK_LOG` の 1 行だけ。消しても困らない。
- **`jev pi install`。** どこで止まってももう一度動かせば続きから終わる。各段は「今あるものを見てから決める」で、我々が置いたと分かるものしか置き換えない。順番は、`pi` の操作(`settings.json` は `pi` が書く)→ telemetry の 2 つの key → 拡張 → 退役 → agent → EGM の案内と `AGENTS.md` の印の段落、である(いまのコードもこの順。前にこの節が「telemetry は最後」と書いていたのは誤り)。
  いまの書き方には、再実行でも直せない止まり方が 2 つある。**どちらも、同じフォルダーの一時ファイルに書いてから rename する**ことで無くす。
  - `settings.json` を直接書くので、切り詰めた直後に止まると、次の回の最初の読み取りが JSON の誤りで止まる。
  - Windows の拡張は copy なので、作ってから 1 行目の印を書き終える前に止まると、次の回は「人のファイル」と見て置き換えを断る。
  - `agents/*.md` も配備先に直接書いていて、しかも我々のものだと示す印が**末尾**にある。ファイルを作るか切り詰めてから末尾を書き終えるまでに止まると、次の回はその半分のファイルを人の agent と判定して上書きを断る。上の 2 つと同じ一時ファイル + rename にすれば、配備先は前の中身か新しい中身のどちらかにしかならないので、印が末尾にあることは問題でなくなる。
- **`jev pi refresh-rtk`。** 一時ファイル + rename にするので、repo の中の source は、前の中身か新しい中身のどちらかになる。
- **検査 3 本。** 専用の proxy と一時フォルダーだけを使う。止まったら proxy が残りうる。job object と、終了時の後始末で止める。

### 用語集(ADR-0106 の D5)

**作る。** このまとまりは状態を持つ(proxy の記録と、Pi の home に置くもの)ので、D5 のとおり、移す前に用語集を作る。既存の `glossary/` は 1 つの Lean の project に本を何冊でも持てる(`Glossary/Registry.lean` の `books` の一覧)。そこで `DiskCleanup.lean` の隣に 2 冊目を足す。小さく保つ。

- 新しいファイルは `glossary/Glossary/JevLaunch.lean` と `glossary/Spec/proxy_handover.qnt`、`glossary/Spec/extension_placement.qnt` の 3 つ。
- 共有のファイルに触るのは、`Glossary/Registry.lean` の `import` 1 行と `books` の 1 項目、`Audit.lean` の 6 行、`Spec/tests.txt` の 6 行、`docs/generated/` の作り直し、`README.md` への 1 節だけにする。分かったことは `docs/findings-jev.md` に別立てで書く。branch `feat/disk-gc-windows` が `DiskCleanup.lean` と `docs/findings.md` を直しているので、そちらには触らない。
- 始点は「コードはあるが、用語集が無い」(B)。到達するのは段階 1(Tier 1)。業界との突き合わせ(段階 2)と control(段階 3)はしない。`control` は `.skipped` のままにする。

**言葉。** 文脈は `launch`(起動)、`proxy`、`piHome`(Pi の home)の 3 つ。

| 言葉 | 役割 | 意味 |
| --- | --- | --- |
| 起動 | | `j-cc` / `j-pi` の 1 回。鍵を読み、Jev に聞き、proxy を用意し、host を起こす |
| deploy | | `jev pi install` の 1 回 |
| 中断 | `.stop` | 起動か deploy が、途中で終わること(Ctrl-C、電源、強制終了、時間切れ) |
| proxy | `.resource` | headroom の proxy の process。1 つの port を持つ。起動より長く生きる |
| 起動の鍵 | `.hold` | 「確かめる・記録する・起こす」を 1 つに限る鍵。process が落ちたら OS が外す |
| 記録 | `.entitlement` | `~/.cache/jev/headroom.json`。次の起動が proxy を見つける唯一の手がかり |
| `/health` の答え | `.externalConfirmation` | proxy が自分で用意できたという答え。起動の外で決まり、止められず、遅れて来る |
| 待ちの上限 | `.deadline` | 用意できるのを待つ上限。過ぎたら proxy 無しで起動する |
| proxy 無しの起動 | `.fallbackChannel` | proxy が使えないときの道。host は必ず起きる |
| 見つけられない proxy | | 動いているのに、どの記録も指していない proxy |
| 置き場所 | `.resource` | `~/.pi/agent/extensions/<名前>.ts` など、1 つのファイルが座る場所 |
| 我々のファイル | | この checkout の source への symlink か、source と 1 バイトも違わないコピー |
| 人のファイル | | それ以外の、置き場所に在るもの |
| 引き取り | | 上流の道具(`rtk init`)がそのまま書いたファイルを、我々のものにすること |
| 退役 | | source の無くなった、我々のファイルを消すこと |
| 鍵の受け渡し | | `JEV_KEY_HANDOFF` で、Pi に 1 回だけ鍵を渡すこと |
| 鍵ファイル | | `~/.config/jev/env`(無ければ `~/.env`)。読み込むだけで、shell としては実行しない |
| 権限の判定 | | その鍵ファイルを使ってよいかの判定(POSIX の mode、Windows の ACL) |
| effort の決め方 | | Jev の答えから effort を決める規則 |

**モデル 1: proxy の受け渡し(`Spec/proxy_handover.qnt`)。** 設計を 4 つ比べる。

1. `now`(いまのコード): 鍵無し。空き port を選ぶ → 起こす → 用意できるまで待つ → 記録する。
2. `locked`: 鍵を取り、「確かめる・起こす・待つ・記録する」をまとめる。
3. `recorded_first`: 鍵を取り、**起こす前に port を記録してから**起こす。
4. `recorded_with_identity`: さらに**記録に proxy の素性も書き**、その素性が生きている間は別の port を選ばない。

場面は 2 つ。(a) 起動が 2 本同時。(b) 起こした後、記録する前に起動が落ちる。不変条件は 4 つ。

- `settledNoLostProxy`: 起動が全部終わったとき、動いている proxy はどれも記録が指している。
- `atMostOneProxy`: 同時に動いている proxy は、多くても 1 つ。
- `noTwoInFlight`: 「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つ。
- `usesOnlyReadyProxy`: 通信するのは、`/health` が headroom として答えた proxy だけ。

**モデルで確かめた結果**(`just glossary-check` が TLC で全状態を調べたもの。見込みと違った点はこの節を直した)。

| 設計 | `atMostOneProxy` | `noTwoInFlight` | `settledNoLostProxy` |
| --- | --- | --- | --- |
| `now` | 反例 | 反例 | 反例 |
| `locked` | 反例 | 成り立つ | 反例 |
| `recorded_first` | 反例 | 成り立つ | 反例 |
| `recorded_with_identity` | 成り立つ | 成り立つ | 成り立つ |

`usesOnlyReadyProxy` は、どの設計でも反例が出ない。

**見込みとの違いは 1 つ。** 「起こす前に port を記録すれば `settledNoLostProxy` は保たれる」と書いていたが、**保たれない**。記録された port の proxy がまだ用意の途中だと、次の起動はそれを「いない」と読んで別の port を選び、前の 1 本が残る。閉じるには `recorded_with_identity` まで要る。

**決め。** Go に入れるのは `recorded_first`(鍵 + 起こす前に記録)までにする。残る隙間は反例の主張として用語集に残し、素性まで書くかは所有者への問いにする。理由は、素性を見る設計は process の生死を見ることになり、素性が別の process に回ると誰も proxy を起こさなくなる(モデルの外の害)ことと、用意中に来た 1 本が proxy 無しで動く費用があることである。`now` から `recorded_first` への改善(同時に 2 本起こさない、途中にいる起動が 1 つ)は、これで手に入る。

**モデル 2: 拡張の置き場所(`Spec/extension_placement.qnt`)。** 設計を 2 つ比べる。

1. `exists_only`(いまの鍵の受け渡しの判定): 置き場所にファイルが有るかだけを見る。設定は直に書く。
2. `owned`: 中身が source と 1 バイトも違わないと認めたときだけ、置き換え、退役させ、鍵を渡す。書き込みは一時ファイル + rename。

場面は、置き場所が 2 つ(片方には source が無い)、deploy が任意の段で中断し、人はいつでも自分のファイルを置ける。不変条件は 4 つ。

- `userFileUntouched`: 人のファイルは、置き換えも退役もされない。
- `keyOnlyToOwnExtension`: 鍵が渡るのは、置いてあるのが我々のファイルのときだけ。
- `noTornWrite`: 書きかけのファイルや、壊れた設定が残らない。
- `rerunRecovers`: どこで中断しても、もう一度動かせば直る。

**結果:** `exists_only` は `keyOnlyToOwnExtension`、`noTornWrite`、`rerunRecovers` の 3 つを破る(`userFileUntouched` は、いまの設計でも保たれる)。`owned` は 4 つとも保つ。見込みどおりで、直すところは無かった。

**Lean で書く主張。** モデルのほかに、値だけで決まるものを 4 つ置く。`tests/unit/jev_effort_cases.json` の場合を 4 つ `#guard` で止める。

- 用語集の形が正しい(ID の重なり、無い語、循環が無い)。証明。
- `strict_structure` の noul が 0.7 以上なら、difficulty が何であっても high になる。証明。**判定はこの条件を先に見る**(`jev_core.effort_from_answers`)。`jev_effort_cases.json` の `strict JSON despite an unsure difficulty` は、確信度 0.27 で noul 0.96、期待は high である。
- `strict_structure` がそれに満たないときに限り、答えが使えなければ(欠け、真偽値、NaN、無限、確信度が 0.5 未満)medium になる。証明。順番を逆に書くと、既存のこの場合に反する。
- いまの Windows の判定は、ACE が 1 件も無いとき(DACL が NULL = 全員にフル権限)に private と答える。反例。直した判定は、持ち主と ACE が全部信頼できる SID のときだけ private と答える。証明。

`stopScene := .modelled` を宣言する。「中断」の語に `.stop` の役割が付き、その語についての主張に、反例と、証明済みと、Quint の検査がそろうからである。

### 秘密を出さない

- 鍵は `jev` の中だけに置き、引数にも、子の環境にも渡さない。例外は `JEV_KEY_HANDOFF` 1 つで、我々の拡張が置けているときだけ、Pi に 1 回渡す(拡張が読み込みの直後に環境から消す)。
- Go では鍵を専用の型にし、`String()` と `MarshalText()` が伏せ字を返すようにする。`%v` や JSON の書き出しに紛れ込んでも、中身は出ない。
- Jev への通信の失敗は、種類だけを出す。応答の本文、header、URL は出さない(上流のエラーが鍵を echo することがある)。
- prompt は Jev に送るが、記録には書かない。hook の記録に入れるのは、種類・model・effort・書き換え前後の agent の名前だけ。
- 検査は、proxy の記録(本文を含む)を一時フォルダーに置き、終わりに消す。印の文字列と件数だけを画面に出す。Pi と Claude の transcript は、この回の session のものだけを読み、中身は出さない。
- テストは作り物の値だけを使う(`TYPESAFE_API_KEY=not-a-real-key`)。本物の鍵ファイル、本物の agent home、本物のネットワークには触らない。commit のたびに `check-forbidden-tokens` が通る。

### commit の順番

全部で 1 本の PR にする。1 件の移植を 1 本の変更で終える(D3)ためで、10 本がたがいに import しているので、途中で切ると main に同じ仕事が 2 つ並ぶ。commit は 5 つに分け、どれもその時点で branch が動く。

1. **用語集**: `Glossary/JevLaunch.lean` と Quint のモデル 2 つ。`Registry.lean`、`Audit.lean`、`Spec/tests.txt` への追記、生成文書の作り直し。コードは変えない。ここで `recorded_first` が設計として立つかを決める(決めた。上の「モデル 1」を見よ)。
2. **構造**: `tools/jev` の module と、上の 6 つの core を、元のテストの表を写した Go のテストと一緒に足す。呼び出し元は変えない。Python はまだ動いている。
3. **振る舞い**: shell(`launch`、`hook`、`codex-exec`、`headroom`、`verify`、`facts`)を足し、`.zshrc`、`deploy.sh` の PowerShell の段落、Pi の agent の template、recipe 6 つ、`ai_tools_check.py` を切り替える。`jev_*.py` 8 本とそのテストを消す。
4. **振る舞い**: `jev pi install`、`verify-egm`、`egm-release`、`egm-required-paths`、`refresh-rtk`。`deploy.sh` と recipe 2 つ、`claude_plugins.py`、`codex_agy_plugins.py`、`tools/agent-bump` の EGM の pin の置き場所を切り替え、`install_pi_extensions.py`、`rtk_pi_refresh.py` とそのテストを消す。`test_codex_agy_plugins.py` と `test_egm_integration.py` は Go の CLI を動かす形にする。
5. **構造と文書**: `scripts/cli_boundary.py` の一覧、`tests/unit/test_repo_lint_boundary.py` の数、`shell-decisions.txt`、`mutation-survivors.txt`、`tools/README.md`、`docs/runbook/jev-launchers.md`、`docs/cli-gates.md`、この計画、`unit-test.yaml` の `windows-jev` の job、`tests/durations/`。

用語集の gate(`just glossary-check`)は Lean と Java が要るので、`just check` と `just ci` には入らない。CI の `glossary.yaml` がいつも動かす。

`tests/unit/jev_effort_cases.json`、`jev_codex_cases.json`、`jev_questions.json` は消さない。Pi の拡張(TypeScript)は移さないので、この 3 つが Go の core と拡張の答えをそろえる唯一の場所になる。Go のテストと `bun test` の両方が読む。

**binary の作り方と、無いときの道。** `go run` は使わない。`j-cc` は対話で何度も動き、hook は Agent の launch ごとに動くので、毎回の build は遅い。`output/jev/jev`(Windows は `jev.exe`)を `just jev-build` が作り、recipe と `j-cc` / `j-pi` はそれを動かす。`just deploy` が build する。build が無いか古いとき(`--source` で見る。`crypto-doctor` と同じ)、doctor が WARN で build のコマンドを出す。

**binary が無くても、起動は止めない。鍵は渡さない。** Jev の経路が壊れても launch は止めない、という今の約束をそのまま守る。`j-cc` / `j-pi` の関数は、`output/jev/jev` が無ければ `just jev-build` を案内する 1 行を出し、素の `claude` / `pi` に引数を渡す。ただし**その子の環境から `TYPESAFE_API_KEY` と `TYPESAFE_AI_API_KEY` を外す**。今のランチャーは、起動するどの子からもこの 2 つを外しており(`build_env`)、この計画も「鍵は `jev` の中だけに置き、子の環境にも渡さない」と書いている。素の host に渡してしまえば、その約束が抜け道で破れる。

- zsh: 空にするのではなく、`env -u TYPESAFE_API_KEY -u TYPESAFE_AI_API_KEY claude "$@"` で外す。空の変数は「無い」とは違う。
- PowerShell: `Env:` から 2 つを消し、`finally` で元に戻す。呼んだ shell の環境は、前と同じままにする。
- テスト: どちらの関数も、2 つの名前が設定されているかを出すだけの作り物の host を使って動かし、外れていることと、呼び出し元の環境が変わっていないことを見る。`tests/unit/test_jev_powershell.py` には、zsh と pwsh の両方を動かす仕組みがすでにある。

`jev launch` 自身も、hook の exe が見つからなければ worker の差し込みをやめ、理由を出して起動する(今は、無ければ hook が黙って失敗する)。

いまの関数は、そうなっていない。`.zshrc` の `j-cc` は `python3 ...` をそのまま呼ぶので、`python3` が無ければ zsh が「command not found」を出して 127 で終わり、`claude` は起きない。`$PROFILE` の関数は `& mise exec -- python ...` なので、mise が無ければ PowerShell のエラーで終わる。つまり、道具が 1 つ欠けると今は起動そのものが止まる。これも直す。

**`git pull` だけして `just deploy` をしていない machine。** 互換の中継は置かない。代わりに、何が壊れて、何で直るかをはっきりさせる。

- **Windows の `$PROFILE` の関数**と、**開いたままの zsh に残っている関数**は、消えた `jev_launch.py` を呼ぶので、`j-cc` / `j-pi` がその場で失敗する。素の `claude` / `pi` は動く。直すのは `just deploy`(zsh は開き直す)。
- **deploy 済みの Pi の agent** には `jev_codex_exec.py` の絶対 path が焼き込まれている。`j-pi` は起動できるが、Codex の worker を呼んだところで失敗する。そこで `jev launch pi` は、agent の定義が**この checkout の program を指しているとき**だけ Codex の worker を使えるとみなし(今はファイルが在るかだけを見ている)、そうでなければ 1 行で理由を出し、`just pi-extensions-install` を案内する。`JEV_CODEX_AGENTS` も立てない。
- doctor の `win-deploy` は、`$PROFILE` の印を `starship init`、`mise activate`、`mise node corepack` の 3 つしか見ていない。Jev の段落は「在る」ので、古いままでも何も言わない。`mise activate` と同じやり方で、段落の中身が古いことを見る検査を足す。
- PR の本文にも、この 3 つと「`just deploy` で終わる」ことを書く。

### 確かめ方

- 元のテスト 4,683 行の場合を、Go の表に写す。実地の検査(`just jev-*-verify`)は所有者の account と鍵が要るので、ここでは動かさない。
- 乱数と壊した入力で、元の Python と Go の判定を突き合わせる(消す前に 1 回、結果を PR に書く)。対象は、Jev の答え(NaN、無限、真偽値、文字列、null、欠け)から effort と Codex の model、鍵ファイルの文、Windows の SID の組、拡張の置き場の状態、companion の command 文字列、検査 3 本の入力(stream の行、hook の記録、subagent の記録)。
- 本物に触らない: `HOME`、`PI_CODING_AGENT_DIR`、`JEV_HEADROOM_STATE_DIR`、`JEV_HOOK_LOG` を一時フォルダーに向け、Jev・Claude・Pi・Codex・headroom・rtk・pi・git は fake にする。Windows の ACL の adapter だけは本物のファイルで確かめる(一時フォルダーに作り、`icacls` で自分と Everyone の SID だけを足す。いまのテストと同じやり方)。
- core-shell-gate と mutation-sweep を通す。`internal/effort`、`internal/keyfile`、`internal/piagent`、`internal/verdict` が主な対象。
- `just glossary-check` を通す(Lean と Java が要る)。用語の指すコードを動かした commit 3 から 5 では、`glossary/docs/generated/anchors.md` の anchor を直す。

### 決めたこと、所有者に残すこと

この節で決めたこと。

- **用語集を作る**(上のとおり。2 冊目として `glossary/` に足す)。
- **binary が無くても起動は止めない。** `j-cc` / `j-pi` は案内を 1 行出して素の `claude` / `pi` に渡す。だから Go の無い machine でも、Jev の選択が付かないだけで、起動はできる。
- **鍵が渡るのは、置いてある拡張が source と 1 バイトも違わないときだけにする。** 人の書いた TypeScript に鍵が渡るほうが重い。書き換えてある machine では、鍵が渡らず、理由の 1 行が出る。戻し方は、書き換えが 1 行目の印を残しているなら `just pi-extensions-install` で上書きされる。印ごと変えてあると、installer は「人のファイル」として上書きを断るので、その人がファイルを別の場所へ移してから `just pi-extensions-install` を動かす。「手で書き換えてあっても `just pi-extensions-install` で戻る」と前に書いたのは、いつでもそうとは限らない。
- **`jev pi install` は `tools/jev` に置く。** 鍵の渡し先の判定(我々のファイルかどうか)を `jev launch` と共有するからである。段階 3 の 5 つ目「agent home への同期」の CLI ができたときに、そちらへ移すかどうかを決め直す。この計画にそう書いておく。

- **proxy の受け渡しは `recorded_first` まで入れる。** 見つけられない proxy が残る隙間は、モデルで示したうえで残す(上の「モデル 1」)。

前に所有者へ残していた 2 つは、どちらも決まった。用語集でも決定済みの主張にする。

- **記録には proxy の素性を書かない。** 代わりに、起動を記録した時刻を書く。port が答えず、記録が待ち時間より若い起動は、別の port を選ばずに、その port の `/health` を残り時間だけ待つ(鍵は持ったまま)。待ち時間を過ぎた記録は死んだものとして扱う。素性も直接の起動も要らないまま、Ctrl-C で止めた用意中の proxy という、いちばん多い場合が片付く。
- **鍵ファイルの権限を読めない machine では、起動のたびに理由を 1 行 stderr に出し、鍵無しで起動する。** 黙って Jev の経路を失うのは、この計画が古いコードの欠点として挙げているものそのものである。

**まだ残っている作業(この PR の外)。** `tools/jev` は boundary gate にも mutation sweep にも、まだ登録していない。登録すると嘘になるためで、`scripts/cli_boundary.py` からはいったん外してある。正直な(空の)一覧で gate を動かすと、いまのところ次のとおり: 一覧に無い shell の決定が 285 件、core が拒む package の var が 27 件、core の import が 1 件(`internal/proxy` が `path/filepath` を引いている)。sweep は 1 度も動かしていないので、`mutation-survivors.txt` は「生き残り無し」ではなく「未実行」である(空のファイルは前者に読めるので、置かずに消してある)。登録は、285 件に 1 行ずつ本当の理由を書き、27 件の var を core から出し、sweep を通してからにする。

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

Jev の起動と検証の節、1 回目(2026-12-24)。指摘は 6 件で、全部採った。どれもコードで確かめた。

| 指摘 | 対応 |
| --- | --- |
| `claude_plugins.py` と `codex_agy_plugins.py` が `install_pi_extensions` を import しているので、消すと deploy が止まる | `jev pi egm-release --json` と `verify-egm` を足し、この 2 本をそこへ向けた。ほかの import 元も探し直し、`tools/agent-bump` が EGM の pin の行を書き換えていることを見つけたので、pin の置き場所と `agent-bump` の向き先も節に書いた |
| `git pull` だけの machine では、`$PROFILE` と開いたままの zsh の関数、焼き込み済みの Pi の agent が壊れる | 中継は置かず、壊れる 3 つと `just deploy` で終わることを節と PR に書いた。`jev launch pi` は、agent がこの checkout の program を指すときだけ Codex の worker を使えるとみなす。doctor の `win-deploy` は Jev の段落の古さを見ていないので、検査を足す |
| binary が無いときに素の host を起こすと、呼び出し元の鍵が子に渡る | 関数は 2 つの名前を外して host を起こし、呼び出し元の環境は元に戻す。zsh と pwsh の両方を作り物の host で試す |
| 1 行目の印だけでは、鍵を渡す先の中身を保証できない | source と 1 バイトも違わないときだけ渡すことにした。印ごと書き換えられた場合は `just pi-extensions-install` で戻らないので、戻し方の文も直した |
| 中断した `jev pi install` が、再実行でも直らない場合がある(`settings.json` の切り詰め、印を書く前の copy) | どちらも一時ファイル + rename にした。telemetry を「最後に書く」と書いていたのも、実際の順(`pi` の操作の次)に直した |
| 予定していた Lean の主張に、既存のテストの場合が反する | 判定の順(`strict_structure` が先)に合わせて、2 つの主張を書き直した |

Jev の節、2 回目(2026-12-24)。指摘は 4 件で、全部採った。3 件目は用語集の直し(下の「用語集」の `placed by us` と `current`)で、残りの 3 件はこの節に書いた。

| 指摘 | 対応 |
| --- | --- |
| `agent-bump` の配備と検証に、消す Python installer の呼び出しが残る。定数を Go の source に向けると、Go のファイルを Python として実行してしまう | `CheckEGMBundle` を `jev pi verify-egm`、`InstallPi` を `jev pi install` に向ける。pin の行の書き換えと合わせて 3 か所を一度に動かす、と「移し先」に書いた |
| `agents/*.md` も配備先に直接書いていて、我々の印が末尾にある。途中で止まると、次の回がそれを人の agent と見て上書きを断る | `settings.json` と Windows の copy と同じく、一時ファイル + rename にする、と「途中で止まったとき」に足した |
| 配備のテストを新しい step の名前に合わせるだけだと、ファイルの文面を検査するテストが残る(ADR-0093) | テストは `just` に step をたずねる形にし、文面は読まない。commit 0f3e5ee7 で直した |
