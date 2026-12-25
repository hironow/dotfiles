import Glossary.Render
import Glossary.DiskCleanup
import Glossary.AgentHomeWrites
import Glossary.JevLaunch
import Glossary.HookWiring

/-!
# Registry

検査と、生成する文書が扱う用語集の一覧。用語集を足すときは、上に `import` を、`books` に
`<Domain>.book.view labels` を足す。
-/

namespace Glossary

def labels : Labels := Labels.ja

def books : List BookView :=
  [DiskCleanup.book.view labels, AgentHomeWrites.book.view labels, JevLaunch.book.view labels,
   HookWiring.book.view labels]

/-- 道具を使わないモデルとの比較(control)をしたか。 -/
def control : Control :=
  .skipped "段階 1 までの範囲なので、していない。モデルが見つけた、とは書かず、確かめた、と書く"

end Glossary
