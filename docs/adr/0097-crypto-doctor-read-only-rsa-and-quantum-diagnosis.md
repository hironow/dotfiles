# ADR 0097 — crypto-doctor は、RSA が破られた場合と量子計算機の影響を読み取り専用で診断し、置き換えを文章で提案する

- **id**: ADR-0097
- **title**: crypto-doctor は、RSA が破られた場合と量子計算機の影響を読み取り専用で診断し、置き換えを文章で提案する
- **status**: Accepted; partly superseded by [0102](0102-crypto-doctor-probes-named-hosts.md) (D5 の、接続先を固定の 3 host に限るところだけ。既定で network を使わないこと、`--probe` の 3 host、request を送らないことは維持)
- **date**: 2026-11-30
- **decided-date**: 2026-11-30
- **decision-maker**: Hiroto N.(所有者)
- **decision-maker-contact**: @hironow
- **author**: Claude Code(owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: [ADR-0102](0102-crypto-doctor-probes-named-hosts.md)(D5 の一部)
- **related**: [ADR-0066](0066-doctor-warns-only-what-needs-action.md)(WARN は手を動かすべきことだけ、未確認は OK にしない)、[ADR-0065](0065-kernel-cve-is-evidence-only.md)(doctor の所見は報告と助言、`just doctor` に入れるときの上限)、[ADR-0092](0092-generated-docs-code-as-spec-provable-glossary.md)(新しい手書きの文書を足さない)、[ADR-0093](0093-tests-check-code-not-file-text.md)(テストはコードの動きを確かめる)、[ADR-0021](0021-git-config-include-split.md)(`user.signingkey` は機体ごとの git config)、[ADR-0068](0068-pin-the-dev-container-mise.md) と [ADR-0001](0001-devcontainer-debian-features.md)(repo が固定している GnuPG の鍵。段 3 で読む)
- **consultation-trace**: 所有者の依頼(2026-11-30 00:52 JST、この Claude Code セッション)「RSAの暗号化手法が破られたと仮定したときに、このマシンやこのdotfiles以下を入れているPC(mac,win,linux,winのwslなど)で、その影響対象をread onlyでscanして、ECCや量子耐性のあるものに置き換えるための診断および提案ができるようにしたい」。計画への所有者の返事(01:01)「進めてください」、(01:13)「第2弾はstacked PRで進めてください」「adr はあなた自身でもレビューして問題なければapproveします」。依頼と指示の原文は [PR #723](https://github.com/hironow/dotfiles/pull/723) の説明に写した。承認はその PR で行う。2026-11-30 02:26 JST、所有者がこのセッションで、ADR-0097 の確認依頼(D1〜D8 を A 案として推奨)に「OKです。推奨で進めよう」と書き、A 案で採択した。この裁定も PR #723 の説明に写した。

## やさしい説明

この記録は、新しい診断の道具 `crypto-doctor` の作り方を決める。
道具は、パソコンにある「鍵」を一覧にする。
鍵とは、SSH での接続や、git の commit の署名に使う暗号の部品である。
そして、もし RSA という方式が破られたら、あるいは量子計算機ができたら、どの鍵が危うくなるか、何に替えればよいかを書き出す。
道具は読むだけで、鍵も設定も変えない。
大事な前提がある。
「RSA から ECC(楕円曲線暗号)に替えれば安全」とは限らない。
量子計算機は ECC も破れるからである。
そのため、道具は「RSA だけが破られた場合」と「量子計算機の場合」の 2 つの判定を、鍵ごとに出す。

## Context

- 所有者の依頼は上の consultation-trace のとおり。対象は、この Mac と、dotfiles を入れている macOS、Linux、Windows、WSL の機体である。
- 量子計算機に対しては、Shor のアルゴリズムが RSA の因数分解と ECC の離散対数(ECDSA、ECDH、Ed25519、X25519)の両方を解く。NIST の post-quantum(量子計算機への耐性)の標準は、ML-KEM(FIPS 203、鍵交換)、ML-DSA(FIPS 204、署名)、SLH-DSA(FIPS 205、署名)である。AES-256 と SHA-256 以上は、Grover のアルゴリズムで強さが下がるだけで、置き換えは要らない。
- 鍵交換と暗号化は、今通信を記録しておき、後で解く攻撃(harvest now, decrypt later)にさらされる。署名は、破れたあとでなければ偽造できない。
- 一次情報で確かめた tool の対応(2026-11-30):
    - OpenSSH 9.0(2022-04-08)は `sntrup761x25519-sha512@openssh.com` を既定にした。9.9(2024-09-19)は `mlkem768x25519-sha256` を足した。10.0(2025-04-09)はそれを既定にした。10.1(2025-10-06)は、post-quantum でない鍵交換に client が警告を出すようにした。出典は <https://www.openssh.org/releasenotes.html>。
    - OpenSSL 3.5.0(2025-04-08)は ML-KEM、ML-DSA、SLH-DSA を足し、TLS の既定の key share を X25519MLKEM768 と X25519 にした。出典は <https://github.com/openssl/openssl/blob/master/NEWS.md>。
    - Go 1.24 は `crypto/mlkem` を足し、`crypto/tls` で X25519MLKEM768 を既定で有効にした。出典は <https://go.dev/doc/go1.24>。
    - GnuPG 2.5.0(2024-07-05)は Kyber+ECC の鍵を実験として足し、2.5.1(2024-09-12)で FIPS 203 の最終版に合わせた。2.5 は開発系で、2.4 系にこの機能は無い。release notes に post-quantum の署名は無い。出典は <https://raw.githubusercontent.com/gpg/gnupg/master/NEWS>。
    - SSH と GnuPG には、今すぐ使える post-quantum の署名鍵が無い。
- この repo は、読み取り専用の doctor を前例として持つ。`tools/ca-doctor` と `tools/kernel-doctor` で、level は OK/WARN/ERR/INFO の 4 種である(`scripts/doctor.sh` は 4 種以外を不整合と数える)。
- ssh は、相手の server も持っている鍵交換のうち、client の一覧で最初のものを使う。`ssh -Q kex` の並びは好みの順ではない。この Mac(OpenSSH 10.5p1)では、`ssh -Q kex` の一覧は最も弱い `diffie-hellman-group1-sha1` から始まり、`ssh -F none -G localhost` の既定は `mlkem768x25519-sha256` から始まった(2026-11-30)。ssh は設定を `~/.ssh/config`、system の ssh_config の順に読み、`Include` はその場所に差し込み、項目ごとに最初に得た値を使う。
- 実機での測定では、`gpg --list-keys` を一覧のためだけに動かしても、GnuPG の home(`~/.gnupg`)を作り、keyboxd(GnuPG の鍵を扱う常駐の process)の socket と lock の file を作った(2026-11-30、一時の HOME で確認)。
- 段 1 は [PR #722](https://github.com/hironow/dotfiles/pull/722)。CI の Windows の job で、path の区切りの不具合が見つかり直した。

## Decision

A 案の次の D1〜D8 を、必須事項(MUST)として採択する(2026-11-30)。

1. **D1 範囲。** `tools/crypto-doctor`(Go、標準ライブラリと goccy/go-json)は、機体の鍵、設定、tool の能力を読み取り専用で洗い出し、資産ごとに「RSA だけが破られた場合」と「量子計算機に対して」の 2 つの判定と、置き換えの提案を出す(MUST)。提案は文章で出すだけで、実行しない(MUST NOT)。
2. **D2 前提の行。** 出力の最初の行は、ECC が量子計算機に耐えないこと、置き換え先(ML-KEM、ML-DSA、SLH-DSA と、その過渡期の hybrid(従来の方式と post-quantum の方式を組み合わせたもの))、AES-256 と SHA-256 以上は影響が無いこと、鍵交換と暗号化を先にすることを示す(MUST)。
3. **D3 level。** ADR-0066 に従う(MUST)。
    - WARN は、operator 自身のもので、今置き換えられ、置き換えれば消えるものだけに使う。自分の RSA の鍵、ssh が最初に提案する鍵交換が hybrid でないのに、その ssh が hybrid を持っていて `~/.ssh/config` を書けば直ること(file が無くても書けば直る)、基準データの見直し期限切れが、これに当たる。`Host` や `Match` の個別の block の設定は、その host だけのものなので INFO にする。
    - 他人の鍵、vendor や OS の鍵、置き換え先がまだ無いもの(post-quantum の署名)、tool の不足は INFO にする。
    - 判定は、ssh と同じ順(`~/.ssh/config`、system の ssh_config(Windows は `%ProgramData%\ssh\ssh_config`)、それぞれの `Include` の先、組み込みの既定)で最初に得た値に対して行う。
    - 確かめていないもの(その値より前にある、読めない file、場所の分からない system の ssh_config、directory に wildcard を含む `Include`、16 KiB より後ろ、ssh が無い機体)は OK にしない。`Include` の wildcard は ssh と同じく、先頭が `.` の名前と directory には当たらない。読めなかった file は `~` と error の種類だけで示し、OS の絶対 path を出さない。
    - ERR は、doctor 自身が動けないとき(引数の誤り、home が分からない)だけに使う。
4. **D4 読み取り専用。** 次のことを守り、それぞれをテストで確かめる(MUST)。テストは、秘密の目印、実行の前後の file の木の比較、偽の command による記録を使う。
    - 機体を読む口(port)は、書き込み、削除、rename、network の method を持たない。
    - private key は先頭の 64 byte(見出し)だけを読む。鍵の中身は出力しない。
    - 外部 command は、固定の表(enum)にあるものと、公開鍵の keyring を読むための固定の 2 つの引数列(`gpg --batch --no-auto-check-trustdb --no-permission-warning --list-keys --with-colons` と `gpgconf --kill all`)だけを、固定の環境(`GOTOOLCHAIN=local`、`LC_ALL=C`)で、時間と出力の上限を付けて動かす。
    - `gpg` は本物の `~/.gnupg` では動かさない。公開鍵の keyring の file を一時の directory に写し、そこで動かして消す。秘密鍵は写さない。
5. **D5 network。** 既定では network を使わない(MUST NOT)。`--probe` を付けたときだけ、別の port を通して、固定の host(`github.com`、`raw.githubusercontent.com`、`storage.googleapis.com`)に TLS の handshake(接続の最初の、鍵を決めるやりとり)を 1 回ずつ行う。request は送らない(MUST)。
6. **D6 基準データ。**
    - どの release がどの post-quantum の機能を足したかは、一次情報の URL と確認日を持つ埋め込みのデータ(`internal/doctor/baseline.json`)に置く(MUST)。
    - データの `reviewBy` を過ぎたら WARN にする(MUST)。
    - tool が答えられるものは、版の表より問い合わせを優先する(MUST)。ssh は `ssh -F none -G localhost`(設定 file を読まず、接続もせず、組み込みの既定を好みの順に出す)で既定の順を、`ssh -Q kex` で対応する一覧を取る。`openssl list -kem-algorithms` もこれに当たる。
7. **D7 文書。** 使い方と仕組みは `crypto-doctor --help`(コードの中)に置き、新しい手書きの runbook を足さない(MUST、ADR-0092 D3)。
8. **D8 段。** 各段は別の PR にする(MUST)。
    - 段 1 は SSH と GnuPG。
    - 段 2 は、tool の能力、`ssh_config` の `KexAlgorithms`、`--probe`、基準データ。
    - 段 3 は、repo の中身(Cloud KMS の algorithm、固定している GnuPG の鍵、CI の署名)と、`just doctor` への組み込み。
    - 段 4 は、Windows の証明書 store と WSL。
    - `just doctor` への組み込みで、crypto-doctor の WARN が `just doctor` の終了コードをどう変えるか(ADR-0065 D4 のように `scripts/doctor.sh` の側で上限を掛けるか)は、段 3 で決めて記録する。

## Options Considered

| 案 | 利点 | 費用・危険 | 結果 |
| --- | --- | --- | --- |
| A: 読み取り専用で診断し、2 つの判定と置き換えを文章で出す(D1〜D8) | 依頼のとおり read only。誤った安心(ECC なら安全)を与えない。機体を壊さない | 置き換えは人が行う。署名は置き換え先が無く、INFO のまま残る | 採択(2026-11-30) |
| B: 置き換えまで自動で行う(鍵の生成、設定の書き換え) | 手間が減る | 依頼は read only。鍵を替えると、GitHub、サーバーの `authorized_keys`、署名の検証側にも登録が要り、取り返しがつかない | 却下(依頼に反し、元に戻せない) |
| C: 「RSA を ECC に替える」だけを提案する | 単純 | 量子計算機に対しては ECC も破られるので、誤った安心を与える | 却下(事実に反する) |
| D: 版の表だけで判定する | 実装が小さい | 表が古くなる。OS が手を入れた版(Apple や distro の patch)の能力と既定は、版の数字だけでは分からない | 却下(問い合わせを優先し、表は補助にする) |
| E: TLS の probe を既定にする | 何も付けずに全体が分かる | 依頼は機体の中を読むことで、外部の server への接続は既定では含まない。結果は相手の server の設定で変わり、機体の状態ではない | 却下(`--probe` を付けたときだけにする) |
| F: 外部の汎用の暗号資産スキャナを入れる | 対象が広い | 依存が増える(標準ライブラリを優先する規則)。その tool 自身の供給網の危険がある。level と期限の作法が既存の doctor と合わない | 却下 |

## Consequences

- **Positive**:
    - RSA の鍵と、post-quantum の鍵交換を外す設定を、各機体で見つけられる。
    - 署名と鍵交換の違い(後回しにできるか)が、行ごとに分かる。
    - 機体を書き換えないことを、作り(port に書き込みの口が無い)とテストの両方で示す。
    - 基準データには期限があるので、古くなればそれが表に出る。
- **Negative**:
    - 署名(SSH、GnuPG、サーバーの証明書)は置き換え先がまだ無いので、INFO の行が多く残る。
    - 基準データの見直しを、人が続ける必要がある。期限切れは WARN で出るが、更新は自動ではない。
    - `Match` の条件は評価しない。個別の block は、その設定を INFO で名前だけ出す。
    - 読まないものがある。directory に wildcard を含む `Include` と 8 段より深い `Include`、`ssh_config` の 16 KiB より後ろ、`known_hosts` と `authorized_keys` の 16 KiB より後ろ、OS の trust store(信頼する証明書の一覧)、証明書の file、Windows の証明書 store は読まない(段 3 と段 4 で一部を足す)。
    - native Windows と WSL での実機の確認は、段 4 まで CI の範囲に留まる。
    - 出力には、鍵の path、key id(鍵の識別子)、fingerprint(鍵の指紋)の公開側が出る。秘密ではないが、ADR-0021 が機体ごとの情報として repo に入れない扱いにしている値(`user.signingkey`)を含むので、公開の場に貼らない。
    - stacked PR(前の段の PR の上に重ねる PR)の後の段は、PR の workflow が `branches: [main]` で絞られているため、base を main に付け替えるまで CI が走らない。
- **Neutral**:
    - 出力の文は英語で、行の作法(`LEVEL name - detail`)は既存の doctor と同じである。
    - `tools/crypto-doctor` は `tools/ca-doctor` と同じく、独立した Go の module である。

## 反転記録 (Reversal)

none

## 他の決定記録との整合

起票時に、`docs/adr/` の 95 件の見出しと status を一覧にした。PDR は無い。さらに、鍵、署名、GnuPG、TLS、証明書、doctor、WARN の語で候補を絞り、本文を読んで 5 つの分類(矛盾、重複、誤読、関係の誤り、関係の種類の誤り)で比べた。読んだのは、0065、0066、0092、0093 の本文と、0001、0005、0021、0033、0068 の Context と Decision である。

- ADR 同士の矛盾、重複、誤読、関係の誤りは見つからなかった。
- 一方で、起票の前に、私の実装が既存の記録に反していた点が 2 つ見つかった。どちらも実装の側を直した(記録を変える必要は無い)。
    - ADR-0092 D3(新しい手書きの文書を足さない)に反して、段 1 で `docs/runbook/crypto-doctor.md` を足していた。runbook を消し、内容を `--help` に移した(D7)。
    - ADR-0066 D2(未確認は OK にしない)に反して、読まない `Include` があるのに `ssh_config` を OK にしていた。INFO に直した(D3)。
- ADR-0068 D2 と ADR-0001 は、repo が固定している GnuPG の鍵(mise の tarball、apt の署名)の決定である。その鍵が RSA なら、RSA が破られたときに署名を偽造できる。これを確かめるのは段 3 で(D8)、本記録はそれらの決定を変えない。
- ADR-0065 D4(kernel-doctor の所見は WARN 止まり)は kernel-doctor についての決定で、本記録とは衝突しない。`just doctor` への組み込みは段 3 で決める(D8)。

## 決定(2026-11-30)

- [x] A 案で Accept / [ ] 修正のうえ Accept / [ ] Reject / [ ] Deferred
- 決定者・日付: Hiroto N.(@hironow)、2026-11-30 02:26 JST。Claude の確認依頼(D1〜D8 を A 案として推奨)に、所有者が「OKです。推奨で進めよう」と書いた。決定欄は、この裁定([PR #723](https://github.com/hironow/dotfiles/pull/723) の説明に引用)に基づいて代理で記入した。
- 採択時に行ったこと: status を Accepted にし、decided-date を入れ、decision-queue の行を決定ログに移し、README の索引と決定変更ログを更新した。段 2 の PR を merge したあと、段 3 に進む。
