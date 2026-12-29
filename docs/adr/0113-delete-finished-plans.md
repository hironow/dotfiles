# ADR 0113 — 終わった計画は、条件がそろったら消す

- **id**: ADR-0113
- **title**: 終わった計画は、条件がそろったら消す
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
- **related**: [0051](0051-adopt-decision-queue-for-new-records.md)、[0092](0092-generated-docs-code-as-spec-provable-glossary.md)、[0093](0093-tests-check-code-not-file-text.md)
- **consultation-trace**: [issue #896](https://github.com/hironow/dotfiles/issues/896)、[所有者の裁定](https://github.com/hironow/dotfiles/issues/896#issuecomment-8182143794)

## やさしい説明

実装が終わった計画は、`docs/plan/` から消してよい。
ただし、残すべき事実がほかの場所にあると、先に確かめる。
計画の全文は Git の履歴に残り、消した計画の名前と commit は表で引ける。

## Context

- 計画は、作る前の案である。後でコードが変わると食い違う。たとえば `docs/plan/disk-gc-job-guard.md` は、今は無い環境変数と、消えた script とテストを説明している。
- 共通の guide(`docs/agents/docs-discipline.md`)は、終わった計画に `done(→移した先)` と印を付けて残す。その repo での違いは、その repo の ADR が決めてよいとしている。
- 所有者は 2026-12-28 に、この repo の方針を示した。コードを仕様とし、コードを繰り返す文書は短くする。過去は Git が持つ。

## Decision

- D1. 実装が終わった計画は、次の 4 つが全部そろったときだけ消してよい。
    1. 計画の文ごとの対応表があり、残すべき事実の移し先が全部埋まっている。移し先は、コード、テスト、用語集、ADR、runbook のどれかである。
    2. 移し先を 1 つずつ開き、その事実があると確かめている。移し先がテストだけのものは、消す直前にそのテストを動かして通している。
    3. 移し先がコード、テスト、用語集のときは、その事実を守る検査が CI で走っている。検査で確かめられる動作の事実は、ADR や runbook だけに移してはいけない。ADR や runbook に移すのは、理由、決めた経緯、事故の記録、人が行う手順に限る。
    4. 消した計画の表に、計画の名前と、全文がある最後の commit がある。
- D2. 表は [`docs/adr/README.md`](README.md) の「消した計画」に置く。採択した ADR は状態の行しか変えられないので、この ADR の中の表には後から行を足せない。今は、まだ 1 つも消していない。
- D3. これは、この repo だけの例外である。所有者の上の方針があるので、印を付けて残す代わりに消す。共通の guide と、ほかの repo は変えない。

## Options considered

- A. 条件がそろったら消す。利点: 古い案が、今の事実として読まれない。欠点: 消す前に確かめる手間がかかる。選んだ案。
- B. 印を付けて残す(共通の guide)。利点: 手間が少ない。却下の理由: コードと食い違う本文が残り、検索にも出る。

## Consequences

- Positive: 終わった計画の古い説明が、少しずつ無くなる。
- Negative: 計画を 1 つ消すたびに、対応表を作って確かめる手間がかかる。
- Negative: ADR や runbook に移した事実を守るのは、条件 2 の、開いて確かめることだけである。
- Negative: 採択済みの ADR から計画への link は直せない。その計画を消すと切れるので、表で引く。
- Neutral: この ADR は何も消さない。最初は disk-gc の計画で試す(issue #896)。

## Reversal

表の commit から計画を戻し、この ADR を新しい ADR で置き換える。

## Consistency with other decision records

- ADR-0092 (D4): 変えない。計画は手で書く記録のままで、終わった後の扱いだけを決める。
- ADR-0093: 変えない。文面を読むテストは足さない。
- ADR-0051: 変えない。
- 採択の前に、全部の記録を `docs/plan`、`../plan/`、`done(`、「終わった計画」で検索した。計画への link を持つ記録はあるが、終わった計画を残すと決めた記録は無く、矛盾は無い。

## Decision (2026-12-29)

- [x] Accept (A 案) / [ ] Accept with changes / [ ] Reject / [ ] Defer
- 決定者と日付: Hiroto N.(@hironow)、2026-12-29 19:14 JST。Claude Code が要点を示して採用を勧め、採用として記録して `main` に入れてよいかを聞いた。所有者は「yes」と答えた。この欄は、[裁定の記録](https://github.com/hironow/dotfiles/issues/896#issuecomment-8182143794)から Claude Code が代わりに書いた。
- 次にすること: 先に core/shell gate を CI で走らせる([issue #892](https://github.com/hironow/dotfiles/issues/892))。その後で、D1 の条件を満たしてから `docs/plan/disk-gc-job-guard.md` を消し、表に足す。
