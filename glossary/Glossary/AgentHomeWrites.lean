import Glossary.Claim

/-!
# agent home への書き込み

dotfiles の道具が agent home に書き込む仕事のうち、途中で止まると、人が直すまで戻らないものの言葉。
2 つある。skill を各 home に置く仕事と、plugin の移行を済ませたと記録する仕事である。
skill を置く仕事は `tools/doctor/cmd/skills-lock`、移行は `tools/doctor/cmd/agent-plugins` が行う。
「前の Python」は、この 2 つに替えた `scripts/skills_lock.py` と `scripts/claude_plugins.py` のことである。
-/

namespace Glossary.AgentHomeWrites

inductive Term where
  | declaration | store | agentHome | consumer | personsEdit
  | mark | placementRecord | ownCopy | force
  | swap | swapNames | leftover | nextMark | recovery | placeLock | placeInterruption | scrap
  | migration | confirmation | migrationRecord | personsChoice | migrationInterruption
  deriving DecidableEq, Repr

inductive Ctx where
  | skill | plugin
  deriving DecidableEq, Repr

open Term

def terms : List (Entry Term Ctx) := [
  -- 置くもの
  { id := declaration, label := "宣言", context := .skill,
    gloss := "この repo が各 machine に置くと決めた skill の一覧。`dump/harness/skill-lock.json` に commit する",
    anchors := ["tools/doctor/internal/skills/declaration.go#const Declaration = \"dump/harness/skill-lock.json\""] },
  { id := store, label := "store", context := .skill,
    gloss := "skills CLI が skill の中身を入れる場所。`~/.agents/skills/<名前>`。書くのは CLI だけで、置く仕事は読むだけである",
    anchors := ["tools/doctor/internal/skills/store.go#= \".agents/skills\""] },
  { id := agentHome, label := "agent home", context := .skill,
    gloss := "agent 1 つの設定のフォルダー。`~/.claude`、`~/.codex` など。一覧は `dump/harness/agent-homes.json` にある",
    anchors := ["dump/harness/agent-homes.json#\"folder\": \".claude\""] },
  { id := consumer, label := "consumer", role := some .resource, context := .skill,
    gloss := "agent home の中の、skill 1 つの置き場所。`<home>/skills/<名前>`。在るのは、store への link、中身の複製、人のもの、のどれかで、無いこともある",
    defDeps := [store, agentHome],
    anchors := ["tools/doctor/internal/homes/homes.go#func WithSkills("] },
  { id := personsEdit, label := "人の直し", context := .skill,
    gloss := "人が consumer に書いた中身。複製を直したものと、自分で置いたものの両方。どこにも控えが無いので、消すと戻らない",
    defDeps := [consumer],
    anchors := ["tools/doctor/internal/skills/placement.go#KeepPersons"] },

  -- 自分のものかを見分ける
  { id := mark, label := "印", context := .skill,
    gloss := "中身から計算した値(fingerprint)。中身が 1 byte でも違えば、別の印になる",
    defDeps := [consumer],
    anchors := ["tools/doctor/port/folders.go#Fingerprint(path string) (string, error)"] },
  { id := placementRecord, label := "配置の記録", context := .skill,
    gloss := "この道具が複製で置いた skill と、その印の一覧。home ごとの `skills/.skills-lock-state.json`",
    defDeps := [mark, agentHome],
    anchors := ["tools/doctor/internal/skills/placement.go#RecordFile = \".skills-lock-state.json\""] },
  { id := ownCopy, label := "自分の複製", context := .skill,
    gloss := "この道具が置いた後、だれも直していない複製。印が配置の記録と同じなら、そうみなす。次の回は、これを新しい中身に置き換えてよい",
    defDeps := [placementRecord, mark, personsEdit],
    anchors := ["tools/doctor/internal/skills/placement.go#ours := marked && found.Fingerprint == e.Fingerprint"] },
  { id := force, label := "強制", context := .skill,
    gloss := "人の直しも置き換える指定(`--force`)。その 1 回だけに効く",
    defDeps := [personsEdit],
    anchors := ["tools/doctor/internal/skills/placement.go#!same && !ours && !rules.Force"] },

  -- 置き換え
  { id := swap, label := "置き換え", context := .skill,
    gloss := "consumer の中身を新しいものにする 4 つの段。一時名で作る、いまのものを退避名へ rename する、一時名を本名へ rename する、退避を消す。2 つの rename の間は、本名が空になる。何も無い consumer に link を置くだけなら、1 回の操作で済むので、使わない",
    defDeps := [consumer],
    anchors := ["tools/doctor/cmd/skills-lock/place.go#) swap(skill string, occupied bool) error"] },
  { id := swapNames, label := "置き換えの名前", context := .skill,
    gloss := "1 回の置き換えのために作る、一時名と退避名。毎回変え、使う前に配置の記録へ書く",
    defDeps := [swap, placementRecord],
    anchors := ["tools/doctor/internal/skills/placement.go#func SwapNames("] },
  { id := leftover, label := "残りもの", context := .skill,
    gloss := "置き換えの名前に見えるフォルダーで、終わった後にも在るもの。配置の記録に名前が在れば、この道具のものである。無ければ、人のものかもしれないので触らない",
    defDeps := [swapNames],
    anchors := ["tools/doctor/internal/skills/placement.go#) Unlisted(present []string)"] },
  { id := nextMark, label := "次の印", context := .skill,
    gloss := "一時名に作った中身の印。本名へ入れる前に、配置の記録へ `next` として書く。前の印は消さない。置き終えたら、これが印になる",
    defDeps := [mark, swap, placementRecord],
    anchors := ["tools/doctor/internal/skills/placement.go#) Ready(next string) Entry"] },
  { id := recovery, label := "片付け", context := .skill,
    gloss := "前の回の残りものを、配置を始める前に片付けること。退避が在って本名が空なら戻し、本名が在れば退避を消し、一時名のものは消す。宣言から外れた skill も見る",
    defDeps := [leftover, swapNames, nextMark, declaration],
    anchors := ["tools/doctor/internal/skills/placement.go#) RepairOf(seen Leftovers) Repair"] },
  { id := placeLock, label := "配置の鍵", context := .skill,
    gloss := "同じ home に置く仕事を、同時に 1 つに限るもの。配置の記録を読む前に取り、process が終わるか落ちると、OS が外す。取れなければ、その home には何も書かない",
    defDeps := [agentHome, placementRecord],
    anchors := ["tools/doctor/internal/skills/placement.go#= \".skills-lock.lock\""] },
  { id := placeInterruption, label := "配置の停止", role := some .stop, context := .skill,
    gloss := "置く仕事が、置き換えのどこかで止まること。process が落ちる、machine が落ちる、人が止める、rename が失敗する、のどれでも起きる",
    defDeps := [swap],
    anchors := ["tools/doctor/cmd/skills-lock/place_test.go#func TestAPlaceStoppedAnywhereIsPutRightByTheNextRun("] },
  { id := scrap, label := "書きかけ", context := .skill,
    gloss := "落ちた回が home に残す、配置の記録の下書きと、link を置けるか試した名前。配置の記録には載らない。この道具だけが作る名前なので、次の回が配置の鍵を取った後に消す",
    defDeps := [placementRecord, placeLock, placeInterruption],
    anchors := ["tools/doctor/internal/skills/placement.go#func Scrap("] },

  -- plugin の移行
  { id := migration, label := "移行", context := .plugin,
    gloss := "使うのをやめた plugin をひとそろい、home ごとに 1 度だけ off にすること。宣言の `retired` の 1 件",
    defDeps := [agentHome],
    anchors := ["tools/doctor/internal/plugins/declaration.go#type Migration struct"] },
  { id := confirmation, label := "確認", context := .plugin,
    gloss := "移行の plugin が全部 off になったことを、一覧を読み直して確かめること",
    defDeps := [migration],
    anchors := ["tools/doctor/internal/plugins/record.go#stillOn := slices.ContainsFunc(migration.Plugins"] },
  { id := migrationRecord, label := "移行の記録", context := .plugin,
    gloss := "その home で済んだ移行の一覧。`claude-plugins.sync-state.json`。確認の後に書く。読めなければ、その home では移行を 1 つもしない",
    defDeps := [migration, confirmation],
    anchors := ["tools/doctor/internal/plugins/record.go#func ParseRecord("] },
  { id := personsChoice, label := "人の選択", context := .plugin,
    gloss := "移行が off にした plugin を、人が on に戻すこと。記録が在れば、次の回は止め直さない",
    defDeps := [migration] },
  { id := migrationInterruption, label := "移行の停止", role := some .stop, context := .plugin,
    gloss := "移行が、plugin を off にしてから記録を書き終えるまでの間に止まること",
    defDeps := [migration, migrationRecord] }
]

theorem terms_wellFormed : WellFormed terms := check_sound _ (by decide)

/-! ## 主張 -/

def writes (main invariant : String) : QuintRef :=
  { file := "Spec/agent_home_writes.qnt", main, invariant }

def claims : List (Claim Term) := [
  { about := [declaration, consumer, migration],
    statement := "用語集に、ID の重なり、無い語への参照、循環する定義は無い",
    verdict := .proved,
    evidence := .lean "Glossary.AgentHomeWrites.terms_wellFormed" (WellFormed terms) terms_wellFormed },

  -- 前の Python の置き方: 決まった名前を使い、残りものは次の置き換えの前に消し、記録は最後に書く
  { about := [swap, placeInterruption, personsEdit],
    statement := "前の Python の置き方では、どこで止まっても、人の直しは、新しいものが入る前に消えない",
    verdict := .counterexample, evidence := .violated (writes "placement_today" "personKept") },
  { about := [swapNames, leftover],
    statement := "前の Python の置き方では、退避名に見える人のファイルは、消されない",
    verdict := .counterexample, evidence := .violated (writes "placement_today" "strayKept") },
  { about := [ownCopy, placementRecord, placeInterruption],
    statement := "前の Python の置き方では、置いた直後に止まっても、次の回は、自分の複製と人の直しを取り違えない",
    verdict := .counterexample, evidence := .violated (writes "placement_today" "readsRight") },
  { about := [consumer, placeInterruption],
    statement := "前の Python の置き方では、2 つの rename の間で止まっても、次の回は、前に在ったものを戻す",
    verdict := .counterexample, evidence := .violated (writes "placement_today" "comesBack") },
  { about := [consumer, placeLock],
    statement := "前の Python の置き方では、置く仕事が 2 つ重なっても、本名に、写している途中のものは入らない",
    verdict := .counterexample, evidence := .violated (writes "placement_today" "neverPartial") },

  -- 直した設計(`skills-lock`): 名前を毎回変えて記録に書き、次の回がそれだけを片付け、鍵を取る
  { about := [swap, recovery, placeInterruption, personsEdit, force],
    statement := "直した設計では、どこで止まっても、人の直しは、強制が無ければ置き換えられず、新しいものが入る前に消えることもない",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "personKept") },
  { about := [swapNames, leftover, recovery, placeInterruption],
    statement := "直した設計では、どこで止まっても、配置の記録に名前の無い残りものは、消されも rename もされない",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "strayKept") },
  { about := [ownCopy, nextMark, placementRecord, placeInterruption, store],
    statement := "直した設計では、どこで止まっても、その間に store が変わっても、自分の複製と人の直しを取り違えない",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "readsRight") },
  { about := [recovery, consumer, declaration, placeInterruption],
    statement := "直した設計では、どこで止まっても、次の回の片付けが終われば、前に在った skill の本名は空ではない。宣言から外れた skill でもそうである",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "comesBack") },
  { about := [swap, consumer, placeInterruption],
    statement := "直した設計では、どこで止まっても、本名に、写している途中のものは無い",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "neverPartial") },
  { about := [consumer, store],
    statement := "直した設計では、store そのものを link 越しに見ている consumer には、触らない",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "storeKept") },
  { about := [placementRecord, agentHome],
    statement := "直した設計では、配置の記録が読めない home には、何も書かない",
    verdict := .proved, evidence := .holds (writes "placement_fixed" "noBlindWrite") },

  -- 直した設計から、条件を 1 つずつ外す
  { about := [swapNames, recovery, leftover],
    statement := "直した設計で、置き換えの名前がいつも同じでも、退避名に見える人のファイルは消されない",
    verdict := .counterexample, evidence := .violated (writes "placement_fixed_names" "strayKept") },
  { about := [recovery, declaration, placeInterruption],
    statement := "直した設計で、宣言に在る skill だけを片付けても、前に在った skill の本名は空のままにならない",
    verdict := .counterexample, evidence := .violated (writes "placement_declared_only" "comesBack") },
  { about := [nextMark, ownCopy, placeInterruption],
    statement := "直した設計で、印を置いた後にだけ書いても、自分の複製と人の直しを取り違えない",
    verdict := .counterexample, evidence := .violated (writes "placement_record_last" "readsRight") },
  { about := [mark, force, personsEdit, placeInterruption],
    statement := "直した設計で、強制の回が、置き換える前にいま在るものの印を記録に書いても、次の回は、強制無しに人の直しを置き換えない",
    verdict := .counterexample, evidence := .violated (writes "placement_force_fingerprint" "personKept") },
  { about := [placeLock, personsEdit],
    statement := "直した設計で、鍵が無く、置く仕事が 2 つ重なっても、人の直しは、強制無しに置き換えられない",
    verdict := .counterexample, evidence := .violated (writes "placement_without_lock" "personKept") },
  { about := [placeLock, ownCopy],
    statement := "直した設計で、鍵が無く、置く仕事が 2 つ重なっても、自分の複製と人の直しを取り違えない",
    verdict := .counterexample, evidence := .violated (writes "placement_without_lock" "readsRight") },
  { about := [placeLock, recovery, consumer],
    statement := "直した設計で、鍵が無く、置く仕事が 2 つ重なっても、前に在った skill の本名は空のままにならない",
    verdict := .counterexample, evidence := .violated (writes "placement_without_lock" "comesBack") },

  -- plugin の移行の記録。直した書き方は `agent-plugins` のもの
  { about := [migrationRecord, migrationInterruption],
    statement := "前の Python の書き方(記録のファイルへ直に書く)では、書いている途中で止まっても、読めない記録は残らない",
    verdict := .counterexample, evidence := .violated (writes "migration_today" "recordWhole") },
  { about := [migrationRecord, migrationInterruption],
    statement := "直した書き方(一時ファイルに書いてから rename する)では、書いている途中で止まっても、読めない記録は残らない",
    verdict := .proved, evidence := .holds (writes "migration_fixed" "recordWhole") },
  { about := [migrationRecord, personsChoice],
    statement := "直した書き方では、記録した後に人が on に戻した plugin は、また off にならない",
    verdict := .proved, evidence := .holds (writes "migration_fixed" "choiceAfterRecordKept") },
  { about := [migrationRecord, confirmation, migrationInterruption],
    statement := "直した書き方では、どこで止まっても、済んだという記録が在れば、移行は plugin を一度は off にしている",
    verdict := .proved, evidence := .holds (writes "migration_fixed" "doneMeansTurnedOff") },
  { about := [migrationRecord, confirmation, personsChoice, migrationInterruption],
    statement := "直した書き方では、どこで止まっても、人が on に戻した plugin は、また off にならない",
    verdict := .counterexample, evidence := .violated (writes "migration_fixed" "choiceKept") },
  { about := [migrationRecord, confirmation, migrationInterruption],
    statement := "記録を先に書いて、それから off にしても、済んだという記録が在れば、移行は plugin を一度は off にしている",
    verdict := .counterexample, evidence := .violated (writes "migration_record_first" "doneMeansTurnedOff") },

  -- 問い
  { about := [migration, personsChoice, migrationInterruption],
    statement := "off にしてから記録を書くまでの間に止まり、その後で人が on に戻すと、次の回はまた off にする。道具には、止める前に落ちたのか、人が戻したのかが見分けられない。それを受け入れるか、on になっている理由を人に聞くか?",
    verdict := .undecided,
    evidence := .question [writes "migration_fixed" "choiceKept", writes "migration_record_first" "doneMeansTurnedOff"] },
  { about := [leftover, swapNames],
    statement := "配置の記録に名前の無い残りものは、消さずに、毎回 1 行で知らせるだけにする。だれが、いつ片付けるか?",
    verdict := .undecided,
    evidence := .questionOutsideModel "人のファイルかどうかは中身を見た人にしか分からず、道具の状態には現れない" }
]

def book : Book Term Ctx :=
  { title := "agent home への書き込み", terms, claims, stopScene := .modelled }

theorem book_check : book.check = true := by decide

end Glossary.AgentHomeWrites
