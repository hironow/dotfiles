<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 用語と主張

## runner と disk の掃除

### 用語

| 用語 | ID | 文脈 | 定義 | 定義依存 | 関連 |
|---|---|---|---|---|---|
| runner の置き場所 | `runnerInstall` | runner | GitHub Actions の runner を入れたフォルダー。`_work`、`_diag`、`bin` を持つ。1 台の machine に、Windows のものと WSL のものが 1 つずつ在りうる |  |  |
| job | `job` | runner | runner が 1 回に受け持つ仕事。動いている間は `Runner.Worker` という process が見える。いつ始まるかは GitHub が決め、掃除からは止められない | runner の置き場所 |  |
| ほかの job | `foreignJob` | runner | 掃除を起こした job ではない、動いている job。掃除の process の先祖に、その `Runner.Worker` がいない | job |  |
| job の検査 | `jobCheck` | runner | いま job が動いているかを、process の一覧で 1 回調べること。答えは「いる」「いない」「分からない」の 3 つ。調べた時点の観察で、鍵ではない。`disk-gc` は、掃除を起こした job も数える。数えずに済ませるのは、job の終わりの掃除が、自分を起こした job を除くときだけである。`runner_gc_win.ps1` は、誰が起こしても、ほかの job だけを数える | job, ほかの job |  |
| 分からない | `unknownAnswer` | runner | process の一覧が取れず、job がいるとも、いないとも言えない答え。`disk-gc` は区別して止まる。`runner_gc_win.ps1` は、失敗を捨てて「いない」と読む | job の検査 |  |
| 掃除の対象 | `target` | cleanup | 消してよいかを判断する単位。フォルダー 1 つ、container 1 つ、image 1 つなど。job が使っている間に消してはいけない |  |  |
| workspace | `workspace` | cleanup | repo 1 つの checkout と、build がその中に書いたもの。runner の `_work/<repo>`。runner 自身のフォルダー(`_actions`、`_diag`、`_PipelineMapping`、`_temp`、`_tool`、`_update`)は含まない | runner の置き場所, job, 掃除の対象 |  |
| toolcache の version | `toolVersion` | cleanup | `setup-*` が入れた道具の version 1 つ。`_work/_tool/<道具>/<version>/`。中に `<arch>.complete` があると、runner は「入っている」と読む。Windows の掃除は、これを消さない | runner の置き場所, 掃除の対象 |  |
| 系列 | `toolSeries` | cleanup | toolcache の version の、major と minor までが同じ集まり。`1.25.8` と `1.25.11` は、同じ `1.25` の系列である。新しい順に 5 つの系列を残し、それぞれの中でいちばん新しい version だけを残す(`RUNNER_GC_TOOLCACHE_KEEP`) | toolcache の version |  |
| runner の古い version | `supersededRunner` | cleanup | runner の自動更新が残した `bin.<version>`、`externals.<version>`、installer の archive、`_work/_update`。24 時間より古いものだけを消す。`bin` と `externals` が link でない置き方では、`bin.<version>` と `externals.<version>` は、いま動いている runner そのものなので消さない。その置き方のとき、Linux は残りの 2 つも消さない。Windows は、installer の archive と `_work/_update` を消す | runner の置き場所, 掃除の対象 |  |
| 開発用の cache | `devCache` | cleanup | uv、bun、cargo、Go などが、もう一度取りに行けるものを置く場所。人の作業と job が同じものを使う。人が `just disk-gc` を動かしたときだけ消す | 掃除の対象 |  |
| 診断の記録 | `diagLog` | cleanup | runner が `_diag` に書く記録。job の失敗を後から調べる、ただ 1 つの手がかりなので、7 日は残す | runner の置き場所, 掃除の対象 |  |
| job の使用 | `folderUse` | cleanup | job が、掃除の対象を開いてから job が終わるまでの間。どの対象を使っているかを書き残す仕組みは、コードには無い。掃除に分かるのは、job がいるかどうかだけである | job, 掃除の対象 |  |
| 使用の印 | `lastUsedMark` | cleanup | workspace の中の `.runner-gc-last-used`。job の終わりに付くので、job の最中には付かない。印が無ければ、フォルダーの更新時刻で代える | workspace, job |  |
| 保存期間 | `retention` | cleanup | この時間より新しい対象は消さない。`RUNNER_GC_RETENTION`、既定は 2 時間。workspace は使用の印から、container と image は作られた時刻から数える。`disk-gc` は 1 回だけ読み、読めない値なら何も消さない。`runner_gc_win.ps1` は 2 か所で読み、読み方が違う | 掃除の対象, 使用の印 |  |
| container | `container` | podman | Podman の container。止まっていて、保存期間より前に作られたものだけを、強制せずに消す。検査の後で動き出したものは、Podman が断る | 掃除の対象, 保存期間 |  |
| image | `image` | podman | Podman の image。保存期間より前に作られ、どの container も使わず、保護の tag が無いものだけを、ID を 1 つずつ指して消す。情報を 1 つでも読めなければ残す | 掃除の対象, 保存期間, container |  |
| 保護の tag | `keepTag` | podman | `keep/` で始まる tag。1 つでも付いていれば、image を残す(`RUNNER_GC_KEEP_TAG_PREFIX`) | image |  |
| 掃除 | `sweep` | cleanup | 対象を一覧にし、残すか消すかを決め、消す 1 回の動き。job がいれば、何も消さずに終わる | 掃除の対象, job の検査 |  |
| job の終わりの掃除 | `jobEndSweep` | cleanup | job が終わるたびに、runner の hook が起こす掃除。`Runner.Worker` の中から呼ばれるので、その job を数えない。0 以外で終わると、job の失敗になる。だから Linux の hook は、掃除が失敗しても 0 で終わる | 掃除, job, ほかの job |  |
| 毎時の掃除 | `hourlySweep` | cleanup | job が来ない間にもたまる分を、1 時間に 1 回消す掃除。Linux は systemd の timer、Windows は task が起こす | 掃除 |  |
| dry run | `dryRun` | cleanup | 消すはずのものを出すだけで、何も消さない掃除 | 掃除 |  |
| 強制 | `force` | cleanup | job がいても掃除を進める指定。Linux では、Podman の段だけに効く。Windows では、workspace の前の検査も飛ばす。直した設計には無い。`disk-gc caches` も持たない。Linux では別に、置き場所を 1 つ指した人が、その workspace の段の検査だけを飛ばせる(`RUNNER_GC_ALLOW_BUSY`) | 掃除, job の検査 |  |
| 掃除の中断 | `sweepInterruption` | cleanup | 掃除が、フォルダーを消している途中で止まること。task の 30 分の上限、再起動、`wsl --shutdown` で起きる。job は、その後も始まる | 掃除 |  |
| 消しかけのフォルダー | `tornFolder` | cleanup | 中身の一部だけが消えたフォルダー。toolcache の version では、中身が欠けたまま `<arch>.complete` だけが残りうる。コードには、これを見分ける仕組みが無い | 掃除の対象, 掃除 |  |
| ごみ置き場 | `trash` | cleanup | 消すと決めたフォルダーを、消し終わるまで置く場所。元と同じ disk に置く。job は、この中を見ない。`disk-gc` が使う。Windows の runner の掃除には、まだ無い | 掃除の対象, 掃除 |  |
| 掃除の鍵 | `sweepLock` | cleanup | 同じごみ置き場を使う掃除を、同時に 1 つに限るもの。job の検査より先に取り、掃除の process が終わるか落ちると、OS が外す。取れなかった掃除は、そのごみ置き場を使うものを、何も消さずに終わる。`disk-gc` が使う。Windows の runner の掃除には、まだ無い | 掃除, ごみ置き場 |  |
| ごみ置き場への移動 | `retirement` | cleanup | フォルダーを rename でごみ置き場へ移し、job の検査をもう一度してから消すこと。job がいるか、分からなければ、元の場所へ戻す。job がもう同じ場所に作り直していれば、戻さずに置いておく。`disk-gc` が使う。ただし、`mise prune` は自分で消すので、通らない。Windows の runner の掃除には、まだ無い | ごみ置き場, job の検査, 分からない, job の使用 |  |

### 主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 用語集に、ID の重なり、無い語への参照、循環する定義は無い | 掃除, 掃除の対象, job | Lean: `Glossary.DiskCleanup.terms_wellFormed` |
| 反例あり | いまのコードで、同じ保存期間の値は、どの段でも同じ長さに読まれる(コードから写した読み方で比べた) | 保存期間 | Lean (否定を証明): `Glossary.DiskCleanup.readings_differ` |
| 証明済み | いまのコードで、単位を付けた整数(0 で始まらないもの)なら、1970 年より前にならない長さでは、どの段でも同じ長さに読まれる(コードから写した読み方で比べた) | 保存期間 | Lean: `Glossary.DiskCleanup.readings_agree` |
| 反例あり | いまの Windows の runner の掃除(検査してから、その場で消す)では、job が使っているフォルダーの中身は消されない | 掃除, job の検査, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `in_place.contentKept` |
| 反例あり | いまの Windows の runner の掃除では、job は、消しかけのフォルダーを開かない | 掃除, 消しかけのフォルダー, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `in_place.neverOpensTorn` |
| 反例あり | いまの Windows の runner の掃除では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | 掃除の中断, 消しかけのフォルダー | Quint 反例: `Spec/folder_removal.qnt` `in_place.restIsWhole` |
| 証明済み | 直した設計(同時に動く掃除を 1 つに限り、ごみ置き場へ移し、調べ直してから消す)では、掃除がいつ中断しても、job が使っているフォルダーの中身は消されない | ごみ置き場への移動, 掃除の鍵, ごみ置き場, job の検査, job の使用, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.contentKept` |
| 証明済み | 直した設計では、job は、消しかけのフォルダーを開かない | ごみ置き場への移動, ごみ置き場, 消しかけのフォルダー, job の使用 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.neverOpensTorn` |
| 証明済み | 直した設計では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, ごみ置き場, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.restIsWhole` |
| 証明済み | 直した設計では、job の終わりの掃除が、すべての step を終えたその job を数えなくても、ほかの job が使っているフォルダーの中身は消されない | ごみ置き場への移動, job の終わりの掃除, ほかの job, job の使用 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.contentKept` |
| 証明済み | 直した設計では、job の終わりの掃除が中断しても、job は、消しかけのフォルダーを開かない | ごみ置き場への移動, job の終わりの掃除, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.neverOpensTorn` |
| 証明済み | 直した設計では、job の終わりの掃除が中断しても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, job の終わりの掃除, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.restIsWhole` |
| 反例あり | 直した設計で、同じごみ置き場を使う掃除が 2 つ同時に動いても、job が使っているフォルダーの中身は消されない | ごみ置き場への移動, 掃除の鍵, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `retired_without_lock.contentKept` |
| 反例あり | 直した設計で、同じごみ置き場を使う掃除が 2 つ同時に動いても、job は、消しかけのフォルダーを開かない | ごみ置き場への移動, 掃除の鍵, 消しかけのフォルダー, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `retired_without_lock.neverOpensTorn` |
| 反例あり | 直した設計で、同じごみ置き場を使う掃除が 2 つ同時に動いても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, 掃除の鍵, 消しかけのフォルダー | Quint 反例: `Spec/folder_removal.qnt` `retired_without_lock.restIsWhole` |
| 反例あり | 直した設計で、「分からない」を「いない」と読んでも、job が使っているフォルダーの中身は消されない | ごみ置き場への移動, 分からない | Quint 反例: `Spec/folder_removal.qnt` `retired_unknown_is_idle.contentKept` |
| 反例あり | 直した設計で、job の途中の step が起こした掃除がその job を数えなくても、job が使っているフォルダーの中身は消されない | ごみ置き場への移動, ほかの job, 開発用の cache | Quint 反例: `Spec/folder_removal.qnt` `retired_caller_ignored.contentKept` |
| 反例あり | 直した設計では、job が使っているフォルダーは、いつも元の場所に在る | ごみ置き場への移動, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `retired.pathKept` |
| 反例あり | 直した設計では、掃除が終わるか中断した後には、job が使っているフォルダーは元の場所に在る | ごみ置き場への移動, job の使用, 掃除の中断 | Quint 反例: `Spec/folder_removal.qnt` `retired.pathBackAfterSweep` |
| 未決定 | 検査と移動の間(ごく短い)に始まった job は、使い始めたフォルダーの場所を失って、失敗しうる。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか? | ごみ置き場への移動, job, job の使用 | 業務側への質問。空白を示す反例: `Spec/folder_removal.qnt` `retired.pathKept`, `Spec/folder_removal.qnt` `retired.pathBackAfterSweep` |
| 未決定 | ある道具について、workflow が使う系列が 5 つを超えたら、消えた系列は job のたびに取り直しになる。残す数は、誰が、何を見て決めるか? | 系列, toolcache の version | 業務側への質問。モデルで示せない理由: どの系列を使うかは各 repo の workflow に書いてあり、runner の中からは見えない |
| 未決定 | job の検査が失敗し続けると、掃除は何も消さず、いつか disk が埋まる。何回続いたら、誰に知らせるか? | 分からない, job の検査, 掃除 | 業務側への質問。モデルで示せない理由: 知らせる相手と、待ってよい回数は、運用の決めごとである |

## Jev の起動と deploy

### 用語

| 用語 | ID | 文脈 | 定義 | 定義依存 | 関連 |
|---|---|---|---|---|---|
| 起動 | `launch` | jev | `j-cc` か `j-pi` の 1 回。鍵を読み、Jev に 1 回たずねて effort を決め、proxy を用意し、host(Claude Code か Pi)を起こす。いつ落ちてもよい |  |  |
| deploy | `deployment` | piHome | `just pi-extensions-install` の 1 回。Pi の package、拡張、agent、EGM の bundle を置く。段ごとに進み、どの段でも止まりうる |  |  |
| 中断 | `interruption` | jev | 起動か deploy が、途中で終わること。Ctrl-C、電源断、強制終了、待ちの上限。止まるのは起動と deploy だけで、起こした proxy と、置いたファイルはその後も残る | 起動, deploy |  |
| proxy 無しの起動 | `directLaunch` | jev | proxy が使えないときに通る道。host は必ず起きる。Jev の経路が壊れても、起動そのものは止めない | 起動 |  |
| proxy | `proxy` | proxy | headroom の proxy の process。1 つの port を持ち、起動より長く生きる。次の起動が使い回す。1 台の machine に 1 つで足りる |  |  |
| 起動の鍵 | `launchLock` | proxy | 「確かめる・選ぶ・起こす・記録する」を同時に 1 つに限る鍵。`~/.cache/jev/headroom.lock` を OS の鍵で取る(Unix は flock、Windows は共有を許さない open)。ファイルは消さない。鍵は OS が持つので、起動がどう落ちても次の起動に残らない。鍵が空かない起動は、待たずに proxy 無しで起こす | 起動, proxy |  |
| 記録 | `proxyRecord` | proxy | `~/.cache/jev/headroom.json` に書いた port。次の起動が proxy を見つける唯一の手がかりで、当たりでしかない。使う前に必ず確かめ直す | proxy |  |
| `/health` の答え | `healthAnswer` | proxy | proxy が自分で用意できたという答え。起動の外で決まり、止められず、遅れて来る。決まった形(`service` が `headroom-proxy`、`ready` が真)でなければ、使わない | proxy |  |
| 待ちの上限 | `readyDeadline` | proxy | 用意できるのを待つ上限。過ぎたら、起こした proxy を止めて proxy 無しで起動する | `/health` の答え, proxy 無しの起動 |  |
| 見つけられない proxy | `lostProxy` | proxy | 動いているのに、どの記録も指していない proxy。誰も使わず、誰も止めず、port と memory を持ち続ける | proxy, 記録 |  |
| 置き場所 | `destination` | piHome | `~/.pi/agent/extensions/<名前>.ts` のように、1 つのファイルが座る場所。中身は 1 つだけで、持ち主は我々か人のどちらかである | deploy |  |
| 我々が置いたファイル | `placedByUs` | piHome | この checkout の source への symlink か、1 行目に我々の印を持つファイル。deploy が置き換えてよく、source が無くなれば退役させてよいのは、これだけである | 置き場所 |  |
| いまの source と同じファイル | `currentFile` | piHome | source への symlink か、source と 1 byte も違わないコピー。鍵を渡してよいのはこれだけである。1 行目の印だけでは、中身が source と同じとは言えない | 我々が置いたファイル |  |
| 古い我々のコピー | `staleFile` | piHome | 1 行目の印は我々のものだが、いまの source と同じではないコピー。`git pull` のたびに、次の `just deploy` までの間ずっとこの形になる。人が中身だけ書き換えたものと、この時点では見分けられない。deploy はどちらも置き換え、起動はどちらにも鍵を渡さず、理由と直し方を 1 行出す | 我々が置いたファイル, いまの source と同じファイル |  |
| 人のファイル | `userFile` | piHome | 置き場所に在る、我々が置いたのではない中身。deploy は決して置き換えず、退役もさせず、理由を出して次の置き場所に進む | 置き場所, 我々が置いたファイル |  |
| 引き取り | `takeOver` | piHome | 上流の道具(`rtk init`)がそのまま書いたファイルを、我々のものに置き換えること。中身が上流の書いたものと同じときだけ認める | 置き場所, 我々が置いたファイル |  |
| 退役 | `retirement` | piHome | source の無くなった拡張を、置き場所から消すこと。我々が置いたと印で分かるものだけを消す | 置き場所, 我々が置いたファイル |  |
| 鍵ファイル | `keyFile` | jev | `~/.config/jev/env`(無ければ `~/.env`)。`TYPESAFE_API_KEY` の行を持つ。他人が読めるなら使わない。読み込むだけで、shell として実行はしない | 起動 |  |
| 権限の判定 | `aclVerdict` | jev | 鍵ファイルを使ってよいかの判定。POSIX では、持ち主が自分で、group と other に権限が無いこと。Windows では、持ち主と Allow の ACE が全部、自分か SYSTEM か Administrators であること | 鍵ファイル |  |
| 鍵の受け渡し | `keyHandoff` | piHome | Pi の拡張にだけ、環境変数で鍵を 1 回渡すこと。拡張は読み込みの直後に環境から消すので、bash の道具にも子の session にも見えない。渡してよいのは、置いてある拡張がいまの source と同じファイルのときだけである。確かめた時と Pi がそれを読む時は別なので、その間に差し替えられないことまでは約束しない | 鍵ファイル, いまの source と同じファイル |  |
| effort の決め方 | `effortChoice` | jev | Jev の答えから effort を決める規則。構造の厳しさを先に見て、0.7 以上なら high。そうでなければ difficulty を見て、確信度が 0.5 未満なら medium、score が 1.5 以上なら high、ほかは medium | 起動 |  |

### 主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 用語集に、ID の重なり、無い語への参照、循環する定義は無い | 起動, proxy, 置き場所 | Lean: `Glossary.JevLaunch.terms_wellFormed` |
| 証明済み | 構造の厳しさが 0.7 以上なら、difficulty が何であっても high になる(コードから写した判定で確かめた) | effort の決め方 | Lean: `Glossary.JevLaunch.strict_structure_wins` |
| 証明済み | 構造の厳しさがそれに満たないとき、difficulty が使えなければ medium になる(コードから写した判定で確かめた) | effort の決め方 | Lean: `Glossary.JevLaunch.unusable_difficulty_is_medium` |
| 反例あり | いまの Windows の判定は、直した判定と同じ答えを出す(コードから写した判定で比べた) | 鍵ファイル, 権限の判定 | Lean (否定を証明): `Glossary.JevLaunch.verdicts_differ` |
| 証明済み | 直した判定が「他人は読めない」と答えるのは、持ち主が自分か SYSTEM か Administrators のときだけである | 鍵ファイル, 権限の判定 | Lean: `Glossary.JevLaunch.repaired_needs_a_trusted_owner` |
| 反例あり | 鍵が無く、用意できてから記録する設計(移行前の Python)では、1 台の machine で動いている proxy は多くても 1 つである | proxy, 起動, 起動の鍵 | Quint 反例: `Spec/proxy_handover.qnt` `now.atMostOneProxy` |
| 反例あり | 鍵が無い設計(移行前の Python)では、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つである | proxy, 起動の鍵, 起動 | Quint 反例: `Spec/proxy_handover.qnt` `now.noTwoInFlight` |
| 反例あり | 用意できてから記録する設計(移行前の Python)では、起動が全部終わったとき、見つけられない proxy は残らない | 中断, 見つけられない proxy, 記録 | Quint 反例: `Spec/proxy_handover.qnt` `now.settledNoLostProxy` |
| 証明済み | 鍵で 1 つに限ると、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つになる | 起動の鍵, 起動, proxy | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `locked.noTwoInFlight` |
| 反例あり | 鍵で 1 つに限っても、用意できてから記録する限り、中断した起動が残した proxy は見つけられないままになる | 中断, 見つけられない proxy, 記録, 起動の鍵 | Quint 反例: `Spec/proxy_handover.qnt` `locked.settledNoLostProxy` |
| 反例あり | 鍵で 1 つに限れば、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 起動の鍵 | Quint 反例: `Spec/proxy_handover.qnt` `locked.atMostOneProxy` |
| 反例あり | 起こす前に port を記録すれば、中断した起動が残した proxy は、いつでも次の起動が見つける | 中断, 見つけられない proxy, 記録 | Quint 反例: `Spec/proxy_handover.qnt` `recorded_first.settledNoLostProxy` |
| 反例あり | 起こす前に port を記録すれば、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録 | Quint 反例: `Spec/proxy_handover.qnt` `recorded_first.atMostOneProxy` |
| 証明済み | 記録に起こし始めた時刻も書き、待ちの上限より若い記録の port が答えないときは別の port を選ばずにその port を待てば、起動が全部終わったとき、見つけられない proxy は残らない(仮定: proxy は上限までに用意できるか、そうでなければ process ごと終わる) | 中断, 見つけられない proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `waits_for_record.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `waits_for_record.atMostOneProxy` |
| 証明済み | 同じ設計で、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つである | 起動の鍵, 起動, proxy | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `waits_for_record.noTwoInFlight` |
| 証明済み | 同じ設計で、通すのは `/health` が headroom として答えた proxy だけである | 記録, `/health` の答え, proxy 無しの起動 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `waits_for_record.usesOnlyReadyProxy` |
| 反例あり | その仮定を外し、用意の途中で上限が過ぎうるとすると、同じ設計でも見つけられない proxy が残る | 待ちの上限, 中断, 見つけられない proxy | Quint 反例: `Spec/proxy_handover.qnt` `waits_without_the_assumption.settledNoLostProxy` |
| 反例あり | 同じく仮定を外すと、1 台の machine で動いている proxy が 2 つになりうる | 待ちの上限, proxy | Quint 反例: `Spec/proxy_handover.qnt` `waits_without_the_assumption.atMostOneProxy` |
| 反例あり | 記録を信じて `/health` で確かめ直さずに通すと、まだ用意できていない proxy に通してしまう | 記録, `/health` の答え | Quint 反例: `Spec/proxy_handover.qnt` `trusts_the_record.usesOnlyReadyProxy` |
| 証明済み | 記録に proxy の素性も書き、記録された proxy が生きている間は別の port を選ばなければ、仮定を置かなくても、見つけられない proxy は残らない | 中断, 見つけられない proxy, 記録, 起動の鍵 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `recorded_with_identity.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `recorded_with_identity.atMostOneProxy` |
| 反例あり | 置き場所にファイルが在るかだけで渡しても、鍵が渡るのはいまの source と同じファイルのときだけである | 鍵の受け渡し, いまの source と同じファイル, 置き場所 | Quint 反例: `Spec/extension_placement.qnt` `exists_only.keyOnlyToOwnExtension` |
| 反例あり | 直接書き込む deploy では、書きかけのものが残らない | deploy, 中断 | Quint 反例: `Spec/extension_placement.qnt` `exists_only.noTornWrite` |
| 反例あり | 直接書き込む deploy では、中断しても、もう一度動かせば直る | deploy, 中断, 人のファイル | Quint 反例: `Spec/extension_placement.qnt` `exists_only.rerunRecovers` |
| 反例あり | 1 行目の印だけで鍵を渡しても、鍵が渡るのはいまの source と同じファイルのときだけである | 鍵の受け渡し, 我々が置いたファイル, 古い我々のコピー | Quint 反例: `Spec/extension_placement.qnt` `marked_only.keyOnlyToOwnExtension` |
| 反例あり | 「我々が置いたか」を見ない deploy でも、人のファイルは置き換えも退役もされない | 人のファイル, 置き場所, deploy | Quint 反例: `Spec/extension_placement.qnt` `replaces_anything.userFileUntouched` |
| 証明済み | source への link か、source と 1 byte も違わないときだけ渡せば、鍵が渡るのはいまの source と同じファイルのときだけになる | 鍵の受け渡し, いまの source と同じファイル | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.keyOnlyToOwnExtension` |
| 証明済み | 我々が置いたと分かるものしか置き換えず、退役もさせなければ、人がいつ置き場所にファイルを置いても、deploy はそれを触らない | 人のファイル, 置き場所, deploy, 我々が置いたファイル | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.userFileUntouched` |
| 証明済み | 一時ファイルに書いてから rename すれば、書きかけのものは残らない | deploy, 中断 | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.noTornWrite` |
| 証明済み | 一時ファイルに書いてから rename すれば、どこで中断しても、もう一度動かせば直る | deploy, 中断, 人のファイル | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.rerunRecovers` |

