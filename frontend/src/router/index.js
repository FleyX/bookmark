import { createRouter, createWebHistory } from "vue-router";
import { pinia, loginInit, logoutClear, usePluginSession, waitForNoLogin } from "../store/index";
import { useGlobalConfigStore } from "../store/globalConfig";
import { setLoginRedirect } from "@/util/HttpUtil";
import { checkJwtValid, jwtExpiresAt } from "@/util/UserUtil";

/**
 * 管理后台子路由，页面权限由后端管理员 URL 鉴权承担
 */
const adminChildren = [
  { path: "user", component: () => import("@/views/admin/user/index.vue") },
  { path: "bookmarkOps", component: () => import("@/views/admin/bookmarkOps/index.vue") },
];

const routes = [
  { path: "/", component: () => import("@/views/home/index.vue") },
  { path: "/noHead/addBookmark", component: () => import("@/views/noHead/addBookmark/index.vue") },
  {
    path: "/manage",
    component: () => import("@/views/manage/index.vue"),
    children: [
      { path: "", redirect: "/manage/bookmarkTree" },
      { path: "bookmarkTree", component: () => import("@/views/manage/bookmarkTree/index.vue") },
      { path: "personSpace/userInfo", component: () => import("@/views/manage/personSpace/index.vue") },
      { path: "sso/auth", component: () => import("@/views/manage/sso/auth/index.vue") },
    ],
  },
  {
    path: "/admin",
    component: () => import("@/layout/admin/index.vue"),
    redirect: "/admin/user",
    children: adminChildren,
  },
  {
    path: "/public",
    component: () => import("@/views/public/index.vue"),
    children: [
      { path: "login", component: () => import("@/views/public/login/index.vue") },
      { path: "register", component: () => import("@/views/public/register/index.vue") },
      { path: "resetPassword", component: () => import("@/views/public/passwordReset/index.vue") },
      { path: "verifyEmail", component: () => import("@/views/public/verifyEmail/index.vue") },
      { path: "oauth/github", component: () => import("@/views/public/oauth/github/index.vue") },
      { path: "about", component: () => import("@/views/public/about/index.vue") },
      { path: "404", component: () => import("@/views/public/notFound/index.vue") },
      { path: "403", component: () => import("@/views/public/403/index.vue") },
    ],
  },
  { path: "/:pathMatch(.*)*", redirect: "/public/404" },
];

const router = createRouter({
  history: createWebHistory(),
  routes,
});

function loginLocation({ path, fullPath }) {
  return { path: "/public/login", query: { redirect: path === "/noHead/addBookmark" ? path : fullPath } };
}

setLoginRedirect(() => router.replace(loginLocation(router.currentRoute.value)));

/**
 * 在此进行登录信息判断，以及重定向到登录页面
 */
router.beforeEach(async (to, from, next) => {
  const globalConfig = useGlobalConfigStore(pinia);
  await waitForNoLogin();
  if (to.path === "/noHead/addBookmark" && window.self !== window.top) {
    usePluginSession(checkJwtValid(to.query.token) ? to.query.token : null);
  }
  let supportNoLogin = to.path === "/" || to.path.startsWith("/public");
  globalConfig.supportNoLogin = supportNoLogin;
  if (!supportNoLogin && !checkJwtValid(globalConfig.token)) {
    //如不支持未登录进入，切jwt已过期，直接跳转到登录页面,并清理缓存
    if (globalConfig.token) await logoutClear();
    next({ ...loginLocation(to), replace: true });
    return;
  }
  next();
});

// 已打开的书签树即使不再发请求，令牌到期后也应清除。
let expiryTimer;
function checkExpiry() {
  window.clearTimeout(expiryTimer);
  const globalConfig = useGlobalConfigStore(pinia);
  if (!globalConfig.token) return;
  const remaining = jwtExpiresAt(globalConfig.token) - Date.now();
  if (remaining > 0) {
    expiryTimer = window.setTimeout(checkExpiry, Math.min(remaining, 2147483647));
    return;
  }
  const route = router.currentRoute.value;
  logoutClear(globalConfig.sessionId).then((sessionId) => {
    if (globalConfig.isSessionActive(sessionId) && !globalConfig.supportNoLogin) {
      router.replace(loginLocation(route));
    }
  });
}
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) checkExpiry();
});

// 确认目标路由后再开始请求，避免首次加载返回未登录时丢失原目标。
router.afterEach((to, from, failure) => {
  if (failure) return;
  checkExpiry();
  if (!to.path.startsWith("/public")) {
    loginInit().catch(() => {});
  }
});

export default router;
