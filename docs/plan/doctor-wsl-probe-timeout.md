# 計画: doctor の WSL 確認が、wsl.exe の失敗で doctor 全体を止めないようにする

**Date:** 2026-12-23
**Status:** 実装済み（レビュー 2 回目で指摘なし）
**Branch:** `fix/doctor-wsl-probe-timeout`
**Related:** [ADR-0066](../adr/0066-doctor-warns-only-what-needs-action.md)（WARN は手を動かすべきことだけ。未確認のものを合格にしない）

## 依頼（引用）

> 最新のMainを取り込んでも再発してますか？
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
- 一覧の取得（ヒアドキュメントの中の `wsl.exe -l --running -q`）は、失敗しても doctor を止めない
  （展開の終了コードは見られない）。ただしエラー文が stdout に出ると distro 名として読まれ、
  その名前で上の確認が走って、同じ所で止まる。

## 変更

1. [Red] `tests/unit/test_doctor_wsl_probe.py` を足す。既存の `_doctor_sandbox.run_doctor`
   （本物の doctor.sh を、偽のコマンドだけの PATH で動かす）に、偽の `wsl.exe` を置く。
   - 確認が exit 127（タイムアウト）または exit 1 → doctor は最後まで走り、`wsl-ext4-*` の行は出ない。
   - 一覧の取得がタイムアウト（エラー文を stdout に出して exit 127）→ 同上。
   - 対照: 確認が `ext4 rw,...` を返す → `OK   wsl-ext4-Ubuntu - '/' is ext4 rw`（今の動きを固定）。
   Red を確認済み: 上の 3 件が落ち、対照は通る。
2. [Green] 代入が失敗したら、その distro を飛ばす（既存のコメントの「読めなければ飛ばす」）。

   ```bash
   _wroot="$(... | tr -d '\0\r')" || continue
   ```

   失敗時に `_wroot` に残るエラー文は、判定に使われない。
   `_wroot` を空にする形（`|| _wroot=''`）は採らない。直後の `set -- $_wroot ""` が引数を 1 つしか作らず、
   `${2%%,*}` が `set -u` で doctor を止める（レビュー 1 回目の指摘。実行して確かめた）。
3. 同じ形（`set -e` の下で、失敗しうる外部コマンドの結果をそのまま代入）が doctor.sh のほかにないかを見た。
   Windows の分岐の `realpath` の代入は既に `|| true` で守られている。`wsl.exe` の呼び出しはこの 2 か所だけ。
   ほかの範囲は変えない（YAGNI）。

## 変えないこと

- 読めないときに WARN を出す、などの振る舞いは足さない。既存の意図（「読めなければ飛ばす」）に合わせる最小の修正にする。
  何も出さないのは ADR-0066 にも合う。セッションが張れないことに、この確認として手を動かすべきことはない（WARN にしない）。
  読めていないので OK も出さない（未確認のものを合格にしない）。
- repo-lint の規則、CI、ほかのスクリプト。

## 確認

- `just test-unit -k test_doctor_wsl_probe`（Windows）と、関連する doctor のテスト（`-k doctor`）。
- `shellcheck scripts/doctor.sh`、`just repo-lint`（doctor-facts）、ruff と `just check-ty`。
- 最後に `just ci`。

## commit と PR

- `fix(doctor): ...` 1 本（テストと修正と、この計画）。テストだけの commit は Red のままなので、merge commit の各 commit が
  単体で gate を通るよう、1 本にまとめる。
- PR の本文には一般的な言い方だけを書く（「WSL のセッションがタイムアウトすると」）。機体固有の情報は書かない。

## レビューの記録

- Codex 1 回目: (b) 1 件。`|| _wroot=''` では `set -- $_wroot ""` の後の `${2%%,*}` が `set -u` で止まる。
  `bash -c 'set -euo pipefail; _wroot=; set -- $_wroot ""; _wfs="$1" _wopt="${2%%,*}"'` が exit 1 になることを確かめ、採った。
  `|| continue` に変えた。
- Codex 2 回目: 指摘なし。
