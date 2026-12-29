"""Disposable Linux observer used only by the opt-in Windows CLI tests."""
import json
import os
import signal
import socket
import subprocess
import sys
import threading
import time

HOST = "127.0.0.1"


def bind(port=0):
    sock = socket.socket()
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    sock.bind((HOST, port))
    sock.listen()
    return sock


def serve(sock, tag):
    while True:
        conn, _ = sock.accept()
        with conn:
            conn.sendall(f"{tag}:{os.getpid()}".encode())


def probe(port):
    try:
        with socket.create_connection((HOST, port), timeout=0.5) as conn:
            return conn.recv(100).decode()
    except OSError:
        return ""


def pb(*args):
    return subprocess.run(["./procbox", *args, "--json"], capture_output=True,
                          text=True, timeout=9, check=True).stdout


if sys.argv[1] == "launch":
    if os.fork():
        sys.exit(0)
    os.setsid()
    signal.alarm(240)
    serve(bind(int(sys.argv[2])), "child")

signal.alarm(260)
control = bind()
side = control.getsockname()[1]
threading.Thread(target=serve, args=(control, "control"), daemon=True).start()
marker = probe(side)
assert marker == f"control:{os.getpid()}"
with bind() as reserved:
    port = reserved.getsockname()[1]
print(port, flush=True)
finished = threading.Event()


def observe_input():
    sys.stdin.readline()
    finished.set()


threading.Thread(target=observe_input, daemon=True).start()
seen = ""
try:
    while not finished.wait(0.08):
        if seen or not (reply := probe(port)).startswith("child:"):
            continue
        try:
            job = json.loads(pb("status", "web"))[0]
            if (job["port"] == port and job["portState"] == "owned"
                    and job["rootPid"] not in job["pids"]
                    and int(reply.split(":")[1]) in job["listenerPids"]):
                seen = job["id"]
        except (subprocess.SubprocessError, IndexError):
            pass
    with bind(port):
        print(json.dumps(dict(run=seen, portReusable=True,
                              siblingHealthy=probe(side) == marker)), flush=True)
finally:
    try:
        job = json.loads(pb("status", "web"))[0]
        if job["port"] == port:
            pb("stop", "web", "--id", job["id"], "--force")
    except (subprocess.SubprocessError, IndexError):
        pass
