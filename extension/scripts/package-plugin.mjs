// 统一插件打包的 Node 校验与注入逻辑：校验 version.json，把发布版本与站点地址
// 注入暂存目录中的插件副本，不修改仓库内的插件源码。由 package-plugin.sh 调用。
import fs from "node:fs";
import path from "node:path";

const [pluginDir, versionFile, origin] = process.argv.slice(2);
if (!pluginDir || !versionFile) {
  console.error("用法: node package-plugin.mjs <插件暂存目录> <version.json 路径> [站点 origin]");
  process.exit(1);
}

// Both the standalone ZIP and the embedded site use the same runtime files.
const source = path.resolve(import.meta.dirname, "..");
fs.mkdirSync(pluginDir);
for (const entry of ["manifest.json", "background.js", "bookmark", "options", "popup", "side-panel", "static"]) {
  fs.cpSync(path.join(source, entry), path.join(pluginDir, entry), { recursive: true });
}

const manifestPath = path.join(pluginDir, "manifest.json");
const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
const loginScript = manifest.content_scripts.find(script => script.js.includes("static/js/content.js"));
const configPath = path.join(pluginDir, "static/js/config.js");
const config = fs.readFileSync(configPath, "utf8");
const hostDeclaration = /^var bookmarkHost\s*=\s*(['"])([^'"]+)\1;\s*$/m;
const configuredOrigin = config.match(hostDeclaration)?.[2];
if (!loginScript || !configuredOrigin || !manifest.host_permissions.includes(loginScript.matches[0])) {
  throw new Error("找不到浏览器插件的登录脚本或站点地址配置");
}

const site = origin || configuredOrigin;
const url = URL.canParse(site) ? new URL(site) : null;
if (
  !url ||
  !["http:", "https:"].includes(url.protocol) ||
  url.username ||
  url.password ||
  url.href !== `${url.origin}/` ||
  url.hostname.includes("*")
) {
  console.error("站点 origin 必须是 HTTP(S) 站点地址，例如 https://bm.148481.xyz 或 http://192.168.1.20:4531");
  process.exit(1);
}
const match = `${url.origin}/*`;

const versionPattern = /^\d+(\.\d+)*$/;
const pluginVersionPattern = /^(?:0|[1-9]\d{0,4})(?:\.(?:0|[1-9]\d{0,4})){0,3}$/;
const versions = JSON.parse(fs.readFileSync(versionFile, "utf8"));
if (typeof versions?.appVersion !== "string" || !versionPattern.test(versions.appVersion)) {
  throw new Error("version.json 中的 appVersion 必须是分段数字版本");
}
if (typeof versions.pluginVersion !== "string" || !pluginVersionPattern.test(versions.pluginVersion)) {
  throw new Error("version.json 中的 pluginVersion 必须是有效的 Chrome 插件版本");
}
const pluginVersionParts = versions.pluginVersion.split(".").map(Number);
if (pluginVersionParts.some(part => part > 65535) || pluginVersionParts.every(part => part === 0)) {
  throw new Error("version.json 中的 pluginVersion 必须是有效的 Chrome 插件版本");
}
manifest.version = versions.pluginVersion;

manifest.host_permissions = manifest.host_permissions.map(permission =>
  permission === loginScript.matches[0] ? match : permission
);
loginScript.matches = [match];
fs.writeFileSync(manifestPath, JSON.stringify(manifest, null, 2) + "\n");
fs.writeFileSync(configPath, config.replace(hostDeclaration, () => `var bookmarkHost = ${JSON.stringify(url.origin)};`));
console.log(`[浏览器插件] 站点地址: ${url.origin}，插件版本: ${versions.pluginVersion}`);
