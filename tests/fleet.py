"""Exercise the two executables together, without any actual SSH connections."""

import json
import os
from pathlib import Path
import select
import subprocess
import tempfile
import time


def exercise(root):
    env = dict(HOME=str(root), XDG_CONFIG_HOME=str(root / 'config'),
               XDG_STATE_HOME=str(root / 'state'), CODEX_HOME=str(root / 'codex'), PATH=str(root))
    for catalog in ('repo', 'overlay'):
        (root / catalog).mkdir()
        (root / catalog / 'terran.json').write_text(json.dumps(
            dict(schema_version=2, id=catalog, version='1')))
    peers = [dict(name=f'cc{i}', ssh=f'alias{i}', platform='linux') for i in (10, 2)]
    (root / 'overlay/command-centers.json').write_text(json.dumps(
        dict(schema_version=1, command_centers=peers)))
    calls = root / 'calls'
    ssh = root / 'ssh'
    ssh.write_text('''#!/bin/sh
set -eu
test "$1 $2 $3 $4 $6 $7 $9" = '-o BatchMode=yes -o ConnectTimeout=5 .local/bin/terran status --json'
echo "$5" >> "$HOME/calls"
if [ "$8" = --local ]; then
    echo '{"schema_version":2,"clean":true,"items":[]}'
    exit 0
fi
test "$8" = --summary
while test -f "$HOME/pause"; do /bin/sleep 0.02; done
test ! -f "$HOME/offline" || exit 255
echo "{\\"name\\":\\"cc${5#alias}\\",\\"platform\\":\\"linux\\",\\"local\\":true,\\"reachable\\":true,\\"terran_version\\":\\"1.0\\",\\"clean\\":true,\\"healthy\\":true,\\"held\\":2,\\"drifted\\":0,\\"blocked\\":0,\\"tools_missing\\":0}"
''')
    ssh.chmod(0o755)

    def cli(*args):
        return json.loads(subprocess.check_output(['bin/terran', *args, '--json'], env=env, timeout=15))

    cli('enroll', '--repo', root / 'repo', '--overlay', root / 'overlay', '--name', 'cc1')
    rows = cli('status')['command_centers']
    assert [r['name'] for r in rows] == ['cc1', 'cc2', 'cc10']
    assert rows[1]['reachable'] and rows[1]['held'] == 2 and cli('status', 'cc10')['clean']
    calls.unlink()
    config = root / 'config/terran/config.json'
    roster = config.with_name('fleet.json')
    policy = dict(schema_version=1, local_id='desk', enrollment_id=json.loads(config.read_text())['command_center_id'],
                  devices=[dict(id='mobile', legacy_name='cc2'), dict(id='spare')])
    roster.write_text(json.dumps(policy))
    roster.chmod(0o600)
    pause = root / 'pause'

    with subprocess.Popen(['bin/terran-mcp'], env=env, stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, bufsize=0) as server:
        def send(method, number=None, **params):
            msg = dict(jsonrpc='2.0', method=method, params=params)
            if number is not None:
                msg['id'] = number
            server.stdin.write(json.dumps(msg).encode() + b'\n')

        def read(number):
            assert select.select([server.stdout], [], [], 12)[0], number
            line = server.stdout.readline()
            assert b'alias' not in line and os.fsencode(root) not in line
            msg = json.loads(line)
            assert msg['id'] == number, msg
            return msg

        def refresh(number, **args):
            send('tools/call', number, name='fleet_status', arguments=dict(refresh=True, **args))

        def check(number):
            result = read(number)['result']
            report = result['structuredContent']
            assert json.loads(result['content'][0]['text']) == report
            assert 'history_unavailable' not in report
            return report['devices'][0]['checks'][0]

        def wait_for_probe():
            until = time.monotonic() + 5
            while not calls.exists() or not calls.stat().st_size:
                assert time.monotonic() < until, 'no SSH probe'
                time.sleep(.01)

        try:
            send('tools/list', -1)
            assert read(-1)['error']['code'] == -32002
            send('initialize', 0, protocolVersion='2025-06-18', capabilities={}, clientInfo={})
            assert read(0)['result']['protocolVersion'] == '2025-06-18'
            send('notifications/initialized')
            send('tools/list', 1)
            assert [t['name'] for t in read(1)['result']['tools']] == ['fleet_status']
            refresh(2, device_ids=['mobile', 'unknown'])
            assert read(2)['result']['content'][0]['text'] == 'selection_unavailable'
            refresh(3, device_ids=None)
            assert read(3)['result']['content'][0]['text'] == 'invalid_request'
            refresh(4, device_ids=[])
            assert read(4)['result']['structuredContent']['devices'] == [] and not calls.exists()
            pause.touch()
            for i in range(5, 14):
                refresh(i, device_ids=['mobile'])
            assert read(13)['error']['code'] == -32000
            wait_for_probe()
            for i in range(5, 12):
                send('notifications/cancelled', requestId=i)
            send('ping', '12')
            assert read('12')['result'] == {}
            pause.unlink()
            observed = check(12)
            assert observed['fresh'] and observed['observation']['configuration']['held'] == 2
            assert calls.read_text().splitlines() == ['alias2']
            (root / 'offline').touch()
            refresh(14, device_ids=['mobile'])
            stale = check(14)
            assert not stale['fresh'] and stale['observation'] == observed['observation']
            assert stale['attempt']['outcome'] == 'unreachable'
            (root / 'offline').unlink()
            history = root / 'state/terran/observations.json'
            before = history.read_bytes()
            calls.unlink()
            pause.touch()
            refresh(15, device_ids=['mobile'])
            wait_for_probe()
            policy['devices'] = []
            roster.write_text(json.dumps(policy))
            pause.unlink()
            assert read(15)['result']['content'][0]['text'] == 'scope_changed'
            assert history.read_bytes() == before
            refresh(16)
            assert check(16)['fresh'] and b'mobile' not in history.read_bytes()
            server.stdin.close()
            assert server.wait(timeout=5) == 0 and not server.stdout.read()
        finally:
            if server.poll() is None:
                server.kill()


with tempfile.TemporaryDirectory() as directory:
    exercise(Path(directory).resolve())
