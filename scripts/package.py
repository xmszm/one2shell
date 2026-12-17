"""Build one2shell for Windows x64 and Intel macOS, then assemble the release zips.

Outputs (all ignored by git):
  build/native/<os>-<arch>/      raw `go tool mygo build` output
  build/release/one2shell-<version>-windows-x64.zip
  build/release/one2shell-<version>-macos-intel.zip
  build/release/SHA256SUMS.txt

Usage: python scripts/package.py [--bump patch|minor|major] [--skip-build] [--upload] [--smoke]

app/mygo.json is the single version source. Packaging syncs the version mentions
in README.md and CHANGELOG.md and regenerates everything under build/release/.
--upload builds with MYGO_UPDATER_PRIVATE_KEY, lets `go tool mygo build -upload`
publish update archives/manifests to the draft GitHub release, then uploads the
zip packages there too. Publishing the release is left to the workflow.
"""
from pathlib import Path
import datetime
import hashlib
import json
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile

root = Path(__file__).resolve().parents[1]
app = root / 'app'
build = root / 'build'
native = build / 'native'
release = build / 'release'
stage = build / 'stage'

version = ''

PLATFORMS = [
    # mygo target, zip suffix, archive staging function
    ('windows/amd64', 'windows-x64'),
    ('darwin/amd64', 'macos-intel'),
]


VERSION = re.compile(r'^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$')


def read_version():
    value = json.loads((app / 'mygo.json').read_text(encoding='utf8'))['version']
    if not VERSION.fullmatch(value):
        sys.exit(f'app/mygo.json: invalid version {value!r}, expected X.Y.Z')
    return value


def bump_version(current, part):
    major, minor, patch = map(int, current.split('.'))
    if part == 'patch':
        patch += 1
    elif part == 'minor':
        minor, patch = minor + 1, 0
    elif part == 'major':
        major, minor, patch = major + 1, 0, 0
    else:
        sys.exit('--bump expects patch, minor or major')
    next_version = f'{major}.{minor}.{patch}'
    path = app / 'mygo.json'
    text = path.read_text(encoding='utf8')
    updated, count = re.subn(r'("version":\s*")[^"]+(")', rf'\g<1>{next_version}\g<2>', text, count=1)
    if count != 1:
        sys.exit('app/mygo.json: version field not found')
    json.loads(updated)
    path.write_text(updated, encoding='utf8', newline='\n')
    print(f'app/mygo.json: version {current} -> {next_version}')
    return next_version


def sync_readme():
    """Keep user-facing version references in README.md on the mygo.json version."""
    path = root / 'README.md'
    text = path.read_text(encoding='utf8')
    patterns = [
        (r'当前为 `[0-9]+\.[0-9]+\.[0-9]+` 预览版', f'当前为 `{version}` 预览版'),
        (r'one2shell-[0-9]+\.[0-9]+\.[0-9]+-windows-x64\.zip', f'one2shell-{version}-windows-x64.zip'),
        (r'one2shell-[0-9]+\.[0-9]+\.[0-9]+-macos-intel\.zip', f'one2shell-{version}-macos-intel.zip'),
    ]
    for pattern, replacement in patterns:
        matches = re.findall(pattern, text)
        if len(matches) != 1:
            sys.exit(f'README.md: expected one version reference matching {pattern}, found {len(matches)}')
        text = re.sub(pattern, replacement, text, count=1)
    if text != path.read_text(encoding='utf8'):
        path.write_text(text, encoding='utf8', newline='\n')
        print(f'README.md: version references updated to {version}')


def changelog_pattern(value):
    return re.compile(rf'^## \[?{re.escape(value)}\]?(?:\s|$)', re.M)


def ensure_changelog_section():
    path = root / 'CHANGELOG.md'
    if not path.is_file():
        sys.exit('CHANGELOG.md is missing')
    text = path.read_text(encoding='utf8')
    if not changelog_pattern(version).search(text):
        sys.exit(f'CHANGELOG.md: add a "## [{version}] - YYYY-MM-DD" section for this version')


def add_changelog_section(new_version):
    path = root / 'CHANGELOG.md'
    if not path.is_file():
        sys.exit('CHANGELOG.md is missing')
    text = path.read_text(encoding='utf8')
    if changelog_pattern(new_version).search(text):
        return
    entry = f'## [{new_version}] - {datetime.date.today().isoformat()}\n\n- 待补充\n\n'
    lines = text.splitlines(keepends=True)
    head = []
    while lines and not lines[0].startswith('## '):
        head.append(lines.pop(0))
    combined = ''.join(head) + ('' if ''.join(head).endswith(('\n\n', '')) else '\n') + entry + ''.join(lines)
    path.write_text(combined, encoding='utf8', newline='\n')
    print(f'CHANGELOG.md: added placeholder section for {new_version}')


def upload_target():
    updates = json.loads((app / 'mygo.json').read_text(encoding='utf8')).get('updates') or {}
    if not updates.get('github'):
        sys.exit('app/mygo.json: updates.github is required for --upload')
    return updates['github'], updates.get('tagPrefix', 'v') + version


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def require(path):
    if not path.is_file():
        sys.exit(f'Missing packaged file: {path.relative_to(root)}')
    if path.stat().st_size == 0:
        sys.exit(f'Empty packaged file: {path.relative_to(root)}')


def notices(output, binary):
    subprocess.run([sys.executable, str(root / 'scripts/notices.py'), str(output), str(binary)], check=True)


def readme_for_package():
    """README for release zips: the repo-relative logo files are not shipped."""
    text = (root / 'README.md').read_text(encoding='utf8')
    logo, = [block for block in (text.split('\n\n', 3)) if '<picture>' in block]
    text = text.replace(logo + '\n\n<h1 align="center">one2shell</h1>\n\n', '# one2shell\n\n', 1)
    if 'mark-light.svg' in text:
        sys.exit('README logo block was not rewritten for packaging')
    if f'one2shell-{version}-windows-x64.zip' not in text:
        sys.exit('README for packaging does not match mygo.json version')
    return text


def build_native(upload):
    for target in (build / 'native', build / 'notice-win.txt', build / 'notice-mac.txt'):
        if target.is_dir():
            shutil.rmtree(target)
    cmd = ['go', 'tool', 'mygo', 'build',
           '-platform', ','.join(platform for platform, _ in PLATFORMS),
           '-skip-installer', '-skip-dmg', '-skip-notarize', '-o', str(native)]
    if upload:
        cmd.append('-upload')
    subprocess.run(cmd, cwd=app, check=True)


def stage_windows(folder):
    folder.mkdir(parents=True)
    source = native / 'windows-amd64'
    for name in ('one2shell.exe', 'ghostty-vt.dll', 'icon.png', 'demo.cmd', '.mygo-files'):
        shutil.copy2(source / name, folder / name)
    notices(folder / 'NOTICE.txt', folder / 'one2shell.exe')
    (folder / 'README.md').write_text(readme_for_package(), encoding='utf8', newline='\n')
    for name in ('one2shell.exe', 'ghostty-vt.dll', 'icon.png', 'demo.cmd', '.mygo-files', 'README.md', 'NOTICE.txt'):
        require(folder / name)


def stage_macos(folder):
    source = native / 'darwin-amd64'
    shutil.copytree(source / 'one2shell.app', folder / 'one2shell.app')
    bundle = folder / 'one2shell.app' / 'Contents'
    plist = (bundle / 'Info.plist').read_text(encoding='utf8')
    if f'<string>{version}</string>' not in plist or '<key>CFBundleShortVersionString</key>' not in plist:
        sys.exit('macOS bundle version differs from app/mygo.json')
    notices(folder / 'NOTICE.txt', bundle / 'MacOS' / 'one2shell')
    (folder / 'README.md').write_text(readme_for_package(), encoding='utf8', newline='\n')
    for name in ('MacOS/one2shell', 'Info.plist', 'Resources/libghostty-vt.dylib',
                 'Resources/AppIcon.icns', 'Resources/icon.png'):
        require(bundle / name)


def zip_folder(source, archive):
    archive.parent.mkdir(parents=True, exist_ok=True)
    files = sorted(p for p in source.rglob('*') if p.is_file())
    with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as bundle:
        for file in files:
            info = zipfile.ZipInfo.from_file(file, 'one2shell/' + file.relative_to(source).as_posix())
            info.compress_type = zipfile.ZIP_DEFLATED
            bundle.writestr(info, file.read_bytes())


def smoke(archive):
    with tempfile.TemporaryDirectory(prefix='one2shell-smoke-') as tmp:
        with zipfile.ZipFile(archive) as bundle:
            bundle.extractall(tmp)
        exe = Path(tmp) / 'one2shell' / 'one2shell.exe'
        result = subprocess.run([str(exe), '--smoke'], cwd=tmp, capture_output=True, text=True, timeout=180)
        output = result.stdout + result.stderr
        if result.returncode != 0 or 'smoke: stopped A; B still active; detail returned to list' not in output:
            sys.exit(f'Smoke test failed for {archive.name} (exit {result.returncode}):\n{output}')
        print('Smoke test passed:', archive.name)


def main():
    global version
    args = sys.argv[1:]
    bump = None
    flags = []
    i = 0
    while i < len(args):
        arg = args[i]
        if arg == '--bump':
            if i + 1 >= len(args):
                sys.exit('--bump expects patch, minor or major')
            bump = args[i + 1]
            i += 2
            continue
        if arg.startswith('--bump='):
            bump = arg.split('=', 1)[1]
            i += 1
            continue
        flags.append(arg)
        i += 1
    allowed = {'--skip-build', '--smoke', '--upload'}
    unknown = [flag for flag in flags if flag not in allowed]
    if unknown or (bump is not None and bump not in ('patch', 'minor', 'major')):
        sys.exit(__doc__)

    version = read_version()
    if bump is not None:
        version = bump_version(version, bump)
        add_changelog_section(version)
    sync_readme()
    ensure_changelog_section()

    if '--skip-build' not in flags:
        build_native('--upload' in flags)
    if release.exists():
        shutil.rmtree(release)
    if stage.exists():
        shutil.rmtree(stage)

    archives = []
    for platform, suffix in PLATFORMS:
        folder = stage / suffix
        if platform.startswith('windows/'):
            stage_windows(folder)
        else:
            stage_macos(folder)
        archive = release / f"one2shell-{version}-{suffix}.zip"
        zip_folder(folder, archive)
        archives.append(archive)

    shutil.rmtree(stage)
    sums = release / 'SHA256SUMS.txt'
    sums.write_text(''.join(f'{digest(p)}  {p.name}\n' for p in archives), encoding='ascii', newline='\n')
    for item in [*archives, sums]:
        print(f'{item.relative_to(root)}  {item.stat().st_size / 1024 / 1024:.1f} MB')

    if '--upload' in flags:
        repo, tag = upload_target()
        subprocess.run(['gh', 'release', 'upload', tag, '--repo', repo, '--clobber',
                        *[str(p) for p in [*archives, sums]]], check=True)
        print(f'Uploaded packages to draft release {tag} of {repo}')

    if '--smoke' in flags:
        smoke(next(a for a in archives if 'windows-x64' in a.name))


if __name__ == '__main__':
    main()
