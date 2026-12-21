import * as http from "axios";
import { message, notification } from "ant-design-vue";
import router from "../router/index";
import { pinia, expireSession } from "../store/index";
import { useGlobalConfigStore } from "../store/globalConfig";

const STALE_SESSION_ERROR = "STALE_SESSION";

function createStaleSessionError() {
  const error = new Error("请求所属会话已失效");
  error.code = STALE_SESSION_ERROR;
  return error;
}

export function isStaleHttpError(error) {
  return error && error.code === STALE_SESSION_ERROR;
}

/**
 * 请求
 * @param {*} url url
 * @param {*} method 方法
 * @param {*} params url参数
 * @param {*} body 请求体
 * @param {*} isForm 是否form
 * @param {*} redirect 接口返回未认证是否跳转到登陆
 * @returns 数据
 */
async function request(url, method, params, body, isForm, redirect) {
  const globalConfig = useGlobalConfigStore(pinia);
  const requestSessionId = globalConfig.sessionId;
  const requestToken = window.jwtToken;
  let options = {
    url,
    baseURL: "/bookmark/api",
    method,
    params,
    headers: {
      "jwt-token": window.jwtToken,
    },
  };
  //如果是表单类型的请求，添加请求头
  if (isForm) {
    options.headers["Content-Type"] = "multipart/form-data";
  }
  if (body) {
    options.data = body;
  }
  let res;
  try {
    res = await http.default.request(options);
  } catch (err) {
    if (!globalConfig.isSessionActive(requestSessionId) || window.jwtToken !== requestToken) {
      throw createStaleSessionError();
    }
    message.error("网络连接异常");
    console.error("网络请求失败", err?.message || "未知错误");
    throw err;
  }
  if (!globalConfig.isSessionActive(requestSessionId) || window.jwtToken !== requestToken) {
    throw createStaleSessionError();
  }
  const { code, data, message: msg } = res.data;
  if (code === 1) {
    return data;
  } else if (code === -1 && redirect) {
    //未登陆，根据redirect参数判断是否需要跳转到登陆页
    const clearedSessionId = await expireSession(requestSessionId);
    if (!clearedSessionId) {
      throw createStaleSessionError();
    }
    if (globalConfig.isSessionActive(clearedSessionId)) {
      message.error("您尚未登陆，请先登陆");
      const route = router.currentRoute.value;
      const redirect = route.path === "/noHead/addBookmark" ? route.path : route.fullPath;
      await router.replace({ path: "/public/login", query: { redirect } });
    }
    throw new Error(msg);
  } else if (code === 0) {
    //通用异常，使用error提示
    notification.error({
      message: "异常",
      description: msg,
    });
    throw new Error(msg);
  } else if (code === -3) {
    //无权限异常，与code 0一样使用error提示，不跳登录
    notification.error({
      message: "无权限",
      description: msg,
    });
    throw new Error(msg);
  } else if (code === -2) {
    //表单异常，使用message提示
    message.error(msg);
    throw new Error(msg);
  }
}

/**
 * get方法
 * @param {*} url url
 * @param {*} params url参数
 * @param {*} redirect 未登陆是否跳转到登陆页
 */
async function get(url, params = null, redirect = true) {
  return request(url, "get", params, null, false, redirect);
}

/**
 * post方法
 * @param {*} url url
 * @param {*} params url参数
 * @param {*} body body参数
 * @param {*} isForm 是否表单数据
 * @param {*} redirect 是否重定向
 */
async function post(url, params, body, isForm = false, redirect = true) {
  return request(url, "post", params, body, isForm, redirect);
}

/**
 * put方法
 * @param {*} url url
 * @param {*} params url参数
 * @param {*} body body参数
 * @param {*} isForm 是否表单数据
 * @param {*} redirect 是否重定向
 */
async function put(url, params, body, isForm = false, redirect = true) {
  return request(url, "put", params, body, isForm, redirect);
}

/**
 * delete方法
 * @param {*} url url
 * @param {*} params url参数
 * @param {*} redirect 是否重定向
 */
async function deletes(url, params = null, redirect = true) {
  return request(url, "delete", params, null, false, redirect);
}

export default {
  get,
  post,
  put,
  delete: deletes,
  http,
};
