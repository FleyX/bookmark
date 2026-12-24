// 本地只读核验。只使用仓库返回的匿名 pull 挑战，不读取本机 Docker 或 CI 凭据。

const accept = [
  "application/vnd.oci.image.index.v1+json", "application/vnd.oci.image.manifest.v1+json",
  "application/vnd.docker.distribution.manifest.list.v2+json", "application/vnd.docker.distribution.manifest.v2+json"
].join(", ");

async function anonymousToken(challenge, name) {
  if (!/^Bearer /i.test(challenge)) throw new Error("仓库未提供匿名 Bearer 认证");
  const fields = Object.fromEntries(Array.from(challenge.matchAll(/(\w+)="([^"]*)"/g), m => m.slice(1)));
  const url = new URL(fields.realm);
  if (url.protocol !== "https:" || !fields.service) throw new Error("仓库认证地址无效");
  url.searchParams.set("service", fields.service);
  url.searchParams.set("scope", `repository:${name}:pull`);
  const response = await fetch(url, { signal: AbortSignal.timeout(30000), redirect: "error" });
  if (!response.ok) throw new Error(`仓库匿名认证失败 HTTP ${response.status}`);
  const data = await response.json();
  const token = data.token || data.access_token;
  if (!token) throw new Error("仓库未返回匿名令牌");
  return token;
}

export function registry(repository) {
  const [host, ...parts] = repository.split("/");
  const name = parts.join("/");
  let token;

  return async label => {
    const path = "manifests/" + label;
    const url = `https://${host}/v2/${name}/${path}`;
    const headers = { Accept: accept };
    const request = () => {
      if (token) headers.Authorization = "Bearer " + token;
      return fetch(url, { headers, signal: AbortSignal.timeout(30000) });
    };
    let response = await request();
    if (response.status === 401) {
      await response.body?.cancel();
      token = await anonymousToken(response.headers.get("www-authenticate"), name);
      response = await request();
    }
    if (response.status !== 200) throw new Error(`${repository} ${path} 匿名拉取失败 HTTP ${response.status}`);
    return Buffer.from(await response.arrayBuffer());
  };
}
