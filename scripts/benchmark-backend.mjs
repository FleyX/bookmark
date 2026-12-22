// Linux + Docker (local cgroup v2). Run from the checkout root via taskset.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync, realpathSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { request } from "node:http";
import { setTimeout as sleep } from "node:timers/promises";
import { createBookmarkSearchIndex, searchBookmarkIndex } from "../bookmark_front/src/util/BookmarkSearchUtil.js";

const image = process.argv[2];
// execFileSync errors otherwise include the command and container credentials.
function invoke(args, input) {
  try {
    return execFileSync("docker", args, { input, encoding: "utf8", stdio: ["pipe", "pipe", "pipe"] }).trim();
  } catch (err) {
    const message = String(err.stderr ?? "").replaceAll(password, "[redacted]");
    throw Error("docker " + args[0] + " failed: " + message.slice(0, 300));
  }
}
const docker = (...args) => invoke(args);
const read = (path) => readFileSync(path, "utf8");
const sum = (xs) => xs.reduce((a, b) => a + b, 0);
const emit = (data) => console.log(JSON.stringify(data));
// Docker with the containerd image store may include compressed blobs in .Size.
// Count only the actual uncompressed tar streams referenced by the image.
function imageSize() {
  const archive = execFileSync("docker", ["image", "save", image], { maxBuffer: 256 << 20 });
  const member = (name) => execFileSync("tar", ["-xO", name], { input: archive, maxBuffer: 256 << 20 });
  const manifest = JSON.parse(member("manifest.json"));
  assert.equal(manifest.length, 1);
  return sum(
    manifest[0].Layers.map((name) => {
      const blob = member(name);
      if (blob.readUInt16BE() === 0x1f8b) return gunzipSync(blob).length;
      assert.equal(blob.toString("ascii", 257, 262), "ustar", "unsupported layer compression");
      return blob.length;
    }),
  );
}
const containers = [];
const network = "bookmark-" + randomUUID();
const password = randomUUID();
function cleanup() {
  if (containers.length) docker("rm", "-f", "-v", ...containers.splice(0));
}
function run(cpus, ...args) {
  const id = docker("run", "-d", "--network", network, "--cpuset-cpus", cpus, "--memory", "2g", ...args);
  containers.push(id);
  return id;
}
function meter(id) {
  const pid = docker("inspect", "-f", "{{.State.Pid}}", id);
  const dir =
    "/sys/fs/cgroup" +
    read("/proc/" + pid + "/cgroup")
      .trim()
      .split("::")[1];
  return {
    cpu: () => Number(read(dir + "/cpu.stat").match(/usage_usec (\d+)/)[1]),
    memory: () => Number(read(dir + "/memory.current")),
    rss: () => Number(read("/proc/" + pid + "/status").match(/VmRSS:\s+(\d+)/)[1]) * 1024,
  };
}
async function wait(fn) {
  const deadline = performance.now() + 90000;
  for (;;) {
    try {
      return await fn();
    } catch (err) {
      if (performance.now() > deadline) throw err;
      await sleep(50);
    }
  }
}
// Pinning limits the competitors we start, not unrelated host load. Wait
// before warm-up, never discard or retry slow requests inside a sample.
async function quietHost() {
  const ticks = () => read("/proc/stat").split("\n")[0].trim().split(/\s+/).slice(1, 9).map(Number);
  return wait(async () => {
    const before = ticks();
    await sleep(500);
    const delta = ticks().map((n, i) => n - before[i]);
    const busy = 100 * (1 - delta[3] / sum(delta));
    assert.ok(busy < 12, "host busy, postpone benchmark");
    return busy;
  });
}
let port, token, elapsed;
async function api(path, body, method = body ? "POST" : "GET") {
  const payload = body && Buffer.from(JSON.stringify(body));
  const headers = { "Content-Type": "application/json", "jwt-token": token };
  if (payload) headers["Content-Length"] = payload.length;
  const start = performance.now();
  const raw = await new Promise((resolve, reject) => {
    const req = request({ host: "127.0.0.1", port, path: "/bookmark/api" + path, headers, method }, (res) => {
      const chunks = [];
      res.on("data", (chunk) => chunks.push(chunk));
      res.on("error", reject);
      res.on("end", () => {
        elapsed = performance.now() - start;
        if (res.statusCode !== 200) return reject(Error(path + " HTTP " + res.statusCode));
        resolve(chunks);
      });
    });
    req.setTimeout(60000, () => req.destroy(Error("request timeout")));
    req.on("error", reject).end(payload);
  });
  const result = JSON.parse(Buffer.concat(raw));
  assert.equal(result.code, 1, path + " " + result.message);
  return result.data;
}
const snapshot = () => api("/bookmark/currentUser/snapshot");
const sample = "Sample_123";
const legacy = "3d76f26cb32c81acc7893c90811f58b7f67b6510"; // accounts/credentials_test.go
const login = (str) => api("/user/login", { str, password: sample });

async function setup(java, size) {
  token = "";
  const db = java
    ? run(
        "2,3",
        "--network-alias",
        "db",
        "--tmpfs",
        "/var/lib/mysql",
        "-e",
        "MYSQL_DATABASE=bookmark",
        "-e",
        "MYSQL_ROOT_HOST=%",
        "-e",
        "MYSQL_ROOT_PASSWORD=" + password,
        "mysql:8.0",
        "--lower-case-table-names=1",
      )
    : run(
        "2,3",
        "--network-alias",
        "db",
        "--tmpfs",
        "/var/lib/postgresql",
        "-e",
        "POSTGRES_DB=bookmark",
        "-e",
        "POSTGRES_PASSWORD=" + password,
        "postgres:18",
      );
  const redis = java && run("2,3", "--network-alias", "redis", "redis:7-alpine");
  const sql = (query) =>
    invoke(
      [
        "exec",
        "-i",
        ...(java
          ? ["-e", "MYSQL_PWD=" + password, db, "mysql", "--default-character-set=utf8mb4", "-h127.0.0.1", "-uroot", "-Ns", "bookmark"]
          : ["-e", "PGPASSWORD=" + password, db, "psql", "-h127.0.0.1", "-U", "postgres", "-Atq", "-v", "ON_ERROR_STOP=1", "bookmark"]),
      ],
      query,
    );
  await wait(() => assert.equal(sql("SELECT 1;"), "1"));
  const app = run(
    "0,1",
    "-p",
    "127.0.0.1::8080",
    "-e",
    "JWT_SECRET=" + password,
    "-e",
    "INITIAL_ADMIN_PASSWORD=Admin_123",
    "-e",
    "BOOKMARK_HOST=http://127.0.0.1",
    ...(java
      ? [
          "-v",
          realpathSync(baseline + "/bookMarkService/web/target/bookmark-web-1.0-SNAPSHOT.jar") + ":/app.jar:ro",
          "-e",
          "SPRING_DATASOURCE_PASSWORD=" + password,
          "eclipse-temurin:25-jre",
          "java",
          "-jar",
          "/app.jar",
          "--server.port=8080",
          "--fileSavePath=/opt/files/",
          "--spring.data.redis.host=redis",
          "--spring.datasource.url=jdbc:mysql://db:3306/bookmark?sslMode=DISABLED&allowPublicKeyRetrieval=true&serverTimezone=UTC",
          "--mybatis-plus.configuration.log-impl=org.apache.ibatis.logging.nologging.NoLoggingImpl",
          "--urlIconAddress=http://127.0.0.1:0",
          "--bing.host=http://127.0.0.1:0",
        ]
      : [
          "-e",
          "BOOKMARK_BING_HOST=",
          "-e",
          "BOOKMARK_DATABASE_URL=postgres://postgres:" + password + "@db/bookmark?sslmode=disable",
          image,
        ]),
  );
  const ready = async () => {
    port = Number(docker("port", app, "8080/tcp").split(":")[1]);
    await wait(() => api("/common/config/global"));
  };
  await ready();
  if (!java && size === 1000) {
    docker("stop", app);
    assert.equal(sql("SELECT 1;"), "1");
    await quietHost();
    const start = performance.now();
    docker("start", app);
    await ready();
    const startupMs = performance.now() - start;
    const proc = meter(app);
    const rss = [];
    for (let i = 0; i < 30; i++) {
      await sleep(1000);
      rss.push(proc.rss());
    }
    emit({ startupMs, rss, imageID: docker("image", "inspect", "-f", "{{.Id}}", image), bytes: imageSize() });
  }
  if (java) assert.equal(sql("SELECT version FROM flyway_schema_history WHERE success=1 ORDER BY installed_rank DESC LIMIT 1;"), "33");
  await api("/user", { username: "PerfUser", email: "bench@example.invalid", password: sample }, "PUT");
  if (!java) sql("UPDATE users SET password='" + legacy + "' WHERE username='PerfUser';");
  const table = java ? "user" : "users";
  assert.ok(sql("SELECT password FROM " + table + " WHERE username='PerfUser';") === legacy, "unexpected credential format");
  const owner = Number(sql("SELECT " + (java ? "userId" : "user_id") + " FROM " + table + " WHERE username='PerfUser';"));
  assert.ok(owner > 0);
  const columns = java
    ? "bookmarkId,userId,path,type,name,url,icon,sort,searchKey,addTime,createTime"
    : "bookmark_id,user_id,path,type,name,url,icon,sort,search_key,add_time,create_time";
  const rows = [];
  for (let root = 1; root <= size / 1000; root++) {
    rows.push(`(${root},${owner},'',1,'Folder${root}','','',${root},'folder${root}',1700000000000,1700000000000)`);
    for (let i = 1; i <= 1000; i++) {
      const id = 1000 * root + i;
      const url = "https://example.invalid/" + id;
      rows.push(
        `(${id},${owner},'.${root}',0,'学习资料${id}','${url}','/favicon.ico',${i},'学习资料${id}||xuexiziliao${id}||xxzl${String(id)[0]}||${url}',1700000000000,1700000000000)`,
      );
    }
  }
  while (rows.length) sql("INSERT INTO bookmark(" + columns + ") VALUES " + rows.splice(0, 1000).join(",") + ";");
  sql(
    java
      ? "ANALYZE TABLE bookmark;"
      : "SELECT setval(pg_get_serial_sequence('bookmark','bookmark_id'),max(bookmark_id)) FROM bookmark; ANALYZE bookmark;",
  );
  return { app: meter(app), db: meter(db), ...(redis && { redis: meter(redis) }) };
}

async function bench(engine, size) {
  const java = engine === "java";
  const meters = await setup(java, size);
  const sampleMeters = (fn) => Object.fromEntries(Object.entries(meters).map(([name, meter]) => [name, fn(meter)]));
  async function measure(op, fn, warm = 10, count = 50) {
    const hostBusy = await quietHost();
    for (let i = 0; i < warm; i++) await fn(i);
    const cpu = sampleMeters((m) => m.cpu());
    const memory = sampleMeters((m) => m.memory());
    const times = [];
    const start = performance.now();
    for (let i = 0; i < count; i++) {
      await fn(i);
      times.push(elapsed);
    }
    const wall = performance.now() - start;
    const resources = {};
    for (const [name, m] of Object.entries(meters)) {
      resources[name] = { cpu: (m.cpu() - cpu[name]) / wall / 10, bytes: m.memory(), before: memory[name], rss: m.rss() };
    }
    const sorted = times.toSorted((a, b) => a - b);
    const q = (p) => sorted[Math.ceil(count * p) - 1];
    emit({ engine, size, op, hostBusy, warm, count, p50: q(0.5), p95: q(0.95), rps: (count * 1000) / sum(times), wall, resources, times });
    console.error(engine, size, op, q(0.5).toFixed(2), q(0.95).toFixed(2), ((count * 1000) / sum(times)).toFixed(1));
  }
  await measure("login", async () => {
    const key = await login("PerfUser");
    assert.ok(key);
    token = key;
  });
  const roots = size / 1000;
  await measure(
    "snapshot",
    async () => {
      const { treeData } = await snapshot();
      assert.equal(treeData[""].length, roots);
      for (let i = 1; i <= roots; i++) assert.equal(treeData["." + i].length, 1000);
    },
    5,
    20,
  );
  const index = createBookmarkSearchIndex((await snapshot()).treeData);
  assert.equal(index.length, size);
  const last = size + 1000;
  const query = "folder" + roots + " xxzl example.invalid/" + last;
  await measure(
    "search",
    () => {
      const start = performance.now();
      const hits = searchBookmarkIndex(index, query);
      elapsed = performance.now() - start;
      assert.equal(hits[0]?.bookmarkId, last);
    },
    10,
    100,
  );
  const added = [];
  await measure("add", async () => {
    const n = await api("/bookmark", { type: 0, path: ".1", name: "新增" + added.length, url: "about:blank#" + added.length }, "PUT");
    assert.ok(n.bookmarkId > last);
    added.push(n.bookmarkId);
  });
  await measure("edit", async (i) => {
    const name = "项目标题" + i;
    const n = await api("/bookmark/updateOne?detail=true", { bookmarkId: last, type: 0, name, url: null });
    assert.equal(n.name, name);
  });
  const path = "." + roots;
  await measure("move", async (i) => {
    await api("/bookmark/moveNode", { bookmarkId: last, sourcePath: i % 2 ? "" : path, targetPath: i % 2 ? path : "", sort: -1 });
  });
  const edited = (await snapshot()).treeData;
  assert.equal(edited[path].at(-1).bookmarkId, last);
  assert.equal(edited[".1"].filter((n) => added.includes(n.bookmarkId)).length, added.length);
  const updated = createBookmarkSearchIndex(edited);
  for (const word of ["项目标题49", "xiangmubiaoti49", "xmbt"]) assert.equal(searchBookmarkIndex(updated, word)[0]?.bookmarkId, last);
  await api("/bookmark/batchDelete", { pathList: [], bookmarkIdList: added });
  const pairs = [];
  const profileUuid = randomUUID();
  const state = (pair) => api("/bookmark/sync/state?" + new URLSearchParams(pair));
  const apply = (body) => api("/bookmark/sync/apply", body);
  for (let root = 1; root <= roots; root++) {
    const pair = { pairId: randomUUID(), profileUuid };
    await api("/bookmark/sync/merge", { ...pair, appRootBookmarkId: root, chromeRootId: String(root), chromeTree: [] });
    const { revision, tree } = await state(pair);
    assert.equal(tree.length, 1000);
    tree.forEach((n, i) => {
      assert.equal(n.appId, root * 1000 + i + 1);
      n.chromeId = String(n.appId);
    });
    const bound = await apply({ ...pair, tree, revision, operationId: randomUUID() });
    pairs.push({ pair, current: bound });
  }
  await measure("state", async (i) => {
    const p = pairs[i % roots];
    const current = await state(p.pair);
    assert.equal(current.revision, p.current.revision);
    assert.deepEqual(current.tree, p.current.tree);
  });
  let serial = 0;
  await measure("apply", async (i) => {
    const p = pairs[i % roots];
    const { tree, revision } = p.current;
    tree[0].title = "同步" + ++serial;
    p.body = { ...p.pair, tree, revision, operationId: randomUUID() };
    p.current = await apply(p.body);
    assert.equal(p.current.replayed, false);
    assert.notEqual(p.current.revision, revision);
    assert.deepEqual(p.current.tree, tree);
  });
  const after = await snapshot();
  for (const [i, p] of pairs.entries()) {
    assert.deepEqual((await state(p.pair)).tree, p.current.tree);
    assert.deepEqual(await apply(p.body), { ...p.current, replayed: true });
    assert.equal(after.treeData["." + (i + 1)][0].name, p.current.tree[0].title);
  }
  assert.equal((await snapshot()).version, after.version);
  if (!java) {
    token = "";
    await api("/user", { username: "NewUser", email: "new@example.invalid", password: sample }, "PUT");
    await measure("pbkdf2", async () => assert.ok(await login("NewUser")), 5, 20);
  }
}

assert.ok(image);
docker("network", "create", network);
process.on("exit", () => {
  cleanup();
  docker("network", "rm", network);
});
process.on("SIGINT", () => process.exit(130));
process.on("SIGTERM", () => process.exit(143));
const engines = process.argv.length > 3 ? process.argv.slice(3) : ["go"];
const baseline = engines.includes("java") && execFileSync("bash", ["scripts/java-baseline.sh"], { encoding: "utf8" }).trim();
for (const engine of engines) {
  assert.ok(["java", "go"].includes(engine));
  for (const size of [1000, 10000, 50000]) {
    await bench(engine, size);
    cleanup();
  }
}
