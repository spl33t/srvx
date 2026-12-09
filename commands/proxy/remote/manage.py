#!/usr/bin/env python3
"""Manage srvx's dedicated Caddy service; never edit another Caddy instance."""
import base64
import fcntl
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile
import urllib.request

STATE = Path('/run/srvx-proxy/routes')
CONFIG = Path('/run/srvx-proxy/caddy.json')
CADDY = '/usr/local/lib/srvx-proxy/caddy'
ADMIN = '127.0.0.1:20191'
SERVICE = 'srvx-proxy.service'
LOCK = Path('/run/lock/srvx-proxy.lock')


def build_config(routes):
    servers = {'health': {
        'listen': ['127.0.0.1:20192'],
        'routes': [{'handle': [{'handler': 'static_response', 'body': 'srvx proxy\n'}]}],
    }}
    policies = {}
    for route in sorted(routes, key=lambda item: item['id']):
        host, port = route['host'], route['port']
        server = servers.setdefault('proxy-' + str(port), {
            'listen': [':' + str(port)], 'routes': [],
            'tls_connection_policies': [{}],
            'automatic_https': {'disable_redirects': True},
        })
        if route['ip']:
            # Browsers omit SNI for IP URLs. In particular, NAT must not make
            # Caddy select a certificate for the server's private interface IP.
            policy = server['tls_connection_policies'][0]
            if policy.get('default_sni', host) != host:
                raise ValueError('Different IPs on one port require separate ports.')
            policy['default_sni'] = host
        transport = {'protocol': 'http'}
        if route['targetScheme'] == 'https':
            transport['tls'] = {'server_name': route['targetHost']}
        server['routes'].append({
            'match': [{'host': [host]}],
            'handle': [{
                'handler': 'reverse_proxy',
                'upstreams': [{'dial': '127.0.0.1:' + str(route['tunnelPort'])}],
                'transport': transport,
                # Vite accepts its local target host, while forwarded headers
                # continue to describe the public request. WS upgrades work too.
                'headers': {'request': {'set': {'Host': [route['targetAuthority']]}}},
            }],
            'terminal': True,
        })
        issuer = {'module': 'internal'} if route['tls'] == 'internal' else {
            'module': 'acme', 'ca': 'https://acme-v02.api.letsencrypt.org/directory',
        }
        if route['ip'] and route['tls'] == 'public':
            issuer['profile'] = 'shortlived'
        if host in policies and policies[host]['issuers'] != [issuer]:
            raise ValueError('Use the same TLS mode for the same host on all ports.')
        policies[host] = {'subjects': [host], 'issuers': [issuer]}
    apps = {'http': {'servers': servers}}
    if policies:
        apps['tls'] = {'automation': {'policies': list(policies.values())}}
    if any(route['tls'] == 'internal' for route in routes):
        apps['pki'] = {'certificate_authorities': {'local': {'install_trust': False}}}
    return {'admin': {'listen': ADMIN}, 'apps': apps}


def validate_route(route):
    if not re.fullmatch(r'[0-9a-f]{24}', route['id']):
        raise ValueError('Invalid route ID.')
    if not re.fullmatch(r'[0-9a-f]{32}', route['lease']):
        raise ValueError('Invalid route lease.')
    if not re.fullmatch(r'[a-z0-9.:-]+', route['host']):
        raise ValueError('Invalid public host.')
    if not 1 <= route['port'] <= 65535 or route['port'] in (80, 20191, 20192):
        raise ValueError('Invalid public port.')
    if not 1024 <= route['tunnelPort'] <= 65535:
        raise ValueError('Invalid tunnel port.')
    if route['targetScheme'] not in ('http', 'https') or route['tls'] not in ('internal', 'public'):
        raise ValueError('Invalid scheme/TLS mode.')
    try:
        ipaddress.ip_address(route['host'])
        is_ip = True
    except ValueError:
        is_ip = False
    if route['ip'] != is_ip:
        raise ValueError('IP flag does not match host.')
    for key in ('targetHost', 'targetAuthority'):
        if not isinstance(route[key], str) or re.search(r'[\s{}]', route[key]):
            raise ValueError('Invalid target address.')


def read_routes():
    return [json.loads(path.read_text()) for path in sorted(STATE.glob('*.json'))]


def check_forward(port):
    addresses = []
    for path in (Path('/proc/net/tcp'), Path('/proc/net/tcp6')):
        if not path.exists():
            continue
        for line in path.read_text().splitlines()[1:]:
            fields = line.split()
            address, number = fields[1].split(':')
            if fields[3] == '0A' and int(number, 16) == port:
                addresses.append(address)
    if not addresses or any(address != '0100007F' for address in addresses):
        raise ValueError('SSH forward must listen only on 127.0.0.1. Set sshd GatewayPorts to no or clientspecified.')


def write_atomic(path, data):
    fd, temporary = tempfile.mkstemp(dir=str(path.parent), prefix='.srvx-')
    try:
        with os.fdopen(fd, 'w') as stream:
            stream.write(data)
        os.chmod(temporary, 0o644)
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def reload_routes(routes):
    previous = CONFIG.read_text() if CONFIG.exists() else None
    write_atomic(CONFIG, json.dumps(build_config(routes)))
    try:
        # Validate as the service user, so internal CA state has correct ownership.
        subprocess.run(['runuser', '-u', 'srvx-proxy', '--', 'env',
                        'XDG_DATA_HOME=/var/lib/srvx-proxy/data',
                        'XDG_CONFIG_HOME=/var/lib/srvx-proxy/config',
                        CADDY, 'validate', '--config', str(CONFIG)], check=True)
        subprocess.run([CADDY, 'reload', '--config', str(CONFIG), '--address', ADMIN], check=True)
    except BaseException:
        if previous is not None:
            write_atomic(CONFIG, previous)
            # A failed /load normally keeps the old config; reload also covers
            # failure after an ambiguous response from the admin endpoint.
            subprocess.run([CADDY, 'reload', '--config', str(CONFIG), '--address', ADMIN], check=False)
        raise


def change_route(action, route):
    validate_route(route)
    with LOCK.open('w') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        routes = read_routes()
        old = next((item for item in routes if item['id'] == route['id']), None)
        if action == 'add' and old and old['lease'] != route['lease']:
            # Never steal a URL or remove someone else's tunnel configuration.
            raise ValueError('URL already registered. Stop its proxy first, or choose another port/domain.')
        if action == 'remove' and (not old or old['lease'] != route['lease']):
            return
        updated = [item for item in routes if item['id'] != route['id']]
        if action == 'add':
            updated.append(route)
        path = STATE / (route['id'] + '.json')
        if action == 'add':
            write_atomic(path, json.dumps(route))
        else:
            path.unlink()
        try:
            reload_routes(updated)
        except BaseException:
            if old:
                write_atomic(path, json.dumps(old))
            elif path.exists():
                path.unlink()
            raise


def main():
    action = sys.argv[1]
    if action == 'base':
        print(json.dumps(build_config([])))
        return
    if os.geteuid() != 0:
        raise PermissionError('Proxy management requires root/sudo.')
    if action == 'init':
        STATE.mkdir(mode=0o700, parents=True, exist_ok=True)
        os.chmod(STATE.parent, 0o755)
        if not CONFIG.exists():
            write_atomic(CONFIG, json.dumps(build_config([])))
        return
    if action == 'check':
        subprocess.run(['systemctl', 'is-active', '--quiet', SERVICE], check=True)
        with urllib.request.urlopen('http://127.0.0.1:20192/', timeout=2) as response:
            if response.read() != b'srvx proxy\n':
                raise RuntimeError('Unexpected proxy health response.')
        print('SRVX_PROXY_OK')
        return
    if action == 'ca':
        print(Path('/var/lib/srvx-proxy/data/caddy/pki/authorities/local/root.crt').read_text())
        return
    if action not in ('hold', 'remove'):
        raise ValueError('Unknown action.')
    route = json.loads(base64.b64decode(sys.argv[2], validate=True))
    if action == 'remove':
        change_route('remove', route)
        return
    # SSH starts this process after establishing the remote forwarding. Its
    # stdin closes when the SSH channel dies, even if the client cannot clean up.
    def interrupted(signum, frame):
        raise SystemExit(0)
    signal.signal(signal.SIGTERM, interrupted)
    signal.signal(signal.SIGHUP, interrupted)
    try:
        check_forward(route['tunnelPort'])
        change_route('add', route)
        print('SRVX_PROXY_READY', flush=True)
        sys.stdin.buffer.read()
    finally:
        # A failed add can only remove its own lease. This also covers a signal
        # received immediately after registration, before the ready marker.
        change_route('remove', route)


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        print('srvx proxy: ' + str(error), file=sys.stderr)
        sys.exit(1)
