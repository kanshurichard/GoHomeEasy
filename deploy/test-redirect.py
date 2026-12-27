"""Verify a real TCP or UDP exchange from a separate, disposable WAN."""
import socket
import subprocess
import sys


def exchange(peer, mode, source, target):
    kind = {"tcp": socket.SOCK_STREAM, "udp": socket.SOCK_DGRAM}[mode]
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

if __name__ == "__main__":
    exchange(sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4]))
