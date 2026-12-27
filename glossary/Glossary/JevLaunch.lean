import Glossary.Claim

/-!
# Jev の起動と deploy

`j-cc` と `j-pi` が Claude Code と Pi を起こすときの言葉。Jev に 1 回たずねて effort を決め、
headroom の proxy を用意し、Pi の home に拡張と agent を置く。`scripts/jev_core.py`、
`scripts/jev_launch.py`、`scripts/jev_headroom.py`、`scripts/install_pi_extensions.py` を読んで
書いた。用語集を書いたときは、既存のコードを変えていない。直した設計は、`tools/jev`
(Go)に入れた([計画](../../docs/plan/go-cli-migration.md)の「段階 3 の 2 つ目」)。
-/

namespace Glossary.JevLaunch

inductive Term where
  | launch | deployment | interruption | directLaunch
  | proxy | launchLock | proxyRecord | healthAnswer | readyDeadline | lostProxy
  | destination | placedByUs | currentFile | staleFile | userFile | takeOver | retirement
  | keyFile | aclVerdict | keyHandoff | effortChoice
  deriving DecidableEq, Repr

inductive Ctx where
  | jev | proxy | piHome
  deriving DecidableEq, Repr

open Term

def terms : List (Entry Term Ctx) := [
  -- 起動と deploy
  { id := launch, label := "起動", context := .jev,
    gloss := "`j-cc` か `j-pi` の 1 回。鍵を読み、Jev に 1 回たずねて effort を決め、頼まれていれば proxy を用意し、host(Claude Code か Pi)を起こす。いつ落ちてもよい",
    anchors := ["tools/jev/launch.go#func (w World) runLaunch(", ".zshrc#j-cc() {"] },
  { id := deployment, label := "deploy", context := .piHome,
    gloss := "`just pi-extensions-install` の 1 回。Pi の package、拡張、agent、EGM の bundle を置く。段ごとに進み、どの段でも止まりうる",
    anchors := ["tools/jev/pi.go#func (w World) installPi("] },
  { id := interruption, label := "中断", role := some .stop, context := .jev,
    gloss := "起動か deploy が、途中で終わること。Ctrl-C、電源断、強制終了、待ちの上限。止まるのは起動と deploy だけで、起こした proxy と、置いたファイルはその後も残る",
    defDeps := [launch, deployment] },
  { id := directLaunch, label := "proxy 無しの起動", role := some .fallbackChannel, context := .jev,
    gloss := "proxy を頼まないとき(既定)と、使えないときに通る道。頼むのは `JEV_HEADROOM=on`。host は必ず起きる。Jev の経路が壊れても、起動そのものは止めない",
    defDeps := [launch],
    anchors := ["tools/jev/headroom.go#launching without it"] },

  -- proxy
  { id := proxy, label := "proxy", role := some .resource, context := .proxy,
    gloss := "headroom の proxy の process。1 つの port を持ち、起動より長く生きる。次の起動が使い回す。1 台の machine に 1 つで足りる",
    anchors := ["tools/jev/headroom.go#func (w World) proxyPort("] },
  { id := launchLock, label := "起動の鍵", role := some .hold, context := .proxy,
    gloss := "「確かめる・選ぶ・起こす・記録する」を同時に 1 つに限る鍵。記録された proxy が答えるときは、鍵を取らずに使い回す。`~/.cache/jev/headroom.lock` を OS の鍵で取る(Unix は flock、Windows は共有を許さない open)。ファイルは消さない。鍵は OS が持つので、起動がどう落ちても次の起動に残らない。鍵が空かない起動は、待たずに proxy 無しで起こす",
    defDeps := [launch, proxy],
    anchors := ["tools/jev/proxylock_unix.go#func (proxyHost) Lock(", "tools/jev/proxylock_windows.go#func (proxyHost) Lock(", "tools/jev/headroom.go#release, taken := w.Proxy.Lock("] },
  { id := proxyRecord, label := "記録", role := some .entitlement, context := .proxy,
    gloss := "`~/.cache/jev/headroom.json` に書いた port。次の起動が proxy を見つける唯一の手がかりで、当たりでしかない。使う前に必ず確かめ直す",
    defDeps := [proxy],
    anchors := ["tools/jev/internal/proxy/proxy.go#func WriteRecord("] },
  { id := healthAnswer, label := "`/health` の答え", role := some .externalConfirmation, context := .proxy,
    gloss := "proxy が自分で用意できたという答え。起動の外で決まり、止められず、遅れて来る。決まった形(`service` が `headroom-proxy`、`ready` が真)でなければ、使わない",
    defDeps := [proxy],
    anchors := ["tools/jev/internal/proxy/proxy.go#func (h Health) IsHeadroom("] },
  { id := readyDeadline, label := "待ちの上限", role := some .deadline, context := .proxy,
    gloss := "用意できるのを待つ上限。過ぎたら、起こした proxy を止めて proxy 無しで起動する",
    defDeps := [healthAnswer, directLaunch],
    anchors := ["tools/jev/headroom.go#const readyWait = 60 * time.Second"] },
  { id := lostProxy, label := "見つけられない proxy", context := .proxy,
    gloss := "動いているのに、どの記録も指していない proxy。誰も使わず、誰も止めず、port と memory を持ち続ける",
    defDeps := [proxy, proxyRecord],
    anchors := ["tools/jev/internal/proxy/proxy.go#func (r Record) Fresh("] },

  -- Pi の home
  { id := destination, label := "置き場所", role := some .resource, context := .piHome,
    gloss := "`~/.pi/agent/extensions/<名前>.ts` のように、1 つのファイルが座る場所。中身は 1 つだけで、持ち主は我々か人のどちらかである",
    defDeps := [deployment],
    anchors := ["tools/jev/pi.go#destination := filepath.Join(agentDir, \"extensions\", name)"] },
  { id := placedByUs, label := "我々が置いたファイル", context := .piHome,
    gloss := "この checkout の source への symlink か、1 行目に我々の印を持つファイル。deploy が置き換えてよく、source が無くなれば退役させてよいのは、これだけである",
    defDeps := [destination],
    anchors := ["tools/jev/internal/piagent/egm.go#ExtensionMarker = "] },
  { id := currentFile, label := "いまの source と同じファイル", context := .piHome,
    gloss := "source への symlink か、source と 1 byte も違わないコピー。鍵を渡してよいのはこれだけである。1 行目の印だけでは、中身が source と同じとは言えない",
    defDeps := [placedByUs],
    anchors := ["tools/jev/internal/piagent/piagent.go#func Current("] },
  { id := staleFile, label := "古い我々のコピー", context := .piHome,
    gloss := "1 行目の印は我々のものだが、いまの source と同じではないコピー。`git pull` のたびに、次の `just deploy` までの間ずっとこの形になる。人が中身だけ書き換えたものと、この時点では見分けられない。deploy はどちらも置き換え、起動はどちらにも鍵を渡さず、理由と直し方を 1 行出す",
    defDeps := [placedByUs, currentFile],
    anchors := ["tools/jev/internal/piagent/piagent.go#ExtensionStale ExtensionState = "] },
  { id := userFile, label := "人のファイル", context := .piHome,
    gloss := "置き場所に在る、我々が置いたのではない中身。deploy は決して置き換えず、退役もさせず、理由を出して次の置き場所に進む",
    defDeps := [destination, placedByUs],
    anchors := ["tools/jev/pi.go#refusing to replace "] },
  { id := takeOver, label := "引き取り", context := .piHome,
    gloss := "上流の道具(`rtk init`)がそのまま書いたファイルを、我々のものに置き換えること。中身が上流の書いたものと同じときだけ認める",
    defDeps := [destination, placedByUs],
    anchors := ["tools/jev/internal/piagent/piagent.go#TakeOver Action = \"take-over\""] },
  { id := retirement, label := "退役", context := .piHome,
    gloss := "source の無くなった拡張を、置き場所から消すこと。我々が置いたと印で分かるものだけを消す",
    defDeps := [destination, placedByUs],
    anchors := ["tools/jev/pi.go#func (w World) retireExtensions("] },

  -- 鍵
  { id := keyFile, label := "鍵ファイル", context := .jev,
    gloss := "`~/.config/jev/env`(無ければ `~/.env`)。`TYPESAFE_API_KEY` の行を持つ。他人が読めるなら使わない。読み込むだけで、shell として実行はしない",
    defDeps := [launch],
    anchors := ["tools/jev/internal/keyfile/source.go#func Files("] },
  { id := aclVerdict, label := "権限の判定", context := .jev,
    gloss := "鍵ファイルを使ってよいかの判定。POSIX では、持ち主が自分で、group と other に権限が無いこと。Windows では、持ち主と Allow の ACE が全部、自分か SYSTEM か Administrators であること",
    defDeps := [keyFile],
    anchors := ["tools/jev/internal/keyfile/keyfile.go#func WindowsPrivate("] },
  { id := keyHandoff, label := "鍵の受け渡し", context := .piHome,
    gloss := "Pi の拡張にだけ、環境変数で鍵を 1 回渡すこと。拡張は読み込みの直後に環境から消すので、bash の道具にも子の session にも見えない。渡してよいのは、置いてある拡張がいまの source と同じファイルのときだけである。確かめた時と Pi がそれを読む時は別なので、その間に差し替えられないことまでは約束しない",
    defDeps := [keyFile, currentFile],
    anchors := ["tools/jev/internal/launch/launch.go#JEV_KEY_HANDOFF",
                "config/pi/extensions/jev-sonnet-fallback.ts#JEV_KEY_HANDOFF",
                "tools/jev/launch.go#func (w World) extensionReady() bool {"] },
  { id := effortChoice, label := "effort の決め方", context := .jev,
    gloss := "Jev の答えから effort を決める規則。構造の厳しさを先に見て、0.7 以上なら high。そうでなければ difficulty を見て、確信度が 0.5 未満なら medium、score が 1.5 以上なら high、ほかは medium",
    defDeps := [launch],
    anchors := ["tools/jev/internal/effort/effort.go#func FromAnswers("] }
]

theorem terms_wellFormed : WellFormed terms := check_sound _ (by decide)

/-! ## effort の決め方

`effort.FromAnswers`(移行前は `jev_core.effort_from_answers`)を写した。小数は 100 倍の整数で書く(0.7 は 70)。使えない値
(欠け、真偽値、NaN、無限、数にならないもの)は `none` にした。判定は、構造の厳しさを先に見る。 -/

structure Answers where
  /-- `strict_structure` の noul。 -/
  noul : Option Int
  /-- `difficulty` の score。 -/
  score : Option Int
  /-- `difficulty` の confidence。 -/
  confidence : Option Int

def STRICT : Int := 70
def FLOOR : Int := 50
def HARD : Int := 150

def fromDifficulty (a : Answers) : String :=
  match a.score, a.confidence with
  | some s, some c => if c < FLOOR then "medium" else if HARD ≤ s then "high" else "medium"
  | _, _ => "medium"

def effort (a : Answers) : String :=
  match a.noul with
  | some n => if STRICT ≤ n then "high" else fromDifficulty a
  | none => fromDifficulty a

-- tests/unit/jev_effort_cases.json の場合を 4 つ。
-- "strict JSON despite an unsure difficulty": 確信度が低くても、構造が厳しければ high。
#guard effort ⟨some 96, some 149, some 27⟩ = "high"
-- "unsure but hard-looking stays medium"
#guard effort ⟨some 10, some 200, some 49⟩ = "medium"
-- "confidence floor is inclusive"
#guard effort ⟨some 10, some 200, some 50⟩ = "high"
-- "structure threshold is inclusive"
#guard effort ⟨some 70, some 0, some 100⟩ = "high"

/-- 構造の厳しさが 0.7 以上なら、difficulty が何であっても high になる。 -/
theorem strict_structure_wins (a : Answers) (n : Int) (h : a.noul = some n) (hn : STRICT ≤ n) :
    effort a = "high" := by
  simp [effort, h, hn]

/-- 構造の厳しさがそれに満たないとき、difficulty が使えなければ medium になる。 -/
theorem unusable_difficulty_is_medium (a : Answers)
    (hs : ∀ n, a.noul = some n → n < STRICT)
    (hd : a.score = none ∨ a.confidence = none ∨ ∃ c, a.confidence = some c ∧ c < FLOOR) :
    effort a = "medium" := by
  have hfrom : fromDifficulty a = "medium" := by
    unfold fromDifficulty
    rcases hd with h | h | ⟨c, hc, hlt⟩
    · rw [h]
    · rw [h]; split <;> simp_all
    · rw [hc]; split <;> simp_all; omega
  cases hn : a.noul with
  | none => simp [effort, hn, hfrom]
  | some n =>
    have hlt : ¬ (STRICT ≤ n) := Int.not_le.mpr (hs n hn)
    simp [effort, hn, hlt, hfrom]

/-! ## 鍵ファイルの権限(Windows)

いまの判定は、PowerShell に ACL を印字させ、その行を位置で読む。DACL が付いていないファイルと、
NULL の DACL(Windows では全員にフル権限)のファイルは、どちらも Allow の ACE が 0 件に見える。 -/

/-- SYSTEM と、ローカルの Administrators。既定の profile のファイルは、どれもこの 2 つを許す。 -/
def TRUSTED : List String := ["S-1-5-18", "S-1-5-32-544"]

def trusted (user : String) : List String := user :: TRUSTED

inductive Dacl where
  /-- DACL が付いていない。Windows は、全員にフル権限として扱う。 -/
  | missing
  /-- NULL の DACL。同じく全員にフル権限。 -/
  | nullDacl
  /-- Allow の ACE の一覧。`S-1-3-4`(OWNER RIGHTS)は、そのときの持ち主を指す。 -/
  | allow (aces : List String)
  deriving Repr

/-- PowerShell の `GetAccessRules` が返す行。無い DACL と NULL の DACL は、同じ 0 件になる。 -/
def currentReads : Dacl → List String
  | .missing => []
  | .nullDacl => []
  | .allow aces => aces

def aceAllowed (user owner sid : String) : Bool :=
  decide ((if sid = "S-1-3-4" then owner else sid) ∈ trusted user)

/-- いまの判定(`keyfile.WindowsPrivate`)。 -/
def currentPrivate (user owner : String) (d : Dacl) : Bool :=
  decide (owner ∈ trusted user) && (currentReads d).all (aceAllowed user owner)

/-- 直した判定。DACL を読めないときと、NULL のときは、他人が読めるとして断る。 -/
def repairedPrivate (user owner : String) (d : Dacl) : Bool :=
  match d with
  | .missing => false
  | .nullDacl => false
  | .allow aces => decide (owner ∈ trusted user) && aces.all (aceAllowed user owner)

def SameVerdict (user owner : String) (d : Dacl) : Prop :=
  currentPrivate user owner d = repairedPrivate user owner d

/-- 全員にフル権限のファイルを、いまの判定は「他人は読めない」と答える。 -/
theorem verdicts_differ : ¬ ∀ user owner d, SameVerdict user owner d := by
  intro h
  have key := h "S-1-5-21-1-2-3-1001" "S-1-5-21-1-2-3-1001" .nullDacl
  unfold SameVerdict at key
  exact absurd key (by decide)

/-- 直した判定が「他人は読めない」と答えるのは、持ち主が信頼できる SID のときだけである。 -/
theorem repaired_needs_a_trusted_owner (user owner : String) (aces : List String)
    (h : repairedPrivate user owner (.allow aces) = true) : owner ∈ trusted user := by
  simp only [repairedPrivate, Bool.and_eq_true, decide_eq_true_eq] at h
  exact h.1

/-! ## 主張 -/

def handover (main invariant : String) : QuintRef :=
  { file := "Spec/proxy_handover.qnt", main, invariant }

def placement (main invariant : String) : QuintRef :=
  { file := "Spec/extension_placement.qnt", main, invariant }

def claims : List (Claim Term) := [
  { about := [launch, proxy, destination],
    statement := "用語集に、ID の重なり、無い語への参照、循環する定義は無い",
    verdict := .proved,
    evidence := .lean "Glossary.JevLaunch.terms_wellFormed" (WellFormed terms) terms_wellFormed },

  -- effort の決め方
  { about := [effortChoice],
    statement := "構造の厳しさが 0.7 以上なら、difficulty が何であっても high になる(コードから写した判定で確かめた)",
    verdict := .proved,
    evidence := .lean "Glossary.JevLaunch.strict_structure_wins"
      (∀ a n, a.noul = some n → STRICT ≤ n → effort a = "high")
      (fun a n h hn => strict_structure_wins a n h hn) },
  { about := [effortChoice],
    statement := "構造の厳しさがそれに満たないとき、difficulty が使えなければ medium になる(コードから写した判定で確かめた)",
    verdict := .proved,
    evidence := .lean "Glossary.JevLaunch.unusable_difficulty_is_medium"
      (∀ a, (∀ n, a.noul = some n → n < STRICT) →
        (a.score = none ∨ a.confidence = none ∨ ∃ c, a.confidence = some c ∧ c < FLOOR) →
        effort a = "medium")
      (fun a hs hd => unusable_difficulty_is_medium a hs hd) },

  -- 鍵ファイルの権限
  { about := [keyFile, aclVerdict],
    statement := "いまの Windows の判定は、直した判定と同じ答えを出す(コードから写した判定で比べた)",
    verdict := .counterexample,
    evidence := .leanRefutes "Glossary.JevLaunch.verdicts_differ"
      (∀ user owner d, SameVerdict user owner d) verdicts_differ },
  { about := [keyFile, aclVerdict],
    statement := "直した判定が「他人は読めない」と答えるのは、持ち主が自分か SYSTEM か Administrators のときだけである",
    verdict := .proved,
    evidence := .lean "Glossary.JevLaunch.repaired_needs_a_trusted_owner"
      (∀ user owner aces, repairedPrivate user owner (.allow aces) = true → owner ∈ trusted user)
      (fun user owner aces h => repaired_needs_a_trusted_owner user owner aces h) },

  -- proxy: 移行前の Python(鍵が無く、用意できてから記録する)
  { about := [proxy, launch, launchLock],
    statement := "鍵が無く、用意できてから記録する設計(移行前の Python)では、1 台の machine で動いている proxy は多くても 1 つである",
    verdict := .counterexample, evidence := .violated (handover "now" "atMostOneProxy") },
  { about := [proxy, launchLock, launch],
    statement := "鍵が無い設計(移行前の Python)では、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つである",
    verdict := .counterexample, evidence := .violated (handover "now" "noTwoInFlight") },
  { about := [interruption, lostProxy, proxyRecord],
    statement := "用意できてから記録する設計(移行前の Python)では、起動が全部終わったとき、見つけられない proxy は残らない",
    verdict := .counterexample, evidence := .violated (handover "now" "settledNoLostProxy") },

  -- proxy: 鍵で 1 つに限る
  { about := [launchLock, launch, proxy],
    statement := "鍵で 1 つに限ると、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つになる",
    verdict := .proved, evidence := .holds (handover "locked" "noTwoInFlight") },
  { about := [interruption, lostProxy, proxyRecord, launchLock],
    statement := "鍵で 1 つに限っても、用意できてから記録する限り、中断した起動が残した proxy は見つけられないままになる",
    verdict := .counterexample, evidence := .violated (handover "locked" "settledNoLostProxy") },
  { about := [interruption, proxy, launchLock],
    statement := "鍵で 1 つに限れば、1 台の machine で動いている proxy は多くても 1 つになる",
    verdict := .counterexample, evidence := .violated (handover "locked" "atMostOneProxy") },

  -- proxy: 起こす前に port を記録する
  { about := [interruption, lostProxy, proxyRecord],
    statement := "起こす前に port を記録すれば、中断した起動が残した proxy は、いつでも次の起動が見つける",
    verdict := .counterexample, evidence := .violated (handover "recorded_first" "settledNoLostProxy") },
  { about := [interruption, proxy, proxyRecord],
    statement := "起こす前に port を記録すれば、1 台の machine で動いている proxy は多くても 1 つになる",
    verdict := .counterexample, evidence := .violated (handover "recorded_first" "atMostOneProxy") },

  -- proxy: 記録に時刻も書き、若い記録の port を待つ。記録は鍵を取る前にも見る(いまの Go)
  { about := [interruption, lostProxy, proxyRecord, readyDeadline],
    statement := "記録に起こし始めた時刻も書き、待ちの上限より若い記録の port が答えないときは別の port を選ばずにその port を待つ。記録は、鍵を取る前にも見る。この設計では、起動が全部終わったとき、見つけられない proxy は残らない(仮定: proxy は上限までに用意できるか、そうでなければ process ごと終わる)",
    verdict := .proved, evidence := .holds (handover "shares_ready" "settledNoLostProxy") },
  { about := [interruption, proxy, proxyRecord, readyDeadline],
    statement := "同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる",
    verdict := .proved, evidence := .holds (handover "shares_ready" "atMostOneProxy") },
  { about := [launchLock, launch, proxy],
    statement := "同じ設計で、「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つである",
    verdict := .proved, evidence := .holds (handover "shares_ready" "noTwoInFlight") },
  { about := [proxyRecord, healthAnswer, directLaunch],
    statement := "同じ設計で、通すのは `/health` が headroom として答えた proxy だけである",
    verdict := .proved, evidence := .holds (handover "shares_ready" "usesOnlyReadyProxy") },
  { about := [launchLock, proxyRecord, directLaunch],
    statement := "同じ設計で、使える proxy が記録に在るとき、proxy を頼んだ起動は必ずそれを通す。ほかの起動が鍵を持っていてもよい",
    verdict := .proved, evidence := .holds (handover "shares_ready" "readyProxyIsUsed") },
  { about := [launchLock, proxyRecord, directLaunch],
    statement := "記録を鍵の後でしか見なくても、使える proxy が記録に在るとき、proxy を頼んだ起動は必ずそれを通す",
    verdict := .counterexample, evidence := .violated (handover "waits_for_record" "readyProxyIsUsed") },
  { about := [readyDeadline, interruption, lostProxy],
    statement := "その仮定を外し、用意の途中で上限が過ぎうるとすると、同じ設計でも見つけられない proxy が残る",
    verdict := .counterexample,
    evidence := .violated (handover "waits_without_the_assumption" "settledNoLostProxy") },
  { about := [readyDeadline, proxy],
    statement := "同じく仮定を外すと、1 台の machine で動いている proxy が 2 つになりうる",
    verdict := .counterexample,
    evidence := .violated (handover "waits_without_the_assumption" "atMostOneProxy") },
  { about := [proxyRecord, healthAnswer],
    statement := "記録を信じて `/health` で確かめ直さずに通すと、まだ用意できていない proxy に通してしまう",
    verdict := .counterexample,
    evidence := .violated (handover "trusts_the_record" "usesOnlyReadyProxy") },

  -- proxy: 記録に素性も書く(比べた設計。入れていない)
  { about := [interruption, lostProxy, proxyRecord, launchLock],
    statement := "記録に proxy の素性も書き、記録された proxy が生きている間は別の port を選ばなければ、仮定を置かなくても、見つけられない proxy は残らない",
    verdict := .proved, evidence := .holds (handover "recorded_with_identity" "settledNoLostProxy") },
  { about := [interruption, proxy, proxyRecord],
    statement := "同じ設計で、1 台の machine で動いている proxy は多くても 1 つになる",
    verdict := .proved, evidence := .holds (handover "recorded_with_identity" "atMostOneProxy") },

  -- Pi の home: 移行前の判定と直接の書き込み
  { about := [keyHandoff, currentFile, destination],
    statement := "置き場所にファイルが在るかだけで渡しても、鍵が渡るのはいまの source と同じファイルのときだけである",
    verdict := .counterexample,
    evidence := .violated (placement "exists_only" "keyOnlyToOwnExtension") },
  { about := [deployment, interruption],
    statement := "直接書き込む deploy では、書きかけのものが残らない",
    verdict := .counterexample, evidence := .violated (placement "exists_only" "noTornWrite") },
  { about := [deployment, interruption, userFile],
    statement := "直接書き込む deploy では、中断しても、もう一度動かせば直る",
    verdict := .counterexample, evidence := .violated (placement "exists_only" "rerunRecovers") },

  -- Pi の home: 印だけで鍵を渡す設計
  { about := [keyHandoff, placedByUs, staleFile],
    statement := "1 行目の印だけで鍵を渡しても、鍵が渡るのはいまの source と同じファイルのときだけである",
    verdict := .counterexample,
    evidence := .violated (placement "marked_only" "keyOnlyToOwnExtension") },

  -- Pi の home: 置き換えの判定を持たない設計
  { about := [userFile, destination, deployment],
    statement := "「我々が置いたか」を見ない deploy でも、人のファイルは置き換えも退役もされない",
    verdict := .counterexample,
    evidence := .violated (placement "replaces_anything" "userFileUntouched") },

  -- Pi の home: 直した設計
  { about := [keyHandoff, currentFile],
    statement := "source への link か、source と 1 byte も違わないときだけ渡せば、鍵が渡るのはいまの source と同じファイルのときだけになる",
    verdict := .proved, evidence := .holds (placement "owned" "keyOnlyToOwnExtension") },
  { about := [userFile, destination, deployment, placedByUs],
    statement := "我々が置いたと分かるものしか置き換えず、退役もさせなければ、人がいつ置き場所にファイルを置いても、deploy はそれを触らない",
    verdict := .proved, evidence := .holds (placement "owned" "userFileUntouched") },
  { about := [deployment, interruption],
    statement := "一時ファイルに書いてから rename すれば、書きかけのものは残らない",
    verdict := .proved, evidence := .holds (placement "owned" "noTornWrite") },
  { about := [deployment, interruption, userFile],
    statement := "一時ファイルに書いてから rename すれば、どこで中断しても、もう一度動かせば直る",
    verdict := .proved, evidence := .holds (placement "owned" "rerunRecovers") }
]

def book : Book Term Ctx :=
  { title := "Jev の起動と deploy", terms, claims, stopScene := .modelled }

theorem book_check : book.check = true := by decide

end Glossary.JevLaunch
