#!/usr/bin/env python3
"""Verify the Go HTTP contract and access rules on a disposable site."""
import contextlib
from email import message_from_bytes
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import socketserver
import ssl
import json
import os
from pathlib import Path
import re
import runpy
import subprocess
import tempfile
import threading
from urllib.error import HTTPError
from urllib.request import Request

if not __debug__:
    raise RuntimeError("Python assertions must be enabled")

helpers = runpy.run_path(str(Path(__file__).resolve().parents[2]/"backend/scripts/verify-go-profile.py"))
ROOT, TEMP, http, wait, output, app, container = (
    helpers[k] for k in ("ROOT", "TEMP", "http", "wait", "output", "app", "container"))
os.environ.update(GOMAXPROCS="2", BOOKMARK_ICON_ALLOW_PRIVATE="false")


# Keep expected access independent of the Go permission table.
PUBLIC = (
    "GET /common/config/global",
    "PUT /user",
    "POST /user/login",
    "GET /user/authCode",
    "POST /user/resetPassword",
    "POST /user/oAuthLogin",
    "GET /baseInfo/verifyEmail",
    "GET /home/pin",
)
AUTHENTICATED = (
    "GET /user/loginStatus",
    "POST /user/pluginSession",
    "POST /user/logout",
    "GET /user/currentUserInfo",
    "POST /user/checkPassword",
    "POST /user/icon",
    "POST /baseInfo/password",
    "POST /baseInfo/username",
    "POST /baseInfo/email",
    "POST /baseInfo/updateSearchEngine",
    "GET /searchEngine/list",
    "POST /searchEngine/insert",
    "POST /searchEngine/edit",
    "POST /searchEngine/setChecked",
    "POST /searchEngine/delete",
    "PUT /feedback",
    "GET /announce/user",
    "POST /announce/user/read",
    "PUT /home/pin",
    "DELETE /home/pin",
    "GET /user/version",
    "GET /bookmark/currentUser",
    "GET /bookmark/currentUser/path",
    "GET /bookmark/currentUser/snapshot",
    "PUT /bookmark",
    "POST /bookmark/updateOne",
    "POST /bookmark/moveNode",
    "POST /bookmark/batchDelete",
    "POST /bookmark/uploadBookmarkFile",
    "POST /bookmark/visitNum",
    "GET /bookmark/user/popular",
    "POST /bookmark/updateCurrentUserIcon",
    "POST /bookmark/dealBadBookmark",
    "POST /bookmark/sync/merge",
    "POST /bookmark/sync/overwrite/preview",
    "POST /bookmark/sync/overwrite/confirm",
    "POST /bookmark/sync/overwrite/finalize",
    "GET /bookmark/sync/state",
    "POST /bookmark/sync/apply",
    "DELETE /bookmark/sync/unpair",
)
ADMIN = (
    "GET /user/manage/page",
    "GET /user/manage/detail",
    "PUT /user/manage",
    "POST /user/manage",
    "POST /user/manage/admin",
    "POST /user/manage/status",
    "POST /user/manage/resetPassword",
    "DELETE /user/manage",
    "POST /user/updateAllUserIcon",
    "POST /user/dealAllUserBookmark",
    "POST /bookmark/allPinyinCreate",
)


def routes():
    expected = PUBLIC + AUTHENTICATED + ADMIN
    assert len(expected) == len(set(expected)), "duplicate route in access expectations"
    # Account routes are dispatched separately from the main API switch.
    go = set()
    for source in ("internal/api/api.go", "internal/accounts/handler/handler.go"):
        go.update(re.findall(r'"((?:GET|POST|PUT|DELETE) /[^"]+)"', (ROOT/"backend"/source).read_text()))
    assert set(expected) == go, set(expected) ^ go
    return go, set(PUBLIC), set(ADMIN)


@contextlib.contextmanager
def observed(work, command, coverage):
    with app(work, command) as origin:
        with subprocess.Popen(["node", "scripts/integration/compatibility-coverage.mjs", origin],
                              stdout=subprocess.PIPE, text=True) as proxy:
            try:
                address = proxy.stdout.readline().strip()
                assert re.fullmatch(r"http://127\.0\.0\.1:\d+", address)
                yield address
            finally:
                proxy.terminate()
                records, _ = proxy.communicate(timeout=10)
            assert proxy.returncode == 0
            coverage.update(map(tuple, json.loads(records)))


def call(origin, resource, token="", body=None, code=1, message=None):
    method, route = resource.split()
    data = json.dumps(body).encode() if body is not None else None
    req = Request(origin + "/bookmark/api" + route, data,
                  {"Content-Type": "application/json", "jwt-token": token}, method=method)
    with http.open(req, timeout=10) as response:
        assert response.status == 200
        result = json.load(response)
    assert result == dict(code=code, message=message, data=result["data"] if code == 1 else None), (
        method, route.split("?")[0], result.get("code"), result.get("message"))
    return result["data"]


def upload_methods(origin):
    call(origin, "PUT /user", body=dict(username="Import", email="import@test.invalid", password="Sample_123"))
    token = call(origin, "POST /user/login", body=dict(str="Import", password="Sample_123"))

    def snapshot():
        return call(origin, "GET /bookmark/currentUser/snapshot", token)

    before = snapshot()
    for method in ["GET", "DELETE", "PATCH", "PUT", "POST"]:
        headers = {"jwt-token": token, "Content-Type": "multipart/form-data; boundary=fixture"}
        data = ('--fixture\r\nContent-Disposition: form-data; name="path"\r\n\r\n\r\n'
                '--fixture\r\nContent-Disposition: form-data; name="file"; filename="browser.html"\r\n'
                'Content-Type: text/html\r\n\r\n'
                f'<DL><DT><A HREF="https://example.invalid/{method}">{method}</A></DL>'
                '\r\n--fixture--\r\n').encode()
        req = Request(origin + "/bookmark/api/bookmark/uploadBookmarkFile", data, headers, method=method)
        if method == "POST":
            with http.open(req, timeout=10) as response:
                assert json.load(response) == dict(code=1, data=None, message=None)
            after = snapshot()
            assert after["version"] > before["version"]
            assert [n["name"] for n in after["treeData"][""]].count(method) == 1
            before = after
        else:
            try:
                http.open(req, timeout=10)
                raise AssertionError(method)
            except HTTPError as error:
                assert error.code == 404
            assert snapshot() == before
    assert len(before["treeData"][""]) == 1
    print("Multipart methods and snapshot readback passed", flush=True)


def verify_contract(origin, work, all_routes, public, admin):
    token = call(origin, "PUT /user", body=dict(username="Compare", email="compare@test.invalid", password="Sample_123"))
    for resource in sorted(all_routes - public):
        call(origin, resource, code=-1, message="您尚未登录")
    for resource in sorted(admin):
        call(origin, resource, token, code=-3, message="无权限访问")
    print("Go", len(all_routes), "routes,", len(public), "public,", len(admin), "admin", flush=True)
    env = dict(os.environ, BOOKMARK_TEST_ORIGIN=origin, BOOKMARK_TEST_TOKEN=token,
               BOOKMARK_TEST_ACCOUNTS=origin,
               BOOKMARK_TEST_MANAGEMENT=origin, INITIAL_ADMIN_PASSWORD="Admin_123")
    subprocess.run(["go", "test", "-C", "backend", "-count=1", "-run", "^TestLive(Accounts|Contract|Management)$", "./internal/api"],
                   check=True, env=env)
    upload_methods(origin)
    for script, flags in [("tree", []), ("extras", []), ("browser", []), ("browser", ["--roundtrip"])]:
        subprocess.run(["node", f"scripts/integration/verify-bookmark-{script}.mjs", origin, *flags], check=True)
    subprocess.run(["node", "scripts/integration/verify-sync-pairing.mjs", origin, "18",
                    work/"replay.json"], check=True)
    call(origin, "POST /bookmark/updateCurrentUserIcon", token, {})
    assert call(origin, "GET /bookmark/currentUser", token) == {}


@contextlib.contextmanager
def site(work):
    with container(5432, "--tmpfs", "/var/lib/postgresql", "-e", "POSTGRES_PASSWORD=local-only",
                   "postgres:18") as (cid, port):
        sql = ["docker", "exec", "-e", "PGPASSWORD=local-only", cid, "psql", "-h127.0.0.1", "-U", "postgres",
               "-Atq", "-v", "ON_ERROR_STOP=1", "-c"]
        os.environ.update(BOOKMARK_DATABASE_URL=f"postgres://postgres:local-only@127.0.0.1:{port}/postgres?sslmode=disable",
                          BOOKMARK_FILE_SAVE_PATH=str(work))
        command = [work/"bookmark"]
        output("go", "build", "-C", "backend", "-o", command[0], "./cmd/bookmark")
        wait(lambda: subprocess.run(sql+["SELECT 1"], capture_output=True).returncode == 0)
        yield command, sql


class Mail(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(10)
        self.wfile.write(b"220 localhost\r\n")
        while line := self.rfile.readline():
            action = line.split()[0]
            if action == b"EHLO":
                self.wfile.write(b"250-localhost\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n")
            elif action == b"STARTTLS":
                self.wfile.write(b"220 ready\r\n")
                self.connection = self.server.tls.wrap_socket(self.connection, server_side=True)
                self.rfile = self.connection.makefile("rb")
                self.wfile = self.connection.makefile("wb", buffering=0)
            elif action == b"AUTH":
                self.wfile.write(b"235 ok\r\n")
            elif action == b"DATA":
                self.wfile.write(b"354 ready\r\n")
                lines = []
                while chunk := self.rfile.readline():
                    if chunk == b".\r\n":
                        break
                    lines.append(chunk)
                self.server.messages.append(message_from_bytes(b"".join(lines)).get_payload(decode=True).decode())
                self.wfile.write(b"250 ok\r\n")
            elif action == b"QUIT":
                self.wfile.write(b"221 bye\r\n")
                break
            else:
                self.wfile.write(b"250 ok\r\n")


class OAuth(BaseHTTPRequestHandler):
    # Terminate CONNECT here. Never resolve the provider or forward requests.
    def do_CONNECT(self):
        assert self.path in ("github.com:443", "api.github.com:443")
        self.send_response_only(200)
        self.end_headers()
        with self.server.tls.wrap_socket(self.connection, server_side=True) as conn:
            OAuth(conn, self.client_address, self.server)

    def do_GET(self):
        if self.path.startswith("/login/oauth/access_token"):
            form = self.path + self.rfile.read(int(self.headers.get("Content-Length", 0))).decode()
            assert "code=fixture" in form
            body = dict(access_token="fixture")
        else:
            assert self.path == "/user" and self.headers["Authorization"] == "token fixture"
            body = dict(id=789, login="GithubUser", email="github@test.invalid")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(body).encode())

    do_POST = do_GET

    def log_message(self, *args):
        pass


def external(work, command, coverage):
    cert, key = work/"test.crt", work/"test.key"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                    "-keyout", key, "-out", cert, "-subj", "/CN=localhost",
                    "-addext", "subjectAltName=IP:127.0.0.1,DNS:github.com,DNS:api.github.com"],
                   check=True, stderr=subprocess.DEVNULL)
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert, key)
    with ThreadingHTTPServer(("127.0.0.1", 0), OAuth) as provider, socketserver.ThreadingTCPServer(("127.0.0.1", 0), Mail) as mail:
        mail.messages = []
        for server in (provider, mail):
            server.tls = tls
            threading.Thread(target=server.serve_forever, daemon=True).start()
        port = mail.server_address[1]
        os.environ.update(SSL_CERT_FILE=str(cert), PROXY_IP="127.0.0.1", PROXY_PORT=str(provider.server_port),
                          GITHUB_CLIENT_ID="testid", GITHUB_SECRET="local", SMTP_HOST="127.0.0.1",
                          SMTP_PORT=str(port), SMTP_USERNAME="from@test.invalid", SMTP_PASSWORD="local")
        with observed(work, command, coverage) as origin:
            config = call(origin, "GET /common/config/global")
            assert config["map"]["githubClientId"] == "testid"
            assert config["proxyExist"] is True
            for _ in range(2):
                oauth = call(origin, "POST /user/oAuthLogin", body=dict(type="github", code="fixture"))
                info = call(origin, "GET /user/currentUserInfo", oauth)
                assert info["githubId"] == "789" and info["noPassword"]
            token = call(origin, "PUT /user", body=dict(username="EmailTest", email="old@test.invalid", password="Sample_123"))
            address = "changed@test.invalid"
            call(origin, "POST /baseInfo/email", token, dict(oldPassword="Sample_123", email=address))
            secret = re.search(r"verifyEmail\?key=([a-f0-9]{32})", mail.messages.pop())[1]
            verify = "GET /baseInfo/verifyEmail?secret=" + secret
            call(origin, verify)
            call(origin, verify, code=0, message="验证链接已失效，请重新申请")
            assert call(origin, "GET /user/currentUserInfo", token)["email"] == address
            call(origin, "GET /user/authCode?email=" + address)
            code = re.match(r"\d{6}", mail.messages.pop())[0]
            reset = dict(email=address, authCode=code, password="Changed_123")
            call(origin, "POST /user/resetPassword", body=reset)
            call(origin, "POST /user/resetPassword", body=reset, code=-2, message="验证码错误")
            call(origin, "GET /user/loginStatus", token, code=-1, message="您尚未登录")
            call(origin, "POST /user/login", body=dict(str=address, password="Changed_123"))
            print("Local OAuth, email verification, reset and revocation passed", flush=True)
        for server in (provider, mail):
            server.shutdown()


def run():
    all_routes, public, admin = routes()
    coverage = set()
    with tempfile.TemporaryDirectory(dir=TEMP) as tmp, site(Path(tmp)) as (command, sql):
        work = Path(tmp)
        with observed(work, command, coverage) as origin:
            verify_contract(origin, work, all_routes, public, admin)
            output(*sql, "INSERT INTO global_config VALUES ('pluginVersion','old','')")
            (work/"files/private").write_text("private")
            (work/"files/public/escape").symlink_to("../private")
            output(*sql, helpers["fixture"])
            helpers["exercise"](origin, work)
            assert output(*sql, "SELECT count(*) FROM feedback") == "1"
        print("Profile, engines, notices and feedback passed", flush=True)
        external(work, command, coverage)
        required = {(r, 1) for r in all_routes} | {(r, -1) for r in all_routes - public} | {(r, -3) for r in admin}
        assert not required - coverage, sorted(required - coverage)
        print("Observed all successful routes and permission denials", flush=True)


if __name__ == "__main__":
    with helpers["HTTPServer"](("127.0.0.1", 0), helpers["Bing"]) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        os.environ["BOOKMARK_BING_HOST"] = f"http://127.0.0.1:{server.server_port}"
        run()
        server.shutdown()
