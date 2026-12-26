import Glossary.Claim

/-!
# hooks の切り替え

1 つの home の hook を、script から agent-hook に切り替え、また戻す仕事の言葉。切り替えは、
sync、取り付け、取り外しのどれかで起きる。macOS と Linux では `scripts/agent_hook_*.py`、
Windows では `tools/agent-hooks` の `homesync`(Go)が行い、どちらも同じ規則に従う
([計画](../../docs/plan/agent-hooks-windows.md)の「W2, the design」)。

最後の文脈は、切り替えが済んだ home から script を撤去する仕事の言葉である。まだコードは無い
([計画](../../docs/plan/agent-hooks-go.md)の PR 5)。
-/

namespace Glossary.HookWiring

inductive Term where
  | release | stableLink | registration | hookGroup
  | scriptHooks | guards | personsGroup | retiredGroup | wired | trust
  | sync | install | uninstall | uninstallMark | keep
  | switch | stage | journal | restore | settlement | switchInterruption | switchLock
  | releaseCleanup
  | scriptSet | formerGuard | scriptRetirement | awaitedProcesses | retirementGate
  deriving DecidableEq, Repr

inductive Ctx where
  | home | switching | retirement
  deriving DecidableEq, Repr

open Term

def terms : List (Entry Term Ctx) := [
  -- 動くものと、それを指すもの
  { id := release, label := "release", context := .home,
    gloss := "source から作った agent-hook の 1 版。`releases/<ID>/agent-hook`(Windows では `.exe` が付く)。ID は source から決まり、作った後は書き換えない",
    anchors := ["tools/agent-hooks/internal/releasestore/switch.go#func isRelease(",
                "scripts/agent_hook_wiring.py#def release_target("] },
  { id := stableLink, label := "固定の link", context := .home,
    gloss := "home ごとに 1 つの symlink。`current/<home>/agent-hook`。指す先は release だけである。新しい release に替えるとき、変わるのはこの link で、登録は変わらない",
    defDeps := [release],
    anchors := ["tools/agent-hooks/internal/binarypath/binarypath.go#`current/[a-z0-9-]+`",
                "scripts/agent_hook_wiring.py#def link(self, key: str) -> Path:"] },
  { id := registration, label := "登録", role := some .resource, context := .home,
    gloss := "その home の harness が、いつ何を動かすかの宣言。Claude では `settings.json`、Codex では `hooks.json` の、`hooks` の値。この仕事が書くのは、この値だけである",
    anchors := ["scripts/agent_hook_sync.py#registration: str = \"settings.json\"",
                "scripts/sync_agents.py#registration=\"hooks.json\"",
                "tools/agent-hooks/internal/homeplan/order.go#func FileName("] },
  { id := hookGroup, label := "hook の組", context := .home,
    gloss := "登録の中の 1 件。どの道具に当てるか(matcher)と、動かす command の並び。だれのものかは、この単位で決める",
    defDeps := [registration],
    anchors := ["scripts/sync_agents.py#def _is_managed_hook_block(",
                "tools/agent-hooks/internal/registrationfile/registrationfile.go#type Group struct"] },
  { id := scriptHooks, label := "script の hook", context := .home,
    gloss := "home の `hooks/` に置いた script を動かす、我々の組。計画では F と書く",
    defDeps := [hookGroup],
    anchors := ["scripts/sync_agents.py#marker = f\"{agent.directory.as_posix()}/hooks/\"",
                "tools/agent-hooks/internal/hookown/hookown.go#func (h Home) runsScript("] },
  { id := guards, label := "agent-hook の hook", context := .home,
    gloss := "固定の link を通して agent-hook を動かす、我々の組。Codex では、いまは守りの 3 つ(files、secrets、command)だけで、計画では G と書く",
    defDeps := [hookGroup, stableLink],
    anchors := ["scripts/sync_agents.py#def _runs_agent_hook_release(",
                "scripts/agent_hook_codex_policy.py#GUARDS = (\"files-guard\", \"secrets-guard\", \"command-guard\")",
                "tools/agent-hooks/internal/codexpolicy/codexpolicy.go#func Guards("] },
  { id := personsGroup, label := "人の組", context := .home,
    gloss := "我々のものでない組。人や、ほかの道具の installer が書いた。我々の command と別の command が混ざった組も、我々が書かない項目の在る組も、人のものとする。位置も中身も変えない",
    defDeps := [hookGroup, scriptHooks, guards],
    anchors := ["scripts/agent_hook_codex_policy.py#raise PlacementInvalid(f\"user group {event}[{index}] moved or changed\")",
                "tools/agent-hooks/internal/codexpolicy/codexpolicy.go#func check("] },
  { id := retiredGroup, label := "rtk 自身の組", context := .home,
    gloss := "`rtk init` が書く組。我々の hook が代わりをするので、見つけたら外す",
    defDeps := [hookGroup],
    anchors := ["scripts/sync_agents.py#def _is_retired_hook_block(",
                "tools/agent-hooks/internal/hookown/hookown.go#func retired("] },
  { id := wired, label := "つないだ home", context := .home,
    gloss := "登録に agent-hook の hook が在る home",
    defDeps := [guards],
    anchors := ["scripts/sync_agents.py#def wired_from(settings: dict) -> bool:"] },
  { id := trust, label := "信頼", role := some .externalConfirmation, context := .home,
    gloss := "Codex が、組の位置と中身の hash ごとに持つ許し。許しの無い組は動かない。始まった thread は、始まったときの許しを使い続ける。だから Codex では、残す組の位置を変えない",
    defDeps := [hookGroup],
    anchors := ["scripts/codex_hooks_trust.py#def problems("] },

  -- 人が頼むこと
  { id := sync, label := "sync", context := .home,
    gloss := "`just sync-agents` の 1 回。home ごとに、いまの姿と release の有無から、することを決める。前に取り外した home は、つながない",
    defDeps := [wired, release],
    anchors := ["scripts/agent_hook_policy.py#def _decision(",
                "tools/agent-hooks/internal/homeplan/homeplan.go#func claudeAction("] },
  { id := install, label := "取り付け", context := .home,
    gloss := "`just agent-hooks-install`。取り外した home も、つなぐ。release が無ければ、何もせずに止まる",
    defDeps := [wired, release],
    anchors := ["scripts/agent_hook_policy.py#if operation == \"install\":",
                "tools/agent-hooks/internal/homeplan/run.go#case \"install\":"] },
  { id := uninstall, label := "取り外し", context := .home,
    gloss := "`just agent-hooks-uninstall`。登録を script の hook に戻し、外した印を付ける。release は要らない。script の登録が無い home では、戻す先が無いので断る",
    defDeps := [scriptHooks, wired],
    anchors := ["scripts/agent_hook_policy.py#if operation == \"uninstall\":",
                "tools/agent-hooks/internal/homeplan/run.go#case \"uninstall\":"] },
  { id := uninstallMark, label := "外した印", context := .home,
    gloss := "取り外した home に付ける、空のファイル。`uninstalled/<home>`。在る間、sync はその home をつながない。取り付けが消す",
    defDeps := [uninstall, install],
    anchors := ["scripts/agent_hook_wiring.py#return self.state / \"uninstalled\" / _home_key(key)",
                "tools/agent-hooks/internal/switchjournal/journal.go#func (p Place) Mark("] },
  { id := keep, label := "据え置き", role := some .fallbackChannel, context := .home,
    gloss := "release を用意できないとき、つないだ home の登録をそのまま残すこと。つないでいない home には、script の hook を置く。どちらでも、守りの無い home にはならない",
    defDeps := [wired, release, scriptHooks],
    anchors := ["scripts/agent_hook_policy.py#return \"keep\", reason",
                "tools/agent-hooks/internal/homeplan/homeplan.go#Keep Action = \"keep\""] },

  -- 切り替え
  { id := switch, label := "切り替え", context := .switching,
    gloss := "1 つの home の、固定の link、登録、外した印を、新しい姿にそろえること。3 つは 1 度には変えられないので、段に分ける",
    defDeps := [stableLink, registration, uninstallMark],
    anchors := ["scripts/agent_hook_wiring.py#def apply_change(",
                "tools/agent-hooks/internal/homeswitch/homeswitch.go#func (s Switcher) Run("] },
  { id := stage, label := "段", context := .switching,
    gloss := "切り替えの 1 歩。link、登録(file)、外した印(mark)、確かめる(verify)の順に進む。link が先なのは、登録が agent-hook を指すときに、link の先が必ず在るようにするためである",
    defDeps := [switch],
    anchors := ["scripts/agent_hook_wiring.py#\"install\": (\"link\", \"file\", \"mark\", \"verify\"),",
                "tools/agent-hooks/internal/switchjournal/journal.go#func forward("] },
  { id := journal, label := "切り替えの記録", context := .switching,
    gloss := "`switch-<home>.json`。3 つのものの前の値と後の値、使う release、いまの段を持つ。段ごとに、変える前に書く。切り替えが終わると消す。在ることが、終わっていない切り替えの在る証拠である",
    defDeps := [switch, stage, release],
    anchors := ["scripts/agent_hook_wiring.py#return self.state / f\"switch-{_home_key(key)}.json\"",
                "tools/agent-hooks/internal/switchjournal/journal.go#func (p Place) Journal("] },
  { id := restore, label := "復元", context := .switching,
    gloss := "切り替えを、進んだのと逆の順に、前の値へ戻すこと。登録では `hooks` の値だけを戻し、同じファイルのほかの項目は、いまのまま残す。登録がもう前の値でも後の値でもなければ、人が直したものなので、書かずに止まる",
    defDeps := [journal, stage],
    anchors := ["scripts/agent_hook_wiring.py#def _restore_file(",
                "tools/agent-hooks/internal/switchjournal/switch.go#func putBack("] },
  { id := settlement, label := "決着", context := .switching,
    gloss := "残っている切り替えの記録を、次の回が、ほかの何よりも先に終わらせること。確かめる段まで進み、確かめられれば、進めて記録を消す。そうでなければ復元する。決められなければ、記録を残して止まり、人に知らせる",
    defDeps := [journal, restore],
    anchors := ["scripts/agent_hook_wiring.py#def recover(",
                "tools/agent-hooks/internal/homeswitch/homeswitch.go#func (s Switcher) Recover("] },
  { id := switchInterruption, label := "切り替えの停止", role := some .stop, context := .switching,
    gloss := "切り替えが、どこかの段で止まること。process が落ちる、machine が落ちる、人が止める、書き込みが失敗する、のどれでも起きる。harness は止まらず、そのときの登録で動き続ける",
    defDeps := [switch, stage] },
  { id := switchLock, label := "切り替えの鍵", role := some .hold, context := .switching,
    gloss := "切り替えと release の掃除を、machine で同時に 1 つに限るもの。`switch.lock`。決着の前に取り、sync が記録を書き終えるまで持つ。process が終わるか落ちると、OS が外す",
    defDeps := [settlement],
    anchors := ["scripts/agent_hook_wiring.py#def switch_lock(",
                "tools/agent-hooks/internal/releasestore/switchlock_windows.go#func takeSwitchLock("] },
  { id := releaseCleanup, label := "release の掃除", context := .switching,
    gloss := "`just agent-hooks-gc`。どの固定の link も、登録も、切り替えの記録も名指さない release を消すこと。ID がどこかに書いてあれば、残す",
    defDeps := [release, stableLink, registration, journal],
    anchors := ["scripts/agent_hook_sync.py#def release_references(",
                "tools/agent-hooks/internal/releasecleanup/releasecleanup.go#func Unreferenced("] },

  -- 撤去
  { id := scriptSet, label := "script の一式", context := .retirement,
    gloss := "home の `hooks/` に在る、我々の script のファイル全部。登録が名指すのは一部だけだが、名指された script が、隣の別の script を探す。だから、残すか消すかは、いつも全部まとめて決める",
    defDeps := [scriptHooks] },
  { id := formerGuard, label := "前の守り", context := .retirement,
    gloss := "登録に残っている我々の守りの組のうち、いまの release が書く宣言と違うもの。script の守りと、宣言が変わる前の agent-hook の守りの 2 種類が在る",
    defDeps := [scriptHooks, guards, release],
    anchors := ["scripts/agent_hook_codex_policy.py#def with_older_guards(",
                "tools/agent-hooks/internal/codexpolicy/codexpolicy.go#func WithOlderGuards("] },
  { id := scriptRetirement, label := "script の撤去", context := .retirement,
    gloss := "home から前の守りを外し、その後で script の一式を消すこと。1 回の sync ではどちらか一方しかしない。消すのは、外したときに走っていた process が全部終わってからである",
    defDeps := [formerGuard, scriptSet, sync],
    anchors := ["scripts/agent_hook_retirement_policy.py#def _next_step("] },
  { id := awaitedProcesses, label := "待つ process の一覧", context := .retirement,
    gloss := "撤去の次の段が、終わりを待つ process の一覧。home ごとに 1 つ。どちらの段のものか、いまの守りの宣言の hash、process ごとの印を持つ。印は、番号と、OS が出す始まりの値の組で、時刻としては比べない。agent-hook の守りが動くと確かめた後に作る。守りが動いていないと分かったとき、守りを足すか信頼するとき、関門を通ったときに捨てる",
    defDeps := [scriptRetirement, guards, trust],
    anchors := ["scripts/agent_hook_retirement_policy.py#class AwaitedProcesses:",
                "scripts/agent_hook_wiring.py#return self.state / f\"retirement-{_home_key(key)}.json\""] },
  { id := retirementGate, label := "撤去の関門", context := .retirement,
    gloss := "撤去を次の段に進めてよいかの判定。sync の始めに行う。待つ process の一覧が在り、agent-hook の守りが動いていて、一覧の process が全部終わっていれば、開く。一覧に無い process は、agent-hook の守りが動き始めてから始まったので、待たない",
    defDeps := [scriptRetirement, awaitedProcesses],
    anchors := ["scripts/agent_hook_retirement_policy.py#def gate("] }
]

theorem terms_wellFormed : WellFormed terms := check_sound _ (by decide)

/-! ## Claude の home で、何をするか

`agent_hook_policy._decision` を写した。`ready` は、release が在り、登録を作れること。`same` は、
いまの登録が作るはずの登録と同じで、rtk 自身の組も無いこと。`linked` は、固定の link がその
release を指すこと。 -/

inductive Operation where
  | sync | install | uninstall
  deriving DecidableEq, Repr

inductive Action where
  | nothing | link | register | install | unregister | uninstalled | keep | scripts | stop
  deriving DecidableEq, Repr

def action (op : Operation) (marked wired ready same linked : Bool) : Action :=
  let wire := if same then (if linked then .nothing else .link) else .register
  let unmarked := if ready then wire else if wired then .keep else .scripts
  match op with
  | .uninstall => if marked && !wired then .nothing else .unregister
  | .install => if !ready then .stop else if marked then .install else wire
  | .sync => if marked then (if wired then .stop else .uninstalled) else unmarked

/-- その home の登録に、agent-hook の hook を書くか、書かれたまま新しい release に替えること。 -/
def Action.wires : Action → Bool
  | .link | .register | .install => true
  | _ => false

-- 新しい home は、release が在ればつながり、無ければ script の hook になる。
#guard action .sync false false true false false = .register
#guard action .sync false false false false false = .scripts
-- release だけが新しくなった home では、link だけが変わる。
#guard action .sync false true true true false = .link
#guard action .sync false true true true true = .nothing

/-- 外した印の在る home を、sync はつながない。 -/
theorem sync_never_wires_a_marked_home :
    ∀ wired ready same linked, (action .sync true wired ready same linked).wires = false := by
  decide

/-- 印の無い、つないだ home を、release が無いからといって script に戻すことはない。 -/
theorem a_wired_home_is_kept_without_a_release :
    ∀ same linked, action .sync false true false same linked = .keep := by decide

/-- 取り外しは、release が在っても無くても、同じことをする。 -/
theorem uninstall_needs_no_release :
    ∀ marked wired ready ready' same same' linked linked',
      action .uninstall marked wired ready same linked
        = action .uninstall marked wired ready' same' linked' := by decide

/-! ## 主張 -/

def switching (main invariant : String) : QuintRef :=
  { file := "Spec/hook_switch.qnt", main, invariant }

def retiring (main invariant : String) : QuintRef :=
  { file := "Spec/script_retirement.qnt", main, invariant }

/-- いつかは起きる、という性質。 -/
def retiringAtLast (main property : String) : QuintRef :=
  { file := "Spec/script_retirement.qnt", main, invariant := property, temporal := true }

def claims : List (Claim Term) := [
  { about := [release, registration, switch],
    statement := "用語集に、ID の重なり、無い語への参照、循環する定義は無い",
    verdict := .proved,
    evidence := .lean "Glossary.HookWiring.terms_wellFormed" (WellFormed terms) terms_wellFormed },

  -- 何をするか
  { about := [sync, uninstallMark, wired],
    statement := "外した印の在る home を、sync はつながない(コードから写した判定で確かめた)",
    verdict := .proved,
    evidence := .lean "Glossary.HookWiring.sync_never_wires_a_marked_home"
      (∀ wired ready same linked, (action .sync true wired ready same linked).wires = false)
      sync_never_wires_a_marked_home },
  { about := [sync, keep, wired, release],
    statement := "release を用意できない sync は、印の無い、つないだ home を据え置く(コードから写した判定で確かめた)",
    verdict := .proved,
    evidence := .lean "Glossary.HookWiring.a_wired_home_is_kept_without_a_release"
      (∀ same linked, action .sync false true false same linked = .keep)
      a_wired_home_is_kept_without_a_release },
  { about := [uninstall, release],
    statement := "取り外しがすることは、release が在るかどうかで変わらない(コードから写した判定で確かめた)",
    verdict := .proved,
    evidence := .lean "Glossary.HookWiring.uninstall_needs_no_release"
      (∀ marked wired ready ready' same same' linked linked',
        action .uninstall marked wired ready same linked
          = action .uninstall marked wired ready' same' linked')
      uninstall_needs_no_release },

  -- いまの切り替え
  { about := [switch, journal, settlement, switchInterruption],
    statement := "段ごとに切り替えの記録を先に書けば、どこで止まっても、決着の後の home は、前の姿か後の姿のどちらかである。間の姿は残らない",
    verdict := .proved, evidence := .holds (switching "switch_journaled" "oldOrNew") },
  { about := [stage, stableLink, guards, switchInterruption],
    statement := "link を登録より先に変えれば、どこで止まっても、agent-hook を指す登録の先には、必ず release が在る",
    verdict := .proved, evidence := .holds (switching "switch_journaled" "guardsNameARelease") },
  { about := [registration, restore, switchInterruption],
    statement := "登録を書く前に、いまの値が記録にある値かを確かめれば、人がいつ登録を直しても、その直しは消えない(確かめることと書くことの間は、無いものとみなす)",
    verdict := .proved, evidence := .holds (switching "switch_journaled" "personsEditKept") },

  -- 比べた設計
  { about := [switch, journal, switchInterruption],
    statement := "記録を書かない切り替えでも、止まった後の home は、前の姿か後の姿のどちらかである",
    verdict := .counterexample, evidence := .violated (switching "switch_without_journal" "oldOrNew") },
  { about := [stage, stableLink, guards],
    statement := "登録を link より先に変えても、agent-hook を指す登録の先には、必ず release が在る",
    verdict := .counterexample,
    evidence := .violated (switching "switch_registers_first" "guardsNameARelease") },
  { about := [registration, restore],
    statement := "登録を確かめずに書いても、人の直しは消えない",
    verdict := .counterexample,
    evidence := .violated (switching "switch_writes_blindly" "personsEditKept") },

  -- 決めた撤去
  { about := [scriptRetirement, retirementGate, trust],
    statement := "決めた関門で撤去すれば、Codex のどの process も、始まったときの宣言を使っても、いまの宣言を読み直しても、守りが 1 つは動く(外からの邪魔が 3 回まで、process が 2 つのモデル。agent-hook の守りが切られるか無くなるのは、前の守りが在る間だけとする)",
    verdict := .proved, evidence := .holds (retiring "retire_codex" "everyProcessIsGuarded") },
  { about := [scriptRetirement, retirementGate, scriptSet],
    statement := "決めた関門で撤去すれば、走っている Codex の process が名指す script は、必ず在る",
    verdict := .proved, evidence := .holds (retiring "retire_codex" "noScriptIsMissing") },
  { about := [scriptRetirement, retirementGate],
    statement := "sync が走り続け、待たれている process がいつかは終わり、人が守りを外したままにしなければ、Codex の撤去はいつか終わる。その間に、新しい process がいくつ始まってもよい",
    verdict := .proved, evidence := .holds (retiringAtLast "retire_codex" "theRetirementFinishes") },
  { about := [scriptRetirement, retirementGate],
    statement := "信頼の手順が無い Claude でも、決めた関門で撤去すれば、どの process も守られる",
    verdict := .proved, evidence := .holds (retiring "retire_claude" "everyProcessIsGuarded") },
  { about := [scriptRetirement, retirementGate, scriptSet],
    statement := "信頼の手順が無い Claude でも、走っている process が名指す script は、必ず在る",
    verdict := .proved, evidence := .holds (retiring "retire_claude" "noScriptIsMissing") },
  { about := [scriptRetirement, retirementGate],
    statement := "信頼の手順が無い Claude でも、同じ条件で、撤去はいつか終わる",
    verdict := .proved, evidence := .holds (retiringAtLast "retire_claude" "theRetirementFinishes") },

  -- 比べた撤去
  { about := [scriptRetirement, awaitedProcesses],
    statement := "一覧を作らず、次の sync で前の守りを外しても、どの process も守られる",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_at_the_next_sync" "everyProcessIsGuarded") },
  { about := [scriptRetirement, awaitedProcesses, scriptSet],
    statement := "一覧を作らず、次の sync で script の一式を消しても、走っている Claude の process が名指す script は在る",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_claude_at_the_next_sync" "noScriptIsMissing") },
  { about := [scriptRetirement, awaitedProcesses],
    statement := "一覧の代わりに、process が 1 つも走っていないことを待っても、撤去はいつか終わる",
    verdict := .counterexample,
    evidence := .violated (retiringAtLast "retire_when_nobody_runs" "theRetirementFinishes") },
  { about := [awaitedProcesses, trust],
    statement := "守りが動くと確かめる前に一覧を作っても、どの process も守られる",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_lists_first" "everyProcessIsGuarded") },
  { about := [awaitedProcesses, trust],
    statement := "一覧を作った後は、守りが動くかを確かめなくても、どの process も守られる",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_never_asks_again" "everyProcessIsGuarded") },
  { about := [awaitedProcesses, trust],
    statement := "sync が守りを足し、信頼した後で、守りが動くと確かめてから外せば、どの process も守られる",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_decides_last" "everyProcessIsGuarded") },
  { about := [awaitedProcesses, trust],
    statement := "sync の始めに守りが動くと確かめれば、その後で守りを足し直すときに一覧を残しても、どの process も守られる",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_keeps_the_list_when_adding" "everyProcessIsGuarded") },
  { about := [formerGuard, trust],
    statement := "守りの宣言が変わったとき、新しい宣言をその場で前の守りと置き換えても、どの process も守られる",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_replaces_the_guard" "everyProcessIsGuarded") },
  { about := [awaitedProcesses, trust],
    statement := "人が守りを切り、次の sync の前に戻しても、どの process も守られる(決めた関門の、知られた限界)",
    verdict := .counterexample,
    evidence := .violated (retiring "retire_with_an_unseen_toggle" "everyProcessIsGuarded") }
]

def book : Book Term Ctx :=
  { title := "hooks の切り替え", terms, claims, stopScene := .modelled }

theorem book_check : book.check = true := by decide

end Glossary.HookWiring
