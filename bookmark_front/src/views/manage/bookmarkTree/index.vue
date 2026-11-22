<template>
  <a-spin :spinning="loading" :delay="300">
    <a-result v-if="loadFailed" status="warning" title="书签数据加载失败" sub-title="服务端数据暂时不可用，请重试。">
      <template #extra>
        <a-button type="primary" @click="retryLoad">重试</a-button>
      </template>
    </a-result>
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
            <div class="titleContext" :title="rec.dataRef.url">
              <FolderOutlined v-if="!rec.dataRef.isLeaf" />
              <img v-else-if="rec.dataRef.icon.length > 0" :src="rec.dataRef.icon" style="width: 16px" />
              <BookOutlined v-else />
              <span @click.prevent style="display: inline-block; min-width: 50%; padding-left: 0.4em">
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
import AddBookmark from "@/components/main/things/AddBookmark.vue";
import MainSearch from "@/components/main/Search.vue";
import HttpUtil, { isStaleHttpError } from "@/util/HttpUtil.js";
import { mapState } from "pinia";
import {
  BookOutlined,
  CheckOutlined,
  DeleteOutlined,
  EditOutlined,
  ExportOutlined,
  FolderOutlined,
  PlusOutlined,
  ScissorOutlined,
  SyncOutlined,
} from "@ant-design/icons-vue";
import dayjs from "dayjs";
import { downloadFile } from "@/util/FileUtil";
import { useGlobalConfigStore } from "@/store/globalConfig";
import { useTreeDataStore } from "@/store/treeData";
import { loginInit } from "@/store/index";
import { dealList, exportFileHead } from "@/views/manage/bookmarkTree/helper";
export default {
  name: "BookmarkTree",
  components: {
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
      this.addModal = { show: false, targetNode: null, isAdd: false };
      this.resetData();
    },
    totalTreeData() {
      this.syncTreeView();
    },
  },
  async mounted() {
    useTreeDataStore().showRefreshToast = true;
    await this.loadBookmarkData();
  },
  beforeUnmount() {
    useTreeDataStore().showRefreshToast = false;
  },
  methods: {
    async loadBookmarkData() {
      this.loading = true;
      this.loadFailed = false;
      try {
        await loginInit();
        const globalConfig = useGlobalConfigStore();
        await useTreeDataStore().ensureDataOk(globalConfig.sessionId, globalConfig.userInfo?.userId);
        this.resetData();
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
      console.log("加载数据", treeNode);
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
      console.log("重置数据");
      this.treeData = this.totalTreeData[""] || [];
      this.expandedKeys = [];
      this.checkedKeys = [];
      this.checkedNodes = [];
      this.loadedKeys = [];
      this.currentSelect = null;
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
    expand(expandedKeys, { expanded, node }) {
      if (expanded) {
        const item = node.dataRef;
        this.expandedKeys = [
          ...item.path
            .split(".")
            .filter((item) => item.length > 0)
            .map((item) => parseInt(item)),
          item.bookmarkId,
        ];
      } else {
        this.expandedKeys.pop();
      }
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
        const index = this.expandedKeys.indexOf(item.bookmarkId);
        if (index > -1) {
          this.expandedKeys.splice(index, 1);
        } else {
          this.expandedKeys = [
            ...item.path
              .split(".")
              .filter((item) => item.length > 0)
              .map((item) => parseInt(item)),
            item.bookmarkId,
          ];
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
      } else {
        this.mulSelect = true;
        this.currentSelect = null;
      }
    },
    async deleteBookmarks() {
      // 删除，如果有多选，删除多选，否则删除树节点选中项
      const bookmarkIdList = [];
      const pathList = [];
      if (this.checkedNodes) {
        this.checkedNodes.forEach((item) =>
          item.type === 1 ? pathList.push(item.path + "." + item.bookmarkId) : bookmarkIdList.push(item.bookmarkId),
        );
      }
      if (this.currentSelect) {
        this.currentSelect.type === 1
          ? pathList.push(this.currentSelect.path + "." + this.currentSelect.bookmarkId)
          : bookmarkIdList.push(this.currentSelect.bookmarkId);
      }
      if (pathList.length === 0 && bookmarkIdList.length === 0) {
        this.$message.warn("请选择后再进行操作");
        return;
      }
      this.loading = true;
      await HttpUtil.post("/bookmark/batchDelete", null, { pathList, bookmarkIdList });
      await useTreeDataStore().deleteData({ pathList, bookmarkIdList });
      //删除已经被删除的数据
      pathList.forEach((item) => {
        const id = parseInt(item.split(".").reverse()[0]);
        let index = this.loadedKeys.indexOf(id);
        if (index > -1) {
          this.loadedKeys.splice(index, 1);
        }
        index = this.expandedKeys.indexOf(id);
        if (index > -1) {
          this.expandedKeys.splice(index, 1);
        }
      });
      this.checkedNodes = [];
      this.checkedKeys = [];
      this.currentSelect = null;
      this.loading = false;
      this.mulSelect = false;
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
      console.log(item);
      this.refresh(false);
      this.expandedKeys = item.path
        .split(".")
        .filter((one) => one.length > 0)
        .map((one) => parseInt(one));
      this.loadedKeys = item.path
        .split(".")
        .filter((one) => one.length > 0)
        .map((one) => parseInt(one));
      this.expandedKeys.forEach(async (one) => await this.loadData(one));
      this.currentSelect = item;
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
      const globalConfig = useGlobalConfigStore();
      const sessionId = globalConfig.sessionId;
      const owner = globalConfig.userInfo?.userId;
      const target = info.node.dataRef;
      if (!info.dropToGap && target.type === 0) {
        this.$message.error("无法移动到书签内部");
        return;
      }
      this.loading = true;
      const treeData = useTreeDataStore();
      treeData.beginMutation();
      try {
        const body = await treeData.moveNode(info);
        if (!globalConfig.isSessionActive(sessionId)) {
          return;
        }
        await HttpUtil.post("/bookmark/moveNode", null, body);
        this.$message.success("移动完成");
      } catch (error) {
        console.error(error);
        if (!isStaleHttpError(error)) {
          this.$message.error("后台移动失败，将自动刷新书签数据");
        }
      } finally {
        if (globalConfig.isSessionActive(sessionId) && globalConfig.userInfo?.userId === owner) {
          treeData.endMutation();
          treeData.scheduleSnapshotRefresh();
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
      let map = this.totalTreeData;
      let root = document.createElement("DL");
      dealList(root, map[""], map);
      let content = exportFileHead + root.outerHTML;
      downloadFile(dayjs().format("YYYY-MM-DD") + "导出书签.html", content);
    },
  },
};
</script>

<style lang="less" scoped>
.actions {
  height: 0.42rem;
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
.titleContext {
  display: flex;
  align-items: center;
}
</style>
