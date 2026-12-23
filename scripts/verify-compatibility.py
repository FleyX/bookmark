#!/usr/bin/env python3
"""Run common HTTP assertions against the Java jar and the Go server."""
import contextlib
from email import message_from_bytes
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import socketserver
import ssl
import time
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

helpers = runpy.run_path(str(Path(__file__).with_name("verify-go-profile.py")))
ROOT, TEMP, http, wait, output, app, container = (
    helpers[k] for k in ("ROOT", "TEMP", "http", "wait", "output", "app", "container"))
os.environ.update(GOMAXPROCS="2", BOOKMARK_ICON_ALLOW_PRIVATE="false",
                  JAVA_TOOL_OPTIONS=f"-Djava.io.tmpdir={TEMP} -XX:ActiveProcessorCount=2")


def routes():
    java = set()
    for source in BASE.glob("bookMarkService/**/src/main/java/**/*Controller.java"):
        mappings = re.findall(r'@(Get|Post|Put|Delete|Request)Mapping(?:\("([^"]*)"\))?', source.read_text())
        if not mappings:
            continue
        (_, prefix), *methods = mappings
        for verb, path in methods:
            if verb == "Request":
                assert path == "/uploadBookmarkFile"
                verb = "Post"  # multipart client
            java.add(verb.upper() + " " + prefix + ("/" + path.lstrip("/") if path else ""))
    # Account routes are dispatched separately from the main API switch.
    go = set()
    for source in ("internal/api/api.go", "internal/accounts/handler/handler.go"):
        go.update(re.findall(r'"((?:GET|POST|PUT|DELETE) /[^"]+)"', (ROOT/source).read_text()))
    assert java == go, java ^ go
    registry = (BASE/"bookMarkService/web/src/main/resources/permissions.yml").read_text()
    public, admin = [set(x.replace(":", " ") for x in re.findall(r'"([^"]+)"', group))
                     for group in registry.split("admin:")]
    assert public | admin <= java
    return java, public, admin


@contextlib.contextmanager
def observed(work, command, java, coverage):
    with app(work, command, java) as origin:
        with subprocess.Popen(["node", "scripts/compatibility-coverage.mjs", origin],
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


def upload_methods(origin, java):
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
        if java or method == "POST":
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
    assert len(before["treeData"][""]) == (5 if java else 1)
    print("Multipart methods and snapshot readback passed", flush=True)


def compare(origin, work, java):
    all_routes, public, admin = routes()
    token = call(origin, "PUT /user", body=dict(username="Compare", email="compare@test.invalid", password="Sample_123"))
    for resource in sorted(all_routes - public):
        call(origin, resource, code=-1, message="您尚未登录")
    for resource in sorted(admin):
        call(origin, resource, token, code=-3, message="无权限访问")
    print("Java" if java else "Go", len(all_routes), "routes,", len(public), "public,", len(admin), "admin", flush=True)
    env = dict(os.environ, BOOKMARK_TEST_ORIGIN=origin, BOOKMARK_TEST_TOKEN=token,
               BOOKMARK_TEST_JAVA=str(int(java)), BOOKMARK_TEST_ACCOUNTS=origin,
               BOOKMARK_TEST_MANAGEMENT=origin, INITIAL_ADMIN_PASSWORD="123456" if java else "Admin_123")
    subprocess.run(["go", "test", "-count=1", "-run", "^TestLive(Accounts|Contract|Management)$", "./internal/api"],
                   check=True, env=env)
    upload_methods(origin, java)
    args = ["--java"] if java else []
    for script, flags in [("tree", []), ("extras", []), ("browser", []), ("browser", ["--roundtrip"])]:
        subprocess.run(["node", f"scripts/verify-bookmark-{script}.mjs", origin, *args, *flags], check=True)
    subprocess.run(["node", "scripts/verify-sync-pairing.mjs", origin, "--java" if java else "18",
                    work/"replay.json"], check=True)
    call(origin, "POST /bookmark/updateCurrentUserIcon", token, {})
    assert call(origin, "GET /bookmark/currentUser", token) == {}


@contextlib.contextmanager
def site(work, java):
    with contextlib.ExitStack() as stack:
        def start(port, *args):
            return stack.enter_context(container(port, *args))
        if java:
            cid, port = start(3306, "--tmpfs", "/var/lib/mysql", "-e", "MYSQL_DATABASE=bookmark",
                              "-e", "MYSQL_ROOT_PASSWORD=local-only", "-e", "MYSQL_ROOT_HOST=%",
                              "mysql:8.0", "--lower-case-table-names=1")
            _, redis = start(6379, "redis:7-alpine")
            sql = ["docker", "exec", "-e", "MYSQL_PWD=local-only", cid, "mysql", "-h127.0.0.1", "-uroot",
                   "--default-character-set=utf8mb4", "-BN", "bookmark", "-e"]
            jar = next((BASE/"bookMarkService/web/target").glob("bookmark-web-*.jar"))
            command = ["java", "-jar", jar, "--server.address=127.0.0.1", "--server.port=0",
                       f"--spring.datasource.url=jdbc:mysql://127.0.0.1:{port}/bookmark?sslMode=DISABLED&allowPublicKeyRetrieval=true",
                       "--spring.datasource.password=local-only", f"--spring.data.redis.port={redis}",
                       "--spring.data.redis.host=127.0.0.1", "--bing.host="+os.environ["BOOKMARK_BING_HOST"],
                       "--urlIconAddress="+os.environ["BOOKMARK_BING_HOST"], f"--fileSavePath={work}/"]
        else:
            cid, port = start(5432, "--tmpfs", "/var/lib/postgresql", "-e", "POSTGRES_PASSWORD=local-only", "postgres:18")
            sql = ["docker", "exec", "-e", "PGPASSWORD=local-only", cid, "psql", "-h127.0.0.1", "-U", "postgres",
                   "-Atq", "-v", "ON_ERROR_STOP=1", "-c"]
            os.environ.update(BOOKMARK_DATABASE_URL=f"postgres://postgres:local-only@127.0.0.1:{port}/postgres?sslmode=disable",
                              BOOKMARK_FILE_SAVE_PATH=str(work))
            command = [work/"bookmark"]
            output("go", "build", "-o", command[0], "./cmd/bookmark")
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


def external(work, command, java, coverage):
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
        if java:
            output("keytool", "-importcert", "-noprompt", "-file", cert, "-keystore", work/"trust",
                   "-storepass", "changeit")
            (work/"hosts").write_text("127.0.0.1 localhost\n")
            command = ["java", f"-Djavax.net.ssl.trustStore={work}/trust", "-Djavax.net.ssl.trustStorePassword=changeit",
                       f"-Djdk.net.hosts.file={work}/hosts", *command[1:], "--spring.profiles.active=fixture",
                       "--proxy.ip=127.0.0.1", f"--proxy.port={provider.server_port}",
                       "--OAuth.github.clientId=testid", "--OAuth.github.secret=local",
                       "--spring.mail.host=127.0.0.1", f"--spring.mail.port={port}",
                       "--spring.mail.properties.mail.smtp.socketFactory.class=javax.net.DefaultSocketFactory",
                       "--spring.mail.username=from@test.invalid", "--spring.mail.password=local"]
        else:
            os.environ.update(SSL_CERT_FILE=str(cert), PROXY_IP="127.0.0.1", PROXY_PORT=str(provider.server_port),
                              GITHUB_CLIENT_ID="testid", GITHUB_SECRET="local", SMTP_HOST="127.0.0.1",
                              SMTP_PORT=str(port), SMTP_USERNAME="from@test.invalid", SMTP_PASSWORD="local")
        with observed(work, command, java, coverage) as origin:
            config = call(origin, "GET /common/config/global")
            assert config["map"]["githubClientId"] == "testid"
            assert config["proxyExist"] is (not java)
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
            if java:
                time.sleep(1)
            call(origin, "POST /user/login", body=dict(str=address, password="Changed_123"))
            print("Local OAuth, email verification, reset and revocation passed", flush=True)
        for server in (provider, mail):
            server.shutdown()


def run(java):
    coverage = set()
    with tempfile.TemporaryDirectory(dir=TEMP) as tmp, site(Path(tmp), java) as (command, sql):
        work = Path(tmp)
        with observed(work, command, java, coverage) as origin:
            compare(origin, work, java)
            if not java:
                output(*sql, "INSERT INTO global_config VALUES ('pluginVersion','old','')")
                (work/"files/private").write_text("private")
                (work/"files/public/escape").symlink_to("../private")
            output(*sql, helpers["fixture"])
            helpers["exercise"](origin, work, java=java)
            assert output(*sql, "SELECT count(*) FROM feedback") == "1"
        print("Profile, engines, notices and feedback passed", flush=True)
        external(work, command, java, coverage)
        all_routes, public, admin = routes()
        required = {(r, 1) for r in all_routes} | {(r, -1) for r in all_routes - public} | {(r, -3) for r in admin}
        assert not required - coverage, sorted(required - coverage)
        print("Observed all successful routes and permission denials", flush=True)
        return {(r, code) for r, code in coverage if r in all_routes}


if __name__ == "__main__":
    BASE = Path(subprocess.check_output(["bash", "scripts/java-baseline.sh"], text=True).strip())
    with helpers["HTTPServer"](("127.0.0.1", 0), helpers["Bing"]) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        os.environ["BOOKMARK_BING_HOST"] = f"http://127.0.0.1:{server.server_port}"
        legacy = run(True)
        current = run(False)
        assert legacy == current, ("Java only", sorted(legacy - current), "Go only", sorted(current - legacy))
        for route in sorted(routes()[0]):
            codes = sorted(code for resource, code in current if resource == route)
            print(route, codes)
        print("Java and Go method, path and business code sets match")
        server.shutdown()
