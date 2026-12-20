// 发布工作流及本地发布脚本共用的只读结果核验。所有外部参数均按 argv 或 JSON 传递。
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { appendFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

const repos = ["docker.io/fleyx/bookmark", "registry.cn-hangzhou.aliyuncs.com/az3/bookmark"];
const temp = resolve(".scratch/temp");
const image = `ocidir://${temp}/image`;
const versionPattern = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const shaPattern = /^[a-f0-9]{40}$/;
const { GITHUB_SHA: sha, GITHUB_REF: ref, GITHUB_REPOSITORY: repo } = process.env;
const tag = ref?.slice("refs/tags/".length);
const version = tag?.slice(1);
const reported = new Set();

function requireValid(ok, message) {
  if (!ok) throw new Error(message);
}

function report(message) {
  if (reported.has(message)) return;
  reported.add(message);
  console.log(message);
  if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `- ${message}\n`);
}

function run(command, args, options) {
  return execFileSync(command, args, { encoding: "utf8", stdio: "pipe", maxBuffer: 32 * 1024 * 1024, ...options });
}

function plan() {
  requireValid(ref === `refs/tags/v${version}` && versionPattern.test(version), "只接受正式标签 vX.Y.Z");
  requireValid(shaPattern.test(sha) && run("git", ["rev-parse", "HEAD"]).trim() === sha, "工作区 HEAD 与目标提交不符");
  requireValid(/^[\w.-]+\/[\w.-]+$/.test(repo), "缺少 GitHub 仓库 owner/name");
  const read = file => run("git", ["show", `${sha}:${file}`]);
  const file = "bookmark_front/public/static/version.json";
  const versions = read(file);
  requireValid(JSON.parse(versions).appVersion === version && readFileSync(file, "utf8") === versions, "标签与 appVersion 不符");
  const body = read(`docs/releases/${tag}.md`).replace(/\r\n/g, "\n").replace(/\n$/, "");
  const parts = body.split(/^## 升级注意事项\n/m);
  requireValid(parts.length === 2 && parts[0].startsWith("## 变更摘要\n") && parts[0].slice("## 变更摘要\n".length).trim()
    && parts[1].trim(), "确认文案须含非空的变更摘要和升级注意事项");
  return { tag_name: tag, name: tag, target_commitish: sha, body, draft: false, prerelease: false };
}

function newer(value) {
  const other = value.split(".");
  for (const [i, part] of version.split(".").entries()) {
    if (part !== other[i]) return BigInt(other[i]) > BigInt(part);
  }
  return false;
}

function api(path, options = [], input) {
  return JSON.parse(run("gh", ["api", `repos/${repo}/${path}`, ...options], { input }));
}

function checkGitHub(expected) {
  let { object } = api(`git/ref/tags/${tag}`);
  if (object.type === "tag") ({ object } = api(`git/tags/${object.sha}`));
  requireValid(object.type === "commit" && object.sha === sha, `GitHub 标签 ${tag} 未指向 ${sha}`);
  const releases = api("releases?per_page=100", ["--paginate", "--slurp"]).flat();
  for (const item of releases) {
    const v = item.tag_name.slice(1);
    if (!item.draft && !item.prerelease && item.tag_name.startsWith("v") && versionPattern.test(v)) {
      requireValid(!newer(v), `已有更高的正式 Release v${v}，停止旧任务`);
    }
  }
  const matches = releases.filter(item => item.tag_name === tag);
  if (!matches.length) return false;
  requireValid(matches.length === 1 && Object.entries(expected).every(([k, v]) => matches[0][k] === v),
    `${tag} 的 Release 重复或与确认内容冲突`);
  report(`已核对唯一正式 Release ${tag}，ID ${matches[0].id}`);
  return true;
}

// 只把仓库明确返回的 manifest 404 当作不存在。鉴权、限流及网络异常全部中止。
function inspect(repository, label, env = process.env, optional = false) {
  const name = `${repository}:${label}`;
  let raw;
  try {
    raw = run("regctl", ["manifest", "get", name, "--format", "raw-body"], { env });
  } catch (error) {
    if (optional && /^failed to get manifest .+: request failed: not found \[http 404\]/.test(error.stderr)
      && /"code"\s*:\s*"(MANIFEST_UNKNOWN|NAME_UNKNOWN)"/.test(error.stderr)) return null;
    throw error;
  }
  const digest = "sha256:" + createHash("sha256").update(raw).digest("hex");
  const { manifests } = JSON.parse(raw);
  requireValid(manifests?.length === 2, `${name} 未提供双架构清单`);
  let metadata;
  for (const arch of ["amd64", "arm64"]) {
    const entry = manifests.find(m => m.platform?.os === "linux" && m.platform.architecture === arch);
    requireValid(/^sha256:[0-9a-f]{64}$/.test(entry?.digest), `${name} 缺少 linux/${arch}`);
    const config = JSON.parse(run("regctl", ["image", "inspect", `${repository}@${entry.digest}`], { env }));
    const labels = config.config.Labels;
    const v = labels?.["org.opencontainers.image.version"];
    const revision = labels?.["org.opencontainers.image.revision"];
    requireValid(config.os === "linux" && config.architecture === arch && versionPattern.test(v) && shaPattern.test(revision)
      && (!metadata || (metadata.version === v && metadata.sha === revision)), `${name} 平台、版本或提交信息冲突`);
    metadata = { version: v, sha: revision, digest, source: `${repository}@${digest}` };
  }
  report(`${name} → ${metadata.version} / ${metadata.sha} / ${digest}`);
  return metadata;
}

function match(current, expected) {
  requireValid(current.version === version && current.sha === sha && (!expected || current.digest === expected.digest),
    `${current.source} 与 ${tag} 的提交或镜像内容冲突`);
}

function latest(repository, expected) {
  const current = inspect(repository, "latest", process.env, true);
  if (!current) return null;
  requireValid(!newer(current.version), `${repository}:latest 已是 ${current.version}，禁止倒退`);
  if (current.version !== version) return null;
  match(current, expected);
  return current;
}

// 发布前先读完两仓，避免发现第二仓冲突时已经改写第一仓。
function preflight(expected) {
  for (const repository of repos) {
    const existing = inspect(repository, version, process.env, true);
    if (existing) {
      match(existing, expected);
      expected ??= existing;
    }
    const current = latest(repository, expected);
    expected ??= current;
  }
  return expected;
}

function copy(source, target, env = process.env) {
  console.log(`复制 ${source} → ${target}`);
  run("regctl", ["image", "copy", source, target], { env });
}

function prepare(released) {
  const existing = preflight();
  if (existing) {
    // 按摘要恢复最初的镜像，避免重建时基础镜像或依赖变化。
    copy(existing.source, image);
  } else {
    requireValid(!released, "已有 Release 但找不到原镜像，禁止重建覆盖");
    run("docker", ["buildx", "build", "--platform", "linux/amd64,linux/arm64", "--provenance=false",
      "--label", `org.opencontainers.image.version=${version}`, "--label", `org.opencontainers.image.revision=${sha}`,
      "--output", `type=oci,tar=false,dest=${temp}/image`, "."], { stdio: "inherit" });
  }
  match(inspect(image, "latest"), existing);
}

function publish() {
  const candidate = inspect(image, "latest");
  match(candidate);
  preflight(candidate);
  for (const repository of repos) {
    const existing = inspect(repository, version, process.env, true);
    if (!existing) copy(candidate.source, `${repository}:${version}`);
    match(existing || inspect(repository, version), candidate);
  }
  for (const repository of repos) {
    if (!latest(repository, candidate)) {
      copy(`${repository}@${candidate.digest}`, `${repository}:latest`);
      match(inspect(repository, "latest"), candidate);
    }
  }
  return candidate;
}

function publicPull(expected) {
  const work = mkdtempSync(`${temp}/public-`);
  try {
    const env = { ...process.env, REGCTL_CONFIG: `${work}/anonymous.json`, DOCKER_CONFIG: work };
    writeFileSync(env.REGCTL_CONFIG, '{"incDockerCred":false}');
    for (const [i, repository] of repos.entries()) {
      const local = `ocidir://${work}/pull-${i}`;
      copy(`${repository}:${version}`, local, env);
      const pulled = inspect(local, "latest", env);
      match(pulled, expected);
      expected ??= pulled;
      match(inspect(repository, "latest", env), expected);
      report(`${repository} 两个标签匿名核验通过，双架构镜像 ${pulled.digest}`);
    }
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

function main(mode) {
  const expected = plan();
  report(`${repo} / ${tag} / ${sha} / ${mode}`);
  const released = checkGitHub(expected);
  if (mode === "check") return;
  mkdirSync(temp, { recursive: true });
  if (mode === "verify") {
    requireValid(released, "未找到正式 Release");
    return publicPull();
  }
  requireValid(process.env.GITHUB_ACTIONS === "true" && ["prepare", "publish"].includes(mode), "仅工作流可发布");
  if (mode === "prepare") return prepare(released);
  publicPull(publish());
  if (!checkGitHub(expected)) {
    console.log(`创建正式 Release ${tag}`);
    api("releases", ["--method", "POST", "--input", "-"], JSON.stringify(expected));
    requireValid(checkGitHub(expected), "创建后未找到正式 Release");
  }
}

try {
  main(process.argv[2]);
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
