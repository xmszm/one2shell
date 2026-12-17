"""Collect third-party notices for the libraries linked into a one2shell binary.

Usage: python scripts/notices.py <output> <binary>
"""
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parents[1]
app = root / 'app'

if len(sys.argv) != 3:
    sys.exit(__doc__)
output = Path(sys.argv[1])
binary = Path(sys.argv[2]).resolve()

# Read the modules recorded in the built binary: only those are shipped.
data = subprocess.check_output(['go', 'version', '-m', str(binary)], cwd=app, text=True)
modules = {}
for line in data.splitlines():
    # Build info is tab-separated: "\tdep\t<path>\t<version>\t<sum>".
    parts = line.split('\t')
    if len(parts) >= 4 and parts[1] == 'dep':
        modules[parts[2]] = parts[3]

sections = []


def section(title, text):
    sections.append((title, text.rstrip('\n') + '\n'))


section('Go', Path(subprocess.check_output(['go', 'env', 'GOROOT'], text=True).strip(), 'LICENSE').read_text(encoding='utf8'))
section('JetBrains Mono', (app / 'brand/OFL.txt').read_text(encoding='utf8'))
section('Ghostty', (root / 'scripts/licenses/ghostty-MIT.txt').read_text(encoding='utf8'))

for name in sorted(modules):
    if name in ('one2shell', 'one2shell/research'):
        continue
    version = modules[name]
    folder = subprocess.check_output(['go', 'list', '-m', '-f', '{{.Dir}}', f'{name}@{version}'], cwd=app, text=True).strip()
    files = sorted(p for p in Path(folder).iterdir()
                   if p.is_file() and p.name.lower().startswith(('license', 'notice', 'copying', 'copyright')))
    if not files:
        sys.exit('Missing license for ' + name)
    for file in files:
        section(name + '/' + file.name, file.read_text(encoding='utf8'))

output.parent.mkdir(parents=True, exist_ok=True)
with output.open('w', encoding='utf8', newline='\n') as f:
    for i, (title, text) in enumerate(sections):
        print(('\n\n' if i else '') + title + '\n\n' + text, end='', file=f)
print(f'{output}: {len(sections)} notices')
