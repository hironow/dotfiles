# 用語集: machine に書き込む仕事

この repo の道具のうち、途中で止まると困る仕事の言葉と、その約束を集めたもの。言葉は Lean、動きのモデルは Quint で書き、機械で確かめる。用語集は 4 つある。次の 2 つは上から順に説明する。残りの 2 つ(Jev の起動、hooks の切り替え)は、下に節がある。

- **runner と disk の掃除:** self-hosted の GitHub Actions runner がある machine で、たまったフォルダー、container、image を消す仕事。
- **agent home への書き込み:** skill を各 agent home に置く仕事と、plugin の移行を済ませたと記録する仕事。

約束(主張)には、判定が 3 つある。

- **証明済み:** Lean の証明か、モデルの全状態の検査がある。
- **反例あり:** その約束が破れる例を、機械が示した。
- **未決:** 決める人への問い。

数と一覧は [docs/generated/summary.md](docs/generated/summary.md) にある。

## どこまでやったか

- 始点は「コードはあるが、用語集が無い」(B)。`scripts/runner_gc.sh`、`scripts/runner_gc_win.ps1`、`scripts/disk_gc.sh`、それらの installer、`docs/runbook/runner-disk-gc.md` を、`main` の `56eb66b7` で読んだ。用語集を書いたときは、既存のコードを変えていない。その後、`scripts/disk_gc.sh` と `scripts/runner_gc.sh` は `tools/disk-gc`(Go)に移し、直した設計で消すようにした。Windows の runner の掃除は、まだ元のままである。
- 「agent home への書き込み」は、`scripts/skills_lock.py` と `scripts/claude_plugins.py` を `ae0b559e` で読んで書いた。その後、skill を置く仕事は `tools/doctor/cmd/skills-lock`(Go)に移し、直した設計にした。plugin の移行も `tools/doctor/cmd/agent-plugins`(Go)に移し、記録を直した書き方にした。
- 到達したのは、どちらも段階 1。段階 2(問いを業界の慣行と比べる)と段階 3(道具を使わないモデルとの比較、方針の案)は、していない。
- skill の `scan_terms.py` は、`.sh` と `.ps1` を読まない。言葉は、手で読んで拾った。だから、拾い漏れを機械は見つけない。

## 役割の対応

表は [docs/generated/roles.md](docs/generated/roles.md) にある。表だけでは分からないことを書く。

「runner と disk の掃除」:

- **資源:** 掃除の対象。job が使っている間に、掃除が消してはいけない。
- **仮押さえ:** job の使用。期限は無く、job が終わると終わる。どの対象を使っているかは、どこにも書き残されない。
- **停止:** 掃除の中断。止まるのは掃除だけで、job はその後も始まる。
- **外からの確定、権利、締め切り、代わりの窓口など:** この仕事には無い。保存期間は「過ぎたら消してよい」時間で、「過ぎたら価値が無くなる」締め切りではない。

「agent home への書き込み」:

- **資源:** consumer。人が直した中身には控えが無いので、消すと戻らない。
- **停止:** 配置の停止と、移行の停止。止まるのは道具だけで、人はその後も中身を直し、plugin を on に戻す。
- **そのほか:** 無い。どちらの仕事も、外の相手を待たない。

## 分かったこと

くわしくは [docs/findings.md](docs/findings.md) と [docs/findings-agent-home-writes.md](docs/findings-agent-home-writes.md) にある。

1. いまの Windows の runner の掃除は、「調べてから、その場で消す」。Linux の掃除も、Go に移すまではそうだった。調べた後に始まった job が使うフォルダーを、消しうる。消している途中で止まると、欠けたフォルダーが元の場所に残る。
2. ごみ置き場へ移し、調べ直してから消せば、どちらも起きない。開発用の cache の掃除(`just disk-gc`)と、Linux の runner の掃除(`disk-gc runner`)は、こうしている。掃除がいつ止まってもよい。ただし、同じごみ置き場を使う掃除は、同時に 1 つに限る。2 つ重なると、中身を失う。
3. それでも、移した後に戻すまでの間、使い始めた job は場所を失う。無くすには待ち合わせが要る。入れるかは未決。
4. 「分からない」を「いない」と読むと、2 の約束は破れる。いまの `runner_gc_win.ps1` は、そう読んでいる。
5. 単位の無い保存期間の値を、段によって違う長さに読む。`90` は、Windows の workspace の段では 2 時間、残りの段では 90 秒になる。Linux の掃除は、Go に移して 1 つの読み方にした。
6. 前の Python の skill の置き方は、2 つの rename の間で止まると、退避した人の直しを次の回が消した。いまの `skills-lock` は、名前を毎回変えて記録に書き、次の回がそれだけを片付けるので、どこで止まっても残る。
7. 置く仕事は、同じ home に対して同時に 1 つに限る。2 つ重なると、強制を付けていない回が、人の直しを置き換えうる。
8. plugin の移行は、off にしてから記録を書くまでの間に止まると、人が on に戻した plugin を、次の回がまた off にする。順番を入れ替えても、この隙間は消えない。どうするかは未決。

## 2 つ目の用語集: Jev の起動と deploy

`Glossary/JevLaunch.lean` は、`j-cc` と `j-pi` が Claude Code と Pi を起こすときの言葉を集めたもの。
`Spec/proxy_handover.qnt` が headroom の proxy の受け渡しを、`Spec/extension_placement.qnt` が
Pi の home への拡張の置き方をモデルにする。分かったことは
[docs/findings-jev.md](docs/findings-jev.md) にある。

- 始点は、こちらも「コードはあるが、用語集が無い」(B)。`scripts/jev_*.py` と
  `scripts/install_pi_extensions.py` を `main` の `eb723173` で読んだ。用語集を書いたときは、
  既存のコードを変えていない。その後、同じ振る舞いを `tools/jev`(Go)に移し、直した設計の
  うち鍵・起こす前の記録・中身で見る置き換え・rename による書き込みを入れた。語の anchor は
  Go の側を指す。
- 到達したのは段階 1。段階 2 と段階 3 は、していない。
- **停止**(中断)は、この用語集の中でモデルにしている。

## hooks の切り替え

`Glossary/HookWiring.lean` は、1 つの home の hook を script から agent-hook に切り替え、また戻すときの
言葉を集めたもの。`Spec/hook_switch.qnt` が、1 つの home の切り替えをモデルにする。どの段でも止まり、
人はいつでも登録を直す。

| 設計 | 決着の後は、前の姿か後の姿 | 登録の先に必ず release が在る | 人の直しは消えない |
| --- | --- | --- | --- |
| 段ごとに記録を先に書き、link を先に変え、登録は確かめてから書く(**いまの設計**) | 成り立つ | 成り立つ | 成り立つ |
| 記録を書かない | 反例 | — | — |
| 登録を link より先に変える | — | 反例 | — |
| 登録を確かめずに書く | — | — | 反例 |

「—」は、その設計では確かめていない。確かめることと書くことの間は、無いものとみなした。その一瞬に
人が書いた直しは、消えうる。

切り替えが済んだ home からは、いずれ script を撤去する。`Spec/script_retirement.qnt` は、その関門の
モデルである。まだコードは無く、[計画](../docs/plan/agent-hooks-go.md)の PR 5 で作る。走っている
process は、始まったときの宣言と信頼を持ち続けるので、早く外すと、守りの無い process が残る。

| 設計 | どの process も守られる | 名指す script が在る | 撤去がいつか終わる |
| --- | --- | --- | --- |
| 守りが動くと確かめてから一覧を作り、その process が全部終わるのを待つ。進むかは sync の始めに決め、守りを足し直すときは先に一覧を捨てる(**決めた設計**) | 成り立つ | 成り立つ | 成り立つ |
| 一覧を作らず、次の sync で進める | 反例 | 反例 | — |
| process が 1 つも走っていないことを待つ | — | — | 反例 |
| 一覧を作ってから、守りが動くかを確かめる | 反例 | — | — |
| 一覧を作った後は、守りが動くかを確かめない | 反例 | — | — |
| 守りを足し、信頼した後で、確かめて進める | 反例 | — | — |
| 始めに確かめるが、守りを足し直すときに一覧を残す | 反例 | — | — |
| 守りの宣言が変わったら、その場で置き換える | 反例 | — | — |

モデルを作る前の計画は、下から 3 つ目を選び、いちばん下には触れていなかった。限界は 4 つある。

- 人が Codex の守りを切り、session を始め、次の sync の前に戻すと、見えない。その session は、
  撤去の後に守りを失いうる。
- 前の守りを外した後に、agent-hook の守りの宣言か信頼が無くなると、次の sync が直すまでに始まった
  session には、守りが無い。モデルは、無くなるのを、前の守りが在る間だけに限っている。
- 外からの邪魔(人の操作、停止、信頼の失敗、巻き戻しなど)は 3 回まで、process は 2 つまでで調べた。
- 守りでない hook(rtk と整形)は扱わない。

始点は「コードはあるが、用語集が無い」(B)。`scripts/agent_hook_*.py` と `scripts/sync_agents.py` を
`main` の `26f9fe1e` で読んだ。到達したのは段階 1。

## 使い方

repo の root で動かす。Lean 4(version は `lean-toolchain`)、Java、Quint(version は `quint-version`)、Apalache、ripgrep が要る。

```shell
just glossary-check       # 全部の検査。CI の glossary.yaml と同じ
just glossary generate    # docs/generated/ を作り直す
just glossary anchor-check  # 用語が指すコードが、まだ在るかだけを見る
```

用語が指すコード(anchor)を動かしたら、同じ変更の中で用語集も直す。直さないと CI が止まる。

## 手で書くものと、作られるもの

| 種類 | 場所 | 書く人 |
| --- | --- | --- |
| 用語、主張、証明 | `Glossary/DiskCleanup.lean`、`Glossary/AgentHomeWrites.lean`、`Glossary/JevLaunch.lean`、`Glossary/HookWiring.lean` | 人か agent |
| モデル | `Spec/*.qnt`、`Spec/tests.txt` | 人か agent |
| この文書と `docs/findings*.md` | `README.md`、`docs/` | 人か agent |
| 一覧の文書 | `docs/generated/` | `just glossary generate` だけ |
| 共通の仕組み | 残りの `Glossary/*.lean`、`Main.lean`、`mod.just` | 変えない(skill の雛形と同じ) |

`docs/generated/` は 3 つの仕組みで守る。`just glossary-check` が作り直して比べ、Claude Code の hook が手での編集を断り、hk の pre-commit が `glossary/` を変えた commit で比べる。

## 限界

- 確かめたのは、[docs/findings.md](docs/findings.md) と [docs/findings-agent-home-writes.md](docs/findings-agent-home-writes.md) に書いた性質と、モデルの中だけである。「掃除が安全だ」とは言っていない。
- 反例は、モデルの中の動きである。スクリプトで実際に起こして確かめたのは、`pgrep` の失敗を「job は無い」と読むことと、保存期間の読み違いだけである。どちらも、いまは無い `runner_gc.sh` で確かめた。
- 道具を使わないモデルとの比較はしていない。だから「モデルが見つけた」とは言わない。多くは、コードを読んで気づいたことを、モデルで確かめたものである。
