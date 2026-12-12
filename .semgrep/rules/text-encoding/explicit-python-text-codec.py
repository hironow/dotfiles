import tempfile

# ruleid: python-tempfile-text-mode-locale
with tempfile.NamedTemporaryFile(mode="w", encoding=None):
    pass
# ruleid: python-tempfile-text-mode-locale
with tempfile.TemporaryFile("w+", encoding=None):
    pass
# ok: python-tempfile-text-mode-locale
with tempfile.NamedTemporaryFile(mode="wb", encoding=None):
    pass
# ok: python-tempfile-text-mode-locale
with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8"):
    pass

import subprocess as sp
from pathlib import Path

p = Path('input')
# ruleid: python-file-encoding-not-none
p.read_text(encoding=None)
# ruleid: python-file-encoding-not-none
p.write_text('test', encoding=None)
# ruleid: python-file-encoding-not-none
open(p, encoding=None)
# ok: python-file-encoding-not-none
p.open('rb', encoding=None)
# ok: python-file-encoding-not-none
p.read_text(encoding='utf-8-sig')
# ruleid: python-file-literal-text-codec
p.read_text(encoding='cp932')
# ok: python-file-literal-text-codec
open(p, 'w', encoding='ascii')
# ruleid: python-subprocess-text-codec
sp.run(['tool'], text=True, encoding='cp932', errors='replace')
# ruleid: python-subprocess-text-codec
sp.Popen(['tool'], universal_newlines=True, encoding=None, errors='replace')
# ruleid: python-subprocess-text-errors
sp.run(['tool'], text=True, encoding='utf-8')
# ruleid: python-subprocess-text-errors
sp.Popen(['tool'], universal_newlines=True, encoding='utf-8', errors='strict')
# ok: python-subprocess-text-errors
sp.check_output(['tool'], encoding='utf-8', text=True, errors='replace')
# ok: python-subprocess-text-codec
sp.run(['tool'], text=True, encoding='utf-8', errors='replace')
# ok: python-subprocess-text-codec
sp.run(['tool'], stdout=sp.PIPE)
