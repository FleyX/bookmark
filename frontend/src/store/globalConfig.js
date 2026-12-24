import { defineStore } from "pinia";
import localforage from "localforage";
import HttpUtil from "../util/HttpUtil";
import { isValidUserId } from "./bookmarkSnapshot";

/** localforage 中保存token的键，旧版登录态共用 */
const TOKEN = "token";
let loginPromise = null;
let loginPromiseSessionId = null;
let tokenStorageQueue = Promise.resolve();

// 同一站点多个标签页的“比较后删除”与写入串行执行，避免旧会话误删新登录。
function queueTokenWrite(task) {
  tokenStorageQueue = tokenStorageQueue.catch(() => {}).then(() => (navigator.locks ? navigator.locks.request("bookmark:token", task) : task()));
  return tokenStorageQueue;
}

export async function readToken() {
  await tokenStorageQueue.catch(() => {});
  return localforage.getItem(TOKEN);
}

export const SESSION_CHANGE = "bookmark:sessionChange";

function notifySessionChange() {
  try {
    window.localStorage.setItem(SESSION_CHANGE, String(Math.random()));
  } catch {
    // 禁用本地存储时仍可在页面重新可见时核对令牌。
  }
}

export const useGlobalConfigStore = defineStore("globalConfig", {
  state: () => ({
    /**
     * 用户信息
     */
    userInfo: null,
    /**
     * token,null说明未获取登录凭证
     */
    token: null,
    /**
     * 会话轮次。令牌替换和清理时递增，用于丢弃旧请求的副作用。
     */
    sessionId: 0,
    /**
     * 用户信息是否已经初始化完成
     */
    isInit: false,
    /**
     * 是否移动端
     */
    isPhone: /Android|webOS|iPhone|iPod|BlackBerry/i.test(navigator.userAgent),
    /**
     * 是否支持未登录进入页面
     */
    supportNoLogin: false,
    /**
     * 服务端全局配置
     */
    serverConfig: {},
    serverConfigLoaded: false,
  }),
  actions: {
    //未登录需要进行的初始化
    async noLoginInit() {
      const startSessionId = this.sessionId;
      let token;
      try {
        token = await readToken();
      } catch {
        //令牌读取失败也允许页面继续渲染，受保护路由会按未登录处理。
      }
      if (token && this.isSessionActive(startSessionId)) {
        this.sessionId += 1;
        this.token = token;
        window.jwtToken = token;
      }
      //配置请求不阻塞首屏，失败或较慢时继续保持空配置，成功后再响应式更新。
      HttpUtil.get("/common/config/global", null, false)
        .then((config) => {
          this.serverConfig = config;
        })
        .catch(() => {})
        .finally(() => {
          this.serverConfigLoaded = true;
        });
    },
    /**
     * 获取并校验当前账号身份。失败后保持可重试状态。
     */
    async loginInit() {
      if (this.isInit && this.userInfo) {
        return this.userInfo;
      }
      const sessionId = this.sessionId;
      if (loginPromise && loginPromiseSessionId === sessionId) {
        return loginPromise;
      }
      const currentPromise = (async () => {
        const userInfo = await HttpUtil.get("/user/currentUserInfo");
        if (!this.isSessionActive(sessionId)) {
          return null;
        }
        if (!userInfo || !isValidUserId(userInfo.userId)) {
          throw new Error("当前用户信息无效");
        }
        this.userInfo = userInfo;
        this.isInit = true;
        return userInfo;
      })();
      loginPromise = currentPromise;
      loginPromiseSessionId = sessionId;
      try {
        return await currentPromise;
      } catch (error) {
        if (this.isSessionActive(sessionId)) {
          this.userInfo = null;
          this.isInit = false;
        }
        throw error;
      } finally {
        if (loginPromise === currentPromise) {
          loginPromise = null;
          loginPromiseSessionId = null;
        }
      }
    },
    isSessionActive(sessionId) {
      return this.sessionId === sessionId;
    },
    /**
     * 立即切换会话身份并清空旧会话的内存状态。持久化由调用方统一协调。
     */
    invalidateSession() {
      this.sessionId += 1;
      this.userInfo = null;
      this.token = null;
      this.isInit = false;
      window.jwtToken = null;
    },
    storeToken(token) {
      const sessionId = this.sessionId;
      return queueTokenWrite(async () => {
        if (!this.isSessionActive(sessionId)) {
          return false;
        }
        await localforage.setItem(TOKEN, token);
        if (!this.isSessionActive(sessionId)) {
          const storedToken = await localforage.getItem(TOKEN);
          if (storedToken === token) {
            await localforage.removeItem(TOKEN);
          }
          return false;
        }
        this.token = token;
        window.jwtToken = token;
        notifySessionChange();
        return true;
      });
    },
    removeToken(sessionId, expectedToken) {
      return queueTokenWrite(async () => {
        if (!this.isSessionActive(sessionId)) {
          return false;
        }
        const storedToken = await localforage.getItem(TOKEN);
        if (!this.isSessionActive(sessionId) || storedToken !== expectedToken) {
          return false;
        }
        await localforage.removeItem(TOKEN);
        notifySessionChange();
        return this.isSessionActive(sessionId);
      });
    },
  },
});
