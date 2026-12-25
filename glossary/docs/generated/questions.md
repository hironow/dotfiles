<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 業務側への質問

判定が「未決定」の主張の一覧である。業務を知る人が決める。

## runner と disk の掃除

<!-- questions: 4; with-counterexample: 2; outside-model: 2 -->
<!-- industry: classified: 0; researched: 0 -->

| # | 質問 | 用語 | 根拠 | 業界 |
|---|---|---|---|---|
| 1 | job の検査と削除の間(ごく短い)に始まった job が、古い image を使おうとして、container を作る前に失うことがある。job は取り直すか、失敗する。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか? | image, job, job の検査 | 業務側への質問。空白を示す反例: `Spec/podman_image.qnt` `one_image.neededStays` | 未分類 |
| 2 | 検査と移動の間(ごく短い)に始まった job は、使い始めたフォルダーの場所を失って、失敗しうる。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか? | ごみ置き場への移動, job, job の使用 | 業務側への質問。空白を示す反例: `Spec/folder_removal.qnt` `retired.pathKept`, `Spec/folder_removal.qnt` `retired.pathBackAfterSweep` | 未分類 |
| 3 | ある道具について、workflow が使う系列が 5 つを超えたら、消えた系列は job のたびに取り直しになる。残す数は、誰が、何を見て決めるか? | 系列, toolcache の version | 業務側への質問。モデルで示せない理由: どの系列を使うかは各 repo の workflow に書いてあり、runner の中からは見えない | 未分類 |
| 4 | job の検査が失敗し続けると、掃除は何も消さず、いつか disk が埋まる。何回続いたら、誰に知らせるか? | 分からない, job の検査, 掃除 | 業務側への質問。モデルで示せない理由: 知らせる相手と、待ってよい回数は、運用の決めごとである | 未分類 |

## agent home への書き込み

<!-- questions: 2; with-counterexample: 1; outside-model: 1 -->
<!-- industry: classified: 0; researched: 0 -->

| # | 質問 | 用語 | 根拠 | 業界 |
|---|---|---|---|---|
| 1 | off にしてから記録を書くまでの間に止まり、その後で人が on に戻すと、次の回はまた off にする。道具には、止める前に落ちたのか、人が戻したのかが見分けられない。それを受け入れるか、on になっている理由を人に聞くか? | 移行, 人の選択, 移行の停止 | 業務側への質問。空白を示す反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept`, `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` | 未分類 |
| 2 | 配置の記録に名前の無い残りものは、消さずに、毎回 1 行で知らせるだけにする。だれが、いつ片付けるか? | 残りもの, 置き換えの名前 | 業務側への質問。モデルで示せない理由: 人のファイルかどうかは中身を見た人にしか分からず、道具の状態には現れない | 未分類 |

## Jev の起動と deploy

<!-- questions: 0; with-counterexample: 0; outside-model: 0 -->
<!-- industry: classified: 0; researched: 0 -->

未決定の主張はない。

## hooks の切り替え

<!-- questions: 0; with-counterexample: 0; outside-model: 0 -->
<!-- industry: classified: 0; researched: 0 -->

未決定の主張はない。

