"""Package an existing Windows release without launching it or accessing user profiles."""
import argparse
import hashlib
import io
import json
import shutil
import struct
import subprocess
import zipfile
from datetime import datetime, timezone
from pathlib import Path


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def nsis_string(value):
    return str(value).replace('$', '$$').replace('"', '$\\"')


def write_utf8(path, text):
    path.write_text(text, encoding='utf-8-sig')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ('program-dir', 'out', 'work', 'nsis', 'sevenzip'):
        parser.add_argument('--' + arg, required=True, type=Path)
    parser.add_argument('--default-install-dir', type=Path,
                        help='Optional local default; public packages use %%LOCALAPPDATA%%/Programs/Whale.')
    args = parser.parse_args()
    repo = Path(__file__).resolve().parents[1]
    config = json.loads((repo / 'mygo.json').read_text(encoding='utf-8-sig'))
    version = config['version']
    args.out.mkdir(parents=True, exist_ok=True)
    # A fresh staging directory prevents old runtime files leaking into a package.
    args.work.mkdir(parents=True, exist_ok=False)
    import sys
    subprocess.run([sys.executable, str(repo / 'scripts/test_windows_installer.py'),
                    '--work', str(args.work / 'guard-tests')], check=True)
    payload = args.work / 'payload'
    payload.mkdir()
    files = ['Whale.exe', 'icon.png', 'LICENSE', 'THIRD_PARTY_NOTICES-lilt.md',
             'qrc_des.LICENSE', 'fonts/LXGWWenKai-Medium.ttf',
             'fonts/LXGWWenKai-Regular.ttf', 'fonts/OFL.txt']
    for name in files:
        source = args.program_dir / name
        destination = payload / name
        destination.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, destination)
    original_sha = sha(args.program_dir / 'Whale.exe')
    assert sha(payload / 'Whale.exe') == original_sha
    # ICO supports embedded PNG data. Resize to a Windows icon size.
    from PIL import Image
    icon = args.work / 'installer.ico'
    picture = Image.open(payload / 'icon.png').convert('RGBA')
    picture.thumbnail((256, 256))
    png = io.BytesIO()
    picture.save(png, format='PNG')
    data = png.getvalue()
    icon.write_bytes(struct.pack('<HHH', 0, 1, 1) +
                     struct.pack('<BBBBHHII', picture.width % 256, picture.height % 256,
                                 0, 0, 1, 32, len(data), 22) + data)
    check = args.work / 'windows-install-check.ps1'
    write_utf8(check, (repo / 'scripts/windows-install-check.ps1').read_text(encoding='utf-8-sig'))
    register, unregister = [], []
    for assoc in config['fileAssociations']:
        for ext in assoc['ext']:
            progid = config['identifier'] + '.' + ext.lower()
            key = 'Software\\Classes\\' + progid
            register += [
                f'WriteRegStr HKCU "{key}" "" "{nsis_string(assoc["name"])}"',
                f'WriteRegStr HKCU "{key}\\DefaultIcon" "" "$INSTDIR\\Whale.exe,0"',
                f'''WriteRegStr HKCU "{key}\\shell\\open\\command" "" '\"$INSTDIR\\Whale.exe\" \"%1\"' ''',
                f'WriteRegStr HKCU "Software\\Classes\\.{ext}\\OpenWithProgids" "{progid}" ""',
            ]
            unregister += [f'DeleteRegKey HKCU "{key}"',
                           f'DeleteRegValue HKCU "Software\\Classes\\.{ext}\\OpenWithProgids" "{progid}"']
    notify = "System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'"
    for name, lines in [('associations-install.nsh', register + [notify]),
                        ('associations-uninstall.nsh', unregister + [notify]),
                        ('payload-delete.nsh', ['Delete "$INSTDIR\\' + n.replace('/', '\\') + '"' for n in files])]:
        write_utf8(args.work / name, '\n'.join(lines) + '\n')
    setup = args.out / f'Whale-{version}-Windows-x64-Setup.exe'
    definitions = {
        'VERSION': version, 'SETUP_OUTPUT': setup.resolve(),
        'DEFAULT_INSTALL_DIR': args.default_install_dir,
        'INSTALLER_ICON': icon.resolve(), 'PAYLOAD_DIR': payload.resolve(),
        'CHECK_SCRIPT': check.resolve(),
        'ASSOCIATIONS_INSTALL': (args.work / 'associations-install.nsh').resolve(),
        'ASSOCIATIONS_UNINSTALL': (args.work / 'associations-uninstall.nsh').resolve(),
        'PAYLOAD_DELETE': (args.work / 'payload-delete.nsh').resolve(),
    }
    # Expand only named build inputs; leave NSIS runtime variables and macros intact.
    script = (repo / 'scripts/windows-installer.nsi').read_text(encoding='utf-8-sig')
    for key, value in definitions.items():
        replacement = (r'$LOCALAPPDATA\Programs\Whale'
                       if key == 'DEFAULT_INSTALL_DIR' and value is None else nsis_string(value))
        script = script.replace('${' + key + '}', replacement)
    staged_script = args.work / 'installer.nsi'
    write_utf8(staged_script, script)
    subprocess.run([str(args.nsis), '-V3', str(staged_script)], check=True)
    # Extract rather than run the installer. Compare every payload byte to the input.
    extracted = args.work / 'extracted'
    subprocess.run([str(args.sevenzip), 'x', '-y', '-bd', '-bso0', '-bsp0',
                    '-o' + str(extracted), str(setup)], check=True)
    for name in files:
        assert sha(extracted / name) == sha(payload / name), name
    assert sha(args.program_dir / 'Whale.exe') == original_sha, 'Client changed during packaging'
    # git archive HEAD would silently omit the current uncommitted animation changes.
    tracked = subprocess.check_output(['git', '-C', str(repo), 'ls-files', '-z']).decode('utf-8').split('\0')
    tracked = {name for name in tracked if name and (repo / name).is_file()}
    tracked.update(['scripts/package-windows.py', 'scripts/windows-installer.nsi',
                    'scripts/windows-install-check.ps1', 'scripts/test_windows_installer.py'])
    forbidden = {'AGENTS.md', 'active-profile.txt', '.env'}
    assert not any(Path(n).name in forbidden or n.startswith(('build/', '.git/')) for n in tracked)
    source_zip = args.out / f'Whale-{version}-Source.zip'
    with zipfile.ZipFile(source_zip, 'w', zipfile.ZIP_DEFLATED) as z:
        for name in sorted(tracked):
            z.write(repo / name, name)
    with zipfile.ZipFile(source_zip) as z:
        assert z.testzip() is None
        for name in tracked:
            assert z.read(name) == (repo / name).read_bytes(), name
    default_directory = str(args.default_install_dir) if args.default_install_dir else r'%LOCALAPPDATA%\Programs\Whale'
    readme = f'''Whale {version}（Windows x64）

安装器优先沿用 Windows 已登记的 Whale 安装位置；未登记时默认使用：
{default_directory}
覆盖安装只替换程序和随包资源，不复制、切换、合并、重置或删除用户资料。
歌曲、歌单、关联文件夹、账号、歌词及听歌统计继续使用原有资料。
用户资料仍由客户端读取 %APPDATA%\\DeepSeek\\小鲸鱼播放器；安装包不含私人资料。

安装前请从 Whale 托盘菜单退出，确保当前听歌统计保存完成。
若程序仍在运行，安装器会要求退出后重试，不强行结束进程。
桌面、开始菜单及安装目录快捷方式统一指向安装后的 Whale.exe，参数 --show。
安装完成页可选择启动；默认不自动启动。无需先卸载现有客户端。
覆盖安装请沿用检测到的原位置；另选目录会留下另一份程序。

Windows-x64.zip 内是可直接解压的程序、资源和许可证。
Source.zip 包含当前版本源码及安装脚本；提交信息见 package-manifest.json。
程序及所有附件的 SHA256 见 SHA256SUMS.txt 和 package-manifest.json。
许可证及第三方声明随包保留。
项目与发布记录：https://github.com/zhongqing0322/little-whale-player/releases
'''
    (args.out / '安装说明.txt').write_text(readme, encoding='utf-8-sig')
    portable = args.out / f'Whale-{version}-Windows-x64.zip'
    with zipfile.ZipFile(portable, 'w', zipfile.ZIP_DEFLATED) as z:
        for name in files:
            z.write(payload / name, name)
        z.writestr('安装说明.txt', readme)
    with zipfile.ZipFile(portable) as z:
        assert z.testzip() is None
        for name in files:
            assert hashlib.sha256(z.read(name)).hexdigest() == sha(payload / name)
    manifest = {
        'version': version, 'createdUtc': datetime.now(timezone.utc).isoformat(),
        'clientSHA256': original_sha, 'clientMatchesInputExecutable': True,
        'sourceRevision': subprocess.check_output(['git', '-C', str(repo), 'rev-parse', 'HEAD']).decode().strip(),
        'sourceIncludesWorkingTreeChanges': bool(subprocess.check_output(
            ['git', '-C', str(repo), 'status', '--porcelain', '--untracked-files=no']).strip()),
        'payload': {name: sha(payload / name) for name in files},
        'checks': {'installerExtractedPayloadMatches': True, 'portablePayloadMatches': True,
                   'sourceMatchesWorkingTree': True, 'installerGuardChecksPassed': 12,
                   'installerExecuted': False},
    }
    manifest_path = args.out / 'package-manifest.json'
    manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2), encoding='utf-8')
    sums = [setup, portable, source_zip, args.out / '安装说明.txt', manifest_path]
    (args.out / 'SHA256SUMS.txt').write_text(''.join(sha(p) + '  ' + p.name + '\n' for p in sums), encoding='utf-8')
    print(json.dumps({'version': version, 'exeSHA256': original_sha,
                      'verifiedPayloadFiles': len(files), 'out': str(args.out)}, ensure_ascii=False))


if __name__ == '__main__':
    main()
