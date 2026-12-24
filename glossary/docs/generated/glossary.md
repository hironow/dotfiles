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

## agent home への書き込み

### 用語

| 用語 | ID | 文脈 | 定義 | 定義依存 | 関連 |
|---|---|---|---|---|---|
| 宣言 | `declaration` | skill | この repo が各 machine に置くと決めた skill の一覧。`dump/harness/skill-lock.json` に commit する |  |  |
| store | `store` | skill | skills CLI が skill の中身を入れる場所。`~/.agents/skills/<名前>`。書くのは CLI だけで、置く仕事は読むだけである |  |  |
| agent home | `agentHome` | skill | agent 1 つの設定のフォルダー。`~/.claude`、`~/.codex` など。一覧は `dump/harness/agent-homes.json` にある |  |  |
| consumer | `consumer` | skill | agent home の中の、skill 1 つの置き場所。`<home>/skills/<名前>`。在るのは、store への link、中身の複製、人のもの、のどれかで、無いこともある | store, agent home |  |
| 人の直し | `personsEdit` | skill | 人が consumer に書いた中身。複製を直したものと、自分で置いたものの両方。どこにも控えが無いので、消すと戻らない | consumer |  |
| 印 | `mark` | skill | 中身から計算した値(fingerprint)。中身が 1 byte でも違えば、別の印になる | consumer |  |
| 配置の記録 | `placementRecord` | skill | この道具が複製で置いた skill と、その印の一覧。home ごとの `skills/.skills-lock-state.json` | 印, agent home |  |
| 自分の複製 | `ownCopy` | skill | この道具が置いた後、だれも直していない複製。印が配置の記録と同じなら、そうみなす。次の回は、これを新しい中身に置き換えてよい | 配置の記録, 印, 人の直し |  |
| 強制 | `force` | skill | 人の直しも置き換える指定(`--force`)。その 1 回だけに効く | 人の直し |  |
| 置き換え | `swap` | skill | consumer の中身を新しいものにする 4 つの段。一時名で作る、いまのものを退避名へ rename する、一時名を本名へ rename する、退避を消す。2 つの rename の間は、本名が空になる | consumer |  |
| 置き換えの名前 | `swapNames` | skill | 1 回の置き換えのために作る、一時名と退避名。毎回変え、置き換えの前に配置の記録へ書く。いまの Python は、いつも同じ名前を使う | 置き換え, 配置の記録 |  |
| 残りもの | `leftover` | skill | 置き換えの名前に見えるフォルダーで、終わった後にも在るもの。配置の記録に名前が在れば、この道具のものである。無ければ、人のものかもしれないので触らない | 置き換えの名前 |  |
| 次の印 | `nextMark` | skill | 一時名に作った中身の印。本名へ入れる前に、配置の記録へ `next` として書く。前の印は消さない。置き終えたら、これが印になる | 印, 置き換え, 配置の記録 |  |
| 片付け | `recovery` | skill | 前の回の残りものを、配置を始める前に片付けること。退避が在って本名が空なら戻し、本名が在れば退避を消し、一時名のものは消す。宣言から外れた skill も見る | 残りもの, 置き換えの名前, 次の印, 宣言 |  |
| 配置の鍵 | `placeLock` | skill | 同じ home に置く仕事を、同時に 1 つに限るもの。配置の記録を読む前に取り、process が終わるか落ちると、OS が外す。取れなければ、その home には何も書かない | agent home, 配置の記録 |  |
| 配置の停止 | `placeInterruption` | skill | 置く仕事が、置き換えのどこかで止まること。process が落ちる、machine が落ちる、人が止める、rename が失敗する、のどれでも起きる | 置き換え |  |
| 移行 | `migration` | plugin | 使うのをやめた plugin をひとそろい、home ごとに 1 度だけ off にすること。宣言の `retired` の 1 件 | agent home |  |
| 確認 | `confirmation` | plugin | 移行の plugin が全部 off になったことを、一覧を読み直して確かめること | 移行 |  |
| 移行の記録 | `migrationRecord` | plugin | その home で済んだ移行の一覧。`claude-plugins.sync-state.json`。確認の後に書く。読めなければ、その home では移行を 1 つもしない | 移行, 確認 |  |
| 人の選択 | `personsChoice` | plugin | 移行が off にした plugin を、人が on に戻すこと。記録が在れば、次の回は止め直さない | 移行 |  |
| 移行の停止 | `migrationInterruption` | plugin | 移行が、plugin を off にしてから記録を書き終えるまでの間に止まること | 移行, 移行の記録 |  |

### 主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 用語集に、ID の重なり、無い語への参照、循環する定義は無い | 宣言, consumer, 移行 | Lean: `Glossary.AgentHomeWrites.terms_wellFormed` |
| 反例あり | いまの Python の置き方では、どこで止まっても、人の直しは、新しいものが入る前に消えない | 置き換え, 配置の停止, 人の直し | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.personKept` |
| 反例あり | いまの Python の置き方では、退避名に見える人のファイルは、消されない | 置き換えの名前, 残りもの | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.strayKept` |
| 反例あり | いまの Python の置き方では、置いた直後に止まっても、次の回は、自分の複製と人の直しを取り違えない | 自分の複製, 配置の記録, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.readsRight` |
| 反例あり | いまの Python の置き方では、2 つの rename の間で止まっても、次の回は、前に在ったものを戻す | consumer, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.comesBack` |
| 反例あり | いまの Python の置き方では、置く仕事が 2 つ重なっても、本名に、写している途中のものは入らない | consumer, 配置の鍵 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.neverPartial` |
| 証明済み | 直した設計では、どこで止まっても、人の直しは、強制が無ければ置き換えられず、新しいものが入る前に消えることもない | 置き換え, 片付け, 配置の停止, 人の直し, 強制 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.personKept` |
| 証明済み | 直した設計では、どこで止まっても、配置の記録に名前の無い残りものは、消されも rename もされない | 置き換えの名前, 残りもの, 片付け, 配置の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.strayKept` |
| 証明済み | 直した設計では、どこで止まっても、その間に store が変わっても、自分の複製と人の直しを取り違えない | 自分の複製, 次の印, 配置の記録, 配置の停止, store | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.readsRight` |
| 証明済み | 直した設計では、どこで止まっても、次の回の片付けが終われば、前に在った skill の本名は空ではない。宣言から外れた skill でもそうである | 片付け, consumer, 宣言, 配置の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.comesBack` |
| 証明済み | 直した設計では、どこで止まっても、本名に、写している途中のものは無い | 置き換え, consumer, 配置の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.neverPartial` |
| 証明済み | 直した設計では、store そのものを link 越しに見ている consumer には、触らない | consumer, store | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.storeKept` |
| 証明済み | 直した設計では、配置の記録が読めない home には、何も書かない | 配置の記録, agent home | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.noBlindWrite` |
| 反例あり | 直した設計で、置き換えの名前がいつも同じでも、退避名に見える人のファイルは消されない | 置き換えの名前, 片付け, 残りもの | Quint 反例: `Spec/agent_home_writes.qnt` `placement_fixed_names.strayKept` |
| 反例あり | 直した設計で、宣言に在る skill だけを片付けても、前に在った skill の本名は空のままにならない | 片付け, 宣言, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_declared_only.comesBack` |
| 反例あり | 直した設計で、印を置いた後にだけ書いても、自分の複製と人の直しを取り違えない | 次の印, 自分の複製, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_record_last.readsRight` |
| 反例あり | 直した設計で、強制の回が、置き換える前にいま在るものの印を記録に書いても、次の回は、強制無しに人の直しを置き換えない | 印, 強制, 人の直し, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_force_fingerprint.personKept` |
| 反例あり | 直した設計で、鍵が無く、置く仕事が 2 つ重なっても、人の直しは、強制無しに置き換えられない | 配置の鍵, 人の直し | Quint 反例: `Spec/agent_home_writes.qnt` `placement_without_lock.personKept` |
| 反例あり | 直した設計で、鍵が無く、置く仕事が 2 つ重なっても、自分の複製と人の直しを取り違えない | 配置の鍵, 自分の複製 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_without_lock.readsRight` |
| 反例あり | 直した設計で、鍵が無く、置く仕事が 2 つ重なっても、前に在った skill の本名は空のままにならない | 配置の鍵, 片付け, consumer | Quint 反例: `Spec/agent_home_writes.qnt` `placement_without_lock.comesBack` |
| 反例あり | いまの Python の書き方(記録のファイルへ直に書く)では、書いている途中で止まっても、読めない記録は残らない | 移行の記録, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_today.recordWhole` |
| 証明済み | 直した書き方(一時ファイルに書いてから rename する)では、書いている途中で止まっても、読めない記録は残らない | 移行の記録, 移行の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.recordWhole` |
| 証明済み | 直した書き方では、記録した後に人が on に戻した plugin は、また off にならない | 移行の記録, 人の選択 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.choiceAfterRecordKept` |
| 証明済み | 直した書き方では、どこで止まっても、済んだという記録が在れば、移行は plugin を一度は off にしている | 移行の記録, 確認, 移行の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.doneMeansTurnedOff` |
| 反例あり | 直した書き方では、どこで止まっても、人が on に戻した plugin は、また off にならない | 移行の記録, 確認, 人の選択, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept` |
| 反例あり | 記録を先に書いて、それから off にしても、済んだという記録が在れば、移行は plugin を一度は off にしている | 移行の記録, 確認, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` |
| 未決定 | off にしてから記録を書くまでの間に止まり、その後で人が on に戻すと、次の回はまた off にする。道具には、止める前に落ちたのか、人が戻したのかが見分けられない。それを受け入れるか、on になっている理由を人に聞くか? | 移行, 人の選択, 移行の停止 | 業務側への質問。空白を示す反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept`, `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` |
| 未決定 | 配置の記録に名前の無い残りものは、消さずに、毎回 1 行で知らせるだけにする。だれが、いつ片付けるか? | 残りもの, 置き換えの名前 | 業務側への質問。モデルで示せない理由: 人のファイルかどうかは中身を見た人にしか分からず、道具の状態には現れない |

