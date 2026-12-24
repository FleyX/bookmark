<template>
  <a-spin :spinning="loading" :delay="300">
    <a-result v-if="loadFailed" status="warning" title="书签数据加载失败" sub-title="服务端数据暂时不可用，请重试。">
      <template #extra>
        <a-button type="primary" @click="retryLoad">重试</a-button>
      </template>
    </a-result>
    <div v-else-if="!initialized" style="min-height: 1.5rem"></div>
    <template v-else>
      <div class="search">
        <main-search :showLocation="true" @location="location" />
      </div>
      <div class="actions">
        <div class="left">
          <span class="myBookmark">我的书签</span>
          <a-tooltip title="刷新书签缓存">
            <a-button @click="refresh(true)" type="primary" shape="circle">
              <SyncOutlined />
            </a-button>
          </a-tooltip>
          <a-tooltip title="多选">
            <a-button type="primary" shape="circle" @click="switchMul">
              <CheckOutlined />
            </a-button>
          </a-tooltip>
          <a-tooltip
            v-if="
              (checkedKeys.length === 0 && (currentSelect == null || currentSelect.type === 1)) ||
              (checkedKeys.length === 1 && checkedNodes[0].type === 1)
            "
            title="添加书签">
            <a-button type="primary" shape="circle" @click="addData">
              <PlusOutlined />
            </a-button>
          </a-tooltip>
          <a-tooltip v-if="currentSelect || checkedKeys.length === 1" title="编辑书签">
            <a-button type="primary" shape="circle" @click="editData">
              <EditOutlined />
            </a-button>
          </a-tooltip>
          <a-tooltip v-if="moveShow" title="移动书签">
            <a-button type="primary" shape="circle">
              <ScissorOutlined />
            </a-button>
          </a-tooltip>
          <a-popconfirm
            v-if="checkedKeys.length > 0 || currentSelect"
            title="此操作同时也会删除子节点数据，确认？"
            ok-text="是"
            cancel-text="否"
            @confirm="deleteBookmarks">
            <a-tooltip title="删除书签">
              <a-button type="danger" shape="circle">
                <DeleteOutlined />
              </a-button>
            </a-tooltip>
          </a-popconfirm>
        </div>
        <div>
          <a-tooltip title="导出书签">
            <a-button @click="exportBookmark" type="primary" shape="circle">
              <ExportOutlined />
            </a-button>
          </a-tooltip>
        </div>
      </div>
      <a-empty v-if="treeData.length == 0" description="无数据，点击上方 + 新增"></a-empty>
      <a-tree
        v-else
        ref="tree"
        :height="treeHeight"
        :tree-data="treeData"
        :loaded-keys="loadedKeys"
        :selected-keys="currentSelect ? [currentSelect.bookmarkId] : []"
        :load-data="loadData"
        :checked-keys="checkedKeys"
        :field-names="fieldNames"
        :expandedKeys="expandedKeys"
        @select="select"
        @expand="expand"
        @check="check"
        blockNode
        :checkable="mulSelect"
        checkStrictly
        :draggable="!isPhone"
        @drop="onDrop">
        <template #title="rec">
          <a-dropdown :trigger="['contextmenu']">
            <div class="titleContext" :title="rec.dataRef.url || rec.dataRef.name">
              <FolderOutlined v-if="!rec.dataRef.isLeaf" />
              <img v-else-if="rec.dataRef.icon.length > 0" :src="rec.dataRef.icon" style="width: 16px" />
              <BookOutlined v-else />
              <span class="nodeName" @click.prevent>
                {{ rec.dataRef.name }}
              </span>
            </div>
            <template #overlay>
              <a-menu @click="rightClick($event, rec.dataRef)">
                <a-menu-item v-if="!rec.dataRef.isLeaf" key="add">新增</a-menu-item>
                <a-menu-item v-else key="copy">复制URL</a-menu-item>
                <a-menu-item v-if="rec.dataRef.isLeaf" key="pin">
                  {{ homePinList.filter((item) => item.id && item.bookmarkId == rec.dataRef.bookmarkId).length > 0 ? "从首页移除" : "固定到首页" }}
                </a-menu-item>
                <a-menu-item key="edit">编辑</a-menu-item>
                <a-menu-item key="delete">删除</a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
        </template>
      </a-tree>
      <!-- 新增、修改 -->
      <a-modal v-model:open="addModal.show" :title="addModal.isAdd ? '新增' : '编辑'" :footer="null">
        <add-bookmark v-if="addModal.show" :isAdd="addModal.isAdd" :targetNode="addModal.targetNode" @close="close" />
      </a-modal>
    </template>
  </a-spin>
</template>

<script>
import ADropdown from "ant-design-vue/es/dropdown";
import AMenu, { MenuItem as AMenuItem } from "ant-design-vue/es/menu";
import ATooltip from "ant-design-vue/es/tooltip";
import AButton from "ant-design-vue/es/button";
import AEmpty from "ant-design-vue/es/empty";
import APopconfirm from "ant-design-vue/es/popconfirm";
import AResult from "ant-design-vue/es/result";
import ASpin from "ant-design-vue/es/spin";
import ATree from "ant-design-vue/es/tree";
import AddBookmark from "@/components/main/things/AddBookmark.vue";
import MainSearch from "@/components/main/Search.vue";
import HttpUtil, { isStaleHttpError } from "@/util/HttpUtil.js";
import { mapState } from "pinia";
import BookOutlined from "@ant-design/icons-vue/es/icons/BookOutlined";
import CheckOutlined from "@ant-design/icons-vue/es/icons/CheckOutlined";
import DeleteOutlined from "@ant-design/icons-vue/es/icons/DeleteOutlined";
import EditOutlined from "@ant-design/icons-vue/es/icons/EditOutlined";
import ExportOutlined from "@ant-design/icons-vue/es/icons/ExportOutlined";
import FolderOutlined from "@ant-design/icons-vue/es/icons/FolderOutlined";
import PlusOutlined from "@ant-design/icons-vue/es/icons/PlusOutlined";
import ScissorOutlined from "@ant-design/icons-vue/es/icons/ScissorOutlined";
import SyncOutlined from "@ant-design/icons-vue/es/icons/SyncOutlined";
import dayjs from "dayjs";
import { downloadFile } from "@/util/FileUtil";
import { useGlobalConfigStore } from "@/store/globalConfig";
import { useTreeDataStore } from "@/store/treeData";
import { loginInit } from "@/store/index";
import { exportBookmarkHtml } from "@/views/manage/bookmarkTree/helper";
export default {
  name: "BookmarkTree",
  components: {
    ADropdown,
    AMenu,
    AMenuItem,
    ATooltip,
    AButton,
    AEmpty,
    APopconfirm,
    AResult,
    ASpin,
    ATree,
    AddBookmark,
    MainSearch,
    BookOutlined,
    CheckOutlined,
    DeleteOutlined,
    EditOutlined,
    ExportOutlined,
    FolderOutlined,
    PlusOutlined,
    ScissorOutlined,
    SyncOutlined,
  },
  data() {
    return {
      treeData: [],
      treeHeight: Math.max(180, window.innerHeight - 190),
      expandedKeys: [], // 已展开的keys
      checkedKeys: [], // 已选择的keys，多选框优先级高于树节点选择
      checkedNodes: [], // 选中的节点数据
      loadedKeys: [], // 已加载数据
      fieldNames: {
        title: "name",
        key: "bookmarkId",
      },
      mulSelect: false, // 多选框是否显示
      currentSelect: null, // 当前树的选择项
      loading: true, // 是否显示loading
      loadFailed: false,
      initialized: false,
      moveShow: false, // 是否显示移动节点
      // 新增书签弹窗相关
      addModal: {
        show: false,
        // 新增、修改目标数据，null说明向根节点增加数据
        targetNode: null,
        // 是否为新增动作
        isAdd: false,
      },
    };
  },
  computed: {
    ...mapState(useTreeDataStore, ["totalTreeData", "homePinList"]),
    ...mapState(useGlobalConfigStore, ["isPhone", "sessionId"]),
  },
  watch: {
    sessionId() {
      this.initialized = false;
      this.addModal = { show: false, targetNode: null, isAdd: false };
      this.resetData();
    },
    totalTreeData() {
      if (this.initialized) {
        this.syncTreeView();
      }
    },
  },
  async mounted() {
    window.addEventListener("resize", this.resizeTree);
    useTreeDataStore().showRefreshToast = true;
    await this.loadBookmarkData();
  },
  beforeUnmount() {
    window.removeEventListener("resize", this.resizeTree);
    useTreeDataStore().showRefreshToast = false;
  },
  methods: {
    resizeTree() {
      this.treeHeight = Math.max(180, window.innerHeight - 190);
    },
    async loadBookmarkData() {
      this.loading = true;
      this.loadFailed = false;
      this.initialized = false;
      try {
        await loginInit();
        const globalConfig = useGlobalConfigStore();
        await useTreeDataStore().ensureDataOk(globalConfig.sessionId, globalConfig.userInfo?.userId);
        this.resetData();
        this.initialized = true;
      } catch {
        this.loadFailed = true;
        this.loading = false;
      }
    },
    retryLoad() {
      this.loadBookmarkData();
    },
    /**
     * 加载数据，兼容treeNode为id
     */
    loadData(treeNode) {
      return new Promise((resolve) => {
        const data = typeof treeNode === "number" ? useTreeDataStore().getById(treeNode) : treeNode.dataRef;
        let newPath = data.path + "." + data.bookmarkId;
        if (!this.totalTreeData[newPath]) {
          this.totalTreeData[newPath] = [];
        }
        data.children = this.totalTreeData[newPath];
        this.loadedKeys.push(data.bookmarkId);
        resolve();
      });
    },
    /**
     * 刷新书签数据
     */
    async refresh(deleteCache) {
      if (deleteCache) {
        this.loading = true;
        try {
          await useTreeDataStore().refresh();
        } catch {
          return;
        } finally {
          this.loading = false;
        }
      }
      this.resetData();
    },
    /**
     * 重置当前data中书签相关数据
     */
    resetData() {
      this.treeData = this.totalTreeData[""] || [];
      this.expandedKeys = [];
      this.checkedKeys = [];
      this.checkedNodes = [];
      this.loadedKeys = [];
      this.currentSelect = null;
      this.mulSelect = false;
      this.loading = false;
    },
    syncTreeView() {
      this.treeData = this.totalTreeData[""] || [];
      const treeStore = useTreeDataStore();
      // 同账号后台回填后，重新绑定已经显示的目录和当前选中的节点。
      this.loadedKeys = [...new Set([...this.loadedKeys, ...this.expandedKeys])].filter((id) => {
        const node = treeStore.getById(id);
        if (!node || node.isLeaf) {
          return false;
        }
        node.children = this.totalTreeData[`${node.path}.${node.bookmarkId}`] || [];
        return true;
      });
      const loaded = new Set(this.loadedKeys);
      this.expandedKeys = this.expandedKeys.filter((id) => loaded.has(id));
      this.checkedNodes = this.checkedKeys.map((id) => treeStore.getById(id)).filter(Boolean);
      this.checkedKeys = this.checkedNodes.map((node) => node.bookmarkId);
      this.currentSelect = this.currentSelect ? treeStore.getById(this.currentSelect.bookmarkId) : null;
    },
    /**
     * 树节点展开
     */
    expand(expandedKeys) {
      this.expandedKeys = expandedKeys;
    },
    check(checkedObj, { checked, node }) {
      const item = node.dataRef;
      if (checked) {
        this.checkedKeys.push(item.bookmarkId);
        this.checkedNodes.push(item);
      } else {
        this.checkedKeys.splice(this.checkedKeys.indexOf(item.bookmarkId), 1);
        this.checkedNodes.splice(
          this.checkedNodes.findIndex((item1) => item1.bookmarkId === item.bookmarkId),
          1,
        );
      }
    },
    select(key, { selected, node }) {
      const item = node.dataRef;
      if (item.type === 1) {
        if (selected && this.mulSelect === false) {
          this.currentSelect = item;
        } else {
          this.currentSelect = null;
        }
        if (this.expandedKeys.includes(item.bookmarkId)) {
          this.expandedKeys = this.expandedKeys.filter((id) => id !== item.bookmarkId);
        } else {
          this.expandedKeys = [...this.expandedKeys, item.bookmarkId];
        }
      } else {
        HttpUtil.post("/bookmark/visitNum", { id: item.bookmarkId }, null);
        window.open(item.url);
      }
    },
    //切换多选
    switchMul() {
      if (this.mulSelect) {
        this.mulSelect = false;
        this.checkedKeys = [];
        this.checkedNodes = [];
      } else {
        this.mulSelect = true;
        this.currentSelect = null;
      }
    },
    async deleteBookmarks() {
      if (this.loading) {
        return;
      }
      const bookmarkIdList = [];
      const pathList = [];
      const nodes = this.mulSelect ? this.checkedNodes : [this.currentSelect].filter(Boolean);
      for (const item of nodes) {
        if (item.type === 1) {
          pathList.push(item.path + "." + item.bookmarkId);
        } else {
          bookmarkIdList.push(item.bookmarkId);
        }
      }
      if (nodes.length === 0) {
        this.$message.warning("请选择后再进行操作");
        return;
      }
      this.loading = true;
      try {
        await HttpUtil.post("/bookmark/batchDelete", null, { pathList, bookmarkIdList });
        await useTreeDataStore().deleteData({ pathList, bookmarkIdList });
        this.checkedNodes = [];
        this.checkedKeys = [];
        this.currentSelect = null;
        this.mulSelect = false;
        this.syncTreeView();
      } catch {
        // HttpUtil 已显示错误，保留选择供重试。
      } finally {
        this.loading = false;
      }
    },
    async editData() {
      this.addModal.show = true;
      this.addModal.isAdd = false;
      this.addModal.targetNode = this.currentSelect || (this.checkedNodes.length > 0 ? this.checkedNodes[0] : null);
    },
    async addData() {
      this.addModal.show = true;
      this.addModal.isAdd = true;
      this.addModal.targetNode = this.currentSelect || (this.checkedNodes.length > 0 ? this.checkedNodes[0] : null);
    },
    async location(item) {
      this.resetData();
      this.expandedKeys = item.path.split(".").filter(Boolean).map(Number);
      for (const id of this.expandedKeys) {
        this.loadData(id);
      }
      this.currentSelect = item;
      await this.$nextTick();
      this.$refs.tree?.scrollTo({ key: item.bookmarkId });
    },
    /**
     * 关闭弹窗
     * @param isUpload 说明为上传书签文件，需要刷新缓存数据
     */
    async close(type) {
      if (type === "file") {
        this.refresh(true);
      }
      this.addModal = {
        show: false,
        targetNode: null,
        isAdd: false,
      };
    },
    async onDrop(info) {
      const sessionId = this.sessionId;
      if (this.loading) {
        return;
      }
      const treeData = useTreeDataStore();
      const body = treeData.getMoveRequest(info);
      if (!body) {
        this.$message.warning("无法移动到该位置");
        return;
      }
      this.loading = true;
      treeData.beginMutation();
      try {
        try {
          await HttpUtil.post("/bookmark/moveNode", null, body);
        } finally {
          if (this.sessionId === sessionId) {
            treeData.endMutation();
          }
        }
        if (this.sessionId === sessionId) {
          this.$message.success("移动完成");
          await treeData.refresh();
        }
      } catch (error) {
        if (this.sessionId === sessionId && !isStaleHttpError(error)) {
          treeData.scheduleSnapshotRefresh();
        }
      } finally {
        if (this.sessionId === sessionId) {
          this.loading = false;
        }
      }
    },
    //右键点击
    async rightClick({ key }, item) {
      if (key === "copy") {
        try {
          await navigator.clipboard.writeText(item.url);
          this.$message.success("复制成功");
        } catch (error) {
          console.error(error);
          this.$message.error("复制失败");
        }
        return;
      }
      //清楚多选状态，并设置当前选中
      this.mulSelect = false;
      this.checkedKeys = [];
      this.checkedNodes = [];
      this.currentSelect = item;
      if (key === "add") {
        this.addData();
      } else if (key === "delete") {
        this.$confirm({
          title: "确认删除？",
          content: "将删除当前节点和所有子节点，且不可恢复",
          onOk: async () => {
            await this.deleteBookmarks();
          },
        });
      } else if (key === "edit") {
        this.editData();
      } else if (key === "pin") {
        let pin = this.homePinList.filter((one) => one.id && one.bookmarkId == item.bookmarkId);
        if (pin.length > 0) {
          await HttpUtil.delete("/home/pin", { id: pin[0].id });
        } else {
          await HttpUtil.put("/home/pin", null, { bookmarkId: item.bookmarkId });
        }
        await useTreeDataStore().refreshHomePinList();
      }
    },
    /**
     * 书签文件导出
     */
    exportBookmark() {
      const content = exportBookmarkHtml(this.totalTreeData);
      downloadFile(dayjs().format("YYYY-MM-DD") + "导出书签.html", content);
    },
  },
};
</script>

<style lang="less" scoped>
.actions {
  min-height: 0.42rem;
  flex-wrap: wrap;
  display: flex;
  align-items: center;
  justify-content: space-between;

  .left {
    display: flex;
    justify-items: center;
  }
}
.myBookmark {
  font-size: 0.25rem;
  font-weight: 600;
}
:deep(.ant-tree-node-content-wrapper) {
  min-width: 0;
}
.titleContext {
  display: flex;
  align-items: center;
  .nodeName {
    padding-left: 0.4em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}
@media (max-width: 500px) {
  .myBookmark {
    font-size: 0.18rem;
  }
  :deep(.ant-tree-indent-unit) {
    width: 0.12rem;
  }
}
</style>
