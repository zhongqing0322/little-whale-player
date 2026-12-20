"""Exercise the installer's read-only guard; never run an installer or client."""
import argparse
import os
import subprocess
import tempfile
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    script = Path(__file__).with_name('windows-install-check.ps1')
    with tempfile.TemporaryDirectory(dir=args.work) as temporary:
        root = Path(temporary)
        # Windows PowerShell needs a BOM for localized messages.
        checked = root / 'check.ps1'
        checked.write_text(script.read_text(encoding='utf-8-sig'), encoding='utf-8-sig')
        wrapper = root / 'run.ps1'
        wrapper.write_text('''function Get-CimInstance {
    if ($env:WHALE_TEST_CIM_FAIL) { throw 'simulated process-query failure' }
    if ($env:WHALE_TEST_PROCESS) {
        [pscustomobject]@{ExecutablePath=$env:WHALE_TEST_PROCESS}
    }
}
if ($env:WHALE_TEST_PATH_ONLY) { & $env:WHALE_TEST_CHECK -PathOnly }
else { & $env:WHALE_TEST_CHECK }
exit $LASTEXITCODE
''', encoding='utf-8-sig')
        program = root / 'program'
        program.mkdir()
        profile = root / 'profile'
        profile.mkdir()
        (profile / 'active-profile.txt').write_text('test-only', encoding='utf-8')
        plain_file = root / 'file'
        plain_file.write_text('test-only', encoding='utf-8')
        roaming = Path(os.environ['APPDATA']) / 'DeepSeek' / '小鲸鱼播放器'
        cases = [
            ('normal program directory', program, 0, {}),
            ('drive root', Path(program.anchor), 1, {}),
            ('profile root', roaming, 1, {}),
            ('profile child', roaming / '曲库' / '正式资料', 1, {}),
            ('profile ancestor', roaming.parent, 1, {}),
            ('system directory', Path(os.environ['WINDIR']), 1, {}),
            ('profile marker', profile, 1, {}),
            ('file as target', plain_file, 1, {}),
            ('running target', program, 2, {'WHALE_TEST_PROCESS': str(program / 'Whale.exe')}),
            ('running old location', program, 2, {'WHALE_OLD_INSTALL_DIR': str(root / 'old'),
             'WHALE_TEST_PROCESS': str(root / 'old' / 'Whale.exe')}),
            ('unrelated process', program, 0, {'WHALE_TEST_PROCESS': str(root / 'other' / 'Whale.exe')}),
            ('process query failure', program, 1, {'WHALE_TEST_CIM_FAIL': '1'}),
        ]
        for name, target, expected, extra in cases:
            env = dict(os.environ)
            for key in ('WHALE_TEST_PROCESS', 'WHALE_OLD_INSTALL_DIR', 'WHALE_TEST_CIM_FAIL',
                        'WHALE_TEST_PATH_ONLY'):
                env.pop(key, None)
            env.update(WHALE_INSTALL_DIR=str(target), WHALE_TEST_CHECK=str(checked))
            env.update(extra)
            result = subprocess.run(['powershell.exe', '-NoProfile', '-NonInteractive',
                                     '-ExecutionPolicy', 'Bypass', '-File', str(wrapper)],
                                    env=env, capture_output=True)
            assert result.returncode == expected, (name, result.returncode, result.stdout, result.stderr)
            print('PASS:', name)
        print(f'{len(cases)} installer guard checks passed; no installation performed.')


if __name__ == '__main__':
    main()
