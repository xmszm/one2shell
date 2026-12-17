"""Build one2shell for Windows x64 and Intel macOS, then assemble the release zips.

Outputs (all ignored by git):
  build/native/<os>-<arch>/      raw `go tool mygo build` output
  build/release/one2shell-<version>-windows-x64.zip
  build/release/one2shell-<version>-macos-intel.zip
  build/release/SHA256SUMS.txt

Usage: python scripts/package.py [--skip-build] [--smoke]
"""
from pathlib import Path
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

config = json.loads((app / 'mygo.json').read_text(encoding='utf8'))
version = config['version']

PLATFORMS = [
    # mygo target, zip suffix, archive staging function
    ('windows/amd64', 'windows-x64'),
    ('darwin/amd64', 'macos-intel'),
]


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
    return text


def build_native():
    for target in (build / 'native', build / 'notice-win.txt', build / 'notice-mac.txt'):
        if target.is_dir():
            shutil.rmtree(target)
    subprocess.run(
        ['go', 'tool', 'mygo', 'build',
         '-platform', ','.join(platform for platform, _ in PLATFORMS),
         '-skip-installer', '-skip-dmg', '-skip-notarize', '-o', str(native)],
        cwd=app, check=True)


def stage_windows(folder):
    source = native / 'windows-amd64'
    shutil.copytree(source, folder)
    stale = folder / '.mygo-files'
    if stale.exists():
        stale.unlink()
    notices(folder / 'NOTICE.txt', folder / 'one2shell.exe')
    (folder / 'README.md').write_text(readme_for_package(), encoding='utf8', newline='\n')
    for name in ('one2shell.exe', 'ghostty-vt.dll', 'icon.png', 'demo.cmd', 'README.md', 'NOTICE.txt'):
        require(folder / name)
    extra = sorted(p.name for p in folder.iterdir() if p.name not in
                   {'one2shell.exe', 'ghostty-vt.dll', 'icon.png', 'demo.cmd', 'README.md', 'NOTICE.txt'})
    if extra:
        sys.exit('Unexpected files in Windows package: ' + ', '.join(extra))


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
    extra = sorted(p.name for p in (source).iterdir() if p.name != 'one2shell.app')
    if extra:
        sys.exit('Unexpected files in macOS build output: ' + ', '.join(extra))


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
    args = sys.argv[1:]
    unknown = [a for a in args if a not in ('--skip-build', '--smoke')]
    if unknown:
        sys.exit(__doc__)

    if '--skip-build' not in args:
        build_native()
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

    if '--smoke' in args:
        smoke(next(a for a in archives if 'windows-x64' in a.name))


if __name__ == '__main__':
    main()
