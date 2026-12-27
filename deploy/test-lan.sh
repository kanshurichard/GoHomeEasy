#!/bin/sh
# CI only. Run in a fresh Linux network namespace, never on the host network.
set -eu
[ "$(readlink /proc/self/ns/net)" != "$(readlink /proc/1/ns/net)" ] || exit 1
nas_test=$PWD/deploy/test-nas.py
work=$(mktemp -d)
pid=
blocker=
peer=
cleanup() {
    if [ -n "$pid" ]; then kill "$pid" || true; fi
    if [ -n "$peer" ]; then kill "$peer" || true; fi
    if [ -n "$blocker" ]; then kill "$blocker" || true; fi
    rm -rf "$work"
}
trap cleanup EXIT
ip link set lo up
ip link add br-lan type dummy
ip address add 192.168.50.1/24 dev br-lan
ip address add 192.168.60.2/24 dev lo
ip link set br-lan up
tar -xzf dist/gohomeeasy-linux-amd64.tar.gz -C "$work"
bin=$work/gohomeeasy-linux-amd64/gohomeeasy
ghe() { "$bin" -config "$work/config.json" "$@"; }
cd "$work"
ghe init >/dev/null
ghe web setup
python3 - <<'PY' &
import socket,time
sockets=[]
for port in (8787,8788):
 s=socket.socket()
 s.bind(('127.0.0.1',port))
 s.listen()
 sockets.append(s)
open('occupied','w').close()
time.sleep(60)
PY
blocker=$!
for i in 1 2 3 4 5; do [ -e occupied ] && break; sleep 1; done
test -e occupied
for session in 1 2; do
    "$bin" -config "$work/config.json" serve &
    pid=$!
    for i in 1 2 3 4 5; do
        if [ -e config.json.https.pem ] && ghe status > status.json; then break; fi
        sleep 1
    done
    openssl x509 -in config.json.https.pem -out cert.pem
    python3 - <<'PY'
import hashlib,http.client,ssl,json
c=json.load(open('config.json'))
s=json.load(open('status.json'))
assert c['sub_port']==18787 and c['admin_port']==18788
assert s['web']['url']=='https://192.168.50.1:18788'
assert s['web']['fingerprint']==hashlib.sha256(ssl.PEM_cert_to_DER_cert(open('cert.pem').read())).hexdigest().upper()
ctx=ssl.create_default_context(cafile='cert.pem')
for path,key,source,code in [('/',None,'192.168.50.1',200),('/api/status',None,'192.168.50.1',403),('/api/status',c['admin'],'192.168.50.1',200),('/api/status',c['admin'],'192.168.60.2',403)]:
 conn=http.client.HTTPSConnection('192.168.50.1',18788,context=ctx,source_address=(source,0),timeout=5)
 conn.request('GET',path,headers={'Authorization':'Bearer '+key} if key else {})
 assert conn.getresponse().status==code
 conn.close()
PY
    if [ "$session" = 1 ]; then cp cert.pem first.pem; else cmp cert.pem first.pem; fi
    kill "$pid"; wait "$pid"; pid=
done
echo "Verified TLS, LAN restrictions, busy ports, certificate reuse and restart."
ip route add default via 192.168.50.254 dev br-lan
ip address add 192.168.50.254/32 dev lo
python3 "$nas_test" "$bin"

# Real packets enter via a virtual WAN. Verify REDIRECT still works when the
# GoHomeEasy process is stopped and the original peer address reaches the proxy.
unshare -n sleep 60 &
peer=$!
sleep 1
test "$(readlink /proc/$peer/ns/net)" != "$(readlink /proc/self/ns/net)"
ip link add testwan type veth peer name sender
ip link set sender netns "$peer"
ip addr add 10.19.0.1/24 dev testwan
ip link set testwan up
nsenter -t "$peer" -n ip addr add 10.19.0.2/24 dev sender
nsenter -t "$peer" -n ip link set sender up
python3 - "$peer" "$bin" <<'PYTEST'
import sys, subprocess, socket, json
peer, binary = sys.argv[1:]
config = json.load(open('config.json'))
for mode, kind, source, target in [('tcp', socket.SOCK_STREAM, 10000, 8000), ('udp', socket.SOCK_DGRAM, 10001, 8001)]:
    config['nodes'] = [dict(id=mode,mode=mode,bind=source,target=target,stun='192.168.50.254:3478',password='test',direct=True)]
    with open('config.json', 'w') as f:
        json.dump(config,f)
    rules = subprocess.check_output([binary,'-config','config.json','redirect',mode,'--nft','testwan'])
    subprocess.run(['nft','-f','-'],input=rules,check=True)
    with socket.socket(type=kind) as server:
        server.settimeout(5)
        server.bind(('10.19.0.1',target))
        if mode=='tcp':
            server.listen()
        with subprocess.Popen(['nsenter','-t',peer,'-n','python3','-c',f"""
import socket
with socket.socket(type={int(kind)}) as s:
    s.settimeout(4)
    s.connect(('10.19.0.1',{source}))
    s.sendall(b'hello')
    assert s.recv(16)==b'ok'
"""]) as client:
            if mode=='tcp':
                conn,remote=server.accept()
                with conn:
                    assert conn.recv(16)==b'hello'
                    conn.sendall(b'ok')
            else:
                msg,remote=server.recvfrom(16)
                assert msg==b'hello'
                server.sendto(b'ok',remote)
            assert remote[0]=='10.19.0.2'
            assert client.wait(timeout=5)==0
    print(f'Kernel {mode} {source}->{target} passed with daemon stopped and original peer preserved')
PYTEST
