import os
import shutil
import shutil as shell_tools
from shutil import which as locate

from _pwsh import resolve_pwsh

# ruleid: powershell-test-uses-shared-resolver
bare = which("pwsh")
# ruleid: powershell-test-uses-shared-resolver
qualified = shutil.which('pwsh.exe')
# ruleid: powershell-test-uses-shared-resolver
module_alias = shell_tools.which("pwsh", path="fixture search path")
# ruleid: powershell-test-uses-shared-resolver
import_alias = locate("pwsh.exe")
# ruleid: powershell-test-uses-shared-resolver
keyword = locate(cmd="pwsh", path="fixture search path")
# ruleid: powershell-test-uses-shared-resolver
multiline = shutil.which(
    "pwsh"
)

# ok: powershell-test-uses-shared-resolver
shared = resolve_pwsh(os.environ)
# ok: powershell-test-uses-shared-resolver
unrelated = shutil.which("bash")
# ok: powershell-test-uses-shared-resolver
not_part_of_this_policy = shutil.which("powershell.exe")
# ok: powershell-test-uses-shared-resolver
example = 'which("pwsh")'  # an explanation, not a lookup
