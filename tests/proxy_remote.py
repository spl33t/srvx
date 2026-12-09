"""Linux tests: python3 tests/proxy_remote.py [--caddy /path/to/caddy]."""
import argparse
import base64
import hashlib
import http.server
import importlib.util
import json
import os
from pathlib import Path
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import unittest
import io
from unittest import mock
import urllib.request

SOURCE = Path(__file__).resolve().parents[1] / 'commands/proxy/remote/manage.py'
spec = importlib.util.spec_from_file_location('proxy_manager', SOURCE)
manager = importlib.util.module_from_spec(spec)
spec.loader.exec_module(manager)
CADDY = None


def route(host='127.0.0.1', port=28443, tunnel_port=25173, tls='internal'):
    return dict(id='1' * 24, lease='a' * 32, host=host, port=port, ip=True,
                tls=tls, targetHost='localhost', targetAuthority='localhost:5173',
                targetScheme='http', tunnelPort=tunnel_port)


def free_port():
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        return sock.getsockname()[1]


class ConfigTests(unittest.TestCase):
    def test_ip_no_sni_and_short_lived_acme(self):
        config = manager.build_config([route('8.8.8.8', tls='public')])
        self.assertEqual(config['apps']['tls']['automation']['policies'][0]['issuers'][0]['profile'], 'shortlived')
        self.assertEqual(config['apps']['http']['servers']['proxy-28443']['tls_connection_policies'][0]['default_sni'], '8.8.8.8')

    def test_multiple_ports_tls_and_websocket_transport(self):
        second = route(port=28444, tunnel_port=25174)
        second['id'] = '2' * 24
        second['targetScheme'] = 'https'
        config = manager.build_config([route(), second])
        proxy = config['apps']['http']['servers']['proxy-28444']['routes'][0]['handle'][0]
        self.assertEqual(proxy['transport']['tls']['server_name'], 'localhost')
        self.assertNotIn('insecure_skip_verify', proxy['transport']['tls'])
        self.assertEqual(len(config['apps']['tls']['automation']['policies']), 1)

    def test_conflicting_tls_policies(self):
        with self.assertRaises(ValueError):
            manager.build_config([route(), route(port=28444, tls='public')])

    def test_ownership_and_failed_reload(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory) / 'routes'
            state.mkdir()
            config = Path(directory) / 'config.json'
            config.write_text('{"old":true}')
            with mock.patch.object(manager, 'STATE', state), mock.patch.object(manager, 'CONFIG', config), \
                    mock.patch.object(manager, 'LOCK', Path(directory) / 'lock'), \
                    mock.patch.object(manager, 'reload_routes') as reload_config:
                first = route()
                manager.change_route('add', first)
                other = dict(first, lease='b' * 32)
                with self.assertRaises(ValueError):
                    manager.change_route('add', other)
                manager.change_route('remove', other)
                self.assertEqual(len(manager.read_routes()), 1)
                reload_config.side_effect = RuntimeError('port occupied')
                with self.assertRaises(RuntimeError):
                    manager.change_route('remove', first)
                self.assertEqual(len(manager.read_routes()), 1)
                reload_config.side_effect = None
                manager.change_route('remove', first)
                self.assertEqual(manager.read_routes(), [])
            with mock.patch.object(manager, 'CONFIG', config), mock.patch.object(manager.subprocess, 'run') as command:
                command.side_effect = [None, RuntimeError('reload failed'), None]
                with self.assertRaises(RuntimeError):
                    manager.reload_routes([])
                self.assertEqual(config.read_text(), '{"old":true}')

    def test_ssh_eof_removes_only_its_route(self):
        item = route()
        payload = base64.b64encode(json.dumps(item).encode()).decode()
        stdin = mock.Mock(buffer=io.BytesIO(b''))
        with mock.patch.object(manager.os, 'geteuid', return_value=0), \
                mock.patch.object(manager.sys, 'argv', ['manage.py', 'hold', payload]), \
                mock.patch.object(manager.sys, 'stdin', stdin), \
                mock.patch.object(manager, 'check_forward'), \
                mock.patch.object(manager, 'change_route') as change, \
                mock.patch('builtins.print') as output:
            manager.main()
            self.assertEqual(change.call_args_list, [mock.call('add', item), mock.call('remove', item)])
            output.assert_called_once_with('SRVX_PROXY_READY', flush=True)
            change.reset_mock()
            change.side_effect = [ValueError('occupied'), None]
            with self.assertRaises(ValueError):
                manager.main()
            self.assertEqual(change.call_args_list, [mock.call('add', item), mock.call('remove', item)])

    def test_forward_is_actually_loopback(self):
        with socket.socket() as listener:
            listener.bind(('127.0.0.1', 0))
            listener.listen()
            manager.check_forward(listener.getsockname()[1])
        with socket.socket() as listener:
            listener.bind(('0.0.0.0', 0))
            listener.listen()
            with self.assertRaises(ValueError):
                manager.check_forward(listener.getsockname()[1])


class Upstream(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.headers.get('Upgrade', '').lower() == 'websocket':
            key = self.headers['Sec-WebSocket-Key']
            accept = base64.b64encode(hashlib.sha1((key + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').encode()).digest()).decode()
            self.send_response(101)
            self.send_header('Upgrade', 'websocket')
            self.send_header('Connection', 'Upgrade')
            self.send_header('Sec-WebSocket-Accept', accept)
            self.end_headers()
            self.wfile.write(b'\x81\x02ok')
        else:
            self.send_response(200)
            self.end_headers()
            self.wfile.write(self.headers['Host'].encode())

    def log_message(self, *args):
        pass


@unittest.skipUnless(CADDY, 'pass --caddy for real HTTPS/WebSocket integration')
class CaddyTests(unittest.TestCase):
    def test_https_ip_without_sni_and_websocket(self):
        with tempfile.TemporaryDirectory() as directory, http.server.ThreadingHTTPServer(('127.0.0.1', 0), Upstream) as upstream:
            threading.Thread(target=upstream.serve_forever, daemon=True).start()
            public_port, admin_port = free_port(), free_port()
            config = manager.build_config([route(port=public_port, tunnel_port=upstream.server_port)])
            config['admin']['listen'] = '127.0.0.1:' + str(admin_port)
            config['apps']['http']['servers'].pop('health')
            config_path = Path(directory) / 'caddy.json'
            config_path.write_text(json.dumps(config))
            env = dict(os.environ, XDG_DATA_HOME=directory, XDG_CONFIG_HOME=directory)
            with open(Path(directory) / 'log', 'w+') as log:
                process = subprocess.Popen([CADDY, 'run', '--config', str(config_path)], env=env, stdout=log, stderr=log)
                try:
                    root = Path(directory) / 'caddy/pki/authorities/local/root.crt'
                    for _ in range(100):
                        if root.exists():
                            try:
                                with socket.create_connection(('127.0.0.1', public_port), timeout=.2):
                                    break
                            except OSError:
                                pass
                        if process.poll() is not None:
                            log.seek(0)
                            self.fail(log.read())
                        time.sleep(.1)
                    context = ssl.create_default_context(cafile=str(root))
                    # The listener starts before asynchronous issuance completes.
                    response = None
                    for _ in range(100):
                        try:
                            response = urllib.request.urlopen('https://127.0.0.1:' + str(public_port), context=context, timeout=1)
                            break
                        except (OSError, urllib.error.URLError):
                            time.sleep(.1)
                    if response is None:
                        log.seek(0)
                        self.fail(log.read())
                    self.assertEqual(response.read(), b'localhost:5173')
                    # IP server_hostname checks the IP SAN but Python sends no SNI.
                    with socket.create_connection(('127.0.0.1', public_port)) as raw, \
                            context.wrap_socket(raw, server_hostname='127.0.0.1') as tls:
                        request = ('GET /hmr HTTP/1.1\r\nHost: 127.0.0.1:' + str(public_port) + '\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n')
                        tls.sendall(request.encode())
                        data = tls.recv(4096)
                        self.assertIn(b'101 Switching Protocols', data)
                        while b'\x81\x02ok' not in data:
                            part = tls.recv(4096)
                            self.assertTrue(part)
                            data += part
                finally:
                    process.terminate()
                    process.wait(timeout=10)
                    upstream.shutdown()


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--caddy')
    options = parser.parse_args()
    CADDY = options.caddy
    # unittest's decorator is evaluated at import time.
    CaddyTests.__unittest_skip__ = not bool(CADDY)
    unittest.main(argv=[__file__], verbosity=2)
