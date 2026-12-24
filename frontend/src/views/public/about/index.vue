<template>
  <div class="about">
    <div>一个开源的书签管理系统。</div>
    <div>
      源码地址：
      <a href="https://github.com/FleyX/bookmark" target="_blank">github.com/FleyX/bookmark</a>
    </div>
    <div v-if="appVersion">
      当前版本：{{ appVersion }}&emsp;&emsp;
      <a v-if="showNewVersion" href="https://github.com/FleyX/bookmark/blob/master/DEPLOY.md">最新版本：{{ latestVersion }}</a>
    </div>
    <div>
      使用教程：
      <a href="https://blog.fleyx.com/blog/detail/20220329" target="_blank">点击跳转</a>
    </div>
    <div>
      浏览器插件：
      <a href="/static/bookmarkBrowserPlugin.zip" download="浏览器插件.zip" target="_blank">下载与本站配套的插件</a>
      <template v-if="pluginVersion">（当前版本 {{ pluginVersion }}，注意更新）</template>
      ,使用详情请参考使用教程
    </div>
    <div>交流反馈qq群：150056494,邮箱：fleyx20@outlook.com</div>
    <div>
      <a href="https://qiezi.fleyx.com" style="" target="_blank">
        <div id="qieziStatisticHtmlHostPv" style="display: none">
          总访问次数:
          <span id="qieziStatisticHtmlHostPvValue"></span>
          次&nbsp;
        </div>
        <div id="qieziStatisticHtmlHostUv" style="display: none">
          &nbsp;总访客数:
          <span id="qieziStatisticHtmlHostUvValue"></span>
          人
        </div>
      </a>
    </div>
  </div>
</template>

<script>
const OFFICIAL_HOST = "bm.148481.xyz";
const VERSION_FILE = "/static/version.json";
const versionPattern = /^\d+(\.\d+)*$/;

export default {
  name: "about",
  data() {
    return {
      appVersion: null, //本站网页版本
      pluginVersion: null, //本站可下载插件版本
      latestVersion: null,
      showNewVersion: false,
    };
  },
  async mounted() {
    //本站版本与插件下载地址使用同一站点根路径下的静态 JSON
    const local = await this.fetchVersion(VERSION_FILE);
    if (local) {
      this.appVersion = local.appVersion;
      this.pluginVersion = local.pluginVersion;
    }
    //仅部署在非官网域名时查询官网版本；官网与本地开发环境只读本站 JSON
    if (import.meta.env.PROD && window.location.hostname !== OFFICIAL_HOST) {
      const official = await this.fetchVersion(`https://${OFFICIAL_HOST}${VERSION_FILE}`);
      if (official?.appVersion && this.appVersion) {
        this.latestVersion = official.appVersion;
        this.showNewVersion = this.isNewerVersion(this.appVersion, official.appVersion);
      }
    }
  },
  methods: {
    //读取失败或内容无效时返回 null，不给出假版本
    async fetchVersion(url) {
      try {
        const res = await fetch(url, { credentials: "omit", cache: "no-store" });
        if (!res.ok) {
          return null;
        }
        const data = await res.json();
        return {
          appVersion: typeof data?.appVersion === "string" && versionPattern.test(data.appVersion) ? data.appVersion : null,
          pluginVersion: typeof data?.pluginVersion === "string" && versionPattern.test(data.pluginVersion) ? data.pluginVersion : null,
        };
      } catch {
        return null;
      }
    },
    //数值分段版本比较，仅对已通过校验的版本使用
    isNewerVersion(version, latestVersion) {
      const versions = version.split(".").map(BigInt);
      const latestVersions = latestVersion.split(".").map(BigInt);
      for (let i = 0; i < Math.max(versions.length, latestVersions.length); i++) {
        const current = versions[i] ?? 0n;
        const latest = latestVersions[i] ?? 0n;
        if (current !== latest) {
          return current < latest;
        }
      }
      return false;
    },
  },
};
</script>

<style lang="less" scoped></style>
