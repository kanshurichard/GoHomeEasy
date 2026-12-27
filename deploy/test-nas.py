"""Exercise Linux SSDP, UPnP, STUN, direct delivery and shutdown in test-lan.sh's namespace."""
import http.server
import json
import os
import socket
import socketserver
import struct
import subprocess
import sys
import threading
import time
import xml.etree.ElementTree as ET

assert os.readlink('/proc/self/ns/net') != os.readlink('/proc/1/ns/net')
client = '192.168.50.1'
gateway = '192.168.50.254'
service = 'urn:schemas-upnp-org:service:WANIPConnection:2'
rule = None
deleted = threading.Event()


def start(fn):
    threading.Thread(target=fn, daemon=True).start()


class Router(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(f'<root><device><serviceList><service><serviceType>{service}</serviceType>'
                         '<controlURL>/control</controlURL></service></serviceList></device></root>'.encode())

    def do_POST(self):
        global rule
        assert self.path == '/control'
        body = ET.fromstring(self.rfile.read(int(self.headers['Content-Length'])))[0][0]
        assert body.findtext('NewProtocol') == 'TCP'
        assert body.findtext('NewExternalPort') == '18001'
        action = body.tag.split('}')[1]
        status = 200
        data = ''
        if action == 'AddPortMapping':
            assert body.findtext('NewInternalClient') == client
            assert body.findtext('NewInternalPort') == '28001'
            rule = body.findtext('NewPortMappingDescription')
        elif action == 'GetSpecificPortMappingEntry':
            if rule is None:
                status = 500
            else:
                data = (f'<NewInternalClient>{client}</NewInternalClient><NewInternalPort>28001</NewInternalPort>'
                        f'<NewPortMappingDescription>{rule}</NewPortMappingDescription>'
                        '<NewEnabled>1</NewEnabled><NewLeaseDuration>600</NewLeaseDuration>')
        elif action == 'DeletePortMapping':
            assert rule
            rule = None
            deleted.set()
        else:
            raise AssertionError(action)
        response = ('<Fault><detail><UPnPError><errorCode>714</errorCode></UPnPError></detail></Fault>'
                    if status == 500 else f'<{action}Response>{data}</{action}Response>')
        self.send_response(status)
        self.end_headers()
        self.wfile.write(f'<Envelope><Body>{response}</Body></Envelope>'.encode())


class STUN(socketserver.StreamRequestHandler):
    def handle(self):
        req = self.rfile.read(20)
        assert rule and self.client_address[1] == 18001
        self.wfile.write(struct.pack('!HH', 257, 12) + req[4:] + struct.pack('!HHHH', 1, 8, 1, 51234)
                         + socket.inet_aton('203.0.113.1'))
        self.rfile.read()


class Echo(socketserver.StreamRequestHandler):
    def handle(self):
        self.wfile.write(self.rfile.readline())


def discover():
    while True:
        data, peer = multicast.recvfrom(8192)
        if data.startswith(b'M-SEARCH'):
            ssdp.sendto(b'HTTP/1.1 200 OK\r\nLOCATION: http://192.168.50.254:8090/root.xml\r\n\r\n', peer)


router = http.server.HTTPServer((gateway, 8090), Router)
stun = socketserver.TCPServer((gateway, 3478), STUN)
proxy = socketserver.TCPServer((client, 28001), Echo)
multicast = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
multicast.bind(('', 1900))
multicast.setsockopt(socket.IPPROTO_IP, socket.IP_ADD_MEMBERSHIP,
                     socket.inet_aton('239.255.255.250') + socket.inet_aton(client))
ssdp = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
ssdp.bind((gateway, 0))
for fn in [router.serve_forever, stun.serve_forever, proxy.serve_forever, discover]:
    start(fn)

cmd = [sys.argv[1], '-config', os.path.abspath('config.json')]
proc = subprocess.Popen(cmd + ['serve'])
try:
    for _ in range(40):
        if subprocess.run(cmd + ['status'], capture_output=True).returncode == 0:
            break
        time.sleep(.1)
    node = dict(id='nas', password='test', mode='tcp', forward='upnp', bind=18001,
                target=28001, stun=gateway + ':3478')
    subprocess.run(cmd + ['put'], input=json.dumps(node).encode(), check=True)
    for _ in range(50):
        status = json.loads(subprocess.check_output(cmd + ['status']))
        if '203.0.113.1:51234' in status['nodes']['nas']:
            break
        time.sleep(.2)
    else:
        raise AssertionError(status)
    assert status['lan_ip'] == client and 'UPnP 已确认' in status['nodes']['nas']
    assert f'{client}:28001' in status['nodes']['nas']
    with socket.socket() as check:
        assert check.connect_ex((client, 18001)) != 0, 'unexpected userspace listener'
    with socket.create_connection((client, 28001), timeout=2) as conn:
        conn.sendall(b'test\n')
        assert conn.makefile('rb').readline() == b'test\n'
finally:
    proc.terminate()
    proc.wait(timeout=8)
assert deleted.is_set() and rule is None
print('Verified gateway discovery, temporary IGD rule, distinct STUN port, direct proxy port and lease cleanup.')
