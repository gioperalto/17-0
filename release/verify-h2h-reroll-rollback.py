#!/usr/bin/env python3
"""Run three packaged servers sequentially on a disposable local PostgreSQL cluster.

Usage: python3 release/verify-h2h-reroll-rollback.py PRE BRIDGE ACTIVE CATALOG_GZ
Requires PostgreSQL tools on PATH, plus the packaged binaries for this host.
"""
import contextlib
import gzip
import json
import os
from pathlib import Path
import shlex
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import ProxyHandler, Request, build_opener

CATALOG_PIN = '22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb'
CONTEXT_PIN = '9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d'
QUEUE = '/api/h2h/queue'


def free_port():
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        return sock.getsockname()[1]


class Server:
    def __init__(self, port):
        self.origin = f'http://127.0.0.1:{port}'
        self.opener = build_opener(ProxyHandler({}))

    def call(self, path, method='GET', cookie=None, body=None, want=200):
        headers = {'Origin': self.origin}
        if cookie:
            headers['Cookie'] = cookie
        if body is not None:
            headers['Content-Type'] = 'application/json'
            body = json.dumps(body).encode()
        try:
            response = self.opener.open(Request(self.origin + path, body, headers, method=method), timeout=5)
        except HTTPError as error:
            response = error
        with response:
            data = response.read()
            assert response.code == want, (path, response.code, want, data)
            return (response.headers, data)

    def data(self, *args, **kwargs):
        return json.loads(self.call(*args, **kwargs)[1])

    def create(self):
        headers, _ = self.call('/api/identity/create', 'POST', body={}, want=201)
        return headers['Set-Cookie'].split(';', 1)[0]

    def match(self):
        one, two = self.create(), self.create()
        assert self.data(QUEUE, 'POST', one)['status'] == 'waiting'
        assigned = self.data(QUEUE, 'POST', two)
        assert assigned['status'] == 'matched', assigned
        return '/api/h2h/matches/' + assigned['match_id'], one


@contextlib.contextmanager
def launch(binary, tmp, dsn, label):
    port = free_port()
    server = Server(port)
    # Do not inherit any production endpoints or rollout settings.
    env = {'PATH': os.environ['PATH'], 'PORT': str(port), 'ONLINE_PLAY_ENABLED': 'true',
           'DATABASE_URL': dsn, 'CATALOG_SEED_PATH': str(tmp / 'catalog.json'),
           'CATALOG_SEED_SHA256': CATALOG_PIN,
           'SEASON_CONTEXT_PATH': str(tmp / 'season-context.json.gz'),
           'SEASON_CONTEXT_SHA256': CONTEXT_PIN}
    with (tmp / (label + '.log')).open('w+') as log:
        proc = subprocess.Popen([binary], cwd=tmp, env=env, stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 15
            while proc.poll() is None and time.monotonic() < deadline:
                try:
                    server.call('/healthz')
                    break
                except URLError:
                    time.sleep(.05)
            else:
                raise RuntimeError(f'{label} failed to start')
            yield server
        except BaseException:
            log.seek(0)
            print(log.read(), file=sys.stderr)
            raise
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()


def hidden(server, path, cookie, revision):
    draft = server.data(path, cookie=cookie)['draft']
    assert draft['revision'] == revision, (draft['revision'], revision)
    assert 'rerolls_used' not in draft and 'franchise_locked' not in draft, draft.keys()
    server.call(path + '/reroll', 'POST', cookie, {'revision': revision, 'control': 'player_year'}, want=404)
    return draft


def pick(server, path, cookie, revision, slot):
    draft = server.data(path + '/pick', 'POST', cookie, {'revision': revision, 'slot': slot})['draft']
    assert draft['revision'] == revision + 1, draft
    assert any(row['slot'] == slot and row.get('pick') for row in draft['roster']), draft
    return draft


def verify(pre, bridge, active, tmp, dsn):
    with launch(pre, tmp, dsn, 'pre-fresh') as server:
        legacy, legacy_cookie = server.match()
        pick(server, legacy, legacy_cookie, 0, 'QB')
    with launch(bridge, tmp, dsn, 'bridge-before-activation') as server:
        hidden(server, legacy, legacy_cookie, 1)
        pick(server, legacy, legacy_cookie, 1, 'RB')
    with launch(pre, tmp, dsn, 'pre-rollback') as server:
        hidden(server, legacy, legacy_cookie, 2)
        pick(server, legacy, legacy_cookie, 2, 'WR1')
    print('PASS: pre-bridge → bridge → pre-bridge on a populated record with actual picks')

    with launch(active, tmp, dsn, 'active') as server:
        legacy_draft = server.data(legacy, cookie=legacy_cookie)['draft']
        assert legacy_draft['revision'] == 3 and not any(legacy_draft['rerolls_used'].values())
        path, cookie = server.match()
        settle_path, settle_cookie = server.match()
        command = {'revision': 0, 'control': 'franchise_team'}
        rerolled = server.data(path + '/reroll', 'POST', cookie, command)['draft']
        assert rerolled['revision'] == 1 and rerolled['rerolls_used']['franchise_team']
        server.data(settle_path + '/reroll', 'POST', settle_cookie, command)
    with launch(bridge, tmp, dsn, 'bridge-rollback') as server:
        assert hidden(server, path, cookie, 1)['franchise'] == rerolled['franchise']
        written = pick(server, path, cookie, 1, 'QB')
        assert written['franchise'] == rerolled['franchise']
        hidden(server, path, cookie, 2)
        # Expire a separate record so the bridge itself runs settlement.
        match_id = settle_path.rsplit('/', 1)[-1]
        subprocess.run(['psql', '-X', '-v', 'ON_ERROR_STOP=1', '-v', 'match_id=' + match_id, '--dbname', dsn],
                       input="UPDATE h2h_matches SET deadline=clock_timestamp() - interval '1 second' WHERE id=:'match_id';\n",
                       text=True, check=True)
        settled = server.data(settle_path, cookie=settle_cookie)
        assert settled['status'] == 'settled' and settled['draft']['revision'] == 1, settled
    with launch(active, tmp, dsn, 'active-restored') as server:
        current = server.data(path, cookie=cookie)
        assert current['draft']['revision'] == 2 and current['draft']['rerolls_used']['franchise_team']
        assert current['draft']['franchise'] == rerolled['franchise']
        assert current['draft']['roster'] == written['roster']
        assert server.data(path + '/reroll', 'POST', cookie, command) == current
        assert server.data(path + '/pick', 'POST', cookie, {'revision': 1, 'slot': 'QB'}) == current
        denied = server.data(path + '/reroll', 'POST', cookie, {'revision': 0, 'control': 'franchise_year'}, want=409)
        assert denied['error'] == 'draft_revision_conflict', denied
        reroll = server.data(path + '/reroll', 'POST', cookie, {'revision': 2, 'control': 'player_year'})['draft']
        assert reroll['revision'] == 3 and reroll['rerolls_used']['player_year'], reroll
        restored = server.data(settle_path, cookie=settle_cookie)
        assert restored['status'] == 'settled' and restored['result'] == settled['result']
        assert restored['draft']['revision'] == 1 and restored['draft']['rerolls_used']['franchise_team']
    print('PASS: active → bridge → active; hidden/404, bridge pick and settlement, history/revision, replay and next action')


def main():
    if not __debug__:
        raise SystemExit('Assertions must be enabled for verification')
    if len(sys.argv) != 5:
        raise SystemExit(__doc__)
    pre, bridge, active, catalog = map(Path, sys.argv[1:])
    with tempfile.TemporaryDirectory(prefix='h2h-rollback-') as directory:
        tmp = Path(directory)
        with gzip.open(catalog, 'rb') as src, (tmp / 'catalog.json').open('wb') as dst:
            shutil.copyfileobj(src, dst)
        shutil.copyfile(catalog.with_name('season-context-v2.json.gz'), tmp / 'season-context.json.gz')
        data = tmp / 'pg'
        port = free_port()
        pg_env = dict(os.environ, LC_ALL='C')
        subprocess.run(['initdb', '-D', data, '-A', 'trust', '-U', 'postgres', '--no-locale'], check=True,
                       stdout=subprocess.DEVNULL, env=pg_env)
        pglog = tmp / 'pg.log'
        try:
            subprocess.run(['pg_ctl', '-D', data, '-l', pglog, '-o',
                            f'-h 127.0.0.1 -p {port} -k {shlex.quote(str(tmp))}', '-w', 'start'],
                           check=True, env=pg_env)
        except subprocess.CalledProcessError:
            print(pglog.read_text(), file=sys.stderr)
            raise
        try:
            dsn = f'postgresql://postgres@127.0.0.1:{port}/postgres?sslmode=disable'
            verify(pre.resolve(), bridge.resolve(), active.resolve(), tmp, dsn)
            subprocess.run(['createdb', '--maintenance-db', dsn, 'h2h_ui'], check=True)
            with launch(active.resolve(), tmp, dsn.replace('/postgres?', '/h2h_ui?'), 'active-ui') as server:
                suite = Path(__file__).resolve().parents[1] / 'cmd/17-0/h2h_match_test.cjs'
                subprocess.run(['node', '--test', '--test-name-pattern', 'real HTTP handlers', suite],
                               env=dict(os.environ, H2H_TEST_ORIGIN=server.origin, H2H_TEST_LEGACY_REROLLS="1"), check=True)
        finally:
            subprocess.run(['pg_ctl', '-D', data, '-m', 'immediate', '-w', 'stop'], check=True)


if __name__ == '__main__':
    main()
