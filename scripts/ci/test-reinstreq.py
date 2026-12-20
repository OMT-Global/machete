"""Run from the repository root on Linux. No host package or service changes."""
from pathlib import Path
import subprocess
import tempfile

with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    for folder in ('packages', 'defaults', 'etc/systemd/system/multi-user.target.wants'):
        (root / folder).mkdir(parents=True)
    (root / 'packages/apt.txt').write_text('example\n')
    (root / 'defaults/systemd-services.txt').write_text('demo\n')
    units = root / 'etc/systemd/system'
    (units / 'demo.service').write_text('[Service]\nExecStart=/bin/true\n[Install]\nWantedBy=multi-user.target\n')
    (units / 'multi-user.target.wants/demo.service').symlink_to('../demo.service')
    (root / 'systemctl').write_text('#!/bin/sh\nexec /usr/bin/systemctl --root="$FIXTURE" "$@"\n')
    (root / 'systemctl').chmod(0o700)
    env = {'PATH': tmp + ':/usr/bin', 'FIXTURE': tmp, 'DPKG_ADMINDIR': tmp}
    for flag, code in [('ok', 0), ('reinstreq', 2)]:
        (root / 'status').write_text(
            f'Package: example\nStatus: install {flag} installed\nArchitecture: all\n'
            'Version: 1\nMaintainer: Test <test@example.invalid>\nDescription: fixture\n\n')
        result = subprocess.run(['bash', 'scripts/ci/check-ubuntu.sh', tmp],
                                env=env, capture_output=True, text=True, timeout=15)
        if result.returncode != code or (code and 'package example: installed:reinstreq' not in result.stdout.splitlines()):
            raise AssertionError((flag, result.returncode, result.stdout, result.stderr))
        print(flag, 'passed')

with tempfile.TemporaryDirectory() as tmp:
    for mode in ('missing', 'empty'):
        if mode == 'empty':
            (Path(tmp) / 'status').touch()
        result = subprocess.run(['bash', 'scripts/ci/check-ubuntu.sh'],
                                env={'PATH': '/usr/bin', 'DPKG_ADMINDIR': tmp},
                                capture_output=True, text=True, timeout=15)
        if result.returncode != 1 or result.stderr.strip() != 'inspection failed: package database':
            raise AssertionError((mode, result.returncode, result.stdout, result.stderr))
        print(mode, 'database passed')
