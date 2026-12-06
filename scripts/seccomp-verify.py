#!/usr/bin/env python3
"""Record which system calls Plenum makes, and check them against the
seccomp policies.

Plenum is confined by three syscall filters:

  * deploy/systemd/plenum.service   SystemCallFilter= (an allow-list)
  * deploy/kubernetes/seccomp/plenum.json (and its Helm and
    security-profiles-operator copies, generated from the unit by
    deploy/kubernetes/seccomp/generate.py)
  * the in-process filter (internal/harden/syscalls_*.go), a deny-list
    installed after start-up.

This script builds the binary, runs a scripted end-to-end session under a
syscall tracer and reports every syscall that was made but is not allowed
by the Kubernetes profile or by the systemd unit's filter, and every
syscall made after the in-process filter was installed that the filter
denies. Started as root, it runs Plenum as an unprivileged user (plenum or
nobody), and the server with CAP_NET_BIND_SERVICE as an ambient capability
(the unit's port-443 set-up), so that the capability drop is exercised too.

The session covers the CLI (version, config check/print, migrate, user add
with a password typed on a terminal, user list, settings list, audit
keygen/verify, healthcheck) and the server: built-in TLS made by
scripts/tls-selfsigned.sh (and a SIGHUP reload), sign-in with TOTP MFA,
imports (YAML, Markdown, CSV questions, PowerPoint), every document and
picture export (PDF, PPTX, DOCX, RTF, SVG, JPEG, Markdown, CSV, XLSX), image,
audio, video and caption uploads, a live session with participants over
SSE, WebSocket and REST, Q&A, reactions, results, analytics, e-mail to a
local SMTP sink, an AI provider stub, the admin pages, audit export,
metrics and a graceful shutdown. --postgres or --mysql run against that
database instead of SQLite, and --redis or --nats add cluster mode with
that bus.

--enforce also loads the Kubernetes profile (or, with --enforce systemd,
the unit's filter) before Plenum starts, as a container runtime does, so a
missing syscall makes the scenario fail as well. --record adds what was
seen to deploy/kubernetes/seccomp/observed-syscalls.json, which
generate.py --check and the Go tests in internal/harden check the policies
against.

amd64 is traced with strace. arm64 is traced with qemu-aarch64 -strace
(qemu-user) on other machines, or with strace on an arm64 machine. Under
qemu the in-process seccomp filter and Landlock are not available, so the
run uses best_effort for both; the syscalls the arm64 binary asks for are
still recorded exactly.

Usage (from the repository root; needs go, strace, openssl and, for
arm64 on amd64, qemu-user):

    python3 -I scripts/seccomp-verify.py                # amd64 (native)
    python3 -I scripts/seccomp-verify.py --arch arm64   # qemu-aarch64
    python3 -I scripts/seccomp-verify.py --arch all
    python3 -I scripts/seccomp-verify.py --postgres 'postgres://u:p@127.0.0.1/db' --redis redis://127.0.0.1:6379/0
    python3 -I scripts/seccomp-verify.py --mysql 'u:p@tcp(127.0.0.1:3306)/db'
    python3 -I scripts/seccomp-verify.py --enforce systemd     # enforce a policy too
    make seccomp-verify                                 # --arch all

Exit status 0 when every recorded syscall is allowed, 1 otherwise.
--keep DIR keeps the traces and logs.
"""

import argparse
import base64
import hashlib
import hmac
import http.client
import json
import os
import platform
import pty
import re
import select
import shutil
import signal
import socket
import ssl
import struct
import subprocess
import sys
import tempfile
import threading
import time
import urllib.parse
import zlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
PROFILE = os.path.join(ROOT, "deploy", "kubernetes", "seccomp", "plenum.json")
GROUPS = os.path.join(ROOT, "deploy", "kubernetes", "seccomp", "systemd-syscall-groups.json")
UNIT = os.path.join(ROOT, "deploy", "systemd", "plenum.service")
OBSERVED = os.path.join(ROOT, "deploy", "kubernetes", "seccomp", "observed-syscalls.json")
# Run as an unprivileged user when started as root, like the container
# image (65532) and the systemd unit (plenum) do: as root, SQLite also calls
# fchown on its journal files, which no deployment does.
def run_user():
    import pwd
    for u in ("plenum", "nobody"):
        try:
            e = pwd.getpwnam(u)
            return e.pw_name, e.pw_uid, e.pw_gid
        except KeyError:
            pass
    return None


PASSWORD = "Correct-Horse-Battery-42!"


def log(*a):
    print("seccomp-verify:", *a, file=sys.stderr, flush=True)


# ---------------------------------------------------------------- policies

def profile_sets():
    with open(PROFILE, encoding="utf-8") as f:
        p = json.load(f)
    allow, enosys = set(), set()
    for s in p["syscalls"]:
        if s["action"] == "SCMP_ACT_ALLOW":
            allow |= set(s["names"])
        elif s.get("errnoRet") == 38:
            enosys |= set(s["names"])
    return allow, enosys


def in_process_denied():
    names = set()
    for arch in ("amd64", "arm64"):
        with open(os.path.join(ROOT, "internal", "harden", "syscalls_%s.go" % arch), encoding="utf-8") as f:
            names |= {m.lower() for m in re.findall(r"unix\.SYS_([A-Z0-9_]+)", f.read())}
    return names


def systemd_sets(opt_in=True):
    """The unit's SystemCallFilter, expanded with the committed snapshot.
    With opt_in, the commented-out "#SystemCallFilter=" lines count too:
    they belong to the unit's optional CAP_NET_BIND_SERVICE set-up, which
    this script's server run uses."""
    with open(GROUPS, encoding="utf-8") as f:
        groups = json.load(f)["groups"]

    def expand(name):
        out = set()
        for x in groups.get(name, []):
            out |= expand(x) if x.startswith("@") else {x}
        return out

    allow = set()
    with open(UNIT, encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if opt_in and line.startswith("#SystemCallFilter="):
                line = line[1:]
            if not line.startswith("SystemCallFilter="):
                continue
            v = line.split("=", 1)[1]
            deny = v.startswith("~")
            items = set()
            for x in v.lstrip("~").split():
                items |= expand(x) if x.startswith("@") else {x}
            allow = allow - items if deny else allow | items
    return allow


# Names strace or qemu print that differ from the seccomp/libseccomp name.
ALIASES = {"fstatat": "newfstatat", "fstatat64": "newfstatat", "_llseek": "lseek", "mmap2": "mmap",
           "sysctl": "_sysctl"}


def syscall_numbers(arch):
    """Number -> name for arch, from golang.org/x/sys (the version in
    go.mod); used for the syscalls qemu has no name for. Empty when the
    module sources cannot be found."""
    try:
        d = subprocess.run(["go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys"], check=True,
                           capture_output=True, text=True, cwd=ROOT).stdout.strip()
        with open(os.path.join(d, "unix", "zsysnum_linux_%s.go" % arch), encoding="utf-8") as f:
            text = f.read()
    except (OSError, subprocess.CalledProcessError) as e:
        log("syscall numbers for %s not available (%s)" % (arch, e))
        return {}
    return {int(m.group(2)): m.group(1).lower()
            for m in re.finditer(r"^\s*SYS_([A-Z0-9_]+)\s*=\s*(\d+)", text, re.M)}


# Loads a seccomp JSON profile with libseccomp, as a container runtime
# does, then execs the command (strace records the loader's syscalls too;
# the analysis starts at the exec of the Plenum binary).
LOADER = """import json, os, seccomp, sys
p = json.load(open(sys.argv[1]))
f = seccomp.SyscallFilter(seccomp.ERRNO(p.get("defaultErrnoRet", 1)))
for s in p["syscalls"]:
    act = seccomp.ALLOW if s["action"] == "SCMP_ACT_ALLOW" else seccomp.ERRNO(s["errnoRet"])
    for n in s["names"]:
        try:
            f.add_rule(act, n)
        except (RuntimeError, ValueError):
            pass  # not a syscall on this architecture
f.load()
os.execv(sys.argv[2], sys.argv[2:])
"""


def enforced_policy(which):
    """The seccomp JSON profile to enforce: the Kubernetes profile, or the
    systemd unit's SystemCallFilter (EPERM for everything else)."""
    if which == "systemd":
        return {"defaultAction": "SCMP_ACT_ERRNO", "defaultErrnoRet": 1,
                "syscalls": [{"names": sorted(systemd_sets()), "action": "SCMP_ACT_ALLOW"}]}
    with open(PROFILE, encoding="utf-8") as f:
        return json.load(f)


def landlock_available():
    """Whether the kernel has Landlock enabled (otherwise the run uses
    hardening.landlock: best_effort). Asks landlock_create_ruleset for the
    ABI version (syscall 444 on x86_64 and aarch64)."""
    import ctypes
    try:
        return ctypes.CDLL(None, use_errno=True).syscall(444, None, 0, 1) > 0
    except (OSError, AttributeError):
        return False


def seccomp_python():
    """A Python interpreter that has the libseccomp bindings (python3-seccomp)."""
    import glob
    for py in [sys.executable, "/usr/bin/python3"] + sorted(glob.glob("/usr/bin/python3.[0-9]*")):
        if os.path.exists(py) and subprocess.run([py, "-c", "import seccomp"], capture_output=True).returncode == 0:
            return py
    return None


def parse_trace(path, qemu, numbers):
    """Returns the syscalls (name, text) in order of appearance, from
    strace -f -o (one call per line; a call that blocks ends on a later
    "<... name resumed>" line, whose text is added to the call's) or qemu
    -d strace (a call that blocks is followed on the same line by the next
    thread's call; syscalls qemu has no name for are logged as "Unknown
    syscall N")."""
    seq, pending = [], {}
    if qemu:
        rx = re.compile(r"(?:^|(?<=\)))\d+ (?:([a-z_][a-z0-9_]*)\(|Unknown syscall (\d+))")
    else:
        rx = re.compile(r"^(\d+)\s+([a-z_][a-z0-9_]*)\(")
        resumed = re.compile(r"^(\d+)\s+<\.\.\. [a-z_0-9]+ resumed>")
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            if qemu:
                ms = list(rx.finditer(line))
                for i, m in enumerate(ms):
                    name = m.group(1) or numbers.get(int(m.group(2)), "unknown_" + m.group(2))
                    end = ms[i + 1].start() if i + 1 < len(ms) else len(line)
                    seq.append((ALIASES.get(name, name), line[m.start(1) if m.group(1) else m.start():end]))
                continue
            m = rx.match(line)
            if m:
                seq.append((ALIASES.get(m.group(2), m.group(2)), line[m.start(2):]))
                if "<unfinished ...>" in line:
                    pending[m.group(1)] = len(seq) - 1
                continue
            m = resumed.match(line)
            if m and m.group(1) in pending:
                i = pending.pop(m.group(1))
                seq[i] = (seq[i][0], seq[i][1] + line[m.end():])
    return seq


# ---------------------------------------------------------------- helpers

def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


class SMTPSink(threading.Thread):
    """A minimal SMTP server that accepts every message."""

    def __init__(self):
        super().__init__(daemon=True)
        self.sock = socket.socket()
        self.sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        self.sock.bind(("127.0.0.1", 0))
        self.sock.listen(8)
        self.port = self.sock.getsockname()[1]
        self.messages = 0

    def run(self):
        while True:
            try:
                c, _ = self.sock.accept()
            except OSError:
                return
            threading.Thread(target=self.serve, args=(c,), daemon=True).start()

    def serve(self, c):
        f = c.makefile("rwb")
        f.write(b"220 sink ESMTP\r\n")
        f.flush()
        data = False
        for line in f:
            if data:
                if line in (b".\r\n", b".\n"):
                    data = False
                    self.messages += 1
                    f.write(b"250 ok\r\n")
                    f.flush()
                continue
            cmd = line[:4].upper()
            if cmd in (b"EHLO", b"HELO"):
                f.write(b"250-sink\r\n250 8BITMIME\r\n")
            elif cmd == b"DATA":
                data = True
                f.write(b"354 go\r\n")
            elif cmd == b"QUIT":
                f.write(b"221 bye\r\n")
                f.flush()
                break
            else:
                f.write(b"250 ok\r\n")
            f.flush()
        c.close()


class AIStub(BaseHTTPRequestHandler):
    """An OpenAI-compatible /chat/completions endpoint answering a fixed draft."""

    def log_message(self, *a):
        pass

    def do_POST(self):
        n = int(self.headers.get("Content-Length") or 0)
        self.rfile.read(n)
        draft = {"slides": [{"type": "multiple_choice", "title": "Which planet is largest?",
                             "options": [{"label": "Jupiter", "correct": True}, {"label": "Mars"}]}],
                 "themes": [], "suggestions": [], "overview": "ok"}
        body = json.dumps({"id": "x", "object": "chat.completion", "choices": [
            {"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": json.dumps(draft)}}]})
        b = body.encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)


def png_bytes(w=64, h=48):
    raw = b"".join(b"\x00" + b"".join(bytes((x * 4 % 256, y * 5 % 256, 128)) for x in range(w)) for y in range(h))

    def chunk(t, d):
        return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) +
            chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def wav_bytes(seconds=1, rate=8000):
    data = bytes(128 + int(100 * ((i // 20) % 2)) for i in range(rate * seconds))
    fmt = struct.pack("<HHIIHH", 1, 1, rate, rate, 1, 8)
    body = b"WAVE" + b"fmt " + struct.pack("<I", len(fmt)) + fmt + b"data" + struct.pack("<I", len(data)) + data
    return b"RIFF" + struct.pack("<I", len(body)) + body


def mp4_bytes():
    def box(t, d):
        return struct.pack(">I", 8 + len(d)) + t + d
    mvhd = struct.pack(">I", 0) + struct.pack(">IIII", 0, 0, 1000, 2000) + bytes(80)
    return box(b"ftyp", b"isom\x00\x00\x02\x00isommp41") + box(b"free", bytes(64)) + box(b"moov", box(b"mvhd", mvhd))


def totp(secret, algo="SHA1", t=None):
    key = base64.b32decode(secret.upper() + "=" * (-len(secret) % 8))
    ctr = struct.pack(">Q", int((t or time.time()) // 30))
    d = hmac.new(key, ctr, getattr(hashlib, algo.lower())).digest()
    o = d[-1] & 15
    return "%06d" % ((struct.unpack(">I", d[o:o + 4])[0] & 0x7fffffff) % 1000000)


class Client:
    def __init__(self, port, cafile):
        self.port = port
        self.ctx = ssl.create_default_context(cafile=cafile)
        self.cookies = {}
        self.csrf = ""
        self.failures = []

    def conn(self, timeout=60):
        return http.client.HTTPSConnection("localhost", self.port, context=self.ctx, timeout=timeout)

    def req(self, method, path, body=None, ctype=None, headers=None, expect=(200, 201, 202, 204), raw=False):
        h = {"Origin": "https://localhost:%d" % self.port}
        if self.cookies:
            h["Cookie"] = "; ".join("%s=%s" % kv for kv in self.cookies.items())
        if self.csrf and method != "GET":
            h["X-CSRF-Token"] = self.csrf
        if isinstance(body, (dict, list)):
            body, ctype = json.dumps(body).encode(), "application/json"
        elif isinstance(body, str):
            body = body.encode()
        if ctype:
            h["Content-Type"] = ctype
        h.update(headers or {})
        c = self.conn()
        try:
            c.request(method, path, body=body, headers=h)
            r = c.getresponse()
            data = r.read()
            for v in r.headers.get_all("Set-Cookie") or []:
                k, _, rest = v.partition("=")
                self.cookies[k] = rest.split(";", 1)[0]
        finally:
            c.close()
        if r.status not in expect:
            self.failures.append("%s %s -> %d %s" % (method, path.split("?")[0], r.status, data[:160]))
            log("unexpected", method, path.split("?")[0], r.status, data[:160])
        if raw:
            return r.status, data
        try:
            return json.loads(data) if data else {}
        except ValueError:
            return {}

    def sse_first(self, path, headers=None):
        c = self.conn(timeout=20)
        c.request("GET", path, headers=headers or {})
        r = c.getresponse()
        buf = b""
        while b"\n\n" not in buf and len(buf) < 1 << 20:
            chunk = r.read1(65536) if hasattr(r, "read1") else r.read(1)
            if not chunk:
                break
            buf += chunk
        c.close()
        if r.status != 200 or b"data:" not in buf:
            self.failures.append("SSE %s -> %d" % (path.split("?")[0], r.status))

    def ws_first(self, path, headers=None):
        raw = socket.create_connection(("127.0.0.1", self.port), timeout=20)
        s = self.ctx.wrap_socket(raw, server_hostname="localhost")
        key = base64.b64encode(os.urandom(16)).decode()
        h = {"Host": "localhost:%d" % self.port, "Upgrade": "websocket", "Connection": "Upgrade",
             "Sec-WebSocket-Key": key, "Sec-WebSocket-Version": "13", "Origin": "https://localhost:%d" % self.port}
        if self.cookies:
            h["Cookie"] = "; ".join("%s=%s" % kv for kv in self.cookies.items())
        h.update(headers or {})
        s.sendall(("GET %s HTTP/1.1\r\n" % path + "".join("%s: %s\r\n" % kv for kv in h.items()) + "\r\n").encode())
        buf = b""
        while b"\r\n\r\n" not in buf:
            d = s.recv(4096)
            if not d:
                break
            buf += d
        ok = buf.startswith(b"HTTP/1.1 101")
        rest = buf.split(b"\r\n\r\n", 1)[1] if ok else b""
        while ok and len(rest) < 2:
            rest += s.recv(4096)
        if not ok or rest[0] & 0x0f not in (1, 2):
            self.failures.append("WS %s -> %r" % (path.split("?")[0], buf[:40]))
        # A masked close frame (status 1000).
        mask = os.urandom(4)
        payload = struct.pack(">H", 1000)
        s.sendall(bytes((0x88, 0x80 | len(payload))) + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(payload)))
        s.close()


# ---------------------------------------------------------------- scenario

def scenario(c):
    """Exercises the server through the Client c; returns the audit export
    (a ZIP), which the CLI then verifies."""
    for p in ("/healthz", "/readyz", "/", "/login", "/theme.css", "/api/v1/info", "/api/v1/themes",
              "/manifest.webmanifest", "/sw.js", "/lti/jwks"):
        c.req("GET", p, expect=(200, 304, 404))
    c.req("GET", "/metrics", headers={"Authorization": "Bearer verify-metrics-token"})

    # Sign in as the admin made by `user add -password`; admins must enrol in MFA.
    c.req("POST", "/api/v1/auth/login", {"email": "admin@example.org", "password": PASSWORD})
    me = c.req("GET", "/api/v1/auth/me")
    c.csrf = me.get("csrf", "")
    setup = c.req("POST", "/api/v1/auth/mfa/setup")
    algo = urllib.parse.parse_qs(urllib.parse.urlparse(setup.get("uri", "")).query).get("algorithm", ["SHA1"])[0]
    c.req("POST", "/api/v1/auth/mfa/enable", {"code": totp(setup.get("secret", "A" * 16), algo)})
    c.csrf = c.req("GET", "/api/v1/auth/me").get("csrf", c.csrf)

    # Users, e-mail (invitation and password reset go to the SMTP sink).
    c.req("POST", "/api/v1/admin/users", {"email": "invitee@example.org", "name": "Invitee", "role": "presenter",
                                         "invite": True})
    c.req("POST", "/api/v1/auth/password/forgot", {"email": "admin@example.org"})
    c.req("GET", "/api/v1/admin/users")
    c.req("GET", "/api/v1/admin/overview")
    c.req("GET", "/api/v1/admin/integrations/checks")
    c.req("GET", "/api/v1/admin/lti")
    c.req("POST", "/api/v1/admin/lti/keys/rotate")

    # Imports.
    with open(os.path.join(ROOT, "examples", "presentations", "conference-keynote-qa.yaml"), "rb") as f:
        pres = c.req("POST", "/api/v1/presentations/import", f.read(), "application/yaml")
    md = ("# Verify deck\n\n## Which transport?\n\ntype: multiple_choice\n\n- SSE\n- WebSocket\n- Polling\n\n"
          "## One word\n\ntype: word_cloud\n")
    c.req("POST", "/api/v1/presentations/import?format=md", md, "text/markdown")
    csv = "question,option1,option2,correct\nCapital of Sweden?,Stockholm,Oslo,1\n"
    c.req("POST", "/api/v1/convert/questions?format=csv&language=en&title=CSV", csv, "text/csv")
    pid, code = pres.get("id", "x"), pres.get("code", "0")
    created = c.req("POST", "/api/v1/presentations", {"title": "Scratch"})
    c.req("POST", "/api/v1/presentations/%s/duplicate" % created.get("id", "x"))

    # Uploads.
    img = c.req("POST", "/api/v1/media", png_bytes(), "image/png")
    c.req("GET", img.get("url", "/media/x"), expect=(200,))
    c.req("POST", "/api/v1/media/audio", wav_bytes(), "audio/wav")
    c.req("POST", "/api/v1/media/video", mp4_bytes(), "video/mp4")
    c.req("POST", "/api/v1/media/captions", "WEBVTT\n\n00:00.000 --> 00:01.000\nHello\n", "text/vtt")
    c.req("GET", "/api/v1/media")

    # Every document and picture export; the PowerPoint and JPEG ones are
    # fed back as a PowerPoint import and an image upload.
    docs = {}
    for fmt in ("yaml", "json", "md", "pdf", "pptx", "docx", "rtf", "svg", "jpg"):
        _, docs[fmt] = c.req("GET", "/api/v1/presentations/%s/document?format=%s" % (pid, fmt), raw=True)
    c.req("POST", "/api/v1/convert/slides?language=en&title=PPTX&include_content=1", docs["pptx"],
          "application/vnd.openxmlformats-officedocument.presentationml.presentation")
    jpg = docs["jpg"]
    if jpg[:2] == b"PK":  # several slides: a ZIP of pictures
        import io
        import zipfile
        with zipfile.ZipFile(io.BytesIO(jpg)) as zf:
            jpg = zf.read([n for n in zf.namelist() if n.endswith(".jpg")][0])
    c.req("POST", "/api/v1/media", jpg, "image/jpeg")
    c.req("POST", "/api/v1/convert/transcript", {"title": "T", "text": "planets planets moons stars", "language": "en"})

    # AI assistant (OpenAI-compatible stub on localhost).
    c.req("GET", "/api/v1/ai")
    c.req("POST", "/api/v1/ai/questions?language=en&title=AI", "Planets\n- Jupiter\n- Mars\n", "text/plain")

    # Live session: presenter streams, participants over SSE, WebSocket, REST.
    c.req("POST", "/api/v1/presentations/%s/live" % pid, {"action": "start"})
    c.req("POST", "/api/v1/presentations/%s/remote" % pid)
    c.sse_first("/api/v1/presentations/%s/live/stream" % pid,
                {"Cookie": "; ".join("%s=%s" % kv for kv in c.cookies.items())})
    c.ws_first("/api/v1/presentations/%s/live/ws" % pid)
    c.req("GET", "/api/v1/qr/%s.svg" % code)
    part = Client(c.port, None)
    part.ctx = c.ctx
    j = part.req("POST", "/api/v1/join", {"code": code})
    tok = j.get("token", "")
    ph = {"X-Participant": tok}
    part.sse_first("/api/v1/live/%s/stream?t=%s" % (code, urllib.parse.quote(tok)))
    part.ws_first("/api/v1/live/%s/ws?t=%s" % (code, urllib.parse.quote(tok)))
    for _ in range(6):
        st = part.req("GET", "/api/v1/live/%s/state" % code, headers=ph)
        s = st.get("slide") or {}
        opts = [o["id"] for o in s.get("options") or []]
        ans = {"multiple_choice": {"choices": opts[:1]}, "quiz": {"choices": opts[:1]},
               "word_cloud": {"words": ["curious"]}, "open_text": {"text": "Hello"},
               "ranking": {"order": opts}, "scale": {"scores": {i: s.get("scale_max", 5) for i in opts}}
               }.get(s.get("type"))
        if ans:
            part.req("POST", "/api/v1/live/%s/respond" % code, {"slide_id": s["id"], "answer": ans}, headers=ph,
                     expect=(200, 409))
        c.req("POST", "/api/v1/presentations/%s/live" % pid, {"action": "next"})
    part.req("POST", "/api/v1/live/%s/questions" % code, {"text": "Will the slides be shared?"}, headers=ph,
             expect=(200, 201, 403, 409))
    part.req("POST", "/api/v1/live/%s/react" % code, {"emoji": "👍"}, headers=ph, expect=(200, 204, 400, 409))
    part.req("GET", "/api/v1/live/%s/me" % code, headers=ph)
    # One participant export (they are rate-limited per participant).
    part.req("GET", "/api/v1/live/%s/export?format=pdf" % code, headers=ph, expect=(200, 404))
    c.req("POST", "/api/v1/presentations/%s/live" % pid, {"action": "stop"})

    # Results, analytics and their exports.
    c.req("GET", "/api/v1/presentations/%s/results" % pid)
    for fmt in ("csv", "xlsx", "pdf", "pptx", "md", "docx", "rtf", "svg", "jpg"):
        c.req("GET", "/api/v1/presentations/%s/results/export/%s" % (pid, fmt), raw=True)
    c.req("GET", "/api/v1/presentations/%s/analytics" % pid)
    for fmt in ("csv", "xlsx", "pdf"):
        c.req("GET", "/api/v1/presentations/%s/insights/export/%s" % (pid, fmt), raw=True)
        c.req("GET", "/api/v1/presentations/%s/qa/followup/export/%s" % (pid, fmt), raw=True)
    c.req("POST", "/api/v1/presentations/%s/recap" % pid)
    c.req("POST", "/api/v1/presentations/%s/ai/summary" % pid)
    c.req("GET", "/api/v1/catalogue?limit=5")
    c.req("GET", "/api/v1/catalogue/export?ids=x&format=pdf", expect=(200, 400, 404))

    # Account and audit exports (ZIP); the audit export is verified by the CLI.
    c.req("GET", "/api/v1/account/export", raw=True)
    c.req("GET", "/api/v1/admin/audit?limit=20")
    c.req("GET", "/api/v1/admin/audit/verify")
    _, z = c.req("GET", "/api/v1/admin/audit/export", raw=True)
    c.req("POST", "/api/v1/auth/logout")
    return z


# ---------------------------------------------------------------- runner

class Run:
    def __init__(self, arch, work, binary, args):
        self.arch, self.work, self.bin, self.args = arch, work, binary, args
        self.qemu = arch == "arm64" and platform.machine() not in ("aarch64", "arm64")
        self.traces = []
        self.user = run_user() if os.geteuid() == 0 else None
        self.as_user = self.user is not None
        self.landlock = not self.qemu and landlock_available()

    def cmd(self, argv, trace, caps=False):
        """Wraps argv so it is traced into trace. When started as root, the
        command runs as an unprivileged user; with caps it keeps
        CAP_NET_BIND_SERVICE as an ambient capability, like the systemd
        unit's documented set-up for ports below 1024, so that Plenum's
        capability drop (capset) runs too."""
        self.traces.append((trace, argv[1] if len(argv) > 1 else argv[0]))
        pre = []
        if self.as_user:
            pre = ["setpriv", "--reuid=%d" % self.user[1], "--regid=%d" % self.user[2], "--clear-groups"]
            if caps:
                pre += ["--inh-caps=+net_bind_service", "--ambient-caps=+net_bind_service"]
        if self.qemu:
            return pre + ["qemu-aarch64", "-d", "strace", "-D", trace] + argv
        if self.args.enforce:
            # Load the policy (with libseccomp, like a container runtime),
            # then exec Plenum.
            pre += [self.args.enforce_python, os.path.join(self.work, "load-profile.py"),
                    os.path.join(self.work, "profile.json")]
        # The analysis starts at the exec of the Plenum binary, so setpriv
        # and the loader are not counted.
        return ["strace", "-f", "-qq", "-o", trace] + pre + argv

    def env(self):
        e = {"PATH": "/usr/bin:/bin", "HOME": self.work, "TMPDIR": os.path.join(self.work, "tmp"),
             "PLENUM_CONFIG": os.path.join(self.work, "plenum.yaml"),
             "SSL_CERT_FILE": os.path.join(self.work, "tls", "ca.pem")}
        return e

    def run_cli(self, name, argv, stdin=None):
        tr = os.path.join(self.work, "trace-%s-%s" % (self.arch, name))
        r = subprocess.run(self.cmd([self.bin] + argv, tr), cwd=self.work, env=self.env(), input=stdin,
                           capture_output=True, timeout=600)
        if r.returncode != 0:
            log("CLI %s failed (%d): %s" % (name, r.returncode, r.stderr[-400:]))
            self.failures.append("cli %s exit %d" % (name, r.returncode))
        return r

    def run_pty(self, name, argv, answers):
        """Runs a CLI command on a pseudo-terminal, typing answers at each
        prompt (user add -password reads it with terminal echo off)."""
        tr = os.path.join(self.work, "trace-%s-%s" % (self.arch, name))
        pid, fd = pty.fork()
        if pid == 0:
            os.chdir(self.work)
            argv2 = self.cmd([self.bin] + argv, tr)
            os.execvpe(argv2[0], argv2, self.env())
        out, i, deadline = b"", 0, time.time() + 300
        while time.time() < deadline:
            r, _, _ = select.select([fd], [], [], 1)
            if r:
                try:
                    d = os.read(fd, 4096)
                except OSError:
                    break
                if not d:
                    break
                out += d
                if i < len(answers) and out.lower().count(b"password") > i:
                    os.write(fd, answers[i].encode() + b"\n")
                    i += 1
        _, st = os.waitpid(pid, 0)
        if os.waitstatus_to_exitcode(st) != 0:
            log("pty %s failed: %s" % (name, out[-400:]))
            self.failures.append("cli %s (terminal) exit %d" % (name, os.waitstatus_to_exitcode(st)))

    def config(self, port, smtp_port, ai_port):
        tls = os.path.join(self.work, "tls")
        a = self.args
        if a.postgres:
            db = "driver: postgres\n  dsn: %s" % a.postgres
        elif a.mysql:
            db = "driver: mysql\n  dsn: %s" % a.mysql
        else:
            db = "driver: sqlite\n  dsn: file:%s/data/plenum.db" % self.work
        cluster = ""
        bus = ("redis", a.redis) if a.redis else ("nats", a.nats) if a.nats else None
        if bus and (a.postgres or a.mysql):
            cluster = ("cluster:\n  enabled: true\n  node_id: verify-%s\n  advertise_url: https://localhost:%d\n"
                       "  ca_file: %s/ca.pem\n  bus:\n    kind: %s\n    url: %s\n" % (self.arch, port, tls, bus[0], bus[1]))
        seccomp_mode = "best_effort" if self.qemu else "required"
        landlock_mode = "required" if self.landlock else "best_effort"
        return """server:
  listen: 127.0.0.1:%(port)d
  public_url: https://localhost:%(port)d
  tls:
    cert_file: %(tls)s/cert.pem
    key_file: %(tls)s/key.pem
database:
  %(db)s
auth:
  cookie_secure: true
  require_mfa_roles: [admin]
  secret_key: verify-secret-key-0123456789abcdef0123456789abcdef
rate_limit:
  join_per_minute_per_ip: 100000
  api_per_minute_per_ip: 100000
  login_per_minute_per_ip: 1000
mail:
  host: localhost
  port: %(smtp)d
  security: none
  from: "Plenum <plenum@example.org>"
ai:
  enabled: true
  providers:
    - name: stub
      kind: openai
      base_url: http://127.0.0.1:%(ai)d/v1
      model: stub
      residency: local
lti:
  enabled: true
metrics:
  token: verify-metrics-token
hardening:
  landlock: %(ll)s
  seccomp: %(sc)s
  data_dir: %(work)s/data
logging:
  level: debug
%(cluster)s""" % {"port": port, "tls": tls, "db": db, "smtp": smtp_port, "ai": ai_port, "ll": landlock_mode, "sc": seccomp_mode,
                  "work": self.work, "cluster": cluster}

    def go(self):
        self.failures = []
        os.makedirs(os.path.join(self.work, "data"), exist_ok=True)
        os.makedirs(os.path.join(self.work, "tmp"), exist_ok=True)
        # A local CA, so that the Go clients (healthcheck, cluster peers)
        # trust the certificate through SSL_CERT_FILE.
        subprocess.run([os.path.join(ROOT, "scripts", "tls-selfsigned.sh"), "--ca", "-o",
                        os.path.join(self.work, "tls"), "localhost", "127.0.0.1"], check=True, capture_output=True)
        smtp = SMTPSink()
        smtp.start()
        ai = ThreadingHTTPServer(("127.0.0.1", 0), AIStub)
        threading.Thread(target=ai.serve_forever, daemon=True).start()
        port = free_port()
        with open(os.path.join(self.work, "plenum.yaml"), "w", encoding="utf-8") as f:
            f.write(self.config(port, smtp.port, ai.server_address[1]))
        with open(os.path.join(self.work, "load-profile.py"), "w", encoding="utf-8") as f:
            f.write(LOADER)
        with open(os.path.join(self.work, "profile.json"), "w", encoding="utf-8") as f:
            json.dump(enforced_policy(self.args.enforce), f)
        if self.as_user:
            for d, _, files in os.walk(self.work):
                os.chown(d, self.user[1], self.user[2])
                for x in files:
                    os.chown(os.path.join(d, x), self.user[1], self.user[2])
            os.chmod(self.work, 0o755)

        cfg = ["-config", os.path.join(self.work, "plenum.yaml")]
        self.run_cli("version", ["version", "-json"])
        self.run_cli("config-check", ["config", "check"] + cfg)
        self.run_cli("config-print", ["config", "print"] + cfg)
        self.run_cli("migrate", ["migrate"] + cfg)
        self.run_pty("user-add-terminal", ["user", "add", "-email", "admin@example.org", "-role", "admin",
                                           "-password"] + cfg, [PASSWORD, PASSWORD])
        self.run_cli("user-add-stdin", ["user", "add", "-email", "presenter@example.org", "-password"] + cfg,
                     stdin=(PASSWORD + "\n").encode())
        self.run_cli("user-add-generate", ["user", "add", "-email", "analyst@example.org", "-role", "analyst",
                                           "-generatepassword"] + cfg)
        self.run_cli("user-list", ["user", "list", "-json"] + cfg)
        self.run_cli("settings-list", ["settings", "list"] + cfg)
        self.run_cli("audit-keygen", ["audit", "keygen", "-out", os.path.join(self.work, "audit.key")])

        trace = os.path.join(self.work, "trace-%s-serve" % self.arch)
        out = open(os.path.join(self.work, "serve-%s.log" % self.arch), "wb")
        srv = subprocess.Popen(self.cmd([self.bin, "serve"] + cfg, trace, caps=True), cwd=self.work, env=self.env(),
                               stdout=out, stderr=subprocess.STDOUT, start_new_session=True)
        c = Client(port, os.path.join(self.work, "tls", "ca.pem"))
        deadline = time.time() + (600 if self.qemu else 180)
        while time.time() < deadline:
            try:
                if c.req("GET", "/readyz", expect=(200, 503)).get("status") == "ready":
                    break
            except OSError:
                pass
            if srv.poll() is not None:
                break
            time.sleep(1)
        c.failures.clear()
        if srv.poll() is not None:
            self.failures.append("server exited at start (%s)" % out.name)
            return
        target = srv.pid
        if not self.qemu:
            # Signal Plenum itself, not strace (it is strace's only child
            # once it serves).
            with open("/proc/%d/task/%d/children" % (srv.pid, srv.pid)) as f:
                target = int(f.read().split()[0])
        try:
            self.serve(c, srv, target, port, smtp, out)
        finally:
            if srv.poll() is None:
                os.killpg(srv.pid, signal.SIGKILL)
        ai.shutdown()

    def serve(self, c, srv, target, port, smtp, out):
        self.run_cli("healthcheck", ["healthcheck", "-url", "https://localhost:%d" % port])
        zipdata = scenario(c)
        os.kill(target, signal.SIGHUP)
        time.sleep(1)
        self.failures += c.failures
        if zipdata:
            zp = os.path.join(self.work, "audit.zip")
            with open(zp, "wb") as f:
                f.write(zipdata)
            if self.as_user:
                os.chown(zp, self.user[1], self.user[2])
            self.run_cli("audit-verify", ["audit", "verify", zp])
        time.sleep(2)  # e-mails are sent in the background
        os.kill(target, signal.SIGTERM)
        try:
            srv.wait(timeout=120)
        except subprocess.TimeoutExpired:
            self.failures.append("server did not stop on SIGTERM")
        if srv.returncode not in (0, None):
            self.failures.append("server exit status %s (%s)" % (srv.returncode, out.name))
        if smtp.messages == 0:
            self.failures.append("no e-mail reached the SMTP sink")
        # The sandbox must have started completely: a syscall the outer
        # policy refuses shows up here as a warning (for example "dropping
        # capabilities failed: operation not permitted").
        out.flush()
        with open(out.name, encoding="utf-8", errors="replace") as f:
            sb = [json.loads(x) for x in f if x.startswith("{") and '"msg":"sandbox"' in x]
        if not sb:
            self.failures.append("no sandbox report in %s" % out.name)
        elif not self.qemu and ([w for w in sb[0].get("warnings") or [] if self.landlock or
                                 not w.startswith("landlock")] or not all(
                sb[0].get(k) for k in ("seccomp", "no_new_privs", "capabilities_dropped") +
                (("landlock",) if self.landlock else ()))):
            self.failures.append("sandbox incomplete: %s" % json.dumps(sb[0]))


def analyse(run, allow, enosys, denied, systemd):
    used_all, after = {}, set()
    numbers = syscall_numbers(run.arch)
    for trace, label in run.traces:
        if not os.path.exists(trace):
            continue
        seq = parse_trace(trace, run.qemu, numbers)
        if not run.qemu:
            # Start at the exec of the Plenum binary (strace -u and the
            # --enforce loader run first).
            start = [i for i, (n, line) in enumerate(seq) if line.startswith('execve("%s",' % run.bin)]
            seq = seq[start[0]:] if start else seq
        sandboxed = False
        for name, line in seq:
            used_all.setdefault(name, set()).add(label)
            if sandboxed:
                after.add(name)
            # The in-process filter is in force from the first successful
            # seccomp(SECCOMP_SET_MODE_FILTER, ...) of the serve command.
            # qemu-user cannot install it (ENOSYS): count from the attempt.
            if name == "seccomp" and (run.qemu or "SECCOMP_SET_MODE_FILTER" in line and
                                      "= 0" in line.rsplit(")", 1)[-1]):
                sandboxed = True
    problems = []
    for n in sorted(used_all):
        where = ", ".join(sorted(used_all[n]))
        if n in enosys:
            log("%s: %s used (answered with ENOSYS by design; callers fall back)" % (run.arch, n))
        elif n not in allow:
            problems.append("%s: %s is used (%s) but not allowed by the Kubernetes profile" % (run.arch, n, where))
        if n not in systemd and n not in enosys:
            problems.append("%s: %s is used (%s) but not allowed by the systemd unit" % (run.arch, n, where))
    for n in sorted(after & denied - enosys):
        problems.append("%s: %s is used after the in-process filter is installed, which denies it" % (run.arch, n))
    return used_all, after, problems


def record(summary):
    """Merges this run's syscalls into the committed record (a union per
    architecture, so runs with different databases add up)."""
    try:
        with open(OBSERVED, encoding="utf-8") as f:
            data = json.load(f)
    except FileNotFoundError:
        data = {}
    data["_comment"] = ("Syscalls Plenum was seen to make, recorded by scripts/seccomp-verify.py --record "
                        "(see docs/SECURITY.md#verifying-the-syscall-filters). 'sandboxed' are those made "
                        "after the in-process seccomp filter was installed. generate.py --check and "
                        "internal/harden tests require every one of them to be allowed.")
    for arch, v in summary.items():
        cur = data.setdefault(arch, {"all": [], "sandboxed": []})
        for k in ("all", "sandboxed"):
            # restart_syscall is the kernel's, not Plenum's (strace shows it
            # after a signal interrupted a sleep).
            cur[k] = sorted((set(cur[k]) | set(v[k])) - {"restart_syscall"})
    with open(OBSERVED, "w", encoding="utf-8") as f:
        f.write(json.dumps(data, indent=1, sort_keys=True) + "\n")
    log("recorded in", os.path.relpath(OBSERVED, ROOT))


def build(arch, out):
    env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH=arch)
    log("building", arch)
    subprocess.run(["go", "build", "-trimpath", "-o", out, "./cmd/plenum"], cwd=ROOT, env=env, check=True)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--arch", default=None, help="amd64, arm64 or all (default: this machine's)")
    ap.add_argument("--bin", help="use this binary instead of building one (single --arch only)")
    ap.add_argument("--postgres", help="PostgreSQL DSN to use instead of SQLite")
    ap.add_argument("--mysql", help="MySQL/MariaDB DSN to use instead of SQLite (user:pass@tcp(host:port)/db)")
    ap.add_argument("--redis", help="Redis URL: with --postgres or --mysql, also run in cluster mode")
    ap.add_argument("--nats", help="NATS URL: like --redis, with a NATS bus")
    ap.add_argument("--keep", help="directory to keep the traces and logs in")
    ap.add_argument("--enforce", nargs="?", const="kubernetes", choices=("kubernetes", "systemd"),
                    help="also enforce a policy on the traced commands: the Kubernetes profile (default) or the "
                         "systemd unit's filter (native architecture only; needs the libseccomp Python "
                         "bindings, e.g. apt install python3-seccomp)")
    ap.add_argument("--record", action="store_true",
                    help="add the syscalls seen to %s (checked by generate.py --check and the Go tests)"
                         % os.path.relpath(OBSERVED, ROOT))
    a = ap.parse_args()
    native = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(platform.machine(), "amd64")
    arches = ["amd64", "arm64"] if a.arch == "all" else [a.arch or native]
    for tool in ("go", "openssl"):
        if not shutil.which(tool) and not (tool == "go" and a.bin):
            log("needs", tool)
            return 2
    if a.enforce:
        if a.arch not in (None, native):
            log("--enforce works on the native architecture only")
            return 2
        a.enforce_python = seccomp_python()
        if not a.enforce_python:
            log("--enforce needs the libseccomp Python bindings (apt install python3-seccomp)")
            return 2
    allow, enosys = profile_sets()
    denied = in_process_denied()
    systemd = systemd_sets()
    base = a.keep or tempfile.mkdtemp(prefix="plenum-seccomp-")
    os.makedirs(base, exist_ok=True)
    os.chmod(base, 0o755)
    problems, summary = [], {}
    for arch in arches:
        work = os.path.join(base, arch)
        os.makedirs(work, exist_ok=True)
        binary = os.path.join(base, "plenum-" + arch)
        if a.bin:
            shutil.copyfile(a.bin, binary)  # readable by the unprivileged user
        else:
            build(arch, binary)
        os.chmod(binary, 0o755)
        run = Run(arch, work, binary, a)
        need = "qemu-aarch64" if run.qemu else "strace"
        if not shutil.which(need):
            log("needs", need, "to trace", arch)
            return 2
        log("tracing", arch, "with", need, "in", work)
        run.go()
        used, after, p = analyse(run, allow, enosys, denied, systemd)
        summary[arch] = {"all": sorted(used), "sandboxed": sorted(after)}
        problems += p + ["%s: scenario: %s" % (arch, f) for f in run.failures]
        log("%s: %d distinct syscalls" % (arch, len(used)))
    with open(os.path.join(base, "syscalls.json"), "w", encoding="utf-8") as f:
        json.dump(summary, f, indent=1)
    if a.record:
        record(summary)
    unused = sorted(allow - set().union(*[set(v["all"]) for v in summary.values()]))
    log("allowed by the profile but not seen in this run (%d): %s" % (len(unused), " ".join(unused)))
    log("syscall lists in", os.path.join(base, "syscalls.json"))
    for p in problems:
        print(p)
    if not a.keep:
        shutil.rmtree(base, ignore_errors=True)
    if problems:
        print("FAIL: %d problem(s)" % len(problems))
        return 1
    print("OK: every syscall made by %s is allowed" % ", ".join(arches))
    return 0


if __name__ == "__main__":
    sys.exit(main())
