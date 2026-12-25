# 計画: doctor の WSL 確認が、wsl.exe の失敗で doctor 全体を止めないようにする

**Date:** 2026-12-23
**Status:** 実装済み（#822 で merge。PR のレビュー 2 回分を反映）
**Branch:** `fix/doctor-wsl-probe-timeout`
**Related:** [ADR-0066](../adr/0066-doctor-warns-only-what-needs-action.md)（WARN は手を動かすべきことだけ。検査の範囲の注意書きは INFO で出す）

## 依頼（引用）

> 最新のMainを取り込んでも再発してますか？
>
> （再発を確認したあと）yes, ただこのマシンのプライベートな情報はPRに記載しないこと

完了の条件: 最新の main で再現する不具合を直す PR を作る。PR・commit・文書に機体固有の情報
（機体名、ユーザー名、パス、組織名、その機体での観測値）を書かない。

## 不具合

`scripts/doctor.sh` の Windows の分岐、1c（WSL の ext4 read-only fallback の確認）:

```bash
_wroot="$(MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' \
  wsl.exe -d "$_wd" -e findmnt -no FSTYPE,OPTIONS / 2>/dev/null | tr -d '\0\r')"
```

doctor は `set -euo pipefail` で動く。`wsl.exe` が失敗すると、pipefail でこの代入が失敗し、
`set -e` が doctor 全体をその終了コードで終わらせる。後ろの検査はすべて飛び、Summary も出ない。

- `wsl.exe` は、セッションを張れないとき（WSAETIMEDOUT）に exit 127 を返す（実機で確認）。
  WSL がメモリ不足や負荷でセッションを張れない間、`just doctor` は毎回ここで止まる。
- distro が一覧の取得と確認の間に止まった場合も同じ（コード上のコメントは「読めなければ飛ばす」と言う）。
- 確認が成功して何も出さない場合も止まる。`set -- $_wroot ""` が引数を 1 つしか作らず、
  `${2%%,*}` が `set -u` に当たる。実機で起きる条件は分かっていない（偽の `wsl.exe` で再現）。
- 一覧の取得（ヒアドキュメントの中の `wsl.exe -l --running -q`）は、失敗しても doctor を止めない
  （展開の終了コードは見られない）。ただしエラー文が stdout に出ると distro 名として読まれ、
  その名前で上の確認が走って、同じ所で止まる。

## 変更

1. [Red] `tests/unit/test_doctor_wsl_probe.py` を足す。既存の `_doctor_sandbox.run_doctor`
   （本物の doctor.sh を、偽のコマンドだけの PATH で動かす）に、偽の `wsl.exe` を置く。

   | 一覧 | 確認 | 出る行 |
   | --- | --- | --- |
   | `Ubuntu` | exit 127（タイムアウト） | `INFO wsl-ext4-Ubuntu - '/' not checked: wsl.exe gave no answer` |
   | `Ubuntu` | exit 1（distro が止まった） | 同上 |
   | `Ubuntu` | 成功、出力は空 | 同上 |
   | `Ubuntu` | `ext4 rw,…` | `OK   wsl-ext4-Ubuntu`（今のまま） |
   | `Ubuntu` | `ext4 ro,…` | `WARN wsl-ext4-Ubuntu`（今のまま） |
   | exit 127 | （呼ばれない） | `INFO wsl-ext4 - not checked: wsl.exe could not list the running distros` |
   | 成功、出力は空 | （呼ばれない） | なし |

   どのテストも、doctor が最後まで走り、Summary の数が行の数と合うこと（`run_doctor` が確かめる）を含む。
2. [Green] 一覧の取得と確認の失敗を分けて扱う。

   ```bash
   if ! _wlist="$(wsl.exe -l --running -q … | tr -d '\0\r')"; then
     log_info 'wsl-ext4' 'not checked: wsl.exe could not list the running distros'
     _wlist=''
   fi
   while IFS= read -r _wd; do
     …
     _wroot="$(wsl.exe -d "$_wd" -e findmnt … | tr -d '\0\r')" || _wroot=''
     if [[ -z "$_wroot" ]]; then
       log_info "wsl-ext4-${_wd}" "'/' not checked: wsl.exe gave no answer"
       continue
     fi
     …（判定は今のまま）
   done <<EOF_WSL
   $_wlist
   EOF_WSL
   ```

   `_wroot` が空なら `set -- $_wroot ""` に届かないので、`set -u` にも当たらない。
   一覧の取得に失敗したときのエラー文は `_wlist` に残さないので、distro 名として読まれない。
3. 同じ形（`set -e` の下で、失敗しうる外部コマンドの結果をそのまま代入）が doctor.sh のほかにないかを見た。
   Windows の分岐の `realpath` の代入は既に `|| true` で守られている。`wsl.exe` の呼び出しはこの 2 か所だけ。
   ほかの範囲は変えない（YAGNI）。

## 出す行の種類（ADR-0066）

- 確認できなかったときは INFO を 1 行出す。ADR-0066 の Decision 2 は「検査の範囲の注意書きと、機体についての事実は
  `INFO` の行で出さなければならない（MUST）」と決めている。何も出さないと、WSL を調べていないことがどこにも見えず、
  doctor が「全部大丈夫」と読めてしまう（ADR-0066 が却下した案 C「未確認を隠すことになる」）。
- WARN にはしない。セッションが張れないことに、この確認として手を動かすべきことはない。
- OK にもしない。読めていないものを合格にしない。

## 分かっていないこと

- 動いている distro が 1 つも無いときの `wsl.exe -l --running -q` の終了コード。
  PR のレビューが読んだ WSL のソース（`WslClient.cpp` の `ListDistributionsHelper`）では、`-q` 付きの空の一覧はエラーにならない。
  `scripts/wsl_autostart.ps1` のコメント（2026-08-20）は「`wsl --list --running` は何も動いていないと
  non-zero で終わる」と書いている。PR のレビューは、これを `-q` の無い呼び方の話と読んだ
  （そのコメントが守っている同じファイルの呼び出しは `--quiet` 付き）。
  distro が動いている状態では、`-q` の有無によらず exit 0 だった。
  動いている distro が無い状態は、WSL を止めないと試せない。中の runner を止めてまで確かめることではないので、
  試さない（PR のレビューの判断）。
  もし non-zero なら、何も動いていないときに `INFO wsl-ext4 - not checked: …` が 1 行出る。INFO なので数には影響しない。

## 確認

- `just test-unit -k test_doctor_wsl_probe` と、doctor のテスト全体（`-k doctor`）を Windows と Linux で。
- `shellcheck -x scripts/doctor.sh`、`just repo-lint`（doctor-facts）、ruff と `just check-ty`。

## commit と PR

- 1 本目 `fix(doctor): WSL の確認が失敗しても、doctor 全体を止めない`（テスト、修正、この計画）。
- 2 本目 `fix(doctor): WSL を確認できなかったことを INFO で出す`（PR のレビューの反映）。
  どちらも単体で gate を通る。PR #822 として merge された。
- PR のレビュー 2 回目の文章の直しは merge に間に合わなかったので、この計画の分は別の PR にした。
- PR の本文には一般的な言い方だけを書く（「WSL のセッションがタイムアウトすると」）。機体固有の情報は書かない。

## レビューの記録

- Codex 1 回目: (b) 1 件。`|| _wroot=''` では `set -- $_wroot ""` の後の `${2%%,*}` が `set -u` で止まる。
  `bash -c 'set -euo pipefail; _wroot=; set -- $_wroot ""; _wfs="$1" _wopt="${2%%,*}"'` が exit 1 になることを確かめ、採った。
  そのときは `|| continue` にした。
- Codex 2 回目: 指摘なし。
- PR のレビュー 1 回目: 2 点とも採った。
    - 確認できなかったら INFO を出す: 計画が ADR-0066 を何も出さない理由に挙げていたのは逆の読み方だった（上の「出す行の種類」）。
    - 確認が成功して出力が空だと、まだ止まる: 偽の `wsl.exe` で `scripts/doctor.sh: line 401: 2: unbound variable` を再現した。
    `|| _wroot=''` と `-z` の分岐で直した（1 回目の指摘の止まり方は、`-z` の分岐が先に抜けるので起きない）。
- PR のレビュー 2 回目: 文章の直しだけを求められ、採った（PR の本文を今のコードに合わせる、
  「オーナー」の表記を「PR のレビュー」にする、`-q` の説明）。レビューは所有者本人ではなく、
  所有者のアカウントで投稿するレビュー担当のエージェントが書いている。
  確認が空白だけを返すと `-z` を通り抜け、`${2%%,*}` で止まる、という点は採らなかった。
  `findmnt` が空白だけを出す場合が見つかっておらず、レビュー自身が「コードの変更は要りません」とした。
