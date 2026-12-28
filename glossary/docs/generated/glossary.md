<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 用語と主張

## runner と disk の掃除

### 用語

| 用語 | ID | 文脈 | 定義 | 定義依存 | 関連 |
|---|---|---|---|---|---|
| runner の置き場所 | `runnerInstall` | runner | GitHub Actions の runner を入れたフォルダー。`_work`、`_diag`、`bin` を持つ。1 台の machine に、Windows のものと WSL のものが 1 つずつ在りうる |  |  |
| job | `job` | runner | runner が 1 回に受け持つ仕事。動いている間は `Runner.Worker` という process が見える。Windows では、その program のファイル名 `Runner.Worker.exe` で見える。いつ始まるかは GitHub が決め、掃除からは止められない | runner の置き場所 |  |
| ほかの job | `foreignJob` | runner | 掃除を起こした job ではない、動いている job。掃除の process の先祖に、その `Runner.Worker` がいない | job |  |
| job の検査 | `jobCheck` | runner | いま job が動いているかを、process の一覧で 1 回調べること。答えは「いる」「いない」「分からない」の 3 つ。調べた時点の観察で、鍵ではない。`disk-gc runner` は、process の一覧を、Unix では `ps`、Windows では OS に直接たずねて取る。`disk-gc caches` は、`Runner.Worker` がいるかだけを、Unix では `pgrep -ax`、Windows では `tasklist` にたずねる。`disk-gc` は、掃除を起こした job も数える。数えずに済ませるのは、job の終わりの掃除が、自分を起こした job を除くときだけである | job, ほかの job |  |
| 分からない | `unknownAnswer` | runner | process の一覧が取れず、job がいるとも、いないとも言えない答え。一覧が全部そろっていなければ、そう読む。`disk-gc` は区別して、何も消さずに止まる | job の検査 |  |
| 掃除の対象 | `target` | cleanup | 消してよいかを判断する単位。フォルダー 1 つ、container 1 つ、image 1 つなど。job が使っている間に消してはいけない |  |  |
| workspace | `workspace` | cleanup | repo 1 つの checkout と、build がその中に書いたもの。runner の `_work/<repo>`。runner 自身のフォルダー(`_actions`、`_diag`、`_PipelineMapping`、`_temp`、`_tool`、`_update`)は含まない | runner の置き場所, job, 掃除の対象 |  |
| toolcache の version | `toolVersion` | cleanup | `setup-*` が入れた道具の version 1 つ。`_work/_tool/<道具>/<version>/`。中に `<arch>.complete` があると、runner は「入っている」と読む。中身だけを消すと、入っているのに使えない状態になるので、version のフォルダーごと消す。どちらの OS も同じ core を通る | runner の置き場所, 掃除の対象 |  |
| 系列 | `toolSeries` | cleanup | toolcache の version の、major と minor までが同じ集まり。`1.25.8` と `1.25.11` は、同じ `1.25` の系列である。新しい順に 5 つの系列を残し、それぞれの中でいちばん新しい version だけを残す(`RUNNER_GC_TOOLCACHE_KEEP`) | toolcache の version |  |
| runner の古い version | `supersededRunner` | cleanup | runner の自動更新が残した `bin.<version>`、`externals.<version>`、installer の archive(Unix は `.tar.gz`、Windows は `.zip`)、`_work/_update`。24 時間より古いものだけを消す。`bin` と `externals` が link でない置き方では、`bin.<version>`、`externals.<version>`、`_work/_update` は、いま動いている runner そのものかもしれないので、どちらの OS も消さない。installer の archive は runner の一部ではないので、link と関係なく消す | runner の置き場所, 掃除の対象 |  |
| 開発用の cache | `devCache` | cleanup | uv、bun、cargo、Go などが、もう一度取りに行けるものを置く場所。人の作業と job が同じものを使う。人が `just disk-gc` を動かしたときだけ消す | 掃除の対象 |  |
| 診断の記録 | `diagLog` | cleanup | runner が `_diag` に書く記録。job の失敗を後から調べる、ただ 1 つの手がかりなので、7 日は残す | runner の置き場所, 掃除の対象 |  |
| 一時ファイル | `scratchFile` | cleanup | job が `_work/_temp` に書いた一時のファイルとフォルダー。runner は job ごとに作り直すが、取り消された job の分は残る。Windows の runner だけが使う。Linux の runner は、disk 上の別のフォルダーを `TMPDIR` に使う。診断の記録と同じ日数だけ残す | runner の置き場所, 掃除の対象, 診断の記録 |  |
| 置き去りのプログラム | `renamedProgram` | cleanup | bun の導入が、使用中で上書きできずに名前を変えて残した `*.stale-*`。1 つが数十 MB あり、bun 自身の掃除は次の導入のときにしか動かない。変えたばかりのものは、まだ process が握っているので、1 日より古いものだけを消す。Windows だけにある | 掃除の対象 |  |
| job の使用 | `folderUse` | cleanup | job が、掃除の対象を開いてから job が終わるまでの間。どの対象を使っているかを書き残す仕組みは、コードには無い。掃除に分かるのは、job がいるかどうかだけである | job, 掃除の対象 |  |
| 使用の印 | `lastUsedMark` | cleanup | workspace の中の `.runner-gc-last-used`。job の終わりに付くので、job の最中には付かない。印が無ければ、フォルダーの更新時刻で代える | workspace, job |  |
| 保存期間 | `retention` | cleanup | この時間より新しい対象は消さない。`RUNNER_GC_RETENTION`、既定は 2 時間。workspace は使用の印から、container と image は作られた時刻から数える。`disk-gc` は、どの OS でも 1 回だけ読む。読めない値と、1970 年より前になる値では、何も消さずに理由を出す | 掃除の対象, 使用の印 |  |
| container | `container` | podman | Podman の container。止まっていて、保存期間より前に作られたものだけを、強制せずに消す。検査の後で動き出したものは、Podman が断る | 掃除の対象, 保存期間 |  |
| image | `image` | podman | Podman の image。保存期間より前に作られ、どの container も使わず、保護の tag が無いものだけを、name を最後の 1 つまで 1 つずつ外してから、ID を 1 つずつ指して消す。情報を 1 つでも読めなければ残す。強制はしない | 掃除の対象, 保存期間, container |  |
| image の name | `imageName` | podman | image に付いた tag(`podman image inspect` の `RepoTags`)。name が 2 つ以上ある image を、Podman は強制せずには消さない。掃除は、最後に見たときに在った name を、最後の 1 つを残して 1 つずつ外し、外した name を log に出してから、ID で image を消す。残した 1 つは image と一緒に消える。残すのは、最後に見た後に name が増えたとき、Podman 自身に断らせるためである。もう一度見たときに name が増えていれば、1 つも外さない。digest で取ったときの参照(`RepoDigests`)は name として数えられるが、`untag` も `rmi` も「tag not known」と断るので外せない(Podman 5.7.0 で確かめた)。その image は rmi の答えに従い、断られれば残る | image |  |
| 保護の tag | `keepTag` | podman | `keep/` で始まる tag。1 つでも付いていれば、image を残す(`RUNNER_GC_KEEP_TAG_PREFIX`) | image |  |
| 掃除 | `sweep` | cleanup | 対象を一覧にし、残すか消すかを決め、消す 1 回の動き。job がいれば、何も消さずに終わる | 掃除の対象, job の検査 |  |
| job の終わりの掃除 | `jobEndSweep` | cleanup | job が終わるたびに、runner の hook が起こす掃除。`Runner.Worker` の中から呼ばれるので、その job を数えない。0 以外で終わると、job の失敗になる。だから Linux の hook は、掃除が失敗しても 0 で終わる | 掃除, job, ほかの job |  |
| 毎時の掃除 | `hourlySweep` | cleanup | job が来ない間にもたまる分を、1 時間に 1 回消す掃除。Linux は systemd の timer、Windows は task が起こす | 掃除 |  |
| dry run | `dryRun` | cleanup | 消すはずのものを出すだけで、何も消さない掃除 | 掃除 |  |
| 時間の予算 | `timeBudget` | cleanup | job の終わりの掃除が、新しい削除を始めてよい長さ。掃除が始まってから 60 秒で、Podman とフォルダーのどの段も、同じ 1 つの予算を使う。過ぎたら新しい削除を始めず、Podman にも新しく尋ねず、残りは次の掃除に任せる。始めた削除と、もう尋ねた 1 つの答えは待つので、掃除はその分だけ長くなりうる。毎時の掃除と、人が動かした掃除には無い。何も消さない dry run も、この予算では止まらない | job の終わりの掃除, dry run |  |
| 強制 | `force` | cleanup | job がいても掃除を進める指定(`RUNNER_GC_FORCE`)。どちらの OS でも、Podman の段だけに効く。フォルダーの段には効かない。`disk-gc caches` は、この指定を持たない。別に、置き場所を 1 つ指した人が、その workspace の段の検査だけを飛ばせる(`RUNNER_GC_ALLOW_BUSY`) | 掃除, job の検査 |  |
| 掃除の中断 | `sweepInterruption` | cleanup | 掃除が、フォルダーを消している途中で止まること。task の 30 分の上限、再起動、`wsl --shutdown` で起きる。job は、その後も始まる | 掃除 |  |
| 消しかけのフォルダー | `tornFolder` | cleanup | 中身の一部だけが消えたフォルダー。toolcache の version では、中身が欠けたまま `<arch>.complete` だけが残りうる。コードには、これを見分ける仕組みが無い | 掃除の対象, 掃除 |  |
| ごみ置き場 | `trash` | cleanup | 消すと決めたフォルダーを、消し終わるまで置く場所。元と同じ disk に置く。job は、この中を見ない。どちらの OS の掃除も使う | 掃除の対象, 掃除 |  |
| 掃除の鍵 | `sweepLock` | cleanup | 同じごみ置き場を使う掃除を、同時に 1 つに限るもの。job の検査より先に取り、掃除の process が終わるか落ちると、OS が外す。取れなかった掃除は、そのごみ置き場を使うものを、何も消さずに終わる。どちらの OS の掃除も使う。Unix は `flock`、Windows は共有を許さずに開いたファイルで取る | 掃除, ごみ置き場 |  |
| ごみ置き場への移動 | `retirement` | cleanup | フォルダーを rename でごみ置き場へ移し、job の検査をもう一度してから消すこと。job がいるか、分からなければ、元の場所へ戻す。job がもう同じ場所に作り直していれば、戻さずに置いておく。どちらの OS の掃除も使う。ただし、`mise prune` は自分で消すので、通らない | ごみ置き場, job の検査, 分からない, job の使用 |  |

### 主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 用語集に、ID の重なり、無い語への参照、循環する定義は無い | 掃除, 掃除の対象, job | Lean: `Glossary.DiskCleanup.terms_wellFormed` |
| 反例あり | 元の Windows の掃除で、同じ保存期間の値は、どの段でも同じ長さに読まれた(コードから写した読み方で比べた) | 保存期間 | Lean (否定を証明): `Glossary.DiskCleanup.readings_differ` |
| 証明済み | 元の Windows の掃除でも、単位を付けた整数(0 で始まらないもの)なら、1970 年より前にならない長さでは、どの段でも同じ長さに読まれた(コードから写した読み方で比べた) | 保存期間 | Lean: `Glossary.DiskCleanup.readings_agree` |
| 反例あり | 元の設計(検査してから、その場で消す)では、job が使っているフォルダーの中身は消されない | 掃除, job の検査, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `in_place.contentKept` |
| 反例あり | 元の設計では、job は、消しかけのフォルダーを開かない | 掃除, 消しかけのフォルダー, job の使用 | Quint 反例: `Spec/folder_removal.qnt` `in_place.neverOpensTorn` |
| 反例あり | 元の設計では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | 掃除の中断, 消しかけのフォルダー | Quint 反例: `Spec/folder_removal.qnt` `in_place.restIsWhole` |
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
| 証明済み | いまの手順では、name が 2 つ以上残っている image は消えない(最後の 1 つを残して外してから、ID で消す) | image, image の name | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.oneNameAtMost` |
| 証明済み | いまの手順では、最後に見たときに在った数より多くの name は外さない | image の name | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.onlySeenNamesGo` |
| 証明済み | いまの手順では、もう一度見たときに、初めに見たときより name が増えていれば、1 つも外さない(増えた name は、job か人が付けたものである) | image の name, 保護の tag, job | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.noNameGoesWhenItGrew` |
| 証明済み | いまの手順では、最後に見たときに name が在った image は、その後に name が増えれば消えない | image, image の name, job | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.gainedStays` |
| 証明済み | いまの手順では、最後に見たときに name が在った image は、その後に保護の tag が付けば消えない | image, image の name, 保護の tag | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.protectedLaterStays` |
| 証明済み | いまの手順では、最後に見たときに name が在った image は、消えずに残るなら name を 1 つは持っている | image, image の name, container | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.stayingKeepsAName` |
| 証明済み | いまの手順(image を見る、job を調べる、container を全部見る、image をもう一度見る、最後の 1 つを残して name を外す、強制せずに消す)では、container が使っている image は消えない | image, container | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.usedStays` |
| 証明済み | いまの手順では、保存期間より新しい image も、ちょうど保存期間の image も消えない | image, 保存期間 | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.youngStays` |
| 証明済み | いまの手順では、最後に見たときに情報を読めなかった image は消えない | image | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.unreadStays` |
| 証明済み | いまの手順では、最後に見たときに保護の tag が付いていた image は消えない | image, 保護の tag | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.seenProtectedStays` |
| 証明済み | いまの手順では、job を調べたときに job が動いていれば、image は消えない(強制を除く) | image, job の検査, job | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.busyStays` |
| 証明済み | いまの手順では、tag の無い親の image は、一緒には消えない | image | Quint + TLC 全状態: `Spec/podman_image.qnt` `one_image.parentStays` |
| 反例あり | Podman に強制して消させても、container が使っている image は消えない | image, container | Quint 反例: `Spec/podman_image.qnt` `one_image_forced.usedStays` |
| 反例あり | `--no-prune` を付けずに消しても、tag の無い親の image は、一緒には消えない | image | Quint 反例: `Spec/podman_image.qnt` `one_image_pruning.parentStays` |
| 反例あり | 消す直前にもう一度見なくても、job を調べたときに保護の tag が付いていた image は消えない | image, 保護の tag | Quint 反例: `Spec/podman_image.qnt` `one_image_looked_at_once.earlierProtectedStays` |
| 反例あり | もう一度見たときに初めの数と比べなくても、その間に name が増えた image からは、1 つも外さない | image の name, job | Quint 反例: `Spec/podman_image.qnt` `one_image_untags_blindly.noNameGoesWhenItGrew` |
| 反例あり | 最後の 1 つの name も外してから消しても、最後に見たときに name が在った image は、その後に保護の tag が付けば消えない | image, image の name, 保護の tag | Quint 反例: `Spec/podman_image.qnt` `one_image_untags_all.protectedLaterStays` |
| 反例あり | 最後の 1 つの name も外してから消しても、最後に見たときに name が在った image は、消えずに残るなら name を 1 つは持っている | image, image の name, container | Quint 反例: `Spec/podman_image.qnt` `one_image_untags_all.stayingKeepsAName` |
| 反例あり | いまの手順では、消す瞬間に保護の tag が付いている image は消えない(name の無かった image に、最後に見た後で初めて付いた場合を含む) | image, 保護の tag | Quint 反例: `Spec/podman_image.qnt` `one_image.protectedStays` |
| 反例あり | いまの手順では、最後に見た後に name が増えた image は、name を 1 つも失わない | image の name, job | Quint 反例: `Spec/podman_image.qnt` `one_image.gainedLosesNone` |
| 反例あり | いまの手順では、job が取り、これから使う image は消えない | image, job | Quint 反例: `Spec/podman_image.qnt` `one_image.neededStays` |
| 未決定 | job の検査と削除の間(ごく短い)に始まった job が、古い image を使おうとして、container を作る前に失うことがある。job は取り直すか、失敗する。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか? | image, job, job の検査 | 業務側への質問。空白を示す反例: `Spec/podman_image.qnt` `one_image.neededStays` |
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
| 置き換え | `swap` | skill | consumer の中身を新しいものにする 4 つの段。一時名で作る、いまのものを退避名へ rename する、一時名を本名へ rename する、退避を消す。2 つの rename の間は、本名が空になる。何も無い consumer に link を置くだけなら、1 回の操作で済むので、使わない | consumer |  |
| 置き換えの名前 | `swapNames` | skill | 1 回の置き換えのために作る、一時名と退避名。毎回変え、使う前に配置の記録へ書く | 置き換え, 配置の記録 |  |
| 残りもの | `leftover` | skill | 置き換えの名前に見えるフォルダーで、終わった後にも在るもの。配置の記録に名前が在れば、この道具のものである。無ければ、人のものかもしれないので触らない | 置き換えの名前 |  |
| 次の印 | `nextMark` | skill | 一時名に作った中身の印。本名へ入れる前に、配置の記録へ `next` として書く。前の印は消さない。置き終えたら、これが印になる | 印, 置き換え, 配置の記録 |  |
| 片付け | `recovery` | skill | 前の回の残りものを、配置を始める前に片付けること。退避が在って本名が空なら戻し、本名が在れば退避を消し、一時名のものは消す。宣言から外れた skill も見る | 残りもの, 置き換えの名前, 次の印, 宣言 |  |
| 配置の鍵 | `placeLock` | skill | 同じ home に置く仕事を、同時に 1 つに限るもの。配置の記録を読む前に取り、process が終わるか落ちると、OS が外す。取れなければ、その home には何も書かない | agent home, 配置の記録 |  |
| 配置の停止 | `placeInterruption` | skill | 置く仕事が、置き換えのどこかで止まること。process が落ちる、machine が落ちる、人が止める、rename が失敗する、のどれでも起きる | 置き換え |  |
| 書きかけ | `scrap` | skill | 落ちた回が home に残す、配置の記録の下書きと、link を置けるか試した名前。配置の記録には載らない。この道具だけが作る名前なので、次の回が配置の鍵を取った後に消す | 配置の記録, 配置の鍵, 配置の停止 |  |
| 移行 | `migration` | plugin | 使うのをやめた plugin をひとそろい、home ごとに 1 度だけ off にすること。宣言の `retired` の 1 件 | agent home |  |
| 確認 | `confirmation` | plugin | 移行の plugin が全部 off になったことを、一覧を読み直して確かめること | 移行 |  |
| 移行の記録 | `migrationRecord` | plugin | その home で済んだ移行の一覧。`claude-plugins.sync-state.json`。確認の後に書く。読めなければ、その home では移行を 1 つもしない | 移行, 確認 |  |
| 人の選択 | `personsChoice` | plugin | 移行が off にした plugin を、人が on に戻すこと。記録が在れば、次の回は止め直さない | 移行 |  |
| 移行の停止 | `migrationInterruption` | plugin | 移行が、plugin を off にしてから記録を書き終えるまでの間に止まること | 移行, 移行の記録 |  |

### 主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 用語集に、ID の重なり、無い語への参照、循環する定義は無い | 宣言, consumer, 移行 | Lean: `Glossary.AgentHomeWrites.terms_wellFormed` |
| 反例あり | 前の Python の置き方では、どこで止まっても、人の直しは、新しいものが入る前に消えない | 置き換え, 配置の停止, 人の直し | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.personKept` |
| 反例あり | 前の Python の置き方では、退避名に見える人のファイルは、消されない | 置き換えの名前, 残りもの | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.strayKept` |
| 反例あり | 前の Python の置き方では、置いた直後に止まっても、次の回は、自分の複製と人の直しを取り違えない | 自分の複製, 配置の記録, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.readsRight` |
| 反例あり | 前の Python の置き方では、2 つの rename の間で止まっても、次の回は、前に在ったものを戻す | consumer, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.comesBack` |
| 反例あり | 前の Python の置き方では、置く仕事が 2 つ重なっても、本名に、写している途中のものは入らない | consumer, 配置の鍵 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.neverPartial` |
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
| 反例あり | 前の Python の書き方(記録のファイルへ直に書く)では、書いている途中で止まっても、読めない記録は残らない | 移行の記録, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_today.recordWhole` |
| 証明済み | 直した書き方(一時ファイルに書いてから rename する)では、書いている途中で止まっても、読めない記録は残らない | 移行の記録, 移行の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.recordWhole` |
| 証明済み | 直した書き方では、記録した後に人が on に戻した plugin は、また off にならない | 移行の記録, 人の選択 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.choiceAfterRecordKept` |
| 証明済み | 直した書き方では、どこで止まっても、済んだという記録が在れば、移行は plugin を一度は off にしている | 移行の記録, 確認, 移行の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.doneMeansTurnedOff` |
| 反例あり | 直した書き方では、どこで止まっても、人が on に戻した plugin は、また off にならない | 移行の記録, 確認, 人の選択, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept` |
| 反例あり | 記録を先に書いて、それから off にしても、済んだという記録が在れば、移行は plugin を一度は off にしている | 移行の記録, 確認, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` |
| 未決定 | off にしてから記録を書くまでの間に止まり、その後で人が on に戻すと、次の回はまた off にする。道具には、止める前に落ちたのか、人が戻したのかが見分けられない。それを受け入れるか、on になっている理由を人に聞くか? | 移行, 人の選択, 移行の停止 | 業務側への質問。空白を示す反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept`, `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` |
| 未決定 | 配置の記録に名前の無い残りものは、消さずに、毎回 1 行で知らせるだけにする。だれが、いつ片付けるか? | 残りもの, 置き換えの名前 | 業務側への質問。モデルで示せない理由: 人のファイルかどうかは中身を見た人にしか分からず、道具の状態には現れない |

## Jev の起動と deploy

### 用語

| 用語 | ID | 文脈 | 定義 | 定義依存 | 関連 |
|---|---|---|---|---|---|
| 起動 | `launch` | jev | `j-cc` か `j-pi` の 1 回。鍵を読み、Jev に 1 回たずねて effort を決め、頼まれていれば proxy を用意し、host(Claude Code か Pi)を起こす。いつ落ちてもよい |  |  |
| deploy | `deployment` | piHome | `just pi-extensions-install` の 1 回。Pi の package、拡張、agent、EGM の bundle を置く。段ごとに進み、どの段でも止まりうる |  |  |
| 中断 | `interruption` | jev | 起動か deploy が、途中で終わること。Ctrl-C、電源断、強制終了、待ちの上限。止まるのは起動と deploy だけで、起こした proxy と、置いたファイルはその後も残る | 起動, deploy |  |
| proxy 無しの起動 | `directLaunch` | jev | proxy を頼まないとき(既定)と、使えないときに通る道。頼むのは `JEV_HEADROOM=on`。host は必ず起きる。Jev の経路が壊れても、起動そのものは止めない | 起動 |  |
| proxy | `proxy` | proxy | headroom の proxy の process。1 つの port を持ち、起動より長く生きる。次の起動が使い回す。1 台の machine に 1 つで足りる |  |  |
| 起動の鍵 | `launchLock` | proxy | 「確かめる・選ぶ・起こす・記録する」を同時に 1 つに限る鍵。記録された proxy が答えるときは、鍵を取らずに使い回す。`~/.cache/jev/headroom.lock` を OS の鍵で取る(Unix は flock、Windows は共有を許さない open)。ファイルは消さない。鍵は OS が持つので、起動がどう落ちても次の起動に残らない。鍵が空かない起動は、待たずに proxy 無しで起こす | 起動, proxy |  |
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
| 証明済み | 記録に起こし始めた時刻も書き、待ちの上限より若い記録の port が答えないときは別の port を選ばずにその port を待つ。記録は、鍵を取る前にも見る。この設計では、起動が全部終わったとき、見つけられない proxy は残らない(仮定: proxy は上限までに用意できるか、そうでなければ process ごと終わる) | 中断, 見つけられない proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.atMostOneProxy` |
| 証明済み | 同じ設計で、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つである | 起動の鍵, 起動, proxy | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.noTwoInFlight` |
| 証明済み | 同じ設計で、通すのは `/health` が headroom として答えた proxy だけである | 記録, `/health` の答え, proxy 無しの起動 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.usesOnlyReadyProxy` |
| 証明済み | 同じ設計で、使える proxy が記録に在るとき、proxy を頼んだ起動は必ずそれを通す。ほかの起動が鍵を持っていてもよい | 起動の鍵, 記録, proxy 無しの起動 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.readyProxyIsUsed` |
| 反例あり | 記録を鍵の後でしか見なくても、使える proxy が記録に在るとき、proxy を頼んだ起動は必ずそれを通す | 起動の鍵, 記録, proxy 無しの起動 | Quint 反例: `Spec/proxy_handover.qnt` `waits_for_record.readyProxyIsUsed` |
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

## hooks の切り替え

### 用語

| 用語 | ID | 文脈 | 定義 | 定義依存 | 関連 |
|---|---|---|---|---|---|
| release | `release` | home | source から作った agent-hook の 1 版。`releases/<ID>/agent-hook`(Windows では `.exe` が付く)。ID は source から決まり、作った後は書き換えない |  |  |
| 固定の link | `stableLink` | home | home ごとに 1 つの symlink。`current/<home>/agent-hook`。指す先は release だけである。新しい release に替えるとき、変わるのはこの link で、登録は変わらない | release |  |
| 登録 | `registration` | home | その home の harness が、いつ何を動かすかの宣言。Claude では `settings.json`、Codex では `hooks.json` の、`hooks` の値。この仕事が書くのは、この値だけである |  |  |
| hook の組 | `hookGroup` | home | 登録の中の 1 件。どの道具に当てるか(matcher)と、動かす command の並び。だれのものかは、この単位で決める | 登録 |  |
| script の hook | `scriptHooks` | home | home の `hooks/` に置いた script を動かす、我々の組。計画では F と書く | hook の組 |  |
| agent-hook の hook | `guards` | home | 固定の link を通して agent-hook を動かす、我々の組。Codex では、いまは守りの 3 つ(files、secrets、command)だけで、計画では G と書く | hook の組, 固定の link |  |
| 人の組 | `personsGroup` | home | 我々のものでない組。人や、ほかの道具の installer が書いた。我々の command と別の command が混ざった組も、我々が書かない項目の在る組も、人のものとする。位置も中身も変えない | hook の組, script の hook, agent-hook の hook |  |
| rtk 自身の組 | `retiredGroup` | home | `rtk init` が書く組。我々の hook が代わりをするので、見つけたら外す | hook の組 |  |
| つないだ home | `wired` | home | 登録に agent-hook の hook が在る home | agent-hook の hook |  |
| 信頼 | `trust` | home | Codex が、組の位置と中身の hash ごとに持つ許し。許しの無い組は動かない。始まった thread は、始まったときの許しを使い続ける。だから Codex では、残す組の位置を変えない | hook の組 |  |
| sync | `sync` | home | `just sync-agents` の 1 回。home ごとに、いまの姿と release の有無から、することを決める。前に取り外した home は、つながない | つないだ home, release |  |
| 取り付け | `install` | home | `just agent-hooks-install`。取り外した home も、つなぐ。release が無ければ、何もせずに止まる | つないだ home, release |  |
| 取り外し | `uninstall` | home | `just agent-hooks-uninstall`。登録を script の hook に戻し、外した印を付ける。release は要らない。script の登録が無い home では、戻す先が無いので断る | script の hook, つないだ home |  |
| 外した印 | `uninstallMark` | home | 取り外した home に付ける、空のファイル。`uninstalled/<home>`。在る間、sync はその home をつながない。取り付けが消す | 取り外し, 取り付け |  |
| 据え置き | `keep` | home | release を用意できないとき、つないだ home の登録をそのまま残すこと。つないでいない home には、script の hook を置く。どちらでも、守りの無い home にはならない | つないだ home, release, script の hook |  |
| 切り替え | `switch` | switching | 1 つの home の、固定の link、登録、外した印を、新しい姿にそろえること。3 つは 1 度には変えられないので、段に分ける | 固定の link, 登録, 外した印 |  |
| 段 | `stage` | switching | 切り替えの 1 歩。link、登録(file)、外した印(mark)、確かめる(verify)の順に進む。link が先なのは、登録が agent-hook を指すときに、link の先が必ず在るようにするためである | 切り替え |  |
| 切り替えの記録 | `journal` | switching | `switch-<home>.json`。3 つのものの前の値と後の値、使う release、いまの段を持つ。段ごとに、変える前に書く。切り替えが終わると消す。在ることが、終わっていない切り替えの在る証拠である | 切り替え, 段, release |  |
| 復元 | `restore` | switching | 切り替えを、進んだのと逆の順に、前の値へ戻すこと。登録では `hooks` の値だけを戻し、同じファイルのほかの項目は、いまのまま残す。登録がもう前の値でも後の値でもなければ、人が直したものなので、書かずに止まる | 切り替えの記録, 段 |  |
| 決着 | `settlement` | switching | 残っている切り替えの記録を、次の回が、ほかの何よりも先に終わらせること。確かめる段まで進み、確かめられれば、進めて記録を消す。そうでなければ復元する。決められなければ、記録を残して止まり、人に知らせる | 切り替えの記録, 復元 |  |
| 切り替えの停止 | `switchInterruption` | switching | 切り替えが、どこかの段で止まること。process が落ちる、machine が落ちる、人が止める、書き込みが失敗する、のどれでも起きる。harness は止まらず、そのときの登録で動き続ける | 切り替え, 段 |  |
| 切り替えの鍵 | `switchLock` | switching | 切り替えと release の掃除を、machine で同時に 1 つに限るもの。`switch.lock`。決着の前に取り、sync が記録を書き終えるまで持つ。process が終わるか落ちると、OS が外す | 決着 |  |
| release の掃除 | `releaseCleanup` | switching | `just agent-hooks-gc`。どの固定の link も、登録も、切り替えの記録も名指さない release を消すこと。ID がどこかに書いてあれば、残す | release, 固定の link, 登録, 切り替えの記録 |  |
| script の一式 | `scriptSet` | retirement | home の `hooks/` に在る、我々の script のファイル全部。登録が名指すのは一部だけだが、名指された script が、隣の別の script を探す。だから、残すか消すかは、いつも全部まとめて決める | script の hook |  |
| 前の守り | `formerGuard` | retirement | 登録に残っている我々の守りの組のうち、いまの release が書く宣言と違うもの。script の守りと、宣言が変わる前の agent-hook の守りの 2 種類が在る | script の hook, agent-hook の hook, release |  |
| script の撤去 | `scriptRetirement` | retirement | home から前の守りを外し、その後で script の一式を消すこと。1 回の sync ではどちらか一方しかしない。消すのは、外したときに走っていた process が全部終わってからである | 前の守り, script の一式, sync |  |
| 待つ process の一覧 | `awaitedProcesses` | retirement | 撤去の次の段が、終わりを待つ process の一覧。home ごとに 1 つ。どちらの段のものか、いまの守りの宣言の hash、process ごとの印を持つ。印は、番号と、OS が出す始まりの値の組で、時刻としては比べない。agent-hook の守りが動くと確かめた後に作る。守りが動いていないと分かったとき、守りを足すか信頼するとき、関門を通ったときに捨てる | script の撤去, agent-hook の hook, 信頼 |  |
| 撤去の関門 | `retirementGate` | retirement | 撤去を次の段に進めてよいかの判定。sync の始めに行う。待つ process の一覧が在り、agent-hook の守りが動いていて、一覧の process が全部終わっていれば、開く。一覧に無い process は、agent-hook の守りが動き始めてから始まったので、待たない | script の撤去, 待つ process の一覧 |  |

### 主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 用語集に、ID の重なり、無い語への参照、循環する定義は無い | release, 登録, 切り替え | Lean: `Glossary.HookWiring.terms_wellFormed` |
| 証明済み | 外した印の在る home を、sync はつながない(コードから写した判定で確かめた) | sync, 外した印, つないだ home | Lean: `Glossary.HookWiring.sync_never_wires_a_marked_home` |
| 証明済み | release を用意できない sync は、印の無い、つないだ home を据え置く(コードから写した判定で確かめた) | sync, 据え置き, つないだ home, release | Lean: `Glossary.HookWiring.a_wired_home_is_kept_without_a_release` |
| 証明済み | 取り外しがすることは、release が在るかどうかで変わらない(コードから写した判定で確かめた) | 取り外し, release | Lean: `Glossary.HookWiring.uninstall_needs_no_release` |
| 証明済み | 段ごとに切り替えの記録を先に書けば、どこで止まっても、決着の後の home は、前の姿か後の姿のどちらかである。間の姿は残らない | 切り替え, 切り替えの記録, 決着, 切り替えの停止 | Quint + TLC 全状態: `Spec/hook_switch.qnt` `switch_journaled.oldOrNew` |
| 証明済み | link を登録より先に変えれば、どこで止まっても、agent-hook を指す登録の先には、必ず release が在る | 段, 固定の link, agent-hook の hook, 切り替えの停止 | Quint + TLC 全状態: `Spec/hook_switch.qnt` `switch_journaled.guardsNameARelease` |
| 証明済み | 登録を書く前に、いまの値が記録にある値かを確かめれば、人がいつ登録を直しても、その直しは消えない(確かめることと書くことの間は、無いものとみなす) | 登録, 復元, 切り替えの停止 | Quint + TLC 全状態: `Spec/hook_switch.qnt` `switch_journaled.personsEditKept` |
| 反例あり | 記録を書かない切り替えでも、止まった後の home は、前の姿か後の姿のどちらかである | 切り替え, 切り替えの記録, 切り替えの停止 | Quint 反例: `Spec/hook_switch.qnt` `switch_without_journal.oldOrNew` |
| 反例あり | 登録を link より先に変えても、agent-hook を指す登録の先には、必ず release が在る | 段, 固定の link, agent-hook の hook | Quint 反例: `Spec/hook_switch.qnt` `switch_registers_first.guardsNameARelease` |
| 反例あり | 登録を確かめずに書いても、人の直しは消えない | 登録, 復元 | Quint 反例: `Spec/hook_switch.qnt` `switch_writes_blindly.personsEditKept` |
| 証明済み | 決めた関門で撤去すれば、Codex のどの process も、始まったときの宣言を使っても、いまの宣言を読み直しても、守りが 1 つは動く(外からの邪魔が 3 回まで、process が 2 つのモデル。agent-hook の守りが切られるか無くなるのは、前の守りが在る間だけとする) | script の撤去, 撤去の関門, 信頼 | Quint + TLC 全状態: `Spec/script_retirement.qnt` `retire_codex.everyProcessIsGuarded` |
| 証明済み | 決めた関門で撤去すれば、走っている Codex の process が名指す script は、必ず在る | script の撤去, 撤去の関門, script の一式 | Quint + TLC 全状態: `Spec/script_retirement.qnt` `retire_codex.noScriptIsMissing` |
| 証明済み | sync が走り続け、待たれている process がいつかは終わり、人が守りを外したままにしなければ、Codex の撤去はいつか終わる。その間に、新しい process がいくつ始まってもよい | script の撤去, 撤去の関門 | Quint + TLC 全状態: `Spec/script_retirement.qnt` `retire_codex.theRetirementFinishes` |
| 証明済み | 信頼の手順が無い Claude でも、決めた関門で撤去すれば、どの process も守られる | script の撤去, 撤去の関門 | Quint + TLC 全状態: `Spec/script_retirement.qnt` `retire_claude.everyProcessIsGuarded` |
| 証明済み | 信頼の手順が無い Claude でも、走っている process が名指す script は、必ず在る | script の撤去, 撤去の関門, script の一式 | Quint + TLC 全状態: `Spec/script_retirement.qnt` `retire_claude.noScriptIsMissing` |
| 証明済み | 信頼の手順が無い Claude でも、同じ条件で、撤去はいつか終わる | script の撤去, 撤去の関門 | Quint + TLC 全状態: `Spec/script_retirement.qnt` `retire_claude.theRetirementFinishes` |
| 反例あり | 一覧を作らず、次の sync で前の守りを外しても、どの process も守られる | script の撤去, 待つ process の一覧 | Quint 反例: `Spec/script_retirement.qnt` `retire_at_the_next_sync.everyProcessIsGuarded` |
| 反例あり | 一覧を作らず、次の sync で script の一式を消しても、走っている Claude の process が名指す script は在る | script の撤去, 待つ process の一覧, script の一式 | Quint 反例: `Spec/script_retirement.qnt` `retire_claude_at_the_next_sync.noScriptIsMissing` |
| 反例あり | 一覧の代わりに、process が 1 つも走っていないことを待っても、撤去はいつか終わる | script の撤去, 待つ process の一覧 | Quint + TLC 反例: `Spec/script_retirement.qnt` `retire_when_nobody_runs.theRetirementFinishes` |
| 反例あり | 守りが動くと確かめる前に一覧を作っても、どの process も守られる | 待つ process の一覧, 信頼 | Quint 反例: `Spec/script_retirement.qnt` `retire_lists_first.everyProcessIsGuarded` |
| 反例あり | 一覧を作った後は、守りが動くかを確かめなくても、どの process も守られる | 待つ process の一覧, 信頼 | Quint 反例: `Spec/script_retirement.qnt` `retire_never_asks_again.everyProcessIsGuarded` |
| 反例あり | sync が守りを足し、信頼した後で、守りが動くと確かめてから外せば、どの process も守られる | 待つ process の一覧, 信頼 | Quint 反例: `Spec/script_retirement.qnt` `retire_decides_last.everyProcessIsGuarded` |
| 反例あり | sync の始めに守りが動くと確かめれば、その後で守りを足し直すときに一覧を残しても、どの process も守られる | 待つ process の一覧, 信頼 | Quint 反例: `Spec/script_retirement.qnt` `retire_keeps_the_list_when_adding.everyProcessIsGuarded` |
| 反例あり | 守りの宣言が変わったとき、新しい宣言をその場で前の守りと置き換えても、どの process も守られる | 前の守り, 信頼 | Quint 反例: `Spec/script_retirement.qnt` `retire_replaces_the_guard.everyProcessIsGuarded` |
| 反例あり | 人が守りを切り、次の sync の前に戻しても、どの process も守られる(決めた関門の、知られた限界) | 待つ process の一覧, 信頼 | Quint 反例: `Spec/script_retirement.qnt` `retire_with_an_unseen_toggle.everyProcessIsGuarded` |

