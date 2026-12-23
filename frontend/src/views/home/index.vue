<template>
  <div class="main" :style="{ backgroundImage: backgroundImg }">
    <top />
    <div class="content">
      <main-search :style="{ width: isPhone ? '100%' : '60%' }" />
      <div :style="{ width: isPhone ? '100%' : '70%' }"><pin-bookmark /></div>
    </div>
    <bottom :bgSrc="bgDownloadSrc" />
  </div>
</template>

<script>
import { mapState } from "pinia";
import Top from "@/layout/home/Top.vue";
import Bottom from "@/layout/home/Bottom.vue";
import MainSearch from "@/components/main/Search.vue";
import PinBookmark from "./PinBookmark.vue";
import { useGlobalConfigStore } from "@/store/globalConfig";

/**
 * 前端内置背景图，后端壁纸不可用时使用
 */
const DEFAULT_BG = "/static/img/homeBg.jpg";

export default {
  name: "HOME",
  components: {
    Top,
    Bottom,
    MainSearch,
    PinBookmark,
  },
  data() {
    return {
      /**
       * 当前实际展示的背景地址
       */
      backgroundSrc: "",
      /**
       * 背景切换轮次，用于忽略旧地址迟到的加载结果
       */
      bgRequestId: 0,
    };
  },
  computed: {
    ...mapState(useGlobalConfigStore, ["isPhone", "serverConfig", "serverConfigLoaded"]),
    wallpaper() {
      // null 表示配置仍在请求中，空字符串才回退到内置图片。
      return this.serverConfigLoaded ? this.serverConfig.bingImgSrc || "" : null;
    },
    backgroundImg() {
      return this.backgroundSrc ? `url("${this.backgroundSrc}")` : "none";
    },
    /**
     * 底栏下载地址，只在实际展示后端壁纸时提供
     */
    bgDownloadSrc() {
      return this.backgroundSrc === DEFAULT_BG ? "" : this.backgroundSrc;
    },
  },
  watch: {
    wallpaper: {
      handler(src) {
        this.switchBackground(src);
      },
      immediate: true,
    },
  },
  beforeUnmount() {
    this.bgRequestId += 1;
  },
  methods: {
    switchBackground(src) {
      const url = typeof src === "string" ? src.trim() : "";
      const requestId = ++this.bgRequestId;
      this.backgroundSrc = "";
      if (src === null) return;
      if (!url) {
        this.backgroundSrc = DEFAULT_BG;
        return;
      }
      const img = new Image();
      img.onload = () => {
        if (requestId === this.bgRequestId) {
          this.backgroundSrc = url;
        }
      };
      img.onerror = () => {
        if (requestId === this.bgRequestId) {
          this.backgroundSrc = DEFAULT_BG;
        }
      };
      img.src = url;
    },
  },
};
</script>

<style lang="less" scoped>
.main {
  width: 100%;
  min-height: 100vh;
  background-color: #344154;
  background-repeat: no-repeat;
  background-size: cover;

  :deep(.wallpaperOverlay) {
    border-radius: 0.24em;
    color: #fff;
    background-color: rgba(12, 12, 12, 0.82);
  }

  .content {
    min-height: calc(~"100vh" - 1.21rem);
    display: flex;
    flex-direction: column;
    justify-content: space-around;
    gap: 0.2rem;
    @media (max-width: 768px) {
      > div {
        width: 96% !important;
      }
    }
    align-items: center;
  }
}
</style>
