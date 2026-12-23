<template>
  <div class="ssoAddBookmark">
    <div class="body">
      <div>
        <div role="status" v-if="missingPageData">旧版插件未提供完整的网页信息，请手动填写标题和网址。</div>
        <a-input :disabled="busy" placeholder="标题" v-model:value="form.name" @pressEnter="addBookmark" ref="nameInput" />
        <a-input :disabled="busy" placeholder="网址" v-model:value="form.url" @pressEnter="addBookmark" />
      </div>
      <div class="list">
        <div class="path">
          <div>保存路径:</div>
          <a-breadcrumb>
            <a-breadcrumb-item class="breadItem"><span @click="breadClick(null)">根</span></a-breadcrumb-item>
            <a-breadcrumb-item class="breadItem" v-for="item in breadList" :key="item.bookmarkId">
              <span @click="breadClick(item)">{{ item.name.length > 4 ? item.name.substr(0, 3) + "..." : item.name }}</span>
            </a-breadcrumb-item>
          </a-breadcrumb>
        </div>
        <div v-if="loadFailed" role="alert">
          目录读取失败，
          <a-button type="link" @click="retry">重试</a-button>
        </div>
        <div v-else-if="!isInit" role="status">正在读取目录...</div>
        <div v-else-if="!dataList.length">当前目录为空</div>
        <div v-else class="folderList">
          <div :class="{ item: true, bg: item.type == 1 }" v-for="item in dataList" :key="item.bookmarkId" :title="item.url">
            <span class="text" @click="folderClick(item)">{{ item.name }}</span>
            <a-popconfirm
              :disabled="busy"
              class="actionBar"
              placement="left"
              title="确认删除?"
              ok-text="是"
              cancel-text="否"
              @confirm="deleteOne(item, $event)">
              <DeleteOutlined />
            </a-popconfirm>
          </div>
        </div>
      </div>
    </div>

    <div class="action">
      <div v-if="showAddInput" style="display: flex">
        <a-input v-model:value="addFolderName" style="width: 8em" @pressEnter="addFolder" ref="folderInput" />
        <a-button shape="circle" @click="showAddInput = false"><CloseOutlined /></a-button>
        <a-button :loading="busy" type="primary" shape="circle" @click="addFolder"><CheckOutlined /></a-button>
      </div>
      <a-button v-else :disabled="busy || !isInit" type="link" @click="showFolderInput">新建文件夹</a-button>
      <div>
        <a-button :disabled="busy" @click="closeIframe">取消</a-button>
        <a-button :disabled="busy || !isInit" type="primary" @click="addBookmark">{{ breadList.length === 0 ? "保存到根" : "保存" }}</a-button>
      </div>
    </div>
  </div>
</template>

<script>
import ABreadcrumb, { BreadcrumbItem as ABreadcrumbItem } from "ant-design-vue/es/breadcrumb";
import AButton from "ant-design-vue/es/button";
import AInput from "ant-design-vue/es/input";
import APopconfirm from "ant-design-vue/es/popconfirm";
import { loginInit } from "@/store";
import HttpUtil from "@/util/HttpUtil";
import { mapState } from "pinia";
import CheckOutlined from "@ant-design/icons-vue/es/icons/CheckOutlined";
import CloseOutlined from "@ant-design/icons-vue/es/icons/CloseOutlined";
import DeleteOutlined from "@ant-design/icons-vue/es/icons/DeleteOutlined";
import { useTreeDataStore } from "@/store/treeData";
export default {
  name: "AddBookmark",
  components: { ABreadcrumb, ABreadcrumbItem, AButton, AInput, APopconfirm, CheckOutlined, CloseOutlined, DeleteOutlined },
  data() {
    return {
      loadFailed: false,
      busy: false,
      missingPageData: false,
      breadList: [],
      showAddInput: false,
      addFolderName: "",
      form: {
        name: null,
        url: null,
        icon: null,
        iconUrl: null,
        type: 0,
        path: "",
      },
    };
  },
  computed: {
    ...mapState(useTreeDataStore, ["totalTreeData", "isInit"]),
    dataList() {
      let path = this.getCurrentPath();
      return this.totalTreeData[path] ? this.totalTreeData[path] : [];
    },
  },
  mounted() {
    window.addEventListener("message", this.receiveBookmark);
    window.parent.postMessage({ code: "getBookmarkData", receiver: "content" }, "*");
    this.$refs.nameInput.focus();
    this.retry();
  },
  unmounted() {
    window.removeEventListener("message", this.receiveBookmark);
  },
  methods: {
    retry() {
      this.loadFailed = false;
      loginInit().catch(() => {
        this.loadFailed = true;
      });
    },
    receiveBookmark(event) {
      if (event.source !== window.parent || event.data?.code !== "addBookmarkAction" || !event.data.data) return;
      window.removeEventListener("message", this.receiveBookmark);
      const data = event.data.data;
      let { name, url } = data;
      // Chrome 可能不向旧插件提供 tab.title 和 tab.url。跨源时 referrer 可能仅有站点地址，不能据此收藏。
      if (window.parent !== window && (!name || !url)) {
        try {
          name ||= window.parent.document.title;
          url ||= window.parent.location.href;
        } catch {
          // 无法读取跨源主页面，保留手动输入。
        }
      }
      this.missingPageData = !name || !url;
      this.form.name ||= name;
      this.form.url ||= url;
      this.form.icon = data.icon;
      this.form.iconUrl = data.iconUrl;
    },
    closeIframe() {
      window.parent.postMessage({ code: "closeIframe", receiver: "content" }, "*");
    },
    async addBookmark() {
      if (this.busy || !this.isInit) return;
      if (!this.form.name?.trim() || !this.form.url?.trim()) {
        this.$message.error("请填写标题和网址");
        return;
      }
      this.busy = true;
      this.form.path = this.getCurrentPath();
      try {
        const res = await HttpUtil.put("/bookmark", null, this.form);
        this.$message.success("添加成功");
        setTimeout(this.closeIframe, 500);
        await useTreeDataStore().addNode({ sourceNode: this.breadList.at(-1) ?? null, targetNode: res });
      } catch {
        this.busy = false;
      }
    },
    //面包屑点击
    async breadClick(item) {
      if (this.busy) return;
      //点击最后一个无效
      if (item == null && this.breadList.length == 0) {
        return;
      }
      if (item === this.breadList[this.breadList.length - 1]) {
        return;
      }
      if (item == null) {
        this.breadList = [];
      } else {
        let index = this.breadList.indexOf(item);
        this.breadList = [...this.breadList.slice(0, index + 1)];
      }
    },
    //点击文件夹
    folderClick(item) {
      if (item.type !== 1 || this.busy) return;
      this.form.path = item.path + "." + item.bookmarkId;
      this.breadList.push(item);
    },
    //新增文件夹
    async addFolder() {
      if (this.busy || !this.isInit) return;
      let length = this.addFolderName.trim().length;
      if (length == 0) {
        this.$message.error("文件夹名称不为空");
        return;
      }
      if (length > 200) {
        this.$message.error("文件夹名称长度不能大于200");
        return;
      }
      let form = {
        name: this.addFolderName,
        path: this.getCurrentPath(),
        type: 1,
        url: "",
      };
      this.busy = true;
      try {
        const res = await HttpUtil.put("/bookmark", null, form);
        await useTreeDataStore().addNode({ sourceNode: this.breadList.at(-1) ?? null, targetNode: res });
        this.addFolderName = "";
        this.showAddInput = false;
        this.$message.success("新增成功");
      } finally {
        this.busy = false;
      }
    },
    //获取当前文件夹路径
    getCurrentPath() {
      if (this.breadList.length == 0) {
        return "";
      } else {
        let lastOne = this.breadList[this.breadList.length - 1];
        return lastOne.path + "." + lastOne.bookmarkId;
      }
    },
    //删除一个
    async deleteOne(item) {
      let body = { pathList: [], bookmarkIdList: [] };
      item.type == 0 ? body.bookmarkIdList.push(item.bookmarkId) : body.pathList.push(item.path + "." + item.bookmarkId);
      if (this.busy) return;
      this.busy = true;
      try {
        await HttpUtil.post("/bookmark/batchDelete", null, body);
        await useTreeDataStore().deleteData(body);
        this.$message.success("删除成功");
      } finally {
        this.busy = false;
      }
    },
    //显示输入框
    showFolderInput() {
      this.showAddInput = true;
      this.$nextTick(() => this.$refs.folderInput.focus());
    },
  },
};
</script>

<style lang="less" scoped>
.ssoAddBookmark {
  display: flex;
  flex-direction: column;
  padding: 0.5em;
  padding-bottom: 1em;
  background: white;
  width: 100%;
  height: 100vh;

  .body {
    flex: 1;
    height: 0;
    display: flex;
    flex-direction: column;

    .list {
      padding-top: 1em;
      display: flex;
      flex-direction: column;
      flex: 1;
      height: 0;

      .path {
        display: flex;
        overflow: auto;
        font-size: 0.9em;

        .breadItem {
          cursor: pointer;
        }

        .breadItem:last-child {
          cursor: text;
        }
      }

      .folderList {
        flex: 1;
        overflow: auto;
        height: 0;
        margin-left: 0.5em;

        .item {
          display: flex;

          .text {
            flex: 1;
            width: 0;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
          }

          .actionBar {
            display: none;
            width: 2em;
            align-items: center;
            color: red;
            cursor: pointer;
          }
        }

        .bg {
          cursor: pointer;
          color: rgb(24, 144, 255);
        }

        .bg:hover {
          background: rgba(74, 74, 74, 0.3);
        }

        .item:hover .actionBar {
          display: flex;
        }
      }
    }
  }

  .action {
    padding-top: 1em;
    display: flex;
    flex-wrap: wrap;
    gap: 0.5em;
    justify-content: space-between;

    > div {
      display: flex;
      gap: 0.5em;
    }
  }
}
</style>
