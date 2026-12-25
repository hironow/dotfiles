import Glossary

/-! Prints the axioms the proofs use. `just lean-check` rejects `sorryAx` and friends.
Add one line for every theorem that a claim cites as evidence. -/

#print axioms Glossary.check_sound
#print axioms Glossary.check_add
#print axioms Glossary.Progress.resolvable
#print axioms Glossary.DiskCleanup.terms_wellFormed
#print axioms Glossary.DiskCleanup.readings_differ
#print axioms Glossary.DiskCleanup.readings_agree
#print axioms Glossary.DiskCleanup.book_check
#print axioms Glossary.AgentHomeWrites.terms_wellFormed
#print axioms Glossary.AgentHomeWrites.book_check
#print axioms Glossary.JevLaunch.terms_wellFormed
#print axioms Glossary.JevLaunch.strict_structure_wins
#print axioms Glossary.JevLaunch.unusable_difficulty_is_medium
#print axioms Glossary.JevLaunch.verdicts_differ
#print axioms Glossary.JevLaunch.repaired_needs_a_trusted_owner
#print axioms Glossary.JevLaunch.book_check
