<template>
  <div>
    <a :href="pinObj.url" v-if="pinObj" class="pinBookmarkItem">
      <img :src="pinObj.icon || '/favicon.ico'" class="icon" />
      <PushpinFilled v-if="pinObj.id" class="pinned wallpaperOverlay" title="已固定" />
      <span class="text wallpaperOverlay" :title="pinObj.name">{{ pinObj.name }}</span>
      <a-dropdown :trigger="['click']">
        <span class="action actionShow wallpaperOverlay" title="操作" @click="(e) => e.preventDefault()">...</span>
        <template #overlay>
          <a-menu @click="objAction">
            <a-menu-item key="pinOrNot">{{ pinObj.id ? "取消固定" : "固定书签" }}</a-menu-item>
            <a-menu-item key="editBookmark">修改书签</a-menu-item>
            <a-menu-item key="delete">删除书签</a-menu-item>
          </a-menu>
        </template>
      </a-dropdown>
    </a>
    <div v-else class="pinBookmarkItem" @click="openAdd" title="新增书签并固定到首页">
      <span class="addIcon wallpaperOverlay"><PlusOutlined style="font-size: 1.5em" /></span>
    </div>
    <a-modal v-model:open="showAddBlock" :title="targetNode ? '修改书签' : '新增书签并固定到首页'" :footer="null" @afterClose="targetNode = null">
      <add-bookmark v-if="showAddBlock" :isAdd="targetNode == null" :targetNode="targetNode" addType="bookmark" @close="addBlockClose" />
    </a-modal>
  </div>
</template>

<script>
import ADropdown from "ant-design-vue/es/dropdown";
import AMenu, { MenuItem as AMenuItem } from "ant-design-vue/es/menu";
import { defineAsyncComponent } from "vue";
import { useGlobalConfigStore } from "@/store/globalConfig";
import PlusOutlined from "@ant-design/icons-vue/es/icons/PlusOutlined";
import PushpinFilled from "@ant-design/icons-vue/es/icons/PushpinFilled";
import { useTreeDataStore } from "@/store/treeData";
import HttpUtil from "@/util/HttpUtil";
export default {
  name: "pinBookmarkItem",
  components: {
    ADropdown,
    AMenu,
    AMenuItem,
    AddBookmark: defineAsyncComponent(() => import("@/components/main/things/AddBookmark.vue")),
    PlusOutlined,
    PushpinFilled,
  },
  props: {
    pinObj: Object,
  },
  data() {
    return {
      showAddBlock: false,
      targetNode: null,
    };
  },
  methods: {
    openAdd() {
      if (!useGlobalConfigStore().userInfo) {
        this.$message.info("请登录后添加书签");
        this.$router.push("/public/login");
        return;
      }
      this.showAddBlock = true;
    },
    //关闭新增
    async addBlockClose(type, obj) {
      this.showAddBlock = false;
      if (type === "bookmark" && obj) {
        try {
          await HttpUtil.put("/home/pin", null, { bookmarkId: obj.bookmarkId });
        } catch {
          this.$message.warning("书签已保存，请检查首页固定状态，无需重复添加");
        }
      }
      await useTreeDataStore().refreshHomePinList();
    },
    //下拉菜单点击处理
    async objAction({ key }) {
      let { id, bookmarkId } = this.pinObj;
      let treeData = useTreeDataStore();
      if (key == "pinOrNot") {
        //已固定的取消固定，否则新增固定
        try {
          await (id ? HttpUtil.delete("/home/pin", { id }) : HttpUtil.put("/home/pin", null, { bookmarkId }));
        } finally {
          await treeData.refreshHomePinList();
        }
      } else if (key == "editBookmark") {
        this.targetNode = treeData.getById(bookmarkId);
        if (!this.targetNode) {
          this.$message.warning("未找到书签，请刷新后重试");
          return;
        }
        this.showAddBlock = true;
      } else if (key == "delete") {
        const sessionId = useGlobalConfigStore().sessionId;
        this.$confirm({
          title: "删除书签？",
          content: "这也会删除书签树中的这条书签，且不可恢复。",
          okText: "删除",
          cancelText: "取消",
          onOk: async () => {
            if (!useGlobalConfigStore().isSessionActive(sessionId)) return;
            const body = { pathList: [], bookmarkIdList: [bookmarkId] };
            await HttpUtil.post("/bookmark/batchDelete", null, body);
            await treeData.deleteData(body);
            await treeData.refreshHomePinList();
          },
        });
      }
    },
  },
};
</script>

<style lang="less" scoped>
.pinBookmarkItem {
  margin-top: 0.1rem;
  border-radius: 5px;
  width: 6em;
  height: 5.5em;
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  color: white;
  cursor: pointer;

  .icon {
    width: 2.8em;
    height: 2.8em;
    padding: 0.5em;
    border-radius: 8px;
    background-color: #4a4a4a;
  }

  .text {
    font-size: 0.8em;
    max-width: 5.5em;
    padding: 0.04em 0.24em 0.08em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .addIcon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 0.35em;
  }

  .pinned {
    position: absolute;
    top: 0.05em;
    left: 0.3em;
    padding: 0.2em;
    font-size: 0.12rem;
  }

  .action {
    position: absolute;
    top: 0.05em;
    right: 0.2em;
    visibility: hidden;
    @media (hover: none), (max-width: 768px) {
      visibility: visible;
      padding: 0.08rem;
    }
    padding: 0.06em 0.34em;
    line-height: 1;
  }
}

.pinBookmarkItem:hover {
  background-color: rgba(66, 66, 66, 0.4);

  .action {
    visibility: visible;
  }
}
</style>
