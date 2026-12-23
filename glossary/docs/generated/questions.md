<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 業務側への質問

判定が「未決定」の主張の一覧である。業務を知る人が決める。

## runner と disk の掃除

<!-- questions: 3; with-counterexample: 1; outside-model: 2 -->
<!-- industry: classified: 0; researched: 0 -->

| # | 質問 | 用語 | 根拠 | 業界 |
|---|---|---|---|---|
| 1 | 検査と移動の間(ごく短い)に始まった job は、使い始めたフォルダーの場所を失って、失敗しうる。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか? | ごみ置き場への移動, job, job の使用 | 業務側への質問。空白を示す反例: `Spec/folder_removal.qnt` `retired.pathKept`, `Spec/folder_removal.qnt` `retired.pathBackAfterSweep` | 未分類 |
| 2 | ある道具について、workflow が使う系列が 5 つを超えたら、消えた系列は job のたびに取り直しになる。残す数は、誰が、何を見て決めるか? | 系列, toolcache の版 | 業務側への質問。モデルで示せない理由: どの系列を使うかは各 repo の workflow に書いてあり、runner の中からは見えない | 未分類 |
| 3 | job の検査が失敗し続けると、掃除は何も消さず、いつか disk が埋まる。何回続いたら、誰に知らせるか? | 分からない, job の検査, 掃除 | 業務側への質問。モデルで示せない理由: 知らせる相手と、待ってよい回数は、運用の決めごとである | 未分類 |

## Jev の起動と配備

<!-- questions: 2; with-counterexample: 1; outside-model: 1 -->
<!-- industry: classified: 0; researched: 0 -->

| # | 質問 | 用語 | 根拠 | 業界 |
|---|---|---|---|---|
| 1 | 起こす前に記録しても、落ちた proxy がまだ用意の途中なら、次の起動はそれを見つけられない。記録に process の素性も書いて、生きている間は待つか? 待つと、その 1 本は proxy 無しで動く。さらに、素性が別の process に回ると、どの起動も proxy を起こさなくなる | 記録, 見つけられない proxy, 中断, proxy 無しの起動 | 業務側への質問。空白を示す反例: `Spec/proxy_handover.qnt` `recorded_first.settledNoLostProxy`, `Spec/proxy_handover.qnt` `recorded_first.atMostOneProxy` | 未分類 |
| 2 | 鍵ファイルの権限を読めない機体で、起動のたびに理由を 1 行出すか、黙って鍵無しで起動するか? | 鍵ファイル, 権限の判定 | 業務側への質問。モデルで示せない理由: どちらも起動は止めない。うるささと、気づかなさのどちらを取るかは、使う人が決める | 未分類 |

