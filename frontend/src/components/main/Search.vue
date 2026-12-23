<template>
  <div class="search">
    <div :class="{ listShow: showResults }" class="newSearch">
      <input ref="searchInput" class="input" type="text" v-model="value" @keydown="keyPress" @focus="inputFocus" @blur="inputBlur" />
      <div class="action">
        <a-dropdown :trigger="['click']">
          <a-tooltip title="点击切换网页搜索">
            <button type="button" class="engine" :title="checkedSearchEngine.name" @click="searchIconClick">
              <my-icon :type="checkedSearchEngine.icon" />
              <span>{{ checkedSearchEngine.name }}</span>
            </button>
          </a-tooltip>
          <template #overlay>
            <a-menu @click="searchEngineChange">
              <a-menu-item v-for="item in searchEngineList" :key="item.id">{{ item.name }}</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
        <SearchOutlined class="icon" @click="submit(true)" />
      </div>
    </div>
    <div v-if="showResults" class="searchContent">
      <div v-if="!list.length" class="noMatches" role="status">未找到匹配的书签</div>
      <div
        class="listItem"
        :class="{ itemActive: index == selectIndex }"
        v-for="(item, index) in list"
        :key="item.bookmarkId"
        @mousedown="itemClick(index)"
        :id="'bookmark:' + item.bookmarkId">
        <div class="name" target="_blank" :title="item.url">
          {{ item.name }}
        </div>
        <div class="icons">
          <a-tooltip title="定位到书签树中" v-if="showLocation">
            <AimOutlined style="color: white; font-size: 1.3em" @mousedown="location($event, item)" />
          </a-tooltip>
          <a-tooltip title="复制链接">
            <CopyOutlined
              style="color: white; font-size: 1.3em; padding-left: 0.5em"
              class="search-copy-to-board"
              @mousedown.prevent="copy($event, item)" />
          </a-tooltip>
          <PushpinOutlined
            v-if="!homePinBookmarkIdMap[item.bookmarkId]"
            style="color: white; font-size: 1.3em; padding-left: 0.5em"
            title="固定到首页"
            @mousedown.prevent="pinBookmark($event, item)" />
        </div>
      </div>
    </div>
    <a ref="targetA" style="left: 1000000px" />
  </div>
</template>

<script>
import ADropdown from "ant-design-vue/es/dropdown";
import AMenu, { MenuItem as AMenuItem } from "ant-design-vue/es/menu";
import ATooltip from "ant-design-vue/es/tooltip";
import { mapState } from "pinia";
import AimOutlined from "@ant-design/icons-vue/es/icons/AimOutlined";
import CopyOutlined from "@ant-design/icons-vue/es/icons/CopyOutlined";
import PushpinOutlined from "@ant-design/icons-vue/es/icons/PushpinOutlined";
import SearchOutlined from "@ant-design/icons-vue/es/icons/SearchOutlined";
import HttpUtil from "@/util/HttpUtil";
import { useGlobalConfigStore } from "@/store/globalConfig";
import { useTreeDataStore } from "@/store/treeData";
import { createBookmarkSearchCache } from "@/util/BookmarkSearchUtil";

// 与新账号的默认引擎保持一致。访客仅在当前页面切换。
const GUEST_ENGINES = [
  { id: "baidu", icon: "icon-baidu", name: "百度", url: "https://www.baidu.com/s?ie=UTF-8&wd=%s" },
  { id: "bing", icon: "icon-bing", name: "必应", url: "https://www.bing.com/search?q=%s" },
  { id: "google", icon: "icon-google", name: "谷歌", url: "https://www.google.com/search?q=%s" },
];
const DEFAULT_SEARCH_ENGINE = GUEST_ENGINES[0];
const searchCache = createBookmarkSearchCache();

export default {
  name: "MainSearch",
  components: { ADropdown, AMenu, AMenuItem, ATooltip, AimOutlined, CopyOutlined, PushpinOutlined, SearchOutlined },
  props: {
    showLocation: Boolean, //是否显示定位等按钮
  },
  data() {
    return {
      value: "",
      focused: false,
      list: [],
      //上下选中
      selectIndex: null,
      searchEngineList: [],
      checkedSearchEngine: DEFAULT_SEARCH_ENGINE,
      changingEngine: false,
    };
  },
  mounted() {
    this.loadSearchEngine().catch(() => {});
  },
  computed: {
    showResults() {
      return this.focused && this.userInfo != null && this.value.trim().length > 0;
    },
    ...mapState(useTreeDataStore, ["totalTreeData", "homePinBookmarkIdMap", "localChangeSequence"]),
    ...mapState(useGlobalConfigStore, ["userInfo"]),
  },
  watch: {
    value(newVal) {
      this.search(newVal);
    },
    userInfo() {
      this.list = [];
      this.selectIndex = null;
      this.searchEngineList = [];
      this.checkedSearchEngine = DEFAULT_SEARCH_ENGINE;
      this.loadSearchEngine().catch(() => {});
    },
    totalTreeData() {
      if (this.value) {
        this.search(this.value);
      }
    },
    localChangeSequence() {
      if (this.value) {
        this.search(this.value);
      }
    },
  },
  methods: {
    async loadSearchEngine() {
      const globalConfig = useGlobalConfigStore();
      const sessionId = globalConfig.sessionId;
      const owner = globalConfig.userInfo?.userId;
      if (owner == null) {
        this.searchEngineList = globalConfig.token ? [] : GUEST_ENGINES;
        return;
      }
      const list = await HttpUtil.get("/searchEngine/list");
      if (!globalConfig.isSessionActive(sessionId) || globalConfig.userInfo?.userId !== owner) {
        return;
      }
      this.searchEngineList = list;
      this.checkedSearchEngine = this.searchEngineList.find((item) => item.checked === 1) || DEFAULT_SEARCH_ENGINE;
    },
    searchIconClick() {
      if (!this.searchEngineList.length) {
        this.loadSearchEngine().catch(() => {});
      }
    },
    search(content) {
      let val = content.toLocaleLowerCase().trim();
      if (val === "" || this.userInfo == null) {
        this.list = [];
      } else {
        this.list = this.dealSearch(val);
      }
      this.selectIndex = null;
    },
    //下方列表点击
    itemClick(index) {
      this.selectIndex = index;
      this.submit();
    },
    //搜索或者跳转到书签
    submit(forceSearch) {
      let url;
      if (forceSearch || this.selectIndex == null) {
        //说明使用网页搜索
        if (!this.userInfo && useGlobalConfigStore().token) {
          this.$message.info("尚未加载个人设置，请稍后重试或刷新页面");
          return;
        }
        if (this.changingEngine) {
          this.$message.info("正在切换搜索引擎，请稍候");
          return;
        }
        if (this.userInfo && !this.searchEngineList.length) {
          this.loadSearchEngine().catch(() => {});
          this.$message.info("正在加载搜索引擎，请稍后重试");
          return;
        }
        const template = this.checkedSearchEngine.url;
        if (!/^https?:\/\//i.test(template) || !template.includes("%s")) {
          this.$message.error("请在个人中心检查搜索引擎地址");
          return;
        }
        url = template.replaceAll("%s", encodeURIComponent(this.value));
      } else {
        //说明跳转到书签
        let bookmark = this.list[this.selectIndex];
        HttpUtil.post("/bookmark/visitNum", { id: bookmark.bookmarkId });
        url = bookmark.url;
      }
      let a = this.$refs["targetA"];
      a.href = url;
      a.click();
    },
    inputBlur() {
      this.focused = false;
    },
    inputFocus() {
      this.focused = true;
    },
    //定位到书签树中
    location(event, item) {
      this.$emit("location", item);
      event.stopPropagation();
    },
    /**
     * 键盘事件处理
     */
    keyPress(e) {
      if (e.isComposing) return;
      if (e.key === "Enter") {
        this.submit();
        return this.stopDefault(e);
      } else if (this.list.length > 0) {
        if (e.key === "ArrowUp") {
          this.selectIndex = this.selectIndex == null ? this.list.length - 1 : this.selectIndex == 0 ? null : this.selectIndex - 1;
          return this.stopDefault(e);
        } else if (e.key === "ArrowDown" || e.key === "Tab") {
          this.selectIndex = this.selectIndex == null ? 0 : this.selectIndex == this.list.length - 1 ? null : this.selectIndex + 1;
          return this.stopDefault(e);
        }
      }
    },
    //修改默认搜索引擎
    async searchEngineChange(item) {
      const target = this.searchEngineList.find((one) => one.id === item.key);
      if (!target || this.changingEngine) return;
      if (!this.userInfo) {
        this.checkedSearchEngine = target;
        return;
      }
      this.changingEngine = true;
      try {
        await HttpUtil.post("/searchEngine/setChecked", null, { id: item.key });
        this.checkedSearchEngine = target;
      } catch {
        // 其他标签页可能已删除该引擎。
        await this.loadSearchEngine().catch(() => {});
      } finally {
        this.changingEngine = false;
      }
    },
    //固定书签到首页
    async pinBookmark(event, { bookmarkId }) {
      this.stopDefault(event);
      await HttpUtil.put("/home/pin", null, { bookmarkId });
      await useTreeDataStore().refreshHomePinList();
    },
    dealSearch(content) {
      return searchCache.search(this.totalTreeData, this.localChangeSequence, content);
    },
    //复制
    async copy(event, item) {
      this.stopDefault(event);
      try {
        await navigator.clipboard.writeText(item.url);
        this.$message.success("复制成功");
      } catch (err) {
        console.error(err);
        this.$message.error("复制失败");
      }
    },
    /**
     * 阻止默认事件
     */
    stopDefault(e) {
      e.preventDefault();
      e.stopPropagation();
      return false;
    },
  },
};
</script>

<style lang="less" scoped>
@inputBgColor: rgb(74, 74, 74);
@listBgColor: #2b2b2b;
@textColor: white;
@listActiveBgColor: #454545;
.search {
  position: relative;

  .listShow {
    border-bottom-left-radius: 0 !important;
    border-bottom-right-radius: 0 !important;
  }

  .newSearch {
    display: flex;
    align-items: center;
    background-color: @inputBgColor;
    border-radius: 0.18rem;
    overflow: hidden;
    font-size: 1.2em;
    color: @textColor;

    .input {
      min-width: 0;
      flex: 1;
      border: 0;
      background-color: @inputBgColor;
      padding: 0.1rem;
      padding-left: 0.19rem;
      outline: none;
    }

    .action {
      padding: 0.1rem;
      padding-right: 0.19rem;
      display: flex;
      align-items: center;

      .engine {
        display: flex;
        align-items: center;
        gap: 0.04rem;
        background: none;
        border: 0;
        padding: 0;
        margin-right: 0.1rem;
        color: inherit;
        cursor: pointer;
        font-size: 0.14rem;

        span:last-child {
          max-width: 5em;
          overflow: hidden;
          text-overflow: ellipsis;
          white-space: nowrap;
        }
      }

      .icon {
        color: @textColor;
        cursor: pointer;
        font-size: 1.3em;
      }
    }
  }

  .searchContent {
    position: absolute;
    width: 100%;
    background: @listBgColor;
    z-index: 1;
    border-top: 1px solid white;
    border-bottom-left-radius: 0.18rem;
    border-bottom-right-radius: 0.18rem;
    overflow: hidden;

    .noMatches {
      padding: 0.1rem 0.19rem;
      font-size: 0.14rem;
      color: @textColor;
    }

    .listItem {
      font-size: 0.16rem;
      display: flex;
      align-items: center;
      height: 0.3rem;
      line-height: 0.3rem;
      color: @textColor;
      margin: 0.05rem 0 0.05rem 0;
      padding: 0 0.19rem 0 0.19rem;
      cursor: pointer;

      .name {
        padding-right: 1em;
        min-width: 0;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }

      .icons {
        flex-shrink: 0;
        display: none;
        align-items: center;
      }
    }

    .listItem:hover {
      background-color: @listActiveBgColor;
    }

    .itemActive {
      background-color: @listActiveBgColor;
    }

    @media (hover: none), (max-width: 500px) {
      .listItem .icons {
        display: flex;
      }
    }

    .listItem:hover .icons {
      display: flex;
    }
  }
}
</style>
