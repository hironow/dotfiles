# 古い hook の script を撤去する

[agent-hooks-go](agent-hooks-go.md) の PR 5 の計画。撤去の規則は、この文書だけに書く。用語は
[用語集](../../glossary/docs/generated/glossary.md)の「hooks の切り替え」に、モデルは
[`script_retirement.qnt`](../../glossary/Spec/script_retirement.qnt) に在る。

## まとめ

- **撤去するもの:** `ROOT_AGENTS_hooks_*` の script 10 個、`.claude/settings.hooks.json`、その test と、Go の test の入力を
  script から作る道具。守りは、release の `agent-hook` だけになる。
- **一度には消せない。** 走っている Codex と Claude Code は、始まったときの登録と信頼を持ち続ける。早く
  消すと、その session は守りの無いまま動く。だから sync が home ごとに、古い session が終わるのを待つ。
- **5 段に分ける。** 1 から 3 は、振る舞いが変わらないので、先に main へ入れる。4 から home の姿が
  変わる。5 で repo から消す。**4 と 5 は、所有者の確認が済むまで入れない。**
- **所有者の承認は 2 回**(3 と 5)。残りは、触る path の上で承認が要らない。

## 撤去の規則

「G」は agent-hook の守りの 3 つ(files、secrets、command)、「script の一式」は home の `hooks/` に在る我々の
script 全部、「前の守り」は、登録に残っている守りのうち、いまの release が書く宣言と違うものを指す。前の守り
には、script の守りと、宣言が変わる前の G が在る。

### home の段

| 段 | home の姿 | sync がすること | 次の段へ進む条件 |
| --- | --- | --- | --- |
| 1. 足す | 前の守りが在り、G が無いか、動いていない | G を前の守りの**隣に**足し、同じ回に信頼する。G が動くと確かめたら、一覧を作る | G が動く |
| 2. 待つ | 前の守りと G が在り、一覧が在る | 何も外さない | 一覧の process が全部終わる |
| 3. 外す | 〃 | **1 回の書き込みで**、前の守りをその位置のまま空にし、agent-hook の rtk と整形を登録する。続けて信頼し、2 つ目の一覧を作る | 2 つ目の一覧の process が全部終わる |
| 4. 消す | 前の守りが無く、script の一式が在る | script の一式を、まとめて消す | — |
| 済み | G と、agent-hook の rtk と整形だけ | — | G の宣言が変わったら、1 へ戻る |

- Claude には信頼の手順が無いので、足すと同時に外す。だから 1 の次は 4 の前の一覧になる。いま
  つないである Claude の home は、もうそこに居る。
- G が「動く」とは、G のどの宣言も登録に在り、信頼され、切られておらず、async でないこと
  (`codex_hooks_trust.problems()` が、G を 1 つも挙げない)。
- 1 から 2 の間の home は、action を `scripts-held` と報告し、待っている process の番号を 1 行で言う。
- 人が切った G を、sync が入れ直すことは無い。
- 「外す」書き込みで、**G の位置と宣言は変えない。** Codex の信頼は位置と宣言の hash に付くので、動かすと、
  信頼し直すまでに始まった session が守りを失う。だから `check` は、まだ要る組が動く書き込みを断る。
- 同じ回に登録する rtk と整形は、守りではない。その信頼に失敗したら WARN を出して先へ進み、次の sync が
  もう一度信頼する。一覧の hash は G だけのものなので、rtk と整形が変わっても、一覧は捨てない。
- script の登録が無い home で G が動かなければ、受け止めるものが無い。WARN ではなく、sync は 0 でない
  終わり方をし、doctor は ERR を出す。

### 1 回の sync の順

sync は、切り替えの鍵を持ったまま、次の順に進む。

1. **決める。** 一覧が在る home だけ、G がいま動いているかを Codex に聞く。動いていなければ、一覧を捨てる。
   動いていて、一覧の process が全部終わっていれば、この回で段を進める。
2. **書く。** 決めた姿を登録に書く。G を足すときは、**書く前に**一覧を捨てる。
3. **信頼する**(Codex だけ)。G を信頼し直すときも、**信頼する前に**一覧を捨てる。
4. **一覧を作る。** 次の段が在り、一覧がまだ無ければ、G が動くと確かめた後に、process を数えて書く。

決めるのは始めで、数えるのは終わりである。すでに「済み」の home には、どれも起きない。

### 一覧

- home ごとに 1 つ、`<state>/retirement-<home>.json`。次の段の名前(守りを外す、または一式を消す)、G の
  宣言の hash、process ごとの印を持つ。command line、path、環境変数は書かない。
- 印は、OS が出す値をそのまま使い、等しいかだけを見る。Windows は `(pid, 作成の FILETIME)`、Linux は
  `(boot_id, pid, 始まりの tick)`、macOS は `(pid, 始まりの時刻)`。時刻の前後は比べない。macOS の時刻は
  `ps` を起こす側の言語とタイムゾーンで文字が変わるので、`ps` はいつも同じ設定(`LC_ALL=C`、`TZ=UTC0`)で起こす。
- G の hash か段の名前が合わない一覧と、読めない一覧は、無いものとする。待つのを、始めからやり直す。
- 数えられない process、答えない `codex app-server`、壊れた `config.toml` では、home を**いまの段に置く**。一覧も
  そのまま残す。どれも、G が動くかと、だれを待つかを決める入力である。
- 書き方は、ほかの状態のファイルと同じで、途中で止まっても半分のファイルを残さない。

### process の見分け方

- 実行ファイルの名前が `claude`、`claude.exe` なら Claude Code、`codex`、`codex.exe` なら Codex。Claude Code の
  公式の installer は、本体に `claude/versions/2.1.322` のような版の名前を付けるので、その置き場所も見る。Windows でも
  同じにする。
- `node` と `bun` は、引数に Claude Code か Codex の入り口の script が在るときだけ数える。引数を
  読めなければ、両方に数える。
- 途中までしか読めない一覧は、短い一覧とはみなさず、数えられなかったことにする。終わったと取り違えるからである。
- Windows には、4 つの名前(`claude.exe`、`codex.exe`、`node.exe`、`bun.exe`)と、その置き場所だけを聞く。
- どの home の process かは、外から分からない。だから、その harness の process は全部数える。
- 待ちすぎる側に倒している。Windows の Claude の desktop app も `claude.exe` なので、app を終えるまで待つ。
- WSL の中の Codex は、Windows の sync からは見えない。WSL の `CODEX_HOME` を Windows の `.codex` に向ける
  設定は、この repo には無い。

### script の一式

- 登録は `block-prohibited-commands.sh` だけを名指し、その wrapper が隣の `.py` を探す。`.py` だけを消すと、
  どの shell command も止まる。だから、**1 つでも名指されている間は、全部残す。**
- いまの sync は、repo に元の無い `hooks/` のファイルを、すぐ消す(`_detect_managed_dir_orphans`)。一式は、
  この掃除の対象から外し、4 の段だけが消す。
- 消すのは、その home の登録を書き終えた後である。登録で止まった home では、何も消さない(いまと同じ)。
- 一式を消した home に、sync は script をまた置かない。例外は 1 つで、守りが 1 つも登録に無く、agent-hook も
  登録できない home である。新しい home と同じに、一式を置き、登録する。何も無いよりよいからである。

### 取り外しと、つなげない home

- 登録に script が無い home では、取り外しを断る。戻す先が無いからである。
- 外した印の在る home は、いまの姿のまま残す。script の登録が在るので、一式も残る。
- release を作れない、Codex の shell が合わない、Windows で Developer Mode が無い、のどれかで G を登録
  できない home は、script のまま残り、sync は 0 でない終わり方をして、直し方を言う。
- script の登録が無い home には、release が用意できる限り、script を足さない。そこでは、段によらず、agent-hook の
  rtk と整形も登録する。
- 5 の後は、新しい machine に置ける script が無い。release を用意できなければ、その home には守りが無い。
  sync は 0 でない終わり方をし、doctor は ERR を出す。Windows の `bootstrap.ps1` は、配る前に
  Developer Mode を確かめる(もう在る)。

## モデルで分かったこと

`agent-hooks-go.md` に決めてあった関門は、2 か所を直した。どちらも、Codex の session が守りを 1 つも
動かさなくなる道が、モデルで見つかったからである。

1. **決めるのを、sync の始めにした。** もとの順は「G を足し、信頼し、動くと確かめて、外す」だった。sync の
   間に G が消え、そのとき始まった session が在っても、sync が G を直してから確かめるので、気づかない。
   直すときに一覧を捨てることも要る。始めに確かめるだけでは、確かめてから足すまでの間が残る。
2. **G の宣言が変わったら、新しい G を前の G の隣に足す。** いまの sync は、その場で置き換える。script が
   隣に在る間は、それで安全だった。撤去の後は、前の G だけを信頼している session が、守りを失う。

ほかの性質も、process が 2 つ、外からの邪魔が 3 回までの全部の状態で確かめた。repo のモデルと CI が調べるのは、
この大きさである。手元の写しで、3 つと 3 回、2 つと 4 回も 1 度ずつ調べ、守りの性質は同じだった。

- どの session も、始まったときの登録でも、いまの登録でも、守りが 1 つは動く。
- 走っている session が名指す script は、在る。
- sync が続き、待たれている process が終われば、撤去はいつか終わる。新しい session がいくつ始まってもよい。

残る限界は 2 つある。

- 人が Codex の `/hooks` で G を切り、session を始め、次の sync の前に戻すと、sync には見えない。その session は、
  撤去の後に守りを失いうる。G を切ることは人の決定なので、受け入れる。
- 前の守りを外した後に、G の宣言か信頼が無くなると(人が消す、ほかの道具が書き直す、Codex が忘れる)、次の sync が
  直すまでに始まった session には、守りが無い。script が受け止めることは、もう無い。Claude の home は、もう同じ
  状態である。モデルは、G が無くなるのを、前の守りが在る間だけに限っている。

## 進め方

| | 中身 | 触る所 | 承認 | いつ |
| --- | --- | --- | --- | --- |
| 1 | この計画、用語、モデル | `docs/plan/`、`glossary/` | 要らない | いま |
| 2 | 関門の判定、process の印、一覧の読み書き。まだだれも呼ばない | `scripts/agent_hook_retirement_policy.py`、`agent_hook_retirement_list.py`、`agent_processes.py` | 要らない | 1 の後 |
| 3 | 登録の作り方に、2 つの指定を足す。既定は、いまと同じ | `scripts/agent_hook_codex_*.py`、`tools/agent-hooks` | **1 回目** | 2 の後 |
| 4 | つなぐ。sync、信頼の手順、doctor、取り外しの断り、指示書の文 | `scripts/`、`tools/doctor`、guide | 要らない | **所有者の確認の後** |
| 5 | repo から消す | 下の一覧 | **2 回目** | 4 が main に入り、この PC と Mac の全部の home が「済み」になった後 |

### 2. 判定

- 純粋な core が、値から値を決める。入力は、登録に在る組の種類、G が動くか(分からない、も在る)、release と
  shell の用意、一覧、いま走っている印、一式が在るか。答えは、script と前の守りを残すか、登録する範囲
  (G だけか、全部か)、一式を消すか、一覧を捨てるか、終わりに数えるか、人に言う 1 行。
- **test は、モデルと同じ世界を、本物の判定で全部歩く。** 反例の筋書きを 1 つずつ写す代わりである。着いた状態の数も、
  モデルと同じになる(Codex は 37,731、Claude は 1,511)。モデルに無い、番号の再利用、数えられない process、読めない
  一覧、外した印は、別に押さえる。
- commit は 400 行以下に分ける。超えると、大きさで承認が要る。4 も同じ。
- process は、標準ライブラリと OS の道具だけで数える。Linux は `/proc`、macOS は `ps`、Windows は
  PowerShell の `Win32_Process`。test は偽物を使い、本物は自分が起こした process だけで確かめる。**macOS の `ps` は、
  Mac の上ではまだ走らせていない。** 4 の前に、Mac で test を走らせる。

### 3. 登録の作り方

- 「前の守りを隣に残すか、置き換えるか」(`older_guards`)と「G だけか、全部か」(`everything`)の 2 つを、Python の
  policy と Go の `homesync` が受け取る。既定は、いまの振る舞い(置き換える、G だけ)で、4 が値を渡し始める。
  Windows の `homesync` には、いまと同じ最初の 1 行で渡す。決めるのが始めになったので、home ごとの `apply` に載せる
  必要は無くなった。Claude の home は、どちらも見ない。いつも全部を登録し、前のものを置き換える。
- 新しい release は、前の release が書いた G の command も受け取る。固定の link は先に新しい release を
  指すからである。これまでの command の形を test に置き、いまの binary が答えることを確かめる
  (`tools/agent-hooks/cmd/agent-hook/declared_test.go`)。形を変えるときは、新しい形を足し、前の形を残す。
- 「外す」書き込みの前と後で、G の組の位置と宣言が同じことを、Python と Go の両方で確かめる。
- Python と Go は、同じ事例の表(`plan-cases.json`)で突き合わせる。

### 4. つなぐ

- 登録とファイルから、判定の入力を作る。切られた G、async の G、`.py` だけが消えた一式の test は、ここに要る。
- 「前の守りが在るか」は、`with_older_guards` と同じ定義で見る。食い違うと、関門が開かず、前の守りがずっと残る。
- `codex_hooks_trust.py` は、G が動くかを機械が読める形でも答える。一覧に数えないように、自分が起こした
  `codex app-server` が終わってから process を数える。
- 同じ手順は、`hooks/` のファイルが repo と違うと、信頼せずに止まる。一式を消した home では、これを見ない。
- doctor は、段と、待っている process を言う。3 の段からは、登録の全部を render と比べる。
- **戻し方:** この commit を revert して sync する。script は repo にまだ在るので、登録とファイルが戻る。
  もう一度進めるときは、段の名前が合わない一覧を捨て、新しく待つ。この道もモデルに入っている。

#### つなぎ方

判定の入力(`Home`)は、2 つの値から作る。純粋な関数にする(`scripts/agent_hook_retirement_facts.py`)。

- **登録:** いまの登録に在る agent-hook の組、script の組が在るか、script のファイルが在るか。組がだれのものかは、
  いまの sync の規則(`_is_managed_hook_block` など)で決める。async の G は、sync が書かない member を持つので、
  もう我々の組ではなく、「G が登録に無い」になる。
- **宣言:** この checkout の agent-hook が home に書くもの(render の全部)と、登録できない理由。G は、その中の守りの組。

外とのやりとりは、1 つの class にまとめる(`scripts/agent_hook_retirement.py`)。一覧の読み書き、Codex への質問、process を
数えることの 3 つで、test では全部を偽物にする。

**どこで決めるか。**

- macOS と Linux: 鍵を持って release を用意した後、home の計画を作るところで決める。登録が途中で変わって計画を作り直す
  ときは、判定もやり直す。
- Windows: 鍵を取るのは `homesync` で、判定の答えはその最初の 1 行に要る。だから、先に決めて `homesync` を起こし、
  鍵を取った後に**もう一度決めて、同じ答えかを見る**。違えば(前の run の後始末で登録が戻った、release が作れなかった)、閉じて、
  新しい答えで 1 度だけやり直す。それでも違えば止まる。G の宣言は、`agent-hook` を手元に build して render する。

**何を、どの順に書くか。**

1. 一覧を、判定の答えに合わせる(多くは、捨てる)。G が登録に無ければ、必ず捨てる。登録を書く直前に行う。
2. 登録を書く。
3. 一式を消す(判定が消すと言った home だけ)。
4. 信頼する。`codex_hooks_trust.py` は、G を信頼し直すなら、その前に一覧を捨てる。手で走らせたときも同じ。
5. 登録を読み直し、終わりの判定をして、要れば process を数えて一覧を書く。待っている process を 1 行で言う。

1 と 5 は、**登録もファイルも変わらない sync でも走る**。いまの sync は、変わるものが無ければ途中で終わるが、待っている home は、
ちょうどその形をしている。飛ばすと、Codex が 1 度答えなかった home は一覧を作れないまま止まり、捨てるはずの一覧も残る。
止まった home だけは、1 から 5 のどれもしない。

**G が動くかの答え。** `codex_hooks_trust.py` に `--answer FILE` を足す。G の宣言の hash と、動くかを JSON で書く。sync は、hash が
自分の G と違う答えを、「分からない」とする。

**script のファイル。** `hooks/` に在る、隠しファイルでも他社の installer のものでもないファイルの全部を、一式とする。step 5 の後は、
repo に元の名前が無いからである。1 つでも在れば「在る」。sync が置き、更新するのは、script が登録に残る home と、
一式が在って、まだ消さない home だけにする。

**取り外し。** 登録に script が無ければ断る。Claude の home は、つないだ時点で script の登録が無いので、いつも断ることになる。
外した印が在る home では、判定はいつも script を登録に戻す。外すと G が無くなるからである。

**doctor。** 段と待つ process は INFO、守りが 1 つも動かない home は ERR。Codex の登録は、script が在る間は G だけを、無くなった後は
render の全部を比べる。どちらも、前の守りは違いに数えない。

**規則を 1 つ、5 へ送る。** 「G を登録できない home は、sync が 0 でない終わり方をする」は、5 で入れる。4 の間は script が
守っているし、dev container の test は、わざと Go を隠した container で sync を走らせているからである。守りが 1 つも動かない home は、
4 から 0 でない終わり方をする。

**commit の順。** 下ごしらえを先に入れ、振る舞いを変えるものを最後にする。

1. 事実から判定の入力を作る関数
2. 信頼の手順(script の無い home、`--answer`、一覧を捨てる)
3. doctor
4. 取り外しの断り
5. 一覧と process と Codex を扱う class
6. macOS と Linux の sync につなぐ
7. Windows の sync につなぐ
8. container の test、guide、`docs/agent-sync.md`

#### 書いて分かったこと

- **空になった組は、使い回される。** 前の守りを空にする書き込みで、agent-hook の rtk が、同じ matcher の空いた組に
  入る。G の位置は変わらない。
- **G が書き直されるときの一覧は、関門が捨てる。** 始めの設計に在った別の関数(足した後に一覧を捨てるもの)は、
  要らなくなって消した。
- **止まった home では、信頼の手順も走らせない。**
- **Windows では、鍵を取る前と後で 2 回決める。** 違えば、新しい答えで 1 度だけやり直す。それでも違えば
  `a home changed while sync ran; run sync again` と言って止まる。
- doctor が process を数えるのは、待っている home が在るときだけである。

確かめたこと(2026-12-26)。どれも捨てる home で行い、本物の home には触っていない。

- Linux: 本物の Codex 0.179.0 と本物の release で、script だけの home が「済み」になるまで。G を足して信頼し、
  前の守りを外し、script の 8 個を消し、その次の sync は何もしなかった。process の一覧は、空にした偽物である。
- Windows: 本物の `homesync` と release で、同じ道の全部。Codex の答えと process の一覧は、偽物である。
- Podman の container で走る `just test`: 130 件が全部通った(2026-12-27、WSL の rootless の Podman)。
- まだのもの: 本物の session を待つこと。process の一覧は、どの確認でも偽物だった。

### 5. 消す

- 「G を登録できない home は、sync が 0 でない終わり方をする」を入れる。
- 直し方の文を 2 つ直す。`uninstalled, yet wired; run just agent-hooks-uninstall … or …` と、`every hook of … blocks until a
  release is ready or the home is uninstalled` は、script の無い home では取り外せないので、合わなくなる。
  `scripts/agent_hook_policy.py` と `tools/agent-hooks/internal/homeplan/` の両方に在り、Go の側に承認が要る。
- script 10 個、`.claude/settings.hooks.json`、fragment を読み、作る code。script の登録を我々のものと見分ける
  code は残す。まだ撤去の途中の machine が在りうるからである。
- その home の script の登録は、いま登録に在るものをそのまま F として渡す。だから Go の変更は要らない。
- script を走らせる test と、corpus を作る 4 つの道具、`old_script_fixes.py`、その recipe と test、Unit Tests の
  Python 3.14 の段。**corpus のファイル(`*.jsonl`)と単語の表は残す。** Go の test の入力だからである。
- repo-lint の規則 `rtk-run-verbs` から Python の側を外す。Go の guard と doctor の突き合わせは残る。
- `hooklatency` から、script との比較を外す。release の時間の上限は残す。
- `tests/durations/*.json` から、消した test を外す。
- dev container の test は、queue ではなく land の後に走る。先に手元で `just test` を通す。その sync は
  release を作るので、container に Go が在ることも確かめる(`ci-bootstrap.sh` が入れている)。

## 所有者の確認

4 の前に要る。A から始まる番号は [Windows の計画](agent-hooks-windows.md)のもの。

| 確認 | いま |
| --- | --- |
| Claude Code の実際の session が、この PC で禁止の command を止める | 済み(2026-12-26、`~/.claude`) |
| A6 Claude Code が、release の無い、答えない、壊れた答えの hook を、止める側に倒す | 済み(2026-12-26)。例外は [Windows の計画](agent-hooks-windows.md)の結果に書いた |
| A1、A2、A3 Codex の実際の session が、禁止の command を止める | 済み(2026-12-27、Windows と WSL)。本物の Codex 0.179.0 に、決まった答えを返す偽のモデルをつないだ。所有者の許しを得て、独立した subagent が確かめた。Codex が素通しにする 2 つの場合は、[Windows の計画](agent-hooks-windows.md)の結果に書いた |
| A7 どの hook も、この PC で動く | 済み(Claude は 2026-12-26、Codex は 2026-12-27)。Codex は、段 4 の sync が script を消した後の home で見た |
| A8 WSL | 済み(Claude は 2026-12-26、所有者がサインインした一時の home で。Codex は 2026-12-27、A7 と同じやり方で) |
| Mac の home が、いまの main で同期済みで、Mac の `just test-unit -k agent_processes` が通る | 済み(2026-12-26、main が `70ea2dc5` のとき。[Mac 側の Claude の報告](https://github.com/hironow/dotfiles/issues/851#issuecomment-8081431669)による) |

## レビュー

2026-12-26、この文脈を持たない subagent が 1 回(Codex は credit 切れ)。指摘は 4 件で、全部採った。

| 指摘 | 直したこと |
| --- | --- |
| 「外す」書き込みで G を動かさない規則と、その test が、移すときに落ちた | 戻した。`check` が見逃すことも code で確かめて書いた |
| rtk と整形の信頼の失敗は WARN、という規則が落ちた | 戻した |
| モデルは、前の守りを外した後に G が無くなる道を締め出している。主張にその限定が無い | 限界として書き、主張の範囲を狭めた。その home では WARN でなく失敗にすることも足した |
| 3 つの process と 4 回の邪魔の検査は、repo のモデルから再現できず、README と食い違う | 手元の写しで調べたことと、repo が調べる大きさを分けて書いた |

同じ日に、段 4 の「つなぎ方」も別の subagent が 1 回見た。指摘は 1 件で、採った。

| 指摘 | 直したこと |
| --- | --- |
| いまの sync は、変わるものが無いと途中で終わる。待っている home は、その形をしている。一覧の後始末と終わりの判定が走らず、撤去が永久に終わらないことがある | 1 と 5 は、何も変わらない sync でも走ると決めて書いた |

段 4 の code は、書いた文脈を持たない subagent 2 人が、担当を分けて 1 回ずつ見た(2026-12-26)。macOS と Linux の sync、信頼の手順、
判定には、指摘が無い。Windows と doctor と文書には 1 件で、採った。

| 指摘 | 直したこと |
| --- | --- |
| Windows では、`homesync` が home を止め、ほかに変わるものが無いと、止まった home でも 1 と 5 が走る | 止まった home が在る run を「変わるものが無い」と数えない。確かめると、その run は「同期済み」と言って 0 で終わっていた。これも直り、いまは 0 でない終わり方をする |

## 触らないもの

- agy と Pi。script を受け取っていない(PR 4 の仕事)。
- 信頼の記録の掃除。空にした位置の記録は、Codex の `config.toml` に残る。害は無い。
- 同期の Go への移行。関門は Python に置き、移行がそのまま運ぶ。
