# 0106. リポジトリの独自ツールを、やさしいものから順に Go へ移す

- **ID:** ADR-0106
- **Title:** リポジトリの独自ツールを、やさしいものから順に Go へ移す
- **Status:** Accepted
- **Date:** 2026-12-23
- **Deadline:** 2027-01-15
- **Decided-date:** 2026-12-23
- **Decision-maker:** Hiroto N.
- **Decision-maker-contact:** @hironow
- **Author:** Claude Code (owner session)
- **Author-contact:** @hironow
- **Supersedes:** [0052](0052-renew-global-agent-instructions.md) の一部(D1 のうち、このリポジトリの中だけで使うツールの配り方。D2 のうち、このリポジトリの独自ツールを Python のまま残すこと)
- **Superseded-by:** none
- **Related:** [0061](0061-version-generator-in-go.md)、[0083](0083-git-hooks-run-no-whole-repository-check.md)、[0085](0085-slim-prek-hooks-to-check-only-guards.md)、[0092](0092-generated-docs-code-as-spec-provable-glossary.md)、[0093](0093-tests-check-code-not-file-text.md)、[0105](0105-dotfiles-lands-changes-through-a-commit-queue.md)、[計画](../plan/go-cli-migration.md)
- **Consultation-trace:** 所有者の指示(2026-12-23、Claude Code の session。「Context」に引用)。相談は [PR #804](https://github.com/hironow/dotfiles/pull/804)、[所有者の裁定](https://github.com/hironow/dotfiles/pull/804#issuecomment-7982092613)

## やさしい説明

このリポジトリには、点検や設定のための自作の道具がたくさんある。
多くは Python と shell で書かれている。
これを、簡単なものから 1 つずつ Go に書き直す。
書き直したら、古いほうはその場で消す。
途中で止めても困らないように、いつも片方だけが動く形にする。

## Context

所有者の指示(2026-12-23):

> あなたの進めやすい進め方で GoCLI への移行をしてほしいです。その際、コアシェル分離証明可能な用語集ミューテーションスイープなど使えるスキルはふんだんに使ってくれて構いません。また、一気に全部を仕上げるのではなく、仕上げやすいところから仕上げていって、最終的に GoCLI にできることがいいと思います。また、GoCLI にやるにあたっては、GoC、Go、JSON や GoC、Go、YAML などのライブラリーも使うことを考えてください。

確かめた事実:

- 0052 の D2 は、既存の Python の規則を既存のコードのために残した。共通の指示も「既存の Python はそのまま」と書いている。独自ツールを Go に移すには、このリポジトリについての例外が要る。
- `scripts/` には、Python が 53 本、shell が 19 本、PowerShell が 9 本ある。Go の CLI は `tools/` にある。
- Go の CLI のうち 3 つ(`mise-versions`、`text-hygiene`、`repo-lint`)は、`go run` で動かす例外を 1 つずつ決めてきた(0061、0085、0093)。
- `repo-lint` の規則は値だけを受け取る純粋な関数で、TOML と YAML は yq で読む。

## Decision

次の項目は必須事項(MUST)とする。

- D1: このリポジトリの独自ツールを Go に移す。順番は、状態を持たない検査、外部を呼ぶ単独の道具、状態を持つまとまり、とする。対象、順番、移さないものは[計画](../plan/go-cli-migration.md)に書き、計画のほうを直していく。
- D2: リポジトリのファイルだけを見る検査は `tools/repo-lint` の規則にする。既存の Go の CLI と同じ対象なら、その CLI に足す。どちらでもないときだけ、新しい CLI を作る。
- D3: 1 件の移植は 1 本の変更で終える。同じ入力で古いほうと比べ、呼び出し元を切り替え、古いファイルとテストを消すところまで入れる。同じ仕事をする実装を main に 2 つ置かない。
- D4: 判定は純粋な core に、I/O は shell に置く。どちらも `scripts/cli_boundary.py` の一覧に載せ、core-shell-gate と mutation-sweep を通す。
- D5: 状態を持つまとまりは、移す前に provable glossary を作る。状態を持たない検査には作らない。
- D6: 依存は、JSON に `github.com/goccy/go-json`、CLI が自分で YAML を読み書きするときに `github.com/goccy/go-yaml` を使う。それ以外は、その PR に理由を書く。
- D7: このリポジトリの checkout の中だけで使うツールは、`go run` で動かしてよい。checkout の無い場所や、Go の無い場所で動くものは、これまでどおり OS と CPU ごとのバイナリで配る。
- D8: まだ移していない Python と shell には、今の規則(uv、ruff、ty、shellcheck)を使い続ける。

この決定は dotfiles だけのもの。共通の指示(`ROOT_AGENTS.md`)の「既存の Python はそのまま」は変えない。

## Options Considered

| 案 | 利点 | コスト・危険 |
| --- | --- | --- |
| **A) やさしいものから 1 件ずつ移す(本案)** | いつでも止められる。小さな移植で決まりを固めてから、難しいものに進める | 長い間、2 つの言語が混ざる |
| B) 1 度に全部移す | 混ざる期間が短い | 却下: 2 万行を超える変更を 1 度に確かめられない。所有者も「一気に全部を仕上げるのではなく」と書いた |
| C) 新しいものだけ Go にし、古いものは残す(今の決まり) | 手間が無い | 却下: 所有者の指示に合わない |
| D) 検査ごとに CLI を 1 つ作る | 1 つずつは小さい | 却下: module、recipe、gate の行が検査の数だけ増える。`repo-lint` に同じ仕組みがある |

## Consequences

- **Positive**:
    - ツールの言語と検査の仕方が 1 つにそろう。
    - 判定が core に集まり、テストが判定の間違いに気づくことを mutation-sweep で確かめられる。
    - Windows の文字コードと、Python の版による違いが無くなる。
- **Negative**:
    - 移している間は、2 つの言語の決まりを両方守る。
    - Go は、cache が無いときの最初の 1 回が遅い。commit のたびに動くものは、移す前と後の速さを測る。
    - 段階 3 は、用語集とモデルを作る分だけ時間がかかる。
- **Neutral**:
    - `just` の recipe が入口であることは変わらない。移した検査の専用の recipe は、`just repo-lint` にまとまる分だけ減る。

## 反転記録 (Reversal)

- **置き換える決定**: 0052 の D1 と D2 の一部。ほかの部分は残る。
- **理由**: D1 の配り方は、checkout の中だけで使うツールについて 3 回例外を認めた。同じ理由の例外なので、1 つの決まりにする。D2 は、所有者が既存のツールも Go に移すと決めた。
- **影響**: 0061、0085、0093 が認めた 3 つの例外は、そのまま有効。

## ほかの決定記録との照合

0001〜0105(0046 は欠番)を、Python、Go、`go run`、`scripts/`、`repo-lint`、mutation、glossary で検索し、当たった記録を読んだ。PDR は無い。

| 記録 | 関係 |
| --- | --- |
| 0044 | Python の道具(uv、ruff、ty)の決まり。残っている Python に続けて使う(D8) |
| 0052 | 上の「反転記録」のとおり、一部を置き換える |
| 0061 | TOML を自作の読み取り器で読む決定は `mise-versions` だけのもの。変えない |
| 0083、0085 | hook の中身と数は変えない。hook が呼ぶ検査を移すときも、同じ場所で同じことをする |
| 0092 | 用語集を、ドメインの言葉の正本にする。D5 はその使いどころを決める |
| 0093 | ファイルについての決まりは lint の規則にする。D2 はこれに沿う |
| 0105 | commit queue が効いた後は、400 行か 20 ファイルを超える commit に人の承認が要る。移植の commit は、これより小さく分ける |

## 決定（2026-12-23）

- [x] A 案で Accept / [ ] 修正のうえ Accept / [ ] Reject / [ ] Deferred
- 決定者・日付: Hiroto N.(@hironow)、2026-12-23 15:20 JST。Claude Code が採択を勧めて裁定を求め、所有者が「それでいい。」と答えた。この欄は、[裁定の記録](https://github.com/hironow/dotfiles/pull/804#issuecomment-7982092613)から Claude Code が代理で記入した。
- 次にすること: 計画の順に、1 件ずつ移す。0052 の状態の行は、この採択と一緒に直した。
