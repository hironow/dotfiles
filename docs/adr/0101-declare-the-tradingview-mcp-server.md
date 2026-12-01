# ADR 0101 — TradingView の remote MCP server を、宣言済みの MCP server に足す

- **id**: ADR-0101
- **title**: TradingView の remote MCP server を、宣言済みの MCP server に足す
- **status**: Accepted
- **date**: 2026-12-02
- **decided-date**: 2026-12-02
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code(owner session)
- **author-contact**: @hironow
- **supersedes**: none(ADR-0087 の D1 の一覧に 1 つ足す補足。D1 の他の部分と D2 から D6 は変えない)
- **superseded-by**: none
- **related**: [ADR-0087](0087-declared-mcp-servers-for-every-agent.md)
- **consultation-trace**: 所有者の依頼(2026-12-02 03:51 JST、このセッションのチャット)「<https://www.tradingview.com/blog/ja/tradingview-mcp-server-public-beta-60864/> の記事を元に tradingview mcp を追加してください」。続けて「ROOT Agent の登録と同時に入る mcp に、です」と、足す先が `just deploy` で登録される宣言であることを示した。決定欄は、この依頼に基づいて代理で記入した。

## やさしい説明

TradingView が公開した MCP server を、`just deploy` が全 agent に登録する一覧に足す。
この server は、TradingView のアカウントでブラウザからログインして使う。
API key は dotfiles を通らない。

## Context

- ADR-0087 D1 は、secret が要らない remote MCP server を `dump/harness/mcp-servers.json` に宣言すると決め、9 つの名前を挙げている。
- TradingView の公式 docs(<https://www.tradingview.com/mcp/docs>、2026-12-02 に確認)と記事は、次のとおり示す。
    - URL は `https://mcp.tradingview.com/mcp`。接続形式は streamable HTTP。
    - 認証は OAuth 2.1 で、TradingView のアカウントでログインする。API key は要らない。
    - Claude Code は `claude mcp add --transport http … <URL>` のあと `/mcp` でログインする。Codex は `codex mcp add tradingview --url <URL>` のあとブラウザで認証する。
- 公開ベータで、有料プランが対象である。1 日の呼び出しは、Essential 10 回、Plus 20 回、Premium 50 回、Ultimate 500 回(AI サブスクリプションを足すと 500 回/日、50 回/分)。個人利用のみで、自動売買には使えない(利用規約の要点)。
- ADR-0087 D3 は、sign-in が要る server を Codex に自動で足さず、`codex mcp add` の command を表示すると決めている。

## Decision

1. **D1** `dump/harness/mcp-servers.json` の `servers` に `tradingview`(`https://mcp.tradingview.com/mcp`、`sign_in: true`)を足す(MUST)。`claude_plugin` は付けない。TradingView の Claude plugin は無いためである。
2. **D2** 登録は ADR-0087 D2 から D6 のとおりにする。`just deploy` は、Claude の各 home、`claude`、Pi、Antigravity に `mcp add` で登録する。Codex には足さず、sign-in の command を表示する。ログインは agent ごとに 1 回、手で行う(MUST)。
3. **D3** この server の利用は、TradingView の利用規約に従う。個人利用のみで、自動売買には使わない(MUST NOT)。1 日の呼び出しの上限は、契約したプランで決まる。

## Options Considered

| 案 | 利点 | 費用・危険 | 結果 |
| --- | --- | --- | --- |
| A: 宣言に足す(D1〜D3) | 他の宣言済みの server と同じ流れで、全 agent に入る。dotfiles は secret を持たない | agent ごとに 1 回のログインが要る。上限と規約に縛られる | 採択(2026-12-02、所有者の依頼) |
| B: 各 agent に手で足す | 宣言を変えない | 機体と agent ごとに食い違う。ADR-0087 が避けた形 | 却下 |
| C: `guided`(手順の表示だけ)に置く | 自動では登録しない | secret が要る server 用の枠で、この server は secret が要らない。使い道に合わない | 却下 |

## Consequences

- Positive: 次の `just deploy` で、Claude の各 home、Pi、Antigravity に TradingView が入る。Codex には入らず、ログイン用の `codex mcp add tradingview --url …` が表示されるので、手で実行する(ADR-0087 D3)。
- Negative: 公開ベータで、一部の tool が期待どおりに動かないことがある(記事)。呼び出しの上限が低いプランでは、すぐに尽きる。ログインは agent ごとに手で行う。
- Neutral: 他の server と、Codex の扱い(自動では足さない)は変わらない。

## 他の決定記録との整合

- ADR-0087: D1 の一覧に 1 つ足す補足で、D2 から D6 は変えない。矛盾はない。
- ほかの MCP の記録(ADR-0026 の D3 など)にも触れない。見つけた不整合はない。

## 決定(2026-12-02)

- [x] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
- 決定者・日付: Hiroto N.(@hironow)、2026-12-02 03:51 JST。依頼の本文は consultation-trace に引用した。決定欄は、この依頼に基づいて代理で記入した。
- 採択時に行ったこと: decision-queue の決定ログと、README の索引と決定変更ログに足した。
