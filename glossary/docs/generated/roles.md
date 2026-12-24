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
| 反例あり | いまの Windows の runner の掃除では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | 掃除の中断, 消しかけのフォルダー | Quint 反例: `Spec/folder_removal.qnt` `in_place.restIsWhole` |
| 証明済み | 直した設計(同時に動く掃除を 1 つに限り、ごみ置き場へ移し、調べ直してから消す)では、掃除がいつ中断しても、job が使っているフォルダーの中身は消されない | ごみ置き場への移動, 掃除の鍵, ごみ置き場, job の検査, job の使用, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.contentKept` |
| 証明済み | 直した設計では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, ごみ置き場, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired.restIsWhole` |
| 証明済み | 直した設計では、job の終わりの掃除が中断しても、job は、消しかけのフォルダーを開かない | ごみ置き場への移動, job の終わりの掃除, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.neverOpensTorn` |
| 証明済み | 直した設計では、job の終わりの掃除が中断しても、元の場所に消しかけのフォルダーは残らない | ごみ置き場への移動, job の終わりの掃除, 消しかけのフォルダー, 掃除の中断 | Quint + TLC 全状態: `Spec/folder_removal.qnt` `retired_at_job_end.restIsWhole` |
| 反例あり | 直した設計では、掃除が終わるか中断した後には、job が使っているフォルダーは元の場所に在る | ごみ置き場への移動, job の使用, 掃除の中断 | Quint 反例: `Spec/folder_removal.qnt` `retired.pathBackAfterSweep` |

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
| 証明済み | 記録に起こし始めた時刻も書き、待ちの上限より若い記録の port が答えないときは別の port を選ばずにその port を待てば、起動が全部終わったとき、見つけられない proxy は残らない(仮定: proxy は上限までに用意できるか、そうでなければ process ごと終わる) | 中断, 見つけられない proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `waits_for_record.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録, 待ちの上限 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `waits_for_record.atMostOneProxy` |
| 反例あり | その仮定を外し、用意の途中で上限が過ぎうるとすると、同じ設計でも見つけられない proxy が残る | 待ちの上限, 中断, 見つけられない proxy | Quint 反例: `Spec/proxy_handover.qnt` `waits_without_the_assumption.settledNoLostProxy` |
| 証明済み | 記録に proxy の素性も書き、記録された proxy が生きている間は別の port を選ばなければ、仮定を置かなくても、見つけられない proxy は残らない | 中断, 見つけられない proxy, 記録, 起動の鍵 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `recorded_with_identity.settledNoLostProxy` |
| 証明済み | 同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる | 中断, proxy, 記録 | Quint + TLC 全状態: `Spec/proxy_handover.qnt` `recorded_with_identity.atMostOneProxy` |
| 反例あり | 直接書き込む deploy では、書きかけのものが残らない | deploy, 中断 | Quint 反例: `Spec/extension_placement.qnt` `exists_only.noTornWrite` |
| 反例あり | 直接書き込む deploy では、中断しても、もう一度動かせば直る | deploy, 中断, 人のファイル | Quint 反例: `Spec/extension_placement.qnt` `exists_only.rerunRecovers` |
| 証明済み | 一時ファイルに書いてから rename すれば、書きかけのものは残らない | deploy, 中断 | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.noTornWrite` |
| 証明済み | 一時ファイルに書いてから rename すれば、どこで中断しても、もう一度動かせば直る | deploy, 中断, 人のファイル | Quint + TLC 全状態: `Spec/extension_placement.qnt` `owned.rerunRecovers` |

