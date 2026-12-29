# ADR 0114 — name が複数の image も、使われていなければ消す

- **id**: ADR-0114
- **title**: name が複数の image も、使われていなければ消す
- **status**: Accepted
- **date**: 2026-12-28
- **deadline**: 2027-01-11
- **decided-date**: 2026-12-29
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [0035](0035-runner-disk-gc.md)、[0067](0067-use-podman-for-managed-containers.md)、[0113](0113-delete-finished-plans.md)
- **consultation-trace**: [issue #896](https://github.com/hironow/dotfiles/issues/896)、[所有者の裁定](https://github.com/hironow/dotfiles/issues/896#issuecomment-8182143794)。決定を入れた変更は [PR #836](https://github.com/hironow/dotfiles/pull/836)

## やさしい説明

runner の掃除は、使われていない古い Podman の image を、name(tag)が 2 つ以上あっても消す。
今の手順は commit `f78eaf0f`(2026-12-25)の形で、name を全部は外さず、最後の 1 つは `podman rmi` が image と一緒に消すまで残す。
所有者が 2026-12-24 に決め、コードはもう `main` にある。
この記録は 2026-12-29 に採択した。

## Context

- この決定の全文は、`docs/plan/go-cli-migration.md` にしか無い。runbook にあるのは要約である。計画は、終わると消すことがある(ADR-0113)。
- image の決定は ADR-0035 と ADR-0067 にもある。どちらも採択済みで、状態の行しか変えられない。日付を付けた追記もできないので、新しい ADR にした。

## Decision (2026-12-24、原文のまま)

下は、計画の「所有者の決定: name が複数の image も消す(2026-12-24)」の節の全文で、文は変えていない。
最初の段落が決定で、commit `643e9f38` で書かれてから変わっていない。
その下は、手順と確かめた事実で、今の手順に直した後の文である。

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

## Options considered

- A. name が複数でも消し、最後の 1 つは `podman rmi` に任せる。利点: 古い image が残らず、最後の守りも残る。欠点: 途中で断られると、name が減る。選んだ案。
- B. name が複数の image は残す(2026-12-24 より前の形)。利点: 手順が増えない。却下の理由: 使われていない古い image が、disk に残り続ける。
- C. `--force` で消す。利点: 1 回の命令で済む。却下の理由: image を使う container ごと消える。
- D. name を先に全部外してから消す(はじめの形)。利点: 手順が単純になる。却下の理由: 後から付いた `keep/` と、使い始めた container を、Podman が守れなくなる。

## Consequences

- Positive: name が複数ある古い image も、disk に残り続けない。
- Negative: 途中で Podman が断ると、image は name が減って残る。外した name は、人が log を見て戻す。
- Negative: 2 回目の確認の時に name が 1 つも無い image は、その後に付いた name では守られない。`keep/` の name でも同じである。
- Neutral: この ADR は、コードも計画も変えない。計画が消えるまで、同じ文が両方にある。

## Consistency with other decision records

- ADR-0035: 変えない。2 時間の保存期間と `keep/` の保護は、そのまま効く。
- ADR-0067 (決定 6): 変えない。強制削除と、親の image への連鎖削除は使わない。
- 採択の前に、全部の記録を `rmi`、`untag`、`keep/`、`image prune`、「画像回収」で検索した。runner の disk にある image の削除を決めた記録は、上の 2 つだけである。ADR-0002 と ADR-0034 は、Artifact Registry に置いた image の話で、別の対象である。矛盾は無い。

## Decision (2026-12-29)

- [x] Accept (A 案) / [ ] Accept with changes / [ ] Reject / [ ] Defer
- 決定者と日付: Hiroto N.(@hironow)。中身は 2026-12-24 に決めた。この記録の採択は 2026-12-29 19:14 JST。Claude Code が要点を示して採用を勧め、採用として記録して `main` に入れてよいかを聞いた。所有者は「yes」と答えた。この欄は、[裁定の記録](https://github.com/hironow/dotfiles/issues/896#issuecomment-8182143794)から Claude Code が代わりに書いた。
- 採択と一緒に足したもの: 「Options considered」と、name が 1 つも無い image の例外。どちらも、上の原文、コード、`docs/runbook/runner-disk-gc.md` にある事実で、決定は変えていない。
- 次にすること: 無い。コードはもう `main` にある。
