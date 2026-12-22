# 0105. dotfiles の変更は、PR の merge ではなく commit queue で main に入れる

- **ID:** ADR-0105
- **Title:** dotfiles の変更は、PR の merge ではなく commit queue で main に入れる
- **Status:** Accepted
- **Date:** 2026-12-22
- **Deadline:** 2027-01-15
- **Decided-date:** 2026-12-22
- **Decision-maker:** Hiroto N.
- **Decision-maker-contact:** @hironow
- **Author:** Claude Code (owner session)
- **Author-contact:** @hironow
- **Supersedes:** [0103](0103-use-merge-commits-for-dotfiles-pull-requests.md)(全部)。次の記録の一部: [0051](0051-adopt-decision-queue-for-new-records.md)(4 項)、[0078](0078-frontend-ci-under-two-minutes.md)(D6)、[0079](0079-dotfiles-follows-the-frontend-ci-guide.md)(D9)、[0084](0084-git-hooks-only-check.md)(D1、D2)、[0085](0085-slim-prek-hooks-to-check-only-guards.md)(D1)、[0088](0088-ci-speed-standard-for-every-language.md)(規則 1、D5)、[0089](0089-dev-container-tests-off-pull-requests.md)(D1 と例外の節)、[0104](0104-agents-keep-to-the-task-and-run-the-full-gate-once.md)(D5)。どの部分をどう置き換えるかは「ほかの決定記録との照合」に書く
- **Superseded-by:** none
- **Related:** [0083](0083-git-hooks-run-no-whole-repository-check.md)、[0093](0093-tests-check-code-not-file-text.md)、[TBD の道具 `tbd`](https://github.com/hironow/skills/tree/main/trunk-based-development)
- **Consultation-trace:** 所有者の指示(2026-12-22、Claude Code の session。「Context」に引用)。相談は [PR #796](https://github.com/hironow/dotfiles/pull/796)、[所有者の裁定](https://github.com/hironow/dotfiles/pull/796#issuecomment-7954165200)

## やさしい説明

いまは、変更ごとに pull request(PR、取り込みの依頼)を作り、検査が通ったら取り込む。
これからは、変更を列(commit queue)に並べると、機械が検査し、通ったものだけを main に入れる。
検査を通っていない変更は、管理者でも入れられない。
大事なファイルの変更と大きな変更は、これまでより厳しくなり、人が承認するまで入らない。

## Context

所有者の指示(2026-12-22):

> 戻すというよりかは、dotfiles/ リポ自体も TBD 開発リポに移行したいんだよね。それもあって途中経過だった
>
> この後 TBD のバージョンとしてリリースキャンディデート .3 が出るので、それを使ってdotfiles の TBD に移行しましょうか。

TBD は trunk-based development(全員が 1 本の main に、小さな変更を何度も入れる進め方)のこと。`tbd` は、それを GitHub で行う道具で、[hironow/skills](https://github.com/hironow/skills) が配る。

確かめた事実:

- main を守る ruleset(GitHub の保護の規則)には、2026-12-06 から、必須の検査が 1 つも無い。検査が終わる前でも merge できる。12-07 には実際に #767 がそうして入り、main が赤くなって、後の PR 2 本が同じ原因で落ちた。
- 2026-11-22 から 12-22 までに main へ入った変更は 115 件。
- いま merge の前に走る検査は、dev container のテストを除くと約 3 分、emulator のテストを含めて約 6 分で終わる。dev container のテストは 28〜38 分かかる。
- dev container のテストがこの 30 日に落ちたのは 9 回。7 回は本物の不具合で、どれも同じ commit で速い検査も落ちていた。2 回は外部からの取得の失敗だった。このテストだけが見つけた不具合は無い。
- PR 機能を止めると、過去の PR のページは 404 になる。`docs/` には PR への link が 69 本あり、そのうち 21 本は裁定のコメントを指す。

## Decision

次の項目は必須事項（MUST）とする。

### dotfiles について

- D1: main に入る変更は、すべて commit queue を通す。変更を `queue/<sha>` に push すると、必須の検査 `tbd-verify` がその commit を調べ、通ったときだけ、bot が main を同じ commit まで早送りする。PR は main に merge しない。直接の push も、管理者を含めて受け付けない。
- D2: `tbd-verify` は、いま PR で走る検査をすべて含む。減らすのは D3 の 1 つだけとする。変えたファイルで選ぶ検査(emulator、Podman GC)の選び方は、いまと同じにする。
- D3: dev container のテストは、main に入った後に走らせる。落ちたら issue を作り、直るまで queue を止める。自動では取り消さない。
- D4: 次の変更は、人の承認が無ければ入らない。
    - `.github/`、`.githooks/`、`.claude/`、`.tbd/`、`tofu/`、`tools/agent-hooks/`、`ROOT_AGENTS_hooks_*`、`hk.pkl` を変えるもの
    - 1 つの commit で 400 行か 20 ファイルを超えるもの。生成物、バイナリ、行を消しただけのファイルは数えない(`tbd` の数え方)
    - 例外は 1 つだけ。main に入った commit をそのまま打ち消す commit(revert)は、どのファイルでも承認なしで入る。壊れた main をすぐ戻すため
- D5: PR 機能は止めない。過去の裁定が読め、Dependabot の PR は「更新がある」という知らせとして残る。その中身は、queue から入れ直す。
- D6: 手元の hook は、いまの 9 つに、`tbd` の `commit-msg` と `pre-push` を足す。`pre-push` は、commit の規則と、main が赤くないかだけを調べる。全体の検査は回さず、作業ツリーのファイルも書き換えない。
- D7: 決定の相談と裁定は、公開の issue でも PR でもよい。queue の表には、その URL を書く。

### `tbd` を使う、すべてのリポジトリについて

- D8: `tbd` の `commit-msg` と `pre-push` は、使ってよい hook とする。それ以外の pre-push の検査は、これまでどおり置かない。
- D9: main に入る前の全部の検査は、commit queue が受け持つ。main に入った後に回してよいのは、そのリポジトリの決定記録が名前を挙げた検査だけとする。
- D10: エージェントは draft PR を作らず、終わった変更を queue に出す。

### 効力

- D11: この決定は、`tbd` を導入する変更が dotfiles の main に入った時から効く。それまでは、いまの PR の流れに従う。導入の変更は、dotfiles に merge する最後の PR とし、所有者が見て merge を決める。

## Options Considered

| 案 | 利点 | コスト・危険 |
| --- | --- | --- |
| **A) commit queue にする(本案)** | 検査を通った commit だけが、その番号のまま main に入る。待ち行列を機械がさばくので、PR の作成、更新、merge の手間が無くなる | 道具はまだ試用版。検査の書き方が変わる。承認の手間が増える(下の「Consequences」) |
| B) PR のまま、必須の検査を戻す | 変えるものが少ない。2026-11-23 の決定(0089)の形 | 変更が続くと、1 件ごとに branch を最新にして検査をやり直す。却下: 所有者は「戻すというよりかは」と、この案を選ばなかった |
| C) `tbd` の既定の形をそのまま使い、PR 機能も止める | 手を加えずに済む | 却下: 過去の PR への link 69 本が切れ、裁定の根拠が読めなくなる。Dependabot の PR と security 更新も止まる |
| D) GitHub の merge queue を使う | GitHub の機能だけで済む | 却下: 個人のアカウントでは使えない。organization への移行は、所有者が 2026-11-23 に却下している(0089) |
| E) A と同じだが、dev container のテストも queue の中で走らせる | 全部の検査が main の前に終わる | 却下: 1 件に 30 分以上かかる。その間に main が進むと、検査をやり直す。このテストだけが見つけた不具合は無いので、その手間に見合わない |

## Consequences

- **Positive**:
    - 検査を通っていない変更は、だれの操作でも main に入らない。
    - 検査した commit の番号が、そのまま main に残る。0103 が守ろうとしたことは保たれる。
    - main への変更が続いても、前の変更の検査は取り消されない。
- **Negative**:
    - 承認の手間が増える。上の 115 件に当てはめると、ファイルで承認が要るのは 26 件(23%)、大きさで要るのは 37 件(32%)、どちらかに当たるのは 53 件(46%)。大きさのほうは、小さく分ければ減る。承認を待つ間に main が進むと、承認もやり直しになる。
    - dev container のテストで本物の不具合が見つかると、だれかが直すか取り消すまで、main は壊れたままで、ほかの変更も入らない。
    - queue の検査は、出された commit の中の workflow で走る。検査そのものを弱める変更は、機械だけでは止めきれない。D4 の承認で守る。
    - エージェントは、所有者と同じ GitHub のアカウントを使っている。承認を人が書いたことは、Claude Code の hook と約束でしか守れない。
    - GitHub Actions が止まると、何も入らない。急ぐときは、所有者が ruleset を一時的に無効にする。
- **Neutral**:
    - 検査の中身と、9 つの hook は変わらない。
    - 過去の commit と PR は、そのまま残る。

## 導入の前に確かめること

GitHub の規則が思ったとおりに働くかは、説明だけでは分からない。公開の使い捨てのリポジトリで先に試し、次がすべて成り立ってから導入する。

- 検査を通っていない commit は、管理者の直接の push でも、PR の merge でも、手で作った検査結果でも、main に入らない。
- 検査を通った commit は、同じ番号のまま main に入る。
- 承認が要る変更は、どんな形で出しても、承認されるまで止まる。
- 入った後の検査が落ちると、queue が止まる。直すと、また動く。
- 下の「戻し方」で、元に戻せる。

## 戻し方

過去の PR は消えない。次の順で戻す。

1. 必須の検査を付けた ruleset を作り直し、`tbd` の ruleset を無効にする。
2. 作業する機体で、`tbd` の hook を外す(`git config --unset core.hooksPath`)。外さないと、`pre-push` が作業 branch への push を拒む。
3. 1 本の PR で、導入の後に queue から入れた設定の変更と、導入の変更を、新しい順に revert する。merge commit で入れる。
4. GitHub の残りの設定を、導入の前に控えたものに合わせる。
5. ほかの機体でも hook を外し、main と指示を取り込む。
6. この記録を置き換える、新しい決定記録を出す。

## 反転記録 (Reversal)

- **置き換える決定**: ADR-0103「dotfiles の PR は merge commit で取り込む」(全部)。
- **理由**: 0103 は、レビューと検査の対象になった commit の番号を main に残すために、merge commit を選んだ。commit queue は、検査した commit まで main を早送りするので、merge commit が無くても番号が残る。PR を main に merge しなくなるので、0103 が決める対象も無くなる。
- **影響**: これまでの merge commit はそのまま残る。これからの main の履歴は 1 本の線になる。

## ほかの決定記録との照合

0001〜0104(0046 は欠番)を、merge、PR、branch、hook、pre-push、必須の検査、draft、Dependabot、相談の場所で検索し、当たった記録を読んだ。PDR は無い。

| 記録 | 置き換える部分 | 残る部分 |
| --- | --- | --- |
| 0103 | 全部(D1) | — |
| 0051 | 4 項: 相談は PR で行う(D7)。Issues は導入のときに有効にする | 1〜3 項(queue の表、採択済みの記録を変えないこと) |
| 0078 | D6 の終わり: 集約の job を必須の検査にする。`tbd` を使うリポジトリでは `tbd-verify` が必須になり、集約の job はその中で見る(D9) | job を分けること、集約の job を 1 つ置くこと |
| 0079 | D9: 「Frontend CI」を必須の検査に登録する。必須は `tbd-verify` になり、「Frontend CI」はその中で見る(D2) | D1〜D8 |
| 0084 | D1 と D2: hook がしてよいことと、pre-push で検査しないこと。例外は `tbd` の 2 つだけ(D8) | hook はファイルを書き換えない |
| 0085 | D1: hook はちょうど 9 つで、push の hook は足さない(D6) | 9 つの中身と、D2〜D5 |
| 0088 | 規則 1 と D5: 全部の検査は main の前。merge queue か、PR の必須の検査で行う(D9) | 失敗を隠さない、速くするために検査を減らさない、という 2 つの規則と、時間の目標 |
| 0089 | D1 と例外の節: dev container のテストは、それを壊しうる PR でも走る(D3) | D2〜D5(検査の分け方と、数え漏れの検査) |
| 0104 | D5: draft PR で作業する(D10) | D1〜D4、D6。最後に全体の検査を 1 回回してから出すことも残る |

矛盾しないもの:

- 0083: hook は全体の検査、テスト、全体の型検査を走らせない。D6 はこれを守る。
- 0093: workflow についての決まりは、テストではなく lint の規則にする。導入のときに足す決まりも、そうする。

## 決定（2026-12-22）

- [x] A 案で Accept / [ ] 修正のうえ Accept / [ ] Reject / [ ] Deferred
- 決定者・日付: Hiroto N.(@hironow)、2026-12-22 23:11 JST。Claude Code が採択を勧めて裁定を求め、所有者が「では accept で。」と答えた。この欄は、[裁定の記録](https://github.com/hironow/dotfiles/pull/796#issuecomment-7954165200)から Claude Code が代理で記入した。
- 次にすること: 「導入の前に確かめること」がすべて成り立ったら、導入の PR を出す。その merge は、所有者が別に決める(D11)。上の表の記録の状態の行は、導入の変更の中で直す。
