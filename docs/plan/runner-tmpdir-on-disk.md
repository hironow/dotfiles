# runner の TMPDIR をディスクへ移す

## 依頼

> 4. runnerの TMPDIR をディスク側に移す恒久対策を検討・実施する。

完了の条件:

- `just runner-gc-install`（WSL の leg）が、runner の `.env` に `TMPDIR` を書き、その先のディレクトリをディスク上に作る。
- 同じ installer を何度実行しても、`.env` のキーは重複しない。他のキー（`LANG`、job-completed hook）は残る。
- WSL の runner 機に適用し、runner を再起動したあとのジョブが、`/tmp` ではなくそのディレクトリを使う。
- 実行中のジョブは止めない。

関係する規則: `ROOT_AGENTS.md`（新しいツールは Go。既存の shell は既存のまま拡張する）、`AGENTS.md`（repo）、`docs/runbook/runner-disk-gc.md`。

## 何が起きたか（2026-12-23、WSL の runner 機）

- Ubuntu 26.04 では `/tmp` が tmpfs（`size=50%`）。WSL のメモリは 6 GB なので 2.9 GB で、使用率が 100% になった。
- pytest の一時ディレクトリ（`pytest-of-<user>`）の 1.8 GB と、テストが消し忘れた `mktemp -d` のツリー 356 MB が大半を占めた。
- tmpfs のページが swap に追い出され、swap が 2041 / 2048 MB になった。メモリの PSI は、ジョブがないときでも 22% だった。
- その状態では Windows 側からの `wsl.exe` の呼び出しが 21.4 秒かかり、定期の容量確認は `Wsl/Service/WSAETIMEDOUT` で 2 回失敗した。
  同じ時刻に kernel が `hvs_probe` → `vmbus_alloc_ring` で order:7 のページ確保に失敗している（hvsocket の接続を開けない）。
- `/tmp` を空けると（39%、swap 933 MB）、同じ呼び出しは 2.1 秒、セッション確立だけなら 0.7 秒になった。
- runner の `.env` は `LANG` と job-completed hook だけで、`TMPDIR` がない。ジョブの一時ファイルは RAM に積もる。

## 変更

`scripts/install_runner_gc.sh` の Linux の leg、手順 4 のループ（runner の install ごと）に足す:

1. runner ディレクトリの所有者 `U`、グループ `G` を `stat` で得る（今の hook と同じ）。
2. `/etc/tmpfiles.d/actions-runner-tmp-U.conf` に 1 行だけ書く: `D /var/tmp/actions-runner-U 0700 U G -`
3. `systemd-tmpfiles --create` をその 1 ファイルだけに対して実行し、ディレクトリを今すぐ作る（`--remove` は付けないので中身は消さない）。
4. `.env` に `TMPDIR=/var/tmp/actions-runner-U` を upsert する。

中身を消すのは、distro の起動時の `systemd-tmpfiles-setup.service`（`--create --remove --boot`、`Before=sysinit.target`）だけである。
runner のサービスは `DefaultDependencies=yes` で `After=sysinit.target basic.target` なので、そのときジョブは存在しない。
期限（age）は付けない。走っている間に消す処理を作らないためである（runbook「Every step deleting paths shared with runner jobs checks for running jobs right before deleting.」）。
今の tmpfs の `/tmp` と同じく「distro の再起動で空になる」動きのまま、置き場所だけを RAM からディスクへ移す。

既存の upsert を関数 `_upsert_env <file> <key> <value>` に切り出す（構造の変更なので先に別 commit）。
同時に、一時ファイルを `.env` と同じディレクトリに `mktemp` で作るよう直す。
今のコードは `/tmp` に作ってから `mv` するので、`/tmp` が満杯だと書き込みに失敗し、`/tmp` から `/home` への `mv` も原子的でない。

テストのため、関数を定義した直後に「source されたら戻る」1 行（`(return 0 2>/dev/null) && return 0`）を置く。
installer の本体は root と systemd が要るので、テストは関数だけを呼ぶ。

### 場所と期限の理由

- **`/var/tmp`**：ext4 のディスク上にある。`/var/tmp` 全体の 30 日規則は、専用の `d` 行があるディレクトリ本体を消さない。
  systemd 259 の dry-run で `Ignoring "...": a separate entry exists.` を確認した。
- **パスの長さ**：2 文字のユーザー名なら `/var/tmp/actions-runner-<user>` は 26 文字で、`/tmp` より 22 文字長い。
  観測した最長の pytest パスは 80 文字なので 102 文字になり、unix socket の上限（108）の内側に収まる。
  `_work/_temp`（45 文字）は、この余裕がなくなるので採らない。
- **ユーザーごと**：pytest も `pytest-of-<user>` でユーザーごとに分けている。同じユーザーの install 同士で共有しても、今の `/tmp` と同じ。
- **期限なし**：走っている間は何も消さない。漏れた `mktemp -d` は次の distro 起動まで残る。
  掃除前の `/tmp` で、pytest の世代以外の漏れは約 3 日で 0.7 GB だった。ディスクの空きは 728 GB あるので、起動までの間なら問題にならない。
  ジョブをまたぐキャッシュ（`bunx-*`、`node-compile-cache`）は、今と同じく起動まで残る。
- **`/tmp` 自体は変えない**：tmpfs をやめる（`tmp.mount` の mask）と distro 全体と対話作業が変わり、`/tmp` が tmpfs であることを前提にした容量確認の道具も使えなくなる。
  サービスの mount namespace で `/tmp` を差し替える方法は、別の namespace の docker daemon が `-v /tmp/...` を別物として解決するので採らない。

## 変えないもの

- native Windows の runner（tmpfs の問題がない）。
- 対話作業の `/tmp`。`TMPDIR` を見ずに `/tmp` へ直接書くジョブのファイルは、引き続き tmpfs に乗る（残るリスク）。
- `/tmp` の容量確認の道具（このリポジトリの外）。runner の pytest は新しい場所へ移る（pytest 自身が 3 世代までに抑える）。
- `scripts/runner_gc.sh`。新しい削除の段は足さない。
- distro が長く起動したままだと、漏れたファイルは起動まで積もる（残るリスク。量は上のとおり）。

## テスト（[Red] を先に）

`tests/unit/test_runner_gc.py` に、`test_scripts_parse` と同じく Linux だけで動くテストを足す:

- `_upsert_env` が、既存の `TMPDIR` を置き換えて 1 行にし、他のキーの行と順序を残す。2 回呼んでも同じ結果になる。
- `_upsert_env` が、`.env` がないときに作る。
- `_upsert_env` が残す `.env` は `0644` で、root で動いたときは runner ディレクトリの所有者のものになる（rename の前に渡す）。
- tmpfiles の行を出す関数が、所有者 `U` に対して `D /var/tmp/actions-runner-U 0700 U G -` を返す。

## 適用（WSL の runner 機）

1. worktree から WSL の leg だけを root で実行する（`wsl.exe -d Ubuntu -u root -e bash <worktree>/scripts/install_runner_gc.sh`）。
2. `pgrep -x Runner.Worker` が空のときにだけ、runner のサービスを再起動する（確認と再起動を同じ shell で続けて行う）。
3. 次のジョブの `Runner.Worker` の環境に `TMPDIR` があること、その配下に一時ファイルができることを確かめる。

## 文書

`docs/runbook/runner-disk-gc.md` に「ジョブの一時ファイル」の節を足す（上の理由を短く）。

## レビュー記録

- Round 1（Codex）: (a) `d … 3d` の定期清掃が、ジョブ確認なしにジョブと共有するパスを消し、runbook の規則に反する。
  採用。runbook の現行版で文を確かめた。`D … -`（起動時だけ削除）に変え、起動順序を実機の `systemctl` で確かめた。
- Round 2（Codex）: 指摘なし。
- PR のレビュー（所有者）: 3 点とも採用。
  (1) `.env` が root 所有の `0600` のまま、後の手順の失敗で残る（runner が読めない）→ `_upsert_env` の中で rename の前に所有者と `0644` を渡す。
  (2) ty（`--python-platform win32`）と macOS（GNU `stat -c` がない）でテストが落ちる → `sys.platform != "linux"` の分岐で skip。
  (3) 公開の履歴に機体、ワークフロー、他のリポジトリの部品の名前を残さない → この文書を一般的な言い方に直した。
