# ADR 0100 — provable glossary のある repo では、隠れた状態を探して core/shell の分離を glossary に照らして確かめ、glossary をなぞるコメントは消す

- **id**: ADR-0100
- **title**: provable glossary のある repo では、隠れた状態を探して core/shell の分離を glossary に照らして確かめ、glossary をなぞるコメントは消す
- **status**: Accepted
- **date**: 2026-12-02
- **decided-date**: 2026-12-02
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code(owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**:
    - [ADR-0092](0092-generated-docs-code-as-spec-provable-glossary.md): この記録が補う。D2 は「コードが仕様」、D5 は「コードは glossary の mapping」。
    - [ADR-0080](0080-established-terms-not-private-ones.md): 用語の選び方。
    - [ADR-0091](0091-review-against-requirements-three-rounds.md): 計画のレビュー。
    - [ADR-0093](0093-tests-check-code-not-file-text.md): Markdown の文面はテストしない。
- **consultation-trace**: 所有者の依頼(2026-12-02 00:47 JST、このセッションのチャット)。計画は `private/tmp/glossary-rules/plan.md`。独立したレビュー(Codex)を 3 回行い、指摘 9 件はすべて確かめて採った。規則は [PR #731](https://github.com/hironow/dotfiles/pull/731) で入り、所有者は merge の後にチャットで承認した(下の「決定」)。

## やさしい説明

provable glossary(証明可能な用語集)は、業務の言葉とその決まりを、機械で確かめられる形で持つ。
コードはその言葉で名前を付ける。
ところが、コードには用語集に載っていない「状態」が紛れ込む。
たとえば、「この flag が立っていて、この日時が空なら、実はまだ仮の予約」といった状態である。
これを隠れた状態(hidden state)と呼ぶ。

この記録は、用語集のある repo でコードを変えるときに、次のことを agent にさせると決める。

- 最近の commit とコードから、隠れた状態を探す。
- 業務の判断が core に集まっているか(shell に漏れていないか)を、用語集に照らして確かめる。
- 用語集を直すか、用語集に合わせてコードを refactor するか、その両方を行う。
- 用語集の中身をなぞるコメントは消す。用語集だけを最新の正(SSOT)にするためである。

業務の決まりが core の 1 か所にあれば、初めて読む人は用語集から core に辿り着ける。
機能を足すときも、core の関数か adapter を足すだけで済む。

## Context

- 所有者の依頼(2026-12-02 00:47 JST)、原文:「少しルートエージェントの指示を変更もしくは更新追加したいです。内容としては、証明可能な用語集が整っているコードベースにおいては、それまでの最新の追加コミットや既存のコードの中にある隠れた状態を探索すること、そして他のルートエージェントの規約であるコアとシェルを分離するということが証明可能な用語集ベースでうまくいっているかという点に従って証明可能な用語集を更新、もしくはそれに基づいてリファクタリングを進めるといった作業をしてほしいです。加えて、この対応を進めるにあたっては、既存のコードベースの中にある証明可能な用語集のようなコメントだったり、それに類するコメントは極めて邪魔になるので、除去をしていくことが必須となります。この点においては、TD ファーストの理念に従い、証明可能な用語集を最新の SSOT にしつつ、コードが仕様や規約であるという原則を常に守り続けるルールとなるわけです。そして、コアとシェルが分離していることによる拡張容易性や初めてコードを見る人の把握容易性を十分に保つことができるのです。前述のことをルートエージェントの指示として付け加えたいです。すでにたくさんの部分で同じようなことが言われているのであれば、それらを少しずつ更新して結びつけておきましょう。」
- 「TD ファースト」は TDD(Red → Green → Refactor)と読んだ。構造の変更を分けて先に commit する Tidy First も、すでに root の規則なので併せて結びつけた。
- 今の規則:
    - hub の「Design」は、core は pure で、外には port を通ると決めている。
    - hub の「Documentation rules」と ADR-0092 は、コードが仕様で、業務の用語は provable glossary が定義し、コードはその mapping だと決めている。
    - どちらも、「隠れた状態を探すこと」「core/shell の分離を用語集に照らして確かめること」「用語集をなぞるコメントを消すこと」は言っていない。
- provable-glossary skill は、コードとの対応を anchor(file と、その file に必ず現れる文字列)で持つ。negative anchor(`!path#text`)は、その文字列が無い間だけ通る。starting point B と C は、用語集を `glossary/` に置き、既存のコードを変えない。
- hub の常時読み込みの規則は、`just instruction-budget` で 40 件までと決まっている。この変更の前は 34 件だった。

## Decision

次の D1〜D6 を、必須事項(MUST)として採択する(2026-12-02)。

1. **D1 隠れた状態を探す。** provable glossary のある repo でコードを変えるとき、agent は、用語集が最後に変わった commit から HEAD までの commit と、その commit と今の作業が触るコードから、隠れた状態を探す(MUST)。隠れた状態とは、業務の判断を変えるのに用語集に名前の無い状態を指す。repo 全体を見るのは、人が頼んだときと、用語集を入れた直後だけにする。業務の判断を変えない技術の状態(結果を使い回すだけの cache、connection pool、retry の回数)は、用語集の対象にしない。
2. **D2 業務の判断がどこで下されるかを確かめる。**
    - shell は、自分では業務の判断を下さない(MUST)。下していたら、そのコードを core に移す。
    - shell が core の判断に従って port を呼び分けるのは、正しい形として残す。
    - core は、呼び出しをまたいで書き換える自分の状態を持たない(MUST)。引数で受け取る値と、1 回の呼び出しの中で作って捨てる値は、構わない。
    - 規則・判断・状態遷移の用語の anchor は、core を指す(MUST)。データや entity の用語の anchor は、保存の形を指してよい。negative anchor は、skill のとおり、その処理が加わるはずの file を指す。
3. **D3 用語集を直す、コードを refactor する、またはその両方を行う。**
    - コードが用語集に合っていれば、用語集を直すだけで終えてよい。
    - 見つけた状態と規則は、先に用語集に入れる(MUST)。業務が決めていない点は open question にし、推測で埋めない(MUST NOT)。
    - 振る舞いを変えない refactor は、今の振る舞いを固定するテストを先に用意し、structural commit で行う(MUST)。
    - 振る舞いを変える修正は、Red → Green で、structural commit の後に、別の `feat` または `fix` の commit にする(MUST)。
    - rename は、人が決めるまでしない。
4. **D4 用語集をなぞるコメントを消す。**
    - 用語集の外のコードから、業務の用語、規則、状態、不変条件を定義したり説明したりするコメントを消す(MUST)。
    - 消す前に、その内容が用語集にあることを確かめる。無ければ、先に足す(MUST)。
    - ほかの規則が求めるコメントは残す。Rust の `// SAFETY:`、lint や型の抑制の横の理由、生成物・license・vendored の目印である。
    - コードでは示せない技術上の理由を書いたコメントも残す。
    - anchor はコードを指し、コメントを指さない(MUST)。コメントを指す anchor は、消す前に、その用語を実装するコードへ付け替える。実装が無ければ、skill のとおり anchor を外し、定義にそう書く。
    - 消す作業は structural commit(`refactor:`)にする。
5. **D5 入れる場所。** 新しい spoke は作らない。今ある箇所を更新して結びつける。
    - hub「Design」に 1 項目を足す(budget 34 → 35)。
    - hub「Documentation rules」の「Code is the spec」に、用語集が SSOT であることとコメントの除去を足す。
    - hub の表で、`core-shell-ports.md` の行の trigger に「provable glossary のある repo でコードを変えるとき」を足す。
    - `core-shell-ports.md` に節「Check the split against the provable glossary」を足す(D1〜D3)。
    - `naming.md` に D4 を足す。
    - `docs-discipline.md` と `tdd-workflow.md` から、上の 2 つにリンクする。
6. **D6 機械の check は足さない。** コメントが業務の説明かどうかは、機械では決められない。lint 規則は作らない。

## Options Considered

| 案 | 利点 | 費用・危険 | 結果 |
| --- | --- | --- | --- |
| A: 今ある hub と spoke を更新して結びつける(D1〜D6) | 依頼の「少しずつ更新して結びつける」に合う。hub の増加は 1 件 | spoke の文章が増える | 採択(2026-12-02、所有者) |
| B: 新しい spoke(`glossary-maintenance.md` など)を作る | 1 か所にまとまる | core/shell と命名の規則が 2 か所に分かれ、同じことを 2 度書く。hub の表の行が増える | 却下 |
| C: 作業のたびに repo 全体の隠れた状態を探す | 漏れが少ない | 小さな変更でも作業が repo の大きさに比例して増える | 却下(全体は、人が頼んだときと、用語集を入れた直後だけ) |
| D: 用語集をなぞるコメントを lint 規則で見つける | 機械で止められる | 業務の説明か技術の理由かを、機械では区別できない。誤検出で、残すべきコメントまで消させる | 却下(D6) |
| E: 業務の判断に関わらない技術の状態も、用語集に入れる | 隠れた状態を一切見逃さない | 確立した技術用語は用語集に入れないという規則(ADR-0092 の所有者の裁定、naming.md)に反する | 却下 |

## Consequences

- **Positive**:
    - 用語集が、業務の言葉と規則の唯一の正になる。コメントとの食い違いが起きない。
    - 業務の判断が core に集まり、初めて読む人は用語集から core に辿り着ける。機能を足すときは、core の関数か adapter を足せばよい。
    - 隠れた状態が、変更のたびに用語集の言葉になるか、open question になる。
- **Negative**:
    - 用語集のある repo では、コードを変えるたびに、最近の commit を読む作業が増える。
    - コメントを消す前に、内容を用語集に移す作業が要る。
    - 「業務の判断」かどうかの見極めは、agent の判断に頼る。D6 のとおり、機械の check は無い。
- **Neutral**:
    - provable-glossary skill そのもの(別の repo)は変えない。skill の導入(B、C)はコードを変えず、この記録の作業はその後に行う。
    - 規則は Markdown なので、文面のテストは足さない(ADR-0093)。hub の件数は `just instruction-budget` が見る。

## 他の決定記録との整合

- ADR-0092: D2 と D5 を補う。矛盾しない。D5 の「code anchor」に、「anchor はコメントを指さない」を足す。
- ADR-0080: 新しい用語を作らない。hidden state、single source of truth、anchor は、確立した用語か skill の用語である。
- ADR-0093: Markdown の文面のテストは足さない。
- ADR-0091: 計画のレビューを 3 回で終えた。
- ADR-0088、ADR-0089(CI)と、ADR-0083〜0085(git hook)には触れない。
- 見つけた不整合: なし。

## 決定(2026-12-02)

- [x] A 案で Accept / [ ] 修正のうえ Accept / [ ] Reject / [ ] Deferred
- 決定者・日付: Hiroto N.(@hironow)、2026-12-02 03:19 JST。規則を入れた #731、hub を整理した #732、repo の `AGENTS.md` を直した #733 が merge され、`just sync-agents all` で各 home に配られた後、承認を求めた Claude に、所有者がチャットで「acceptします」と書いた。決定欄は、この裁定(この記録を Accepted にする PR の説明に引用)に基づいて代理で記入した。
- 採択時に行ったこと: status を Accepted にし、decided-date を入れ、decision-queue の行を決定ログに移し、README の索引と決定変更ログを更新した。採択時の他の決定記録との整合: #732(hub の整理)と #733(repo の `AGENTS.md`)は、この記録の規則に触れていない。不整合はない。
