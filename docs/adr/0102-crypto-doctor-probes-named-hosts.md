# ADR 0102 — crypto-doctor は、operator が名前を書いた host の TLS も `--probe-host` で調べる

- **id**: ADR-0102
- **title**: crypto-doctor は、operator が名前を書いた host の TLS も `--probe-host` で調べる
- **status**: Accepted
- **date**: 2026-12-04
- **decided-date**: 2026-12-04
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code(owner session)
- **author-contact**: @hironow
- **supersedes**: [ADR-0097](0097-crypto-doctor-read-only-rsa-and-quantum-diagnosis.md) の D5 の一部(接続先を固定の 3 host に限るところ)。既定で network を使わないこと、`--probe` の 3 host、request を送らないことは変えない
- **superseded-by**: none
- **related**: [ADR-0097](0097-crypto-doctor-read-only-rsa-and-quantum-diagnosis.md)、[ADR-0066](0066-doctor-warns-only-what-needs-action.md)
- **consultation-trace**: 所有者の依頼(2026-12-04 17:58 JST、このセッションのチャット)「こういう任意のdomainから調べるためのツールoptを追加できる？」。その直前に、所有者のドメイン(非公開ホスト、hironow.dev)を手で調べ、chain の中間 CA が ECDSA P-256 だと分かった。計画は `private/tmp/crypto-chrome/plan-host.md`。独立したレビュー(Codex)を 3 回行い、指摘 6 件はすべて確かめて採った。所有者は、実装と記録を示された後、PR の merge の前に、チャットで承認した(下の「決定」)。

## やさしい説明

Chrome は 2027-03-15 から、ECDSA P-256 の CA の鍵を信頼しない予定である。
自分のサイトがそれに当たるかは、サイトの証明書の chain を見れば分かる。
crypto-doctor の `--probe` は chain を見られるが、接続先は repo の取り込み元の 3 host に固定されている。
この記録は、operator が名前を書いた host も同じやり方で調べられるようにする。

## Context

- ADR-0097 D5 は、`--probe` のときだけ、固定の 3 host(`github.com`、`raw.githubusercontent.com`、`storage.googleapis.com`)に TLS の handshake を 1 回ずつ行い、request は送らないと決めた。
- PR #740 で、`--probe` は chain のすべての CA を鍵の型と一緒に並べ、ECDSA P-256 の CA を Chrome の日付と出典を付けて名指しするようになった。
- 記事は、サイトの運営者に「chain に ECDSA P-256 の CA の鍵がないか確かめよ」と求めている(<https://blog.google/security/keeping-https-connections-safe-in-chrome/>)。所有者のサイトは、固定の 3 host に入っていない。
- 2026-12-04 に手で調べた結果、非公開ホスト と exe.hironow.dev の chain は `WE1 (ECDSA P-256) <- GTS Root R4 (ECDSA P-384)` だった。

## Decision

次の D1〜D5 を、必須事項(MUST)として採択する(2026-12-04)。

1. **D1** `--probe-host <host[:port]>` を足す。operator がコマンド行で名前を書いた host にだけ、`--probe` と同じ TLS の handshake を 1 回ずつ行い、request は送らない(MUST)。既定で network を使わないことと、`--probe` の 3 host は変えない。
2. **D2** 受ける値は、DNS の名前か IPv4 address と、任意の port(1〜65535、既定 443)だけにする。URL、path、user、空白、IPv6、範囲外の port は、理由を付けて ERR `crypto-arguments` で拒み、接続しない(MUST)。一度に 16 host まで、同じ host は 1 回だけ調べる(MUST)。
3. **D3** `--probe-host` は、名前を書いた host の TLS だけを調べ、機体を調べない(MUST)。
    - 出力は、前提の行(ADR-0097 D2)、基準データの見直しの行、host ごとの `crypto-tls`・`crypto-tls-cert`・`crypto-tls-chain`、最後に「機体は調べていない」と言う `crypto-coverage` の順にする。
    - `--probe`、`--home`、`--summary` との組み合わせは拒む(MUST)。`--summary` は host ごとの行を畳んでしまい、その案内の先にも行が無いためである。
4. **D4** level は `--probe` と同じにする(MUST)。hybrid の鍵交換は OK、それ以外の行は INFO で、WARN にはしない。doctor は host を誰が運営しているかを知らない(ADR-0066)。
5. **D5** 文は、運営者を言い切らない(MUST)。名前を書いた host の行には、「Not ours to change」や「A vendor or OS key」を書かない。代わりに、誰が直せるかを条件付きで書く。
    - 鍵交換: 運営する者が X25519MLKEM768 を出せる。
    - 証明書の鍵: 次の証明書の鍵を作る者(運営者か、証明書を管理する CDN)が型を選ぶ。
    - chain: 運営する者が、P-256 でない CA の証明書を得る(CDN が証明書を管理するなら、その CDN の選ぶ CA)。

## Options Considered

| 案 | 利点 | 費用・危険 | 結果 |
| --- | --- | --- | --- |
| A: `--probe-host` を足す(D1〜D5) | 自分のサイトを、`--probe` と同じ判定で調べられる。名前を書いたときだけ繋ぐ | 任意の host に繋げるようになる(16 host、request なしで抑える) | 採択(2026-12-04、所有者) |
| B: 固定の host に所有者のドメインを足す | フラグが増えない | 所有者のドメインを public な repo のコードに書くことになる。ドメインが変わるたびにコードを変える | 却下 |
| C: `--probe-host` で WARN を出す | 目立つ | doctor は host の運営者を知らず、operator が直せないものに WARN を出しうる(ADR-0066 に反する) | 却下 |
| D: `--probe-host` に機体の走査も付ける | 1 回で全部見られる | 出力が長くなり、host の行が埋もれる。`--home` との意味があいまいになる | 却下 |
| E: 手でその都度調べる | コードが増えない | 判定の基準(P-256、日付、出典)が crypto-doctor と分かれる | 却下 |

## Consequences

- Positive: 自分のサイトの chain、鍵、鍵交換を、Chrome の日付と出典付きで、1 コマンドで確かめられる(`just crypto-doctor --probe-host example.com`)。
- Negative: 任意の host への接続口になる。D2 の上限と request を送らないことで、走査の道具にはしない。
- Neutral: chain は、この機体の root で組んだものである。browser の root store では違いうると、行に書く。`just doctor` には組み込まない(network を使うため)。

## 他の決定記録との整合

- ADR-0097: D5 のうち、接続先を固定するところだけを置き換える。D1〜D4、D6〜D8 は変えない。D2(最初の行は前提)はこのモードでも守る。
- ADR-0066: WARN を出さない(D4)。
- 見つけた不整合: なし。

## 決定(2026-12-04)

- [x] A 案で Accept / [ ] 修正のうえ Accept / [ ] Reject / [ ] Deferred
- 決定者・日付: Hiroto N.(@hironow)、2026-12-04 18:18 JST。Claude が実装(テスト、壊し確認、実機での結果)と、この記録を示して承認を求めたところ、所有者がチャットで「acceptします」と書いた。PR の merge の前である。決定欄は、この裁定(PR の説明に引用)に基づいて代理で記入した。
- 採択時に行ったこと: status を Accepted にし、decided-date を入れた。ADR-0097 の status の行に部分的な置き換えを書いた。decision-queue の行を決定ログに移し、README の索引と決定変更ログを更新した。いずれも merge の前に、同じ PR の中で行った。
