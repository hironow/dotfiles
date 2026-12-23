// Pi の home に拡張を置くこと。人のファイル、中断した配備、鍵の受け渡し。
//
// 登場するもの: 置き場所 2 つ(`d1` は source の在る拡張、`d2` は source の無くなった
// 拡張)、配備 1 回(どの段でも止まりうり、何度でもやり直せる)、起動(鍵を渡すかどうかを
// 決める)。人は、いつでも置き場所にファイルを置き、我々のコピーを書き換えられる。
module extension_placement {
  // true: 我々のものと認めるのに、source と 1 バイトも違わないことを求める。
  // false: 置き場所にファイルが在れば鍵を渡す(いまの extension_installed)。
  const OWNED_CHECK: bool
  // true: 書き込みは、同じフォルダーの一時ファイルに書いてから rename する。
  const ATOMIC: bool

  pure val DESTS = Set("d1", "d2")
  // source が在るのは d1 だけ。d2 は退役の対象である。
  pure def hasSource(d: str): bool = d == "d1"

  // 置き場所の中身: "none" "ours"(source と同じ) "edited"(1 行目の印は我々のまま、中身は人が書き換えた)
  // "user"(人のファイル) "upstream"(上流の道具がそのまま書いたもの) "partial"(我々が書きかけたもの)
  var placed: str -> str
  var settings: str      // "ok" "torn"(切り詰めた直後)
  // 配備の段: "idle" "settings" "settingsTorn" "placing" "retiring"
  var phase: str
  var keyLeaked: bool    // 我々のものでない中身に鍵を渡した
  var userTouched: bool  // 人のファイルを置き換えたか消した
  var blocked: bool      // 我々が書きかけたものを、次の回が人のファイルとみなして断った

  action init = all {
    placed' = DESTS.mapBy(_ => "none"),
    settings' = "ok", phase' = "idle",
    keyLeaked' = false, userTouched' = false, blocked' = false,
  }

  // ---- 人と、上流の道具 ----

  action userPlaces(d: str): bool = all {
    placed.get(d) == "none",
    placed' = placed.set(d, "user"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 1 行目の印は残したまま、中身だけ書き換える。
  action userEdits(d: str): bool = all {
    placed.get(d) == "ours",
    placed' = placed.set(d, "edited"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // `rtk init` が自分の拡張を書く。
  action upstreamWrites(d: str): bool = all {
    placed.get(d) == "none",
    placed' = placed.set(d, "upstream"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // ---- 配備 ----

  action begins = all {
    phase == "idle",
    phase' = "settings",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  action writesSettings = all {
    phase == "settings",
    settings' = if (ATOMIC) "ok" else "torn",
    phase' = if (ATOMIC) "placing" else "settingsTorn",
    placed' = placed,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  action finishesSettings = all {
    phase == "settingsTorn",
    settings' = "ok", phase' = "placing",
    placed' = placed,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 我々のものか、誰も置いていないか、上流がそのまま書いたものなら、置く。
  action placesOurs(d: str): bool = all {
    phase == "placing", hasSource(d),
    placed.get(d) == "none" or placed.get(d) == "ours"
      or placed.get(d) == "edited" or placed.get(d) == "upstream",
    placed' = placed.set(d, if (ATOMIC) "ours" else "partial"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  action finishesPlace(d: str): bool = all {
    phase == "placing", placed.get(d) == "partial",
    placed' = placed.set(d, "ours"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 人のファイルは置き換えない。
  action refusesUser(d: str): bool = all {
    phase == "placing", hasSource(d), placed.get(d) == "user",
    placed' = placed, settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 前の回が書きかけたコピーは、1 行目の印が無いので、人のファイルに見える。
  action refusesOwnPartial(d: str): bool = all {
    phase == "placing", hasSource(d), placed.get(d) == "partial",
    blocked' = true,
    placed' = placed, settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched,
  }

  action movesToRetiring = all {
    phase == "placing",
    phase' = "retiring",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // source の無くなった置き場所から、我々が置いたものを消す。印で見分ける。
  action retires(d: str): bool = all {
    phase == "retiring", not(hasSource(d)),
    placed.get(d) == "ours" or placed.get(d) == "edited",
    placed' = placed.set(d, "none"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  action finishes = all {
    phase == "retiring",
    phase' = "idle",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 配備が途中で止まる。
  action stops = all {
    phase != "idle",
    phase' = "idle",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // ---- 起動 ----

  // 置いてある拡張に鍵を渡すか。
  val handsOverKey =
    if (OWNED_CHECK) placed.get("d1") == "ours" else placed.get("d1") != "none"

  // 起動が、その判定のとおりに鍵を渡す。
  action handsKey = all {
    keyLeaked' = (keyLeaked or (handsOverKey and placed.get("d1") != "ours")),
    placed' = placed, settings' = settings, phase' = phase,
    userTouched' = userTouched, blocked' = blocked,
  }

  action step = any {
    nondet d = DESTS.oneOf()
    any {
      userPlaces(d), userEdits(d), upstreamWrites(d),
      placesOurs(d), finishesPlace(d), refusesUser(d), refusesOwnPartial(d), retires(d),
    },
    begins, writesSettings, finishesSettings, movesToRetiring, finishes, stops, handsKey,
  }

  // ---- 性質 ----

  // 鍵が渡るのは、source と同じ中身のときだけ。
  val keyOnlyToOwnExtension = not(keyLeaked)
  // 人のファイルは、置き換えも退役もされない。
  val userFileUntouched = not(userTouched)
  // 書きかけのものが残らない。
  val noTornWrite = settings != "torn" and DESTS.forall(d => placed.get(d) != "partial")
  // 中断した後、もう一度動かせば直る(自分の書きかけを人のファイルとみなして止まらない)。
  val rerunRecovers = not(blocked)
}

// いまのコード: ファイルが在れば鍵を渡し、書き込みは直接する。
module exists_only {
  import extension_placement(OWNED_CHECK = false, ATOMIC = false).*

  // 印を残して中身を書き換えたコピーに、鍵が渡る。
  run theEditedCopyGetsTheKeyTest =
    init.then(begins).then(writesSettings).then(finishesSettings)
      .then(placesOurs("d1")).then(finishesPlace("d1"))
      .then(userEdits("d1")).then(handsKey)
      .expect(keyLeaked)

  // settings を切り詰めた直後に止まると、次の回の最初の読み取りが壊れたものを読む。
  run theInterruptedSettingsWriteIsTornTest =
    init.then(begins).then(writesSettings).then(stops)
      .expect(settings == "torn" and phase == "idle")

  // 書きかけのコピーを、次の回が人のファイルとみなして断る。
  run theHalfWrittenCopyBlocksTheRerunTest =
    init.then(begins).then(writesSettings).then(finishesSettings)
      .then(placesOurs("d1")).then(stops)
      .then(begins).then(writesSettings).then(finishesSettings)
      .then(refusesOwnPartial("d1"))
      .expect(blocked)
}

// 直した設計: source と同じ中身のときだけ鍵を渡し、書き込みは一時ファイル + rename。
module owned {
  import extension_placement(OWNED_CHECK = true, ATOMIC = true).*

  // 手順が働くこと: 置いて、source の無くなったものを退役させる。
  run oneRunPlacesAndRetiresTest =
    init.then(begins).then(writesSettings)
      .then(placesOurs("d1")).then(movesToRetiring).then(finishes)
      .expect(placed.get("d1") == "ours" and phase == "idle")

  // 書き換えられたコピーには鍵を渡さない。
  run theEditedCopyGetsNoKeyTest =
    init.then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .then(userEdits("d1")).then(handsKey)
      .expect(not(keyLeaked))

  // 人のファイルは置き換えない。配備は、ほかの置き場所を続ける。
  run theUserFileIsKeptTest =
    init.then(userPlaces("d1"))
      .then(begins).then(writesSettings).then(refusesUser("d1"))
      .then(movesToRetiring).then(finishes)
      .expect(placed.get("d1") == "user" and not(userTouched))

  // どこで止めても、もう一度動かせば終わる。
  run theRerunFinishesTest =
    init.then(begins).then(writesSettings).then(stops)
      .then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .expect(placed.get("d1") == "ours" and settings == "ok" and not(blocked))
}
