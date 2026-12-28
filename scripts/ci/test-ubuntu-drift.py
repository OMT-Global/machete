# Run from repository root on Linux with dpkg-query and systemctl.
import tempfile, subprocess, pathlib
P = pathlib.Path
profile = P('profiles/ubuntu')
for mode in ['ready', 'missing', 'disabled', 'masked', 'absent', 'bad-db']:
    with tempfile.TemporaryDirectory() as d:
        root = P(d)
        units = root / 'etc/systemd/system'
        wants = units / 'multi-user.target.wants'
        wants.mkdir(parents=True)
        for n in ('fail2ban', 'unattended-upgrades'):
            f = units / (n + '.service')
            if n == 'fail2ban' and mode == 'absent':
                continue
            if n == 'fail2ban' and mode == 'masked':
                f.symlink_to('/dev/null')
                continue
            f.write_text('[Service]\nExecStart=/bin/true\n[Install]\nWantedBy=multi-user.target\n')
            if n != 'fail2ban' or mode != 'disabled':
                (wants / f.name).symlink_to('../' + f.name)
        (root / 'status').write_text('invalid record\n' if mode == 'bad-db' else ''.join((f'Package: {n}\nStatus: install ok installed\nArchitecture: all\nVersion: 1\nMaintainer: Test <test@example.org>\nDescription: fixture\n\n' for n in (profile / 'packages/apt.txt').read_text().splitlines() if n and (not n.startswith('#')) and (not (mode == 'missing' and n == 'curl')))))
        systemctl = root / 'systemctl'
        systemctl.write_text('#!/bin/sh\nexec /usr/bin/systemctl --root="$FIXTURE" "$@"\n')
        systemctl.chmod(0o700)
        # The database preflight and dpkg-query must see the same fixture.
        env = {'PATH': d + ':/usr/bin', 'FIXTURE': d, 'DPKG_ADMINDIR': d}
        r = subprocess.run(['bash', 'scripts/ci/check-ubuntu.sh', profile],
                           env=env, capture_output=True, text=True, timeout=15)
        code, message = {'ready': (0, 'All listed packages installed and services enabled.'), 'missing': (2, 'package curl: missing'), 'disabled': (2, 'service fail2ban: disabled'), 'masked': (2, 'service fail2ban: masked'), 'absent': (2, 'service fail2ban: not-found'), 'bad-db': (1, 'inspection failed: package ca-certificates')}[mode]
        lines = r.stderr.splitlines() if code == 1 else r.stdout.splitlines()
        if r.returncode != code or message not in lines:
            raise AssertionError((mode, r.returncode, r.stdout, r.stderr))
        print(mode, 'passed')
