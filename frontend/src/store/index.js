import { createPinia } from "pinia";
import { useGlobalConfigStore, readToken, SESSION_CHANGE } from "./globalConfig";
import HttpUtil from "@/util/HttpUtil";
import message from "ant-design-vue/es/message";
import { useTreeDataStore } from "./treeData";
import { checkJwtValid } from "@/util/UserUtil";

export const pinia = createPinia();

let noLoginFinish = false;
let loginInitPromise = null;
let loginInitSessionId = null;

//执行各自的非登陆初始化
const noLoginPromise = (async () => {
  try {
    const globalConfig = useGlobalConfigStore(pinia);
    const treeData = useTreeDataStore(pinia);
    await globalConfig.noLoginInit();
    //无需等待执行
    treeData.noLoginInit();
  } finally {
    noLoginFinish = true;
  }
})();

/**
 * 执行各模块的登陆后初始化。同一会话复用初始化任务，失败后下一次路由可重试。
 */
export async function loginInit() {
  if (!noLoginFinish) {
    await waitForNoLogin();
  }
  const globalConfig = useGlobalConfigStore(pinia);
  const treeData = useTreeDataStore(pinia);
  if (!checkJwtValid(globalConfig.token)) {
    return;
  }
  const sessionId = globalConfig.sessionId;
  if (loginInitPromise && loginInitSessionId === sessionId) {
    return loginInitPromise;
  }
  const currentPromise = (async () => {
    const userInfo = await globalConfig.loginInit();
    if (!userInfo || !globalConfig.isSessionActive(sessionId)) {
      return;
    }
    await treeData.loginInit(sessionId, userInfo.userId);
  })();
  loginInitPromise = currentPromise;
  loginInitSessionId = sessionId;
  try {
    await currentPromise;
  } finally {
    if (loginInitPromise === currentPromise) {
      loginInitPromise = null;
      loginInitSessionId = null;
    }
  }
}

// 旧版插件的右键收藏在 iframe 独立使用插件令牌，不覆盖网页会话。
export function usePluginSession(token) {
  const globalConfig = useGlobalConfigStore(pinia);
  globalConfig.invalidateSession();
  useTreeDataStore(pinia).resetSession();
  globalConfig.token = token;
  window.jwtToken = token;
}

async function syncSession() {
  await waitForNoLogin();
  if (window.self !== window.top && window.location.pathname === "/noHead/addBookmark") {
    return;
  }
  const globalConfig = useGlobalConfigStore(pinia);
  const sessionId = globalConfig.sessionId;
  const storedToken = await readToken().catch(() => globalConfig.token);
  if (!globalConfig.isSessionActive(sessionId) || storedToken === globalConfig.token) {
    return;
  }
  globalConfig.invalidateSession();
  useTreeDataStore(pinia).resetSession();
  // 旧页面可能还保留组件私有数据和弹窗。从已写入的共享会话重新进入原路由。
  document.body.hidden = true;
  window.location.reload();
}

window.addEventListener("storage", (event) => {
  if (event.key === SESSION_CHANGE) syncSession();
});
window.addEventListener("pageshow", (event) => {
  if (event.persisted) syncSession();
});
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) syncSession();
});

async function revokeCurrentSession() {
  const globalConfig = useGlobalConfigStore(pinia);
  if (checkJwtValid(globalConfig.token)) {
    try {
      await HttpUtil.post("/user/logout", null, null, false, false);
    } catch {
      message.warning("未能通知服务器退出，已在本机清除会话");
    }
  }
}

export async function logout() {
  const sessionId = useGlobalConfigStore(pinia).sessionId;
  await revokeCurrentSession();
  return logoutClear(sessionId);
}

/**
 * 登录成功后只撤销当前网页会话，其他设备不受影响。
 */
export async function replaceSession(token) {
  const globalConfig = useGlobalConfigStore(pinia);
  const treeData = useTreeDataStore(pinia);
  const sessionId = globalConfig.sessionId;
  await revokeCurrentSession();
  if (!globalConfig.isSessionActive(sessionId)) return;
  globalConfig.invalidateSession();
  treeData.resetSession();
  await globalConfig.storeToken(token);
}

/**
 * 旧请求只能在仍属于原会话时触发会话失效，避免清掉新登录账号。
 */
export async function expireSession(expectedSessionId) {
  const globalConfig = useGlobalConfigStore(pinia);
  if (!globalConfig.isSessionActive(expectedSessionId)) {
    return false;
  }
  try {
    return await logoutClear(expectedSessionId);
  } catch {
    return false;
  }
}

/**
 * 退出登陆时清理当前账号的内存、快照和 token，不影响其他账号快照。
 */
export async function logoutClear(expectedSessionId) {
  const globalConfig = useGlobalConfigStore(pinia);
  const treeData = useTreeDataStore(pinia);
  if (expectedSessionId != null && !globalConfig.isSessionActive(expectedSessionId)) {
    return false;
  }
  const owner = globalConfig.userInfo?.userId;
  const expectedToken = window.jwtToken ?? globalConfig.token;
  globalConfig.invalidateSession();
  const cleanupSessionId = globalConfig.sessionId;
  treeData.resetSession();
  //先入队 token 清理，再等待可能较慢的快照删除，避免登录竞争后误删新 token。
  const tokenRemoval = globalConfig.removeToken(cleanupSessionId, expectedToken);
  try {
    if (owner != null) {
      await treeData.removeCachedSnapshot(owner);
    }
  } finally {
    await tokenRemoval;
  }
  return cleanupSessionId;
}

/**
 * 确保未登录前要初始化的初始化完了
 */
export async function waitForNoLogin() {
  await noLoginPromise;
}
