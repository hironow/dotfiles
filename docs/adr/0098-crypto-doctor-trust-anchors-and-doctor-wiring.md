# ADR 0098 — crypto-doctor は repo が信頼する署名鍵を記録から出し、ずれは CI の repo-lint で見て、`just doctor` には WARN をそのまま数えて入る

- **id**: ADR-0098
- **title**: crypto-doctor は repo が信頼する署名鍵を記録から出し、ずれは CI の repo-lint で見て、`just doctor` には WARN をそのまま数えて入る
- **status**: Proposed
- **date**: 2026-11-30
- **decided-date**: —
- **decision-maker**: Hiroto N.(所有者)
- **decision-maker-contact**: @hironow
- **author**: Claude Code(owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [ADR-0097](0097-crypto-doctor-read-only-rsa-and-quantum-diagnosis.md)(D8 が段 3 で決めるとしたもの)、[ADR-0066](0066-doctor-warns-only-what-needs-action.md)(WARN は手を動かすべきこと、ERR でだけ exit 1)、[ADR-0065](0065-kernel-cve-is-evidence-only.md)(kernel-doctor の所見は WARN 止まり。本記録はこれを crypto-doctor には当てない)、[ADR-0093](0093-tests-check-code-not-file-text.md)(file の決まりは lint の規則にする)、[ADR-0001](0001-devcontainer-debian-features.md) と [ADR-0068](0068-pin-the-dev-container-mise.md)(repo が固定している鍵)
- **consultation-trace**: ADR-0097 の採択(所有者、2026-11-30 02:26 JST「OKです。推奨で進めよう」)のあとの段 3。計画は `private/tmp/crypto/plan-p3.md`(独立したレビュー 3 回で計 11 件、すべて採用)。承認は、この記録を足す [PR #724](https://github.com/hironow/dotfiles/pull/724) で行う。

## やさしい説明

この repo は、自分では鍵を持たない部品を、配る側の「署名」を確かめて取り込んでいる。
mise、gcloud、Claude Code、AWS CLI と、GitHub の merge の commit がそうである。
その署名の鍵は、5 本とも RSA だった。
RSA が破られると、偽の部品に本物の署名を付けられる。
この記録は、その 5 本を crypto-doctor に一覧として出させることと、一覧と repo の中身がずれないよう CI で見張ることを決める。
あわせて、`just doctor` の中で crypto-doctor の結果をどう数えるかを決める。

## Context

- ADR-0097 D8 は、段 3 で repo の中身を扱い、`just doctor` への組み込みで crypto-doctor の WARN が終了コードをどう変えるかを決めて記録する、とした。
- repo が署名で信頼している鍵(2026-11-30、公開鍵を一時の GNUPGHOME で読んで確かめた):
    - Google Cloud の apt(`35BAA0B3…DC6315A3`): RSA 2048、期限なし。`.devcontainer/features/dotfiles-tools/install.sh` で固定(ADR-0001)。
    - mise の release(`24853EC9…7413A06D`): RSA 4096、期限 2028-01-02。dev container の tarball の `SHASUMS256.asc` と、Cursor の環境の apt の `signed-by` で使う。tarball の SHA256 は署名した SHASUMS から取るので、署名が破れると SHA256 も信用できない(ADR-0068)。
    - Claude Code の apt(`31DDDE24…1A7ECACE`): RSA 4096、期限なし(2026-03-30 作成)。
    - AWS CLI(`FB5DB77F…4672475C`): RSA 4096、期限 2027-07-01。`docs/cli-tools.md` が手で確かめる手順を書く。
    - GitHub web-flow(`968479A1…BB952194`): RSA 4096、期限なし。squash merge の commit に GitHub が署名する。repo では固定していない。
- repo に tracked な鍵の file は無く、`tofu/` に Cloud KMS の algorithm の指定も無い(`tofu/tailnet` の state は passphrase と aes_gcm の共通鍵)。
- 計画の段階で、実行時に checkout を読む `--repo` を考えた。独立したレビューで、次の問題が見つかった。
    - 16 KiB しか読まない。
    - `git ls-files` が checkout の `core.fsmonitor`(file の変更を見張る仕組み。hook の実行や daemon の起動)を動かしうる。
    - 隠し directory と global の ignore のせいで、鍵の固定を数え漏らした(`rg` が `.devcontainer/` と `.cursor/` を飛ばした)。
    - repo-lint の loader(file を読み込む部分)は、glob(file 名の pattern)が submodule の gitlink(submodule を指す index の項目)に当たると、読もうとして全体が止まる。
- `scripts/doctor.sh` は子の doctor の行を OK/WARN/ERR/INFO で数え、ERR があれば exit 1、WARN は数えるだけである(ADR-0066 D6)。ca-doctor は、`--summary` を知らない古い binary の `ERR ca-arguments` を WARN `ca-build` に替える。

## Decision

（Proposed。確定後にAcceptedのMUST/SHALL、Rejectedの理由、またはDeferredの再検討条件を記述。）

### 提案する内容(A 案。採択されたら D1〜D5 を MUST とする)

1. **D1 信頼の起点の記録。** `tools/crypto-doctor/internal/doctor/baseline.json` の `anchors` に、repo が固定する、または信頼する vendor の署名鍵を置く(MUST)。各行には次のものを書き、欠けた行は parse で拒む。見直しは、tool の基準データと同じ期限で行う。
    - 何を守るか(道ごとに、二重の守りの有無を含む)
    - 40 桁の指紋、型と bit 数、期限
    - 出典の URL と確認日
    - 固定している file(固定していないものは空)
2. **D2 doctor の出し方。** 記録の鍵は vendor の鍵なので INFO にする(MUST)。「RSA だけが破られた場合」と「量子計算機に対して」の判定、守るもの、固定している file、鍵の期限(過ぎていればそう書く)を出す。crypto-doctor は、鍵の一覧のために checkout を読まず、`git` を動かさない(MUST NOT)。D4 の `--source` の照合で、自身の source の file を読むことは除く。範囲の注意書きには、記録に入れていない信頼の経路(uv の Sigstore の attestation、macOS の AWS CLI の Apple の公証)を書く(MUST)。
3. **D3 ずれは CI の repo-lint で見る。** 新しい規則 `crypto-anchors` が次の 2 つを確かめる(MUST)。
    - (a) 記録した各鍵の指紋が、記録した各 file にあること。
    - (b) tracked な file 全部から、`tests/` の下、test data(`testdata/`)、`*_test.go`、`*.jsonl`、`docs/adr/`、`docs/changelogs.md`、記録そのものを除いた範囲にある 40 桁の大文字の 16 進が、すべて記録にあり、その file が記録の固定している file に載っていること。
    - repo-lint の loader は、glob が submodule の gitlink(mode 160000)、または index にあって worktree に無い file に当たったら、読まずに飛ばす(MUST)。
4. **D4 `just doctor` への組み込み。** `scripts/doctor.sh` は `output/crypto-doctor/crypto-doctor --source tools/crypto-doctor --summary` を呼び、4 種の level を ca-doctor と同じ規則で数える(MUST)。
    - build が無いとき、`--summary` か `--source` を知らない古い binary が `ERR crypto-arguments` を 1 行だけ出して exit 2 で終わったとき、binary の source が checkout と合わないとき(crypto-doctor 自身が出す)は、WARN `crypto-build` にする。
    - crypto-doctor の WARN(自分の RSA の鍵、`~/.ssh/config` を書けば直る鍵交換、記録の見直し期限切れ)は、手を動かすべきことなので、doctor の WARN としてそのまま数える(ADR-0066 D1)。doctor が exit 1 になるのは ERR のときだけで、これは変えない(ADR-0066 D6)。crypto-doctor が ERR を出すのは、自身が動けないときだけである(ADR-0097 D3)。
5. **D5 `--summary`。** OK、WARN、ERR の行はそのまま全部出す(MUST)。同じ name の INFO が 2 行以上あるときだけ、1 行にまとめ、件数と `just crypto-doctor` で全部を見られることを書く。前提の行は最初に置き、INFO が 1 行だけの name(前提の行、範囲の注意書きなど)は文を変えない。

## Options Considered

| 案 | 利点 | 費用・危険 | 結果 |
| --- | --- | --- | --- |
| A: 記録から出し、ずれは CI の repo-lint で見る(D1〜D5) | crypto-doctor は機体だけを読み、`git` を動かさない。repo-lint は file を全部読み、どの機体にも同じ repo が入るので CI の 1 回で足りる | 鍵の型と期限は人が確かめて記録する。期限切れは WARN で出るが、更新は自動ではない | 提案 |
| B: 実行時に checkout を読む `--repo` | 記録が無くても、その場の repo を見られる | 16 KiB の上限、`core.fsmonitor` で hook が動く危険、ignore で数え漏らす。どの機体でも同じ結果を、機体ごとに出すことになる | 却下(読み取り専用と網羅の両方を損なう) |
| C: vendor の鍵を WARN にする | 目立つ | operator には置き換えられず、WARN が消えない(ADR-0066 D1、ADR-0097 D3 に反する) | 却下 |
| D: 鍵を実行時に取りに行き、型を確かめる | 記録が古くならない | 既定で network を使う(ADR-0097 D5 に反する)。取得先の改ざんも防げない | 却下 |
| E: crypto-doctor の WARN を、doctor で INFO に落とす(kernel-doctor の上限と同じ形) | `just doctor` の WARN が減る | 自分の RSA の鍵のように、今直せることが目立たなくなる。kernel は repo の外でしか直せないが、crypto の WARN は operator が直せる | 却下 |

## Consequences

- **Positive**:
    - repo が信頼している署名鍵 5 本(すべて RSA)と、それぞれが守っているものが、各機体の doctor に出る。
    - 鍵を新しく固定すると、記録を足すまで CI が落ちるので、一覧から漏れない。拡張子の無い file(`justfile`、`Dockerfile` など)でも同じ。
    - crypto-doctor は `git` を動かさないので、checkout の hook が動く危険が無い。
    - 古い binary や build の無い機体で、`just doctor` が exit 1 にならない。
- **Negative**:
    - 鍵の型と期限は、人が一次情報を読んで記録する。見直しの期限(2027-02-28)を過ぎると WARN が出て、更新するまで消えない。
    - 規則 (b) は、40 桁の大文字の 16 進を鍵の指紋とみなす。鍵でない同じ形の値を範囲の中に足すと、記録するか、範囲から外すまで CI が落ちる。
    - GitHub の web-flow の鍵は repo で固定していないので、GitHub が鍵を替えても規則は気づかない(見直しで確かめる)。
    - Sigstore(`gh attestation verify`、dev container の uv)の鍵と、macOS の AWS CLI を守る Apple の公証(Team ID)は、型を確かめていないので、まだ記録に入れていない。範囲の注意書きにそう書く。
- **Neutral**:
    - `scripts/doctor.sh` の組み込みは、ca-doctor と同じ形で、テストも同じ作り(`tests/unit/test_doctor_crypto.py`)である。
    - repo-lint の loader の直し(gitlink と、index にあって worktree から消した file を飛ばす)は、ほかの glob の規則にも同じく効く。
    - crypto-doctor が埋め込んで照合する `go.mod`、`go.sum`、`internal/doctor/*.json` は、ca-doctor と同じく `.gitattributes` で LF に固定する。CRLF の Windows の checkout で、source の照合が常に食い違わないためである。

## 反転記録 (Reversal)

none

## 他の決定記録との整合

起票時に、`docs/adr/` の 96 件の見出しと status を一覧にした(PDR は無い)。doctor、WARN、鍵、署名、repo-lint の語で候補を絞り、本文を読んで 5 つの分類で比べた。読んだのは ADR-0097 の全文、0066 と 0065 の Decision、0093 と 0092 の Decision、0001 と 0068 の Context と Decision である。

- ADR-0097 D8 は、段 3 で決めて記録するとした。本記録がそれである(関係は補足で、置き換えではない)。
- ADR-0066 D1 と D6 には従う。WARN は手を動かすべきことで、exit 1 は ERR のときだけである。
- ADR-0065 D4(kernel の所見は WARN 止まり)は kernel-doctor についての決定で、本記録はそれを crypto-doctor に広げない。理由は案 E に書いた。
- ADR-0093 D2(file の決まりは lint の規則)には、規則 `crypto-anchors` で従う。
- ADR-0001 と ADR-0068 の鍵の固定は変えない。記録するだけである。
- 矛盾、重複、誤読、関係の誤り、関係の種類の誤りは見つからなかった。

## 決定（記入待ち）

- [ ] A 案で Accept / [ ] 修正のうえ Accept(修正点: ____) / [ ] Reject(理由: ____) / [ ] Deferred
- 決定者・日付:
- A 案 Accept 時のアクション: status を Accepted にし、decided-date を入れ、decision-queue の行を決定ログに移し、README の索引と決定変更ログを更新する。段 3 の PR を merge し、段 4(Windows の証明書 store と WSL)に進む。
- B〜E 案で Accept 時のアクション: 選んだ案に合わせて D1〜D5 と実装を作り直し、段 3 の PR を閉じて出し直す。
- 修正 Accept 時のアクション: 修正点を D1〜D5 に反映し、それに合わせて実装を直してから merge する。
- Reject 時のアクション: 段 3 の PR を閉じる。crypto-doctor は段 2 までの形で残す。
- Deferred 時のアクション: 再検討の条件と期限を記入し、段 3 の PR を draft に戻す。
