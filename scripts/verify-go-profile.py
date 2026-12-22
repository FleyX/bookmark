#!/usr/bin/env python3
"""Compare the Java 1.6.0 jar and Go with disposable loopback services."""
from concurrent.futures import ThreadPoolExecutor
import contextlib
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
TEMP = ROOT / ".scratch/temp"
TEMP.mkdir(parents=True, exist_ok=True)
os.chdir(ROOT)
os.environ.update(TMPDIR=str(TEMP), GOTMPDIR=str(TEMP), JAVA_TOOL_OPTIONS=f"-Djava.io.tmpdir={TEMP}",
                  JWT_SECRET="profile-test-only", INITIAL_ADMIN_PASSWORD="Admin_123",
                  BOOKMARK_LISTEN="127.0.0.1:0", BOOKMARK_HOST="http://127.0.0.1")
for key in list(os.environ):
    if key.startswith(("GITHUB_", "PROXY_", "SMTP_", "SPRING_", "BOOKMARK_TEST_")):
        del os.environ[key]
http = urllib.request.build_opener(urllib.request.ProxyHandler({}))


class Bing(BaseHTTPRequestHandler):
    def do_GET(self):
        data = {"/HPImageArchive.aspx?format=js&idx=0&n=1": b'{"images":[{"url":"/today.jpg"}]}',
                "/today.jpg": b"test-background"}.get(self.path)
        self.send_response(200 if data else 404)
        self.end_headers()
        if data:
            self.wfile.write(data)

    def log_message(self, *args):
        pass


def output(*args):
    return subprocess.check_output(args, text=True).strip()


@contextlib.contextmanager
def container(port, *args):
    cid = output("docker", "run", "--rm", "-d", "-p", f"127.0.0.1::{port}", *args)
    try:
        yield cid, output("docker", "port", cid, f"{port}/tcp").split(":")[1]
    finally:
        output("docker", "rm", "-f", cid)


def wait(check):
    for _ in range(300):
        if check():
            return
        time.sleep(.1)
    raise TimeoutError("隔离服务未就绪")


@contextlib.contextmanager
def app(work, command, java=False):
    log = work / "server.log"
    with log.open("w") as stream:
        proc = subprocess.Popen(command, cwd=work, stdout=stream, stderr=subprocess.STDOUT)
        try:
            def started():
                if proc.poll() is not None:
                    raise RuntimeError("服务启动失败")
                pattern = r"Tomcat started on port (\d+)" if java else r"已监听 http://127.0.0.1:(\d+)"
                return re.search(pattern, log.read_text())
            wait(started)
            yield "http://127.0.0.1:" + started()[1]
        except RuntimeError:
            print(log.read_text()[-1400:])
            raise
        finally:
            proc.terminate()
            try:
                proc.wait(15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


def exercise(origin, work, java=False, restart=False):
    def call(route, token="", body=None, code=1, msg=None, method=None, upload=None):
        headers = {"jwt-token": token, "Content-Type": "application/json"}
        data = None if body is None else json.dumps(body).encode()
        if upload:
            name, content = upload
            headers["Content-Type"] = "multipart/form-data; boundary=fixture"
            data = (f'--fixture\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\n'
                    'Content-Type: image/png\r\n\r\n').encode() + content + b"\r\n--fixture--\r\n"
        req = urllib.request.Request(origin + "/bookmark/api" + route, data, headers, method=method)
        with http.open(req, timeout=10) as res:
            result = json.load(res)
        assert set(result) == {"code", "message", "data"}
        assert (result["code"], result["message"]) == (code, msg), (route, result["code"], result["message"])
        if code != 1:
            assert result["data"] is None
        return result["data"]

    cfg = call("/common/config/global")
    version = json.loads((ROOT / "bookmark_front/public/static/version.json").read_text())
    assert cfg == {"proxyExist": False, "bingImgSrc": "/files/public/bing.jpg",
                   "map": {"pluginVersion": version["pluginVersion"], "githubClientId": "", "site": "本站"}}
    login = {"str": "Renamed", "password": "Sample_123"}
    profile = "/user/currentUserInfo"
    engines = "/searchEngine/list"
    unread = "/announce/user?status=0"
    read = "/announce/user?status=1"
    if not restart:
        def register(name):
            return call("/user", body={"username": name, "email": name+"@test.invalid",
                                       "password": login["password"]}, method="PUT")
        a, b = register("profileA"), register("profileB")
        first, second = call(profile, a), call(profile, b)
        for route in [engines, profile, unread]:
            call(route, code=-1, msg="您尚未登录")
        for route in ["/user/icon", "/baseInfo/username", "/feedback"]:
            call(route, code=-1, msg="您尚未登录", method="PUT" if route == "/feedback" else "POST")
        rename = "/baseInfo/username"
        call(rename, a, {}, -2, "不能为空")
        call(rename, a, {"username": "invalid_id"}, -2, "用户名为1-10位的数字或字母组合")
        call(rename, a, {"username": "PROFILEB"}, 0, "用户名已经被注册")
        assert call(rename, a, {"username": login["str"], "userId": second["userId"]}) is None
        call("/baseInfo/email", a, {"oldPassword": login["password"], "email": second["email"]}, 0, "邮箱已经被注册")
        for name, content, msg in [("bad.svg", b"x", "请选择有效的头像图片"), ("a.jpg", b"", "请选择有效的头像图片"),
                                   ("big.png", bytes(204801), "文件大小超过限制")]:
            call("/user/icon", a, code=-2, msg=msg, upload=(name, content))
        icon = call("/user/icon", a, upload=("../a.PNG", bytes(204800)))
        assert re.fullmatch(r"/files/public/icon/%d\.\d{13}\.PNG" % first["userId"], icon)
        assert call(profile, a)["icon"] == icon
        assert call(profile, b)["username"] == "profileB" and call(profile, b)["icon"] == second["icon"]
        initial = call(engines, a)
        assert [e["checked"] for e in initial] == [1, 0, 0]
        assert all(type(e["checked"]) is int for e in initial)
        template = dict(name="自定义", url="https://example.invalid/q=%s", icon="icon-custom",
                        id=initial[0]["id"], userId=second["userId"], checked=1)
        for url, msg in [("", "请填写完整"), ("https://example.invalid", "路径中必须包含%s"),
                         ("file:///%s", "请填写有效的网页搜索地址"), ("x"*501, "名称、图标最多20个字符，路径最多500个字符")]:
            call("/searchEngine/insert", a, dict(template, url=url), 0, msg)
        call("/searchEngine/insert", a, template)
        custom = call(engines, a)[-1]
        assert custom["id"] != template["id"] and custom == dict(template, id=custom["id"], userId=first["userId"], checked=0)
        for action in ("delete", "edit", "setChecked"):
            call("/searchEngine/"+action, b, custom, 0, "搜索引擎不存在或已删除")
        call("/searchEngine/delete", a, {}, 0, "服务器异常")
        call("/searchEngine/setChecked", a, {}, 0, "搜索引擎不存在或已删除")
        with ThreadPoolExecutor(max_workers=4) as pool:
            list(pool.map(lambda e: call("/searchEngine/setChecked", a, e), initial + [custom]))
        assert sum(e["checked"] for e in call(engines, a)) == 1
        call("/searchEngine/setChecked", a, custom)
        call("/searchEngine/edit", a, dict(custom, name="修改", userId=second["userId"]))
        call("/searchEngine/delete", a, custom, 0, "默认搜索引擎无法删除")
        call("/baseInfo/updateSearchEngine", a, {"defaultSearchEngine": "bad"}, 0, "搜索引擎不存在")
        call("/baseInfo/updateSearchEngine", a, {"defaultSearchEngine": "bing"})
        call("/searchEngine/delete", a, initial[2])
        assert [e["checked"] for e in call(engines, b)] == [1, 0, 0]
        call("/feedback", a, {}, -2, "内容不能为空", "PUT")
        call("/feedback", a, {"type": "invalid", "content": "x"}, 0, "服务器异常", "PUT")
        call("/feedback", a, {"type": "bug", "content": "反馈", "userId": second["userId"]}, method="PUT")
        call("/announce/user", a, code=0, msg="服务器异常")
        call("/announce/user/read?notifyAnnounceId=x", a, {}, 0, "服务器异常")
        notice = [{"notifyAnnounceId": 1, "title": "有效", "content": None, "readDate": "0"}]
        assert call(unread, a) == call(unread, b) == notice
        call("/announce/user/read?notifyAnnounceId=1", a, {})
        assert call(unread, b) == notice
        call("/user/logout", a, {})
    token = call("/user/login", body=login)
    info = call(profile, token)
    assert info["username"] == login["str"] and info["noPassword"] is False
    assert [(e["name"], e["checked"]) for e in call(engines, token)] == [("百度", 0), ("必应", 1), ("修改", 0)]
    history = call(read, token)
    assert call(unread, token) == [] and len(history) == 1 and re.fullmatch(r"\d{13}", history[0]["readDate"])
    if not java:
        assert info["password"] == ""
        assert http.open(origin + info["icon"]).read() == bytes(204800)
        wait(lambda: (work / "files/public/bing.jpg").exists())
        assert http.open(origin + cfg["bingImgSrc"]).read() == b"test-background"
        for route in ("/files/public/icon/", "/files/private", "/files/public/escape"):
            try:
                http.open(origin + route)
                raise AssertionError(route)
            except urllib.error.HTTPError as err:
                assert err.code == 404


fixture = """INSERT INTO global_config VALUES ('site','本站','test');
UPDATE global_config SET value='old' WHERE code='pluginVersion';
INSERT INTO notify_announce VALUES (1,1,'有效',NULL,1,1,4102444800000),
(2,1,'过期','',1,1,2),(3,1,'未来','',1,4102444800000,4202444800000);"""


def java_site(work):
    with container(3306, "--tmpfs", "/var/lib/mysql", "-e", "MYSQL_DATABASE=bookmark", "-e",
                   "MYSQL_ROOT_PASSWORD=local-only", "-e", "MYSQL_ROOT_HOST=%", "mysql:8.0",
                   "--lower-case-table-names=1") as (mysql, port), container(6379, "redis:7-alpine") as (_, redis):
        cmd = ["docker", "exec", "-e", "MYSQL_PWD=local-only", mysql, "mysql", "-h127.0.0.1", "-uroot",
               "--default-character-set=utf8mb4", "-BN", "bookmark", "-e"]
        wait(lambda: subprocess.run(cmd+["SELECT 1"], capture_output=True).returncode == 0)
        jar = next((BASE/"bookMarkService/web/target").glob("bookmark-web-*.jar"))
        with app(work, ["java", "-jar", jar, "--server.address=127.0.0.1", "--server.port=0",
                        f"--spring.datasource.url=jdbc:mysql://127.0.0.1:{port}/bookmark?sslMode=DISABLED&allowPublicKeyRetrieval=true",
                        "--spring.datasource.password=local-only", f"--spring.data.redis.port={redis}",
                        "--spring.data.redis.host=127.0.0.1", "--bing.host="+os.environ["BOOKMARK_BING_HOST"]], True) as origin:
            output(*cmd, fixture)
            exercise(origin, work, java=True)
            assert output(*cmd, "SELECT username FROM feedback JOIN user USING(userId)") == "Renamed"
            print("Java 1.6.0 OK", flush=True)


def go_site(work, image):
    volume = "/var/lib/postgresql" if image == "18" else "/var/lib/postgresql/data"
    with container(5432, "--tmpfs", volume, "-e", "POSTGRES_DB=bookmark", "-e", "POSTGRES_PASSWORD=local-only",
                   "postgres:"+image) as (pg, port):
        os.environ.update(BOOKMARK_DATABASE_URL=f"postgres://postgres:local-only@127.0.0.1:{port}/bookmark?sslmode=disable",
                          BOOKMARK_FILE_SAVE_PATH=str(work))
        wait(lambda: subprocess.run(["docker", "exec", pg, "pg_isready", "-h127.0.0.1", "-U", "postgres"], capture_output=True).returncode == 0)
        def sql(query):
            return output("docker", "exec", pg, "psql", "-U", "postgres", "-d", "bookmark", "-Atq", "-v", "ON_ERROR_STOP=1", "-c", query)
        with app(work, [binary]) as origin:
            sql("INSERT INTO global_config VALUES ('pluginVersion','old','');" + fixture)
            (work/"files/private").write_text("private")
            (work/"files/public/escape").symlink_to("../private")
            exercise(origin, work)
            sql("UPDATE users SET last_active_time='2000-01-01'")
        assert sql("SELECT username FROM feedback JOIN users USING(user_id) WHERE last_active_time>'2001-01-01'") == "Renamed"
        sql("UPDATE notify_announce SET end_date=2 WHERE notify_announce_id=1")
        with app(work, [binary]) as origin:
            exercise(origin, work, restart=True)
        sql("DELETE FROM users WHERE username='Renamed'")
        assert sql("SELECT count(*) FROM feedback WHERE user_id IS NULL") == "1"
        assert sql("SELECT count(*) FROM user_notify_announce") == "3"
        print("Go PostgreSQL", image, "OK", flush=True)


if __name__ == "__main__":
    BASE = Path(subprocess.check_output(["bash", "scripts/java-baseline.sh"], text=True).strip())
    with tempfile.TemporaryDirectory(dir=TEMP) as tmp, HTTPServer(("127.0.0.1", 0), Bing) as bing_server:
        threading.Thread(target=bing_server.serve_forever, daemon=True).start()
        os.environ["BOOKMARK_BING_HOST"] = f"http://127.0.0.1:{bing_server.server_port}"
        binary = Path(tmp)/"bookmark"
        output("go", "build", "-o", binary, "./cmd/bookmark")
        for backend in ("java", "16-alpine", "17-alpine", "18"):
            work = Path(tmp)/backend
            work.mkdir()
            if backend == "java":
                java_site(work)
            else:
                go_site(work, backend)
        bing_server.shutdown()
