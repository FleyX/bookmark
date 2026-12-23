<template>
  <div class="ssoMain">{{ message }}</div>
</template>

<script>
import HttpUtil from "@/util/HttpUtil";
export default {
  name: "SsoAuth",
  data() {
    return {
      message: "正在连接浏览器插件...",
      timer: null,
      waiting: false,
    };
  },
  async mounted() {
    window.addEventListener("message", this.confirmLogin);
    try {
      const token = await HttpUtil.post("/user/pluginSession");
      if (!this.$el.isConnected) return;
      // 已登录时页面可能早于旧版插件的 content script 就绪。只重发同一份会话。
      this.waiting = true;
      const delays = [300, 700, 1500, 2500];
      const send = () => {
        if (!this.waiting || !this.$el.isConnected) return;
        if (!delays.length) {
          this.message = `未收到插件响应，请检查签签世界插件是否已启用并允许访问 ${window.location.origin}，再从插件弹窗登录或刷新重试。`;
          return;
        }
        window.postMessage({ code: "setToken", data: token }, window.location.origin);
        this.timer = setTimeout(send, delays.shift());
      };
      send();
    } catch {
      this.message = "插件登录失败，请刷新重试";
    }
  },
  unmounted() {
    clearTimeout(this.timer);
    window.removeEventListener("message", this.confirmLogin);
  },
  methods: {
    confirmLogin(event) {
      if (!this.waiting || event.source !== window || event.origin !== window.location.origin) return;
      if (event.data?.code === "setTokenOk") {
        this.waiting = false;
        clearTimeout(this.timer);
        this.message = "登录成功，3s后关闭本页面";
        this.timer = setTimeout(() => window.close(), 3000);
      }
    },
  },
};
</script>

<style lang="less" scoped>
.ssoMain {
  text-align: center;
}
</style>
