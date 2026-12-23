/** 仅用于浏览器界面判断到期时间，身份始终由服务器校验。 */
export function jwtExpiresAt(token) {
  try {
    const payload = token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    const expiry = JSON.parse(window.atob(payload)).exp;
    return Number.isFinite(expiry) ? expiry * 1000 : 0;
  } catch {
    return 0;
  }
}

export function checkJwtValid(token) {
  return !!token && jwtExpiresAt(token) > Date.now();
}
