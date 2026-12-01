# ADR 0099 — Pi の web 検索と fetch は `pi-web-access` に戻し、`@ollama/pi-web-search` の宣言と Ollama の導入処理をやめる

- **id**: ADR-0099
- **title**: Pi の web 検索と fetch は `pi-web-access` に戻し、`@ollama/pi-web-search` の宣言と Ollama の導入処理をやめる
- **status**: Accepted
- **date**: 2026-12-01
- **decided-date**: 2026-12-01
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code(owner session)
- **author-contact**: @hironow
- **supersedes**: [ADR-0058](0058-pi-web-search-ollama.md) の Decision 1 と Decision 3(Decision 3 と 4 は ADR-0062 が Windows・WSL について変えている。Decision 2 の計測停止は維持)
- **superseded-by**: none
- **related**: [ADR-0062](0062-one-windows-ollama-for-wsl.md)、[ADR-0063](0063-declared-tailnet-forward-of-ollama.md)、[ADR-0064](0064-mirrored-wsl-uses-the-shared-loopback.md)(Ollama の持ち主を 1 台に決める仕組み。この記録では残す)、[ADR-0059](0059-retire-remote-pi.md)(退役の仕組みを使う)
- **consultation-trace**: 2026-12-01、所有者がチャットで「ollama web fetch は usage limit がくると使えなくなることがわかったので、除去して、公式が推奨する web fetch を使うようにしたい」と依頼した。Pi 本体の docs と pi.dev に公式の推奨は見つからなかったため、Claude が 3 案(Parallel の拡張、`pi-web-access`、MCP の fetch server)と、Ollama の除去の 2 つの範囲を示して尋ねた(AskUserQuestion)。所有者は「`pi-web-access` に戻す」と「Pi 拡張の宣言と導入処理だけ」を選んだ。承認は、この記録を足す PR で行う。

## やさしい説明

Pi には web を引く道具が入っていない。
この repo は 2026-10-19 から、Ollama が出している拡張 `@ollama/pi-web-search` を使ってきた。
この拡張は、手元の Ollama を通して Ollama の web 検索と fetch を呼ぶ。
その検索と fetch には使える回数の上限(usage limit)があり、上限に来ると使えなくなる。

そこで、前に使っていた `pi-web-access` に戻す。
これは、拡張が自分で web を引くので、Ollama も上限も要らない。
Ollama を機体に入れる処理も、deploy から外す。

## Context

- ADR-0058 は、Pi の web 系を `npm:pi-web-access` から `npm:@ollama/pi-web-search` に一本化した。理由は、2 つが同じ tool 名 `web_search` を登録し、Pi が 2 つ目を読み込まないことだった。
- 2026-12-01、所有者は、Ollama の web fetch が usage limit に来ると使えなくなると分かった、と伝えた。
- Pi 本体(1.6.1)の docs には、web 検索や fetch の組み込みも、公式の推奨も無い。pi.dev の package 一覧には、提供元が公開している拡張(Parallel の `@parallel-web/pi-extension`)、keyless の拡張、`pi-web-access` などが並ぶ。
- `pi-web-access` の最新版は 0.48.0(2026-12-01、npm の registry で確認)。`@earendil-works/pi-coding-agent` などは optional な peer dependency で、拡張の入口は `./dist`。検索と URL の fetch に加え、GitHub repo の clone、PDF、YouTube を扱う。
- `scripts/install_pi_extensions.py` は、宣言に `@ollama/pi-web-search` があると、機体に Ollama を入れた。Windows・WSL では `scripts/ollama_host.py --setup` を呼んだ(ADR-0062)。
- `scripts/ollama_host.py` と `just doctor` の Ollama の検査は、宣言に関わらず Windows・WSL の機体で動く。

## Decision

1. **D1** Pi の web 検索と fetch の宣言は、`dump/harness/pi-packages.json` の `npm:pi-web-access` 1 つにする。`npm:@ollama/pi-web-search` は宣言から外す。
2. **D2** `scripts/install_pi_extensions.py` の `RETIRED_PACKAGES` は、`npm:@ollama/pi-web-search` を入れ、`npm:pi-web-access` を外す。設定に残った古い宣言(pin 付きも)は、次の deploy で `pi remove` される。2 つを同時に入れると、tool 名の衝突で Pi が読み込みに失敗するため。
3. **D3** `scripts/install_pi_extensions.py` は、Ollama を入れたり、`ollama_host.py --setup` を呼んだりしない。`OLLAMA_PACKAGE`、`ollama_missing`、`ollama_command`、`_ollama_reachable`、`_ensure_ollama` と、`ollama_host` の import を消す。
4. **D4** この記録は、Windows・WSL で Ollama の持ち主を 1 台に決める仕組み(ADR-0062、ADR-0063、ADR-0064、`scripts/ollama_host.py`、`just doctor` の Ollama の検査、runbook)を消さない。ADR-0058 Decision 2(Pi 本体の計測停止)も変えない。
5. **D5** 上限のある hosted の検索や fetch を、Pi の宣言に足すときは、先にその上限と、上限に来たときの振る舞いを、この記録と同じ形で確かめる。

## Options Considered

| 案 | 利点 | 費用・危険 | 結果 |
| --- | --- | --- | --- |
| A: `pi-web-access` に戻す | account も API key も要らず、上限に左右されない。search と fetch(GitHub、PDF、YouTube)が 1 つで揃う。ADR-0058 の前に使っていた | 提供元は Pi の公式ではない。Ollama の拡張と同じ tool 名なので、同時には入れられない | 採択(2026-12-01、所有者) |
| B: Parallel の `@parallel-web/pi-extension` | 提供元が自分で公開している。`web_search`・`web_fetch`・`web_research` がある | OAuth か API key が要り、URL が Parallel に送られる。Pi の公式の推奨ではない | 却下(所有者が A を選んだ) |
| C: Pi の MCP 機能と、fetch 用の MCP server | 拡張を入れない。`~/.pi/agent/mcp.json` だけで足りる | どの server にするかが決まっていない。deploy の MCP の宣言(ADR-0087)に足す手間がある | 却下(所有者が A を選んだ) |
| D: Ollama の拡張を残し、上限に来たら別の手段にする | 変更が小さい | 上限に来る度に tool が失敗する。切り替えの仕組みが増える | 却下 |
| E: Ollama の仕組みを全部消す(`ollama_host.py`、doctor、ADR-0062 から 0064 の仕組み、runbook) | 持ち主を決める仕組みごと無くなる | 他の用途の Ollama が無いか確かめていない。範囲が大きい | 却下(所有者が、宣言と導入処理だけを選んだ) |

## Consequences

Positive:

- web 検索と fetch が、Ollama の上限に止められなくなる。
- Ollama を持たない機体でも、web 系の拡張が動く。deploy が Ollama を入れに行かなくなる。
- 古い宣言は deploy で自動的に外れる。

Negative:

- `pi-web-access` の提供元は Pi の公式ではない。
- Windows・WSL の機体では、deploy が `ollama_host.py --setup` を呼ばなくなる。`just doctor` の Ollama の検査(`ollama-install`、`ollama-owner` など)は残り、Ollama が入っていない機体では ERR を出しうる(Windows の `ollama-install` は、Scoop の `extras/ollama-full` が無いと ERR)。Windows・WSL の機体は、この記録の PR を merge したあと、`just doctor` の結果を所有者が確かめる。この Mac では確かめられない。
- Windows・WSL の仕組みの行き先(消すか、必要な機体だけに限るか)は、別の決定で決める。

## 他の決定記録との整合

- ADR-0058: Decision 1 と 3 を替える。Decision 2(計測停止)は維持。status の行に書く。
- ADR-0062、ADR-0063、ADR-0064: 前提(Pi の web 検索が Ollama を要る)は無くなるが、Ollama の持ち主を決める規則そのものは変えない(D4)。矛盾ではなく、前提の弱まりとして記録する。
- ADR-0059: 退役の仕組み(`RETIRED_PACKAGES`)をそのまま使う。
- ADR-0087: MCP の宣言には触れない。
- 見つけた不整合: ADR-0062 Decision 3 は、宣言に Ollama の拡張があるときに `--setup` を呼ぶと決めている。この記録の D3 でその呼び出しが無くなる。D4 で、規則そのものは残すと決め、呼び出しの行き先は上の Negative に残した。

## 決定(2026-12-01)

- [x] A 案で Accept / [ ] 修正のうえ Accept / [ ] Reject / [ ] Deferred
- 決定者・日付: Hiroto N.(@hironow)、2026-12-01。Claude の質問(置き換え先と除去の範囲、AskUserQuestion)に、所有者が「`pi-web-access` に戻す」と「Pi 拡張の宣言と導入処理だけ」を選んだ。決定欄は、この裁定(PR の説明に引用)に基づいて代理で記入した。
- 採択時に行ったこと: decision-queue の行を決定ログに移し、README の索引と決定変更ログを更新し、ADR-0058 の status の行に部分的な置き換えを書いた。
