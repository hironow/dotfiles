<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 役割と停止の場面

共通の役割を、各用語に付けた役割から一覧にする。停止の場面について各用語集が宣言したことも載せる。宣言は `just check` (stop-check) が確かめる。

## runner と disk の掃除

<!-- stop-scene: ok; modelled -->
<!-- roles-tagged: 3 -->

停止の場面: 検査モデルにした。支える主張を下に載せる。

| 役割 | 用語 |
|---|---|
| 資源 (Resource) | 掃除の対象 |
| 仮確保 (Hold) | job の使用 |
| 外部の確認 (External confirmation) | なし |
| 権利 (Entitlement) | なし |
| 停止 (Stop) | 掃除の中断 |
| 計画停止 (Planned stop) | なし |
| 期限 (Deadline) | なし |
| 代わりの経路 (Fallback channel) | なし |
| 供給の取り消し (Supply cancellation) | なし |
| 振替 (Reallocation) | なし |

### 停止についての主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 反例あり | 元の設計では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | 掃除の中断, 消しかけのフォルダー | Quint 反例: `Spec/folder_removal.qnt` `in_place.restIsWhole` |
| 証明済み | 直した設計(同時に動く掃除を 1 つに限り、ごみ置き場へ移し、調べ直してから消す)では、掃除がいつ中断しても、job が使っているフォルダーの中身は消されない | ごみ置き場への移動, 掃除の鍵, ごみ置き場, job の検査, job の使用, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.contentKept` |
| 証明済み | 直した設計では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, ごみ置き場, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.restIsWhole` |
| 証明済み | 直した設計では、job の終わりの掃除が中断しても、job は、消しかけのフォルダーを開かない | ごみ置き場への移動, job の終わりの掃除, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.neverOpensTorn` |
| 証明済み | 直した設計では、job の終わりの掃除が中断しても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, job の終わりの掃除, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.restIsWhole` |
| 反例あり | 直した設計では、掃除が終わるか中断した後には、job が使っているフォルダーは元の場所に在る | ごみ置き場への移動, job の使用, 掃除の中断 | Quint 反例: `Spec/folder_removal.qnt` `retired.pathBackAfterSweep` |

## agent home への書き込み

<!-- stop-scene: ok; modelled -->
<!-- roles-tagged: 2 -->

停止の場面: 検査モデルにした。支える主張を下に載せる。

| 役割 | 用語 |
|---|---|
| 資源 (Resource) | consumer |
| 仮確保 (Hold) | なし |
| 外部の確認 (External confirmation) | なし |
| 権利 (Entitlement) | なし |
| 停止 (Stop) | 配置の停止, 移行の停止 |
| 計画停止 (Planned stop) | なし |
| 期限 (Deadline) | なし |
| 代わりの経路 (Fallback channel) | なし |
| 供給の取り消し (Supply cancellation) | なし |
| 振替 (Reallocation) | なし |

### 停止についての主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 反例あり | 前の Python の置き方では、どこで止まっても、人の直しは、新しいものが入る前に消えない | 置き換え, 配置の停止, 人の直し | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.personKept` |
| 反例あり | 前の Python の置き方では、置いた直後に止まっても、次の回は、自分の複製と人の直しを取り違えない | 自分の複製, 配置の記録, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.readsRight` |
| 反例あり | 前の Python の置き方では、2 つの rename の間で止まっても、次の回は、前に在ったものを戻す | consumer, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_today.comesBack` |
| 証明済み | 直した設計では、どこで止まっても、人の直しは、強制が無ければ置き換えられず、新しいものが入る前に消えることもない | 置き換え, 片付け, 配置の停止, 人の直し, 強制 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.personKept` |
| 証明済み | 直した設計では、どこで止まっても、配置の記録に名前の無い残りものは、消されも rename もされない | 置き換えの名前, 残りもの, 片付け, 配置の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.strayKept` |
| 証明済み | 直した設計では、どこで止まっても、その間に store が変わっても、自分の複製と人の直しを取り違えない | 自分の複製, 次の印, 配置の記録, 配置の停止, store | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.readsRight` |
| 証明済み | 直した設計では、どこで止まっても、次の回の片付けが終われば、前に在った skill の本名は空ではない。宣言から外れた skill でもそうである | 片付け, consumer, 宣言, 配置の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.comesBack` |
| 証明済み | 直した設計では、どこで止まっても、本名に、写している途中のものは無い | 置き換え, consumer, 配置の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `placement_fixed.neverPartial` |
| 反例あり | 直した設計で、宣言に在る skill だけを片付けても、前に在った skill の本名は空のままにならない | 片付け, 宣言, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_declared_only.comesBack` |
| 反例あり | 直した設計で、印を置いた後にだけ書いても、自分の複製と人の直しを取り違えない | 次の印, 自分の複製, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_record_last.readsRight` |
| 反例あり | 直した設計で、強制の回が、置き換える前にいま在るものの印を記録に書いても、次の回は、強制無しに人の直しを置き換えない | 印, 強制, 人の直し, 配置の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `placement_force_fingerprint.personKept` |
| 反例あり | 前の Python の書き方(記録のファイルへ直に書く)では、書いている途中で止まっても、読めない記録は残らない | 移行の記録, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_today.recordWhole` |
| 証明済み | 直した書き方(一時ファイルに書いてから rename する)では、書いている途中で止まっても、読めない記録は残らない | 移行の記録, 移行の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.recordWhole` |
| 証明済み | 直した書き方では、どこで止まっても、済んだという記録が在れば、移行は plugin を一度は off にしている | 移行の記録, 確認, 移行の停止 | Quint + TLC 全状態: `Spec/agent_home_writes.qnt` `migration_fixed.doneMeansTurnedOff` |
| 反例あり | 直した書き方では、どこで止まっても、人が on に戻した plugin は、また off にならない | 移行の記録, 確認, 人の選択, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept` |
| 反例あり | 記録を先に書いて、それから off にしても、済んだという記録が在れば、移行は plugin を一度は off にしている | 移行の記録, 確認, 移行の停止 | Quint 反例: `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` |
| 未決定 | off にしてから記録を書くまでの間に止まり、その後で人が on に戻すと、次の回はまた off にする。道具には、止める前に落ちたのか、人が戻したのかが見分けられない。それを受け入れるか、on になっている理由を人に聞くか? | 移行, 人の選択, 移行の停止 | 業務側への質問。空白を示す反例: `Spec/agent_home_writes.qnt` `migration_fixed.choiceKept`, `Spec/agent_home_writes.qnt` `migration_record_first.doneMeansTurnedOff` |

## Jev の起動と deploy

<!-- stop-scene: ok; modelled -->
<!-- roles-tagged: 7 -->

停止の場面: 検査モデルにした。支える主張を下に載せる。

| 役割 | 用語 |
|---|---|
| 資源 (Resource) | proxy, 置き場所 |
| 仮確保 (Hold) | 起動の鍵 |
| 外部の確認 (External confirmation) | `/health` の答え |
| 権利 (Entitlement) | 記録 |
| 停止 (Stop) | 中断 |
| 計画停止 (Planned stop) | なし |
| 期限 (Deadline) | 待ちの上限 |
| 代わりの経路 (Fallback channel) | proxy 無しの起動 |
| 供給の取り消し (Supply cancellation) | なし |
| 振替 (Reallocation) | なし |

### 停止についての主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 反例あり | 用意できてから記録する設計(移行前の Python)では、起動が全部終わったとき、見つけられない proxy は残らない | 中断, 見つけられない proxy, 記録 | Quint 反例: `Spec/proxy_handover.qnt` `now.settledNoLostProxy` |
| 反例あり | 鍵で 1 つに限っても、用意できてから記録する限り、中断した起動が残した proxy は見つけられないままになる | 中断, 見つけられない proxy, 記録, 起動の鍵 | Quint 反例: `Spec/proxy_handover.qnt` `locked.settledNoLostProxy` |
| 反例あり | 鍵で 1 つに限れば、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 起動の鍵 | Quint 反例: `Spec/proxy_handover.qnt` `locked.atMostOneProxy` |
| 反例あり | 起こす前に port を記録すれば、中断した起動が残した proxy は、いつでも次の起動が見つける | 中断, 見つけられない proxy, 記録 | Quint 反例: `Spec/proxy_handover.qnt` `recorded_first.settledNoLostProxy` |
| 反例あり | 起こす前に port を記録すれば、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録 | Quint 反例: `Spec/proxy_handover.qnt` `recorded_first.atMostOneProxy` |
| 証明済み | 記録に起こし始めた時刻も書き、待ちの上限より若い記録の port が答えないときは別の port を選ばずにその port を待つ。記録は、鍵を取る前にも見る。この設計では、起動が全部終わったとき、見つけられない proxy は残らない(仮定: proxy は上限までに用意できるか、そうでなければ process ごと終わる) | 中断, 見つけられない proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `shares_ready.atMostOneProxy` |
| 反例あり | その仮定を外し、用意の途中で上限が過ぎうるとすると、同じ設計でも見つけられない proxy が残る | 待ちの上限, 中断, 見つけられない proxy | Quint 反例: `Spec/proxy_handover.qnt` `waits_without_the_assumption.settledNoLostProxy` |
| 証明済み | 記録に proxy の素性も書き、記録された proxy が生きている間は別の port を選ばなければ、仮定を置かなくても、見つけられない proxy は残らない | 中断, 見つけられない proxy, 記録, 起動の鍵 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `recorded_with_identity.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `recorded_with_identity.atMostOneProxy` |
| 反例あり | 直接書き込む deploy では、書きかけのものが残らない | deploy, 中断 | Quint 反例: `Spec/extension_placement.qnt` `exists_only.noTornWrite` |
| 反例あり | 直接書き込む deploy では、中断しても、もう一度動かせば直る | deploy, 中断, 人のファイル | Quint 反例: `Spec/extension_placement.qnt` `exists_only.rerunRecovers` |
| 証明済み | 一時ファイルに書いてから rename すれば、書きかけのものは残らない | deploy, 中断 | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.noTornWrite` |
| 証明済み | 一時ファイルに書いてから rename すれば、どこで中断しても、もう一度動かせば直る | deploy, 中断, 人のファイル | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.rerunRecovers` |

## hooks の切り替え

<!-- stop-scene: ok; modelled -->
<!-- roles-tagged: 5 -->

停止の場面: 検査モデルにした。支える主張を下に載せる。

| 役割 | 用語 |
|---|---|
| 資源 (Resource) | 登録 |
| 仮確保 (Hold) | 切り替えの鍵 |
| 外部の確認 (External confirmation) | 信頼 |
| 権利 (Entitlement) | なし |
| 停止 (Stop) | 切り替えの停止 |
| 計画停止 (Planned stop) | なし |
| 期限 (Deadline) | なし |
| 代わりの経路 (Fallback channel) | 据え置き |
| 供給の取り消し (Supply cancellation) | なし |
| 振替 (Reallocation) | なし |

### 停止についての主張

| 判定 | 主張 | 用語 | 証拠 |
|---|---|---|---|
| 証明済み | 段ごとに切り替えの記録を先に書けば、どこで止まっても、決着の後の home は、前の姿か後の姿のどちらかである。間の姿は残らない | 切り替え, 切り替えの記録, 決着, 切り替えの停止 | Quint + TLC 全状態: `Spec/hook_switch.qnt` `switch_journaled.oldOrNew` |
| 証明済み | link を登録より先に変えれば、どこで止まっても、agent-hook を指す登録の先には、必ず release が在る | 段, 固定の link, agent-hook の hook, 切り替えの停止 | Quint + TLC 全状態: `Spec/hook_switch.qnt` `switch_journaled.guardsNameARelease` |
| 証明済み | 登録を書く前に、いまの値が記録にある値かを確かめれば、人がいつ登録を直しても、その直しは消えない(確かめることと書くことの間は、無いものとみなす) | 登録, 復元, 切り替えの停止 | Quint + TLC 全状態: `Spec/hook_switch.qnt` `switch_journaled.personsEditKept` |
| 反例あり | 記録を書かない切り替えでも、止まった後の home は、前の姿か後の姿のどちらかである | 切り替え, 切り替えの記録, 切り替えの停止 | Quint 反例: `Spec/hook_switch.qnt` `switch_without_journal.oldOrNew` |

