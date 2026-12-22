// node --test scripts/release.test.mjs。使用真实 regctl 操作临时 OCI 目录，GitHub 和外部仓库均由本地命令替身接管。
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import test from "node:test";

const sha = "a".repeat(40);
const notes = "## 变更摘要\n- 书签同步 $(false)\n\n## 升级注意事项\n请先备份。";
const script = resolve("scripts/release.mjs");

function fixture(t) {
  mkdirSync(".scratch/temp", { recursive: true });
  const cwd = mkdtempSync(resolve(".scratch/temp/test-release-"));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const write = (file, content) => writeFileSync(resolve(cwd, file), content, { mode: 0o700 });
  const read = file => readFileSync(resolve(cwd, file), "utf8");
  const env = {
    PATH: `${cwd}:${process.env.PATH}`, TMPDIR: cwd, HOME: cwd,
    REGCTL: execFileSync("which", ["regctl"], { encoding: "utf8" }).trim(),
    GITHUB_ACTIONS: "true", GITHUB_SHA: sha, GITHUB_REF: "refs/tags/v1.9.0", GITHUB_REPOSITORY: "example/bookmark"
  };
  mkdirSync(resolve(cwd, "bookmark_front/public/static"), { recursive: true });
  mkdirSync(resolve(cwd, "docs/releases"), { recursive: true });
  write("bookmark_front/public/static/version.json", '{"appVersion":"1.9.0"}');
  write("docs/releases/v1.9.0.md", notes + "\n");
  write("registry-mock.mjs", `import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
globalThis.fetch = async (input, { headers }) => {
  const url = new URL(input);
  const ghcr = url.host === "ghcr.io";
  const dir = ghcr ? "ghcr" : "acr";
  const name = ghcr ? "fleyx/bookmark" : "az3/bookmark";
  if (url.pathname === "/token") {
    assert.equal(url.searchParams.get("scope"), "repository:" + name + ":pull");
    assert.equal(url.searchParams.get("service"), url.host);
    return Response.json(ghcr ? { token: dir } : { access_token: dir });
  }
  assert.ok(url.pathname.startsWith("/v2/" + name + "/"));
  if (!headers.Authorization) return new Response(null, { status: 401, headers: {
    "www-authenticate": 'Bearer realm="' + url.origin + '/token",service="' + url.host + '"'
  } });
  assert.equal(headers.Authorization, "Bearer " + dir);
  const ref = url.pathname.split("/").at(-1);
  if (ref === "latest" && process.env.STALE) return new Response("{}");
  if (process.env.PRIVATE) return new Response(null, { status: 403 });
  assert.ok(["1.9.0", "latest"].includes(ref) && url.pathname.includes("/manifests/"));
  const index = JSON.parse(readFileSync(dir + "/index.json"));
  const digest = index.manifests.find(m => m.annotations["org.opencontainers.image.ref.name"] === ref).digest;
  return new Response(readFileSync(dir + "/blobs/sha256/" + digest.slice(7)));
};`);
  write("git", `#!/bin/bash
case "$1" in
    rev-parse) echo "$GITHUB_SHA" ;;
    show) cat "\${2#*:}" ;;
    *) exit 1 ;;
esac`);
  write("gh", `#!/bin/bash
case "$2" in
    */git/ref/tags/*) printf '{"object":{"type":"commit","sha":"%s"}}' "\${REMOTE_SHA:-$GITHUB_SHA}" ;;
    */releases\\?*)
        if [[ -f release ]]; then printf '[[%s]]' "$(cat release)"; else echo '[[]]'; fi ;;
    */releases)
        [[ ! -f release && -z "$FAIL_RELEASE" ]] || exit 1
        cat > release
        cat release ;;
    *) exit 1 ;;
esac`);
  write("docker", `#!/bin/bash
set -e
[[ "$1 $2" == 'buildx build' ]]
[[ " $* " == *" --platform linux/amd64,linux/arm64 --provenance=false "* ]]
[[ "$*" == *" -f Dockerfile $PWD/.scratch/temp/site-image" ]]
[[ " $* " == *" --label org.opencontainers.image.source=https://github.com/$GITHUB_REPOSITORY "* ]]
cp -r fixture .scratch/temp/image`);
  write("regctl", `#!/bin/bash
set -e
map_ref() {
    case "$1" in
        ghcr.io/fleyx/bookmark[:@]*) echo "ocidir://$PWD/ghcr\${1#*bookmark}" ;;
        registry.cn-hangzhou.aliyuncs.com/az3/bookmark[:@]*) echo "ocidir://$PWD/acr\${1#*bookmark}" ;;
        ocidir://"$PWD"/*) echo "$1" ;;
        *) exit 1 ;;
    esac
}
src=$(map_ref "$3")
case "$1 $2" in
    'manifest get')
        if [[ -n "$FAIL_LOOKUP" && $src == */acr:* ]]; then echo 'http 503' >&2; exit 1; fi
        "$REGCTL" manifest get "$src" --format raw-body 2>err || {
            if grep -Eq 'not found|no such file' err; then
                echo "failed to get manifest $3: request failed: not found [http 404]:" '{"errors":[{"code":"MANIFEST_UNKNOWN"}]}' >&2
            else cat err >&2; fi
            exit 1
        } ;;
    'image inspect') "$REGCTL" image inspect "$src" ;;
    'image copy')
        dst=$(map_ref "$4")
        if [[ $dst == */acr:* && -n "$FAIL_ACR" ]]; then exit 1; fi
        if [[ $dst == */acr:latest && -n "$FAIL_LATEST" ]]; then exit 1; fi
        if [[ $dst == */pull-* ]]; then
            grep -q '"incDockerCred":false' "$REGCTL_CONFIG"
            [[ -z "$PRIVATE" ]] || exit 1
        fi
        "$REGCTL" image copy "$src" "$dst" ;;
    *) exit 1 ;;
esac`);

  const reg = (...args) => execFileSync(env.REGCTL, args, { cwd, env, encoding: "utf8" }).trim();
  function create(name, version, revision = sha, variant = "1") {
    const target = `ocidir://${cwd}/${name}`;
    for (const arch of ["amd64", "arm64"]) {
      reg("image", "create", `${target}:${arch}`, "--platform", "linux/" + arch, "--label", "variant=" + variant,
        "--label", "org.opencontainers.image.version=" + version, "--label", "org.opencontainers.image.revision=" + revision);
      reg("image", "mod", `${target}:${arch}`, "--replace", "--layer-add", "dir=docs/releases");
    }
    reg("index", "create", target + ":latest", "--ref", target + ":amd64", "--ref", target + ":arm64");
    return target;
  }
  const original = create("fixture", "1.9.0");
  env.GITHUB_OUTPUT = resolve(cwd, "output");
  const run = (mode, extra = {}, failure) => {
    if (mode === "verify") env.RELEASE_INDEX = read("output").trim().split("index=").at(-1);
    const args = mode === "verify" ? ["--import", "./registry-mock.mjs", script, mode] : [script, mode];
    const result = spawnSync(process.execPath, args, { cwd, encoding: "utf8", env: { ...env, ...extra } });
    assert.equal(result.status, failure ? 1 : 0, result.stdout + result.stderr);
    if (failure) assert.match(result.stderr, failure);
    return result.stdout;
  };
  return { run, create, read, write, reg, original, path: name => resolve(cwd, name) };
}

test("仅允许标签、提交、版本和文案一致的发布", t => {
  const { run, write } = fixture(t);
  run("check");
  for (const name of ["heads/master", "tags/1.9.0", "tags/v1.9", "tags/v1.9.0-rc1", "tags/v1.09.0"]) {
    run("check", { GITHUB_REF: "refs/" + name }, /正式标签/);
  }
  run("check", { GITHUB_REF: "refs/tags/v2.0.0" }, /appVersion/);
  run("check", { REMOTE_SHA: "b".repeat(40) }, /未指向/);
  write("docs/releases/v1.9.0.md", "## 变更摘要\n只有摘要");
  run("check", {}, /确认文案/);
});

test("单仓失败后按原摘要恢复，匿名拉取、Release 失败可重试，重复运行不重建", t => {
  const { run, reg, path, read, write } = fixture(t);
  run("prepare");
  run("publish", { FAIL_ACR: "1" }, /acr|aliyuncs/);
  assert.equal(reg("tag", "ls", "ocidir://ghcr"), "1.9.0");
  assert.ok(!existsSync(path("release")));
  rmSync(path("fixture"), { recursive: true });
  rmSync(path(".scratch/temp/image"), { recursive: true });
  run("prepare");
  assert.match(run("publish", { PRIVATE: "1" }, /pull-/), /GHCR 匿名拉取失败.*Public/);
  assert.ok(!existsSync(path("release")));
  run("publish", { FAIL_RELEASE: "1" }, /POST/);
  assert.ok(!existsSync(path("release")));
  run("publish");
  run("prepare");
  run("publish");
  run("verify", { PRIVATE: "1" }, /HTTP 403/);
  assert.equal(read("output").trim().split("index=").at(-1), reg("image", "digest", "ocidir://ghcr:1.9.0"));
  run("verify", { RELEASE_INDEX: "" }, /缺少 CI/);
  run("verify", { RELEASE_INDEX: "sha256:" + "0".repeat(64) }, /CI 摘要不一致/);
  run("verify", { STALE: "1" }, /latest.*不一致/);
  run("verify");
  for (const dir of ["ghcr", "acr"]) {
    assert.equal(reg("tag", "ls", "ocidir://" + dir), "1.9.0\nlatest");
    for (const label of ["1.9.0", "latest"]) {
      assert.equal(reg("image", "digest", `ocidir://${dir}:${label}`), reg("image", "digest", "ocidir://.scratch/temp/image"));
    }
  }
  const release = JSON.parse(read("release"));
  assert.deepEqual(release, { tag_name: "v1.9.0", target_commitish: sha, name: "v1.9.0", body: notes, draft: false, prerelease: false });
  write("release", [read("release"), read("release")].join(","));
  run("verify", {}, /Release 重复/);
  write("release", JSON.stringify({ ...release, body: "冲突" }));
  run("publish", {}, /Release 重复或.*冲突/);
});

test("只更新成功一仓 latest 时不创建 Release，重试补齐并保留历史版本", t => {
  const { run, reg, create, path, original } = fixture(t);
  const old = create("old", "1.8.0", "b".repeat(40));
  const digest = name => reg("image", "digest", name);
  for (const dir of ["ghcr", "acr"]) {
    reg("image", "copy", old, "ocidir://" + dir + ":1.8.0");
    reg("image", "copy", old, "ocidir://" + dir + ":latest");
  }
  run("prepare");
  run("publish", { FAIL_LATEST: "1" }, /aliyuncs.*latest/);
  assert.ok(!existsSync(path("release")));
  assert.equal(digest("ocidir://ghcr:latest"), digest(original));
  assert.equal(digest("ocidir://acr:latest"), digest(old));
  run("prepare");
  run("publish");
  run("verify");
  for (const dir of ["ghcr", "acr"]) {
    assert.equal(digest("ocidir://" + dir + ":1.8.0"), digest(old));
    assert.equal(digest("ocidir://" + dir + ":latest"), digest(original));
  }
});

test("两仓在写入前检查，拒绝不明状态、缺失架构、提交或内容冲突、旧任务倒退", t => {
  const { run, reg, create, original, path } = fixture(t);
  run("prepare");
  run("publish", { FAIL_LOOKUP: "1" }, /503/);
  const target = "ocidir://acr:1.9.0";
  reg("image", "copy", original + ":amd64", target);
  run("publish", {}, /双架构/);
  reg("image", "copy", create("other", "1.9.0", "f".repeat(40)), target);
  run("publish", {}, /冲突/);
  reg("image", "copy", create("changed", "1.9.0", sha, "2"), target);
  run("publish", {}, /冲突/);
  reg("image", "copy", original, target);
  const newer = create("next", "1.10.0");
  reg("image", "copy", newer, "ocidir://acr:latest");
  run("publish", {}, /禁止倒退/);
  assert.equal(reg("image", "digest", "ocidir://acr:latest"), reg("image", "digest", newer));
  assert.ok(!existsSync(path("ghcr")) && !existsSync(path("release")));
});
