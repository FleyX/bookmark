<template>
  <div class="main">
    <header class="pageHeader">
      <h1 class="title">用户管理</h1>
      <p class="desc">管理平台用户，查看详情、维护管理员身份或重置密码。</p>
    </header>

    <div class="toolbar">
      <a-input-search v-model:value="keyword" class="searchInput" placeholder="搜索用户名/邮箱" allow-clear @search="search" />
      <a-button type="primary" @click="openCreate">新增用户</a-button>
    </div>

    <div class="tableWrap">
      <a-table
        :columns="columns"
        :data-source="list"
        :loading="loading"
        :pagination="pagination"
        :scroll="{ x: 1192 }"
        row-key="userId"
        @change="tableChange">
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'icon'">
            <img class="userIcon" :src="record.icon" :alt="`${record.username} 的头像`" />
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag class="statusTag" :class="record.status === 1 ? 'enabled' : 'disabled'">{{ record.status === 1 ? "正常" : "禁用" }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'isAdmin'">
            <a-tag class="adminTag" :class="{ admin: record.isAdmin }">{{ record.isAdmin ? "管理员" : "普通用户" }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'createTime'">{{ formatTime(record.createTime) }}</template>
          <template v-else-if="column.dataIndex === 'lastLoginTime'">{{ formatTime(record.lastLoginTime) }}</template>
          <template v-else-if="column.dataIndex === 'operation'">
            <a class="actionLink" @click="openDetail(record)">详情</a>
            <a-divider type="vertical" />
            <a class="actionLink" @click="openEdit(record)">编辑</a>
            <a-divider type="vertical" />
            <a class="actionLink" @click="toggleAdmin(record)">{{ record.isAdmin ? "撤销管理员" : "授予管理员" }}</a>
            <a-divider type="vertical" />
            <a-dropdown :trigger="['click']">
              <a class="actionLink moreLink">
                更多
                <DownOutlined class="moreIcon" />
              </a>
              <template #overlay>
                <a-menu @click="handleMore($event.key, record)">
                  <a-menu-item key="toggle">{{ record.status === 1 ? "禁用" : "启用" }}</a-menu-item>
                  <a-menu-item key="resetPassword" danger>重置密码</a-menu-item>
                  <a-menu-item key="delete" danger>永久删除</a-menu-item>
                </a-menu>
              </template>
            </a-dropdown>
          </template>
        </template>
        <template #emptyText>
          <a-empty class="emptyState" :description="emptyText" />
        </template>
      </a-table>
    </div>

    <a-drawer v-model:open="detailVisible" :title="detailTitle" width="min(420px, 92vw)">
      <a-spin :spinning="detailLoading">
        <a-descriptions :column="1" bordered size="small">
          <a-descriptions-item label="头像">
            <img class="userIcon" :src="detail.icon" :alt="`${detail.username || ''} 的头像`" />
          </a-descriptions-item>
          <a-descriptions-item label="用户名">{{ detail.username }}</a-descriptions-item>
          <a-descriptions-item label="邮箱">{{ detail.email || "-" }}</a-descriptions-item>
          <a-descriptions-item label="状态">
            <a-tag class="statusTag" :class="detail.status === 1 ? 'enabled' : 'disabled'">{{ detail.status === 1 ? "正常" : "禁用" }}</a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="身份">
            <a-tag class="adminTag" :class="{ admin: detail.isAdmin }">{{ detail.isAdmin ? "管理员" : "普通用户" }}</a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="书签数">{{ detail.bookmarkCount || 0 }}</a-descriptions-item>
          <a-descriptions-item label="注册时间">{{ formatTime(detail.createTime) }}</a-descriptions-item>
          <a-descriptions-item label="最近登录">{{ formatTime(detail.lastLoginTime) }}</a-descriptions-item>
        </a-descriptions>
      </a-spin>
    </a-drawer>

    <a-modal
      v-model:open="profileVisible"
      :title="profileTitle"
      :width="500"
      :confirm-loading="profileSaving"
      :cancel-button-props="{ disabled: profileSaving }"
      :closable="!profileSaving"
      :keyboard="!profileSaving"
      :mask-closable="!profileSaving"
      ok-text="保存"
      cancel-text="取消"
      destroy-on-close
      @ok="saveProfile">
      <a-form ref="profileFormRef" class="dialogForm" :model="profileForm" :rules="profileRules" :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="用户名" name="username">
          <a-input v-model:value="profileForm.username" :disabled="profileSaving" placeholder="1-20位字母、数字或下划线" />
        </a-form-item>
        <a-form-item label="邮箱" name="email">
          <a-input v-model:value="profileForm.email" :disabled="profileSaving" placeholder="请输入邮箱" />
        </a-form-item>
        <template v-if="profileMode === 'create'">
          <a-form-item label="初始密码" name="password">
            <a-input-password v-model:value="profileForm.password" :disabled="profileSaving" placeholder="6-18位密码" />
          </a-form-item>
          <a-form-item label="确认密码" name="confirm">
            <a-input-password v-model:value="profileForm.confirm" :disabled="profileSaving" placeholder="请再次输入初始密码" />
          </a-form-item>
        </template>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="passwordVisible"
      :title="`重置密码 - ${currentUser.username || ''}`"
      :width="480"
      :confirm-loading="passwordSaving"
      :cancel-button-props="{ disabled: passwordSaving }"
      :closable="!passwordSaving"
      :keyboard="!passwordSaving"
      :mask-closable="!passwordSaving"
      ok-text="重置密码"
      cancel-text="取消"
      destroy-on-close
      @ok="savePassword">
      <a-alert class="passwordTip" type="warning" show-icon message="重置后该用户的已登录状态将失效" />
      <a-form
        ref="passwordFormRef"
        class="dialogForm"
        :model="passwordForm"
        :rules="passwordRules"
        :label-col="{ span: 5 }"
        :wrapper-col="{ span: 18 }">
        <a-form-item label="新密码" name="password">
          <a-input-password :disabled="passwordSaving" v-model:value="passwordForm.password" placeholder="请输入新密码" />
        </a-form-item>
        <a-form-item label="确认密码" name="confirm">
          <a-input-password :disabled="passwordSaving" v-model:value="passwordForm.confirm" placeholder="请再次输入新密码" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script>
import ADropdown from "ant-design-vue/es/dropdown";
import AMenu, { MenuItem as AMenuItem } from "ant-design-vue/es/menu";
import AAlert from "ant-design-vue/es/alert";
import AButton from "ant-design-vue/es/button";
import ADescriptions, { DescriptionsItem as ADescriptionsItem } from "ant-design-vue/es/descriptions";
import ADivider from "ant-design-vue/es/divider";
import ADrawer from "ant-design-vue/es/drawer";
import AEmpty from "ant-design-vue/es/empty";
import AForm, { FormItem as AFormItem } from "ant-design-vue/es/form";
import AInput, { InputPassword as AInputPassword, InputSearch as AInputSearch } from "ant-design-vue/es/input";
import ASpin from "ant-design-vue/es/spin";
import ATable from "ant-design-vue/es/table";
import ATag from "ant-design-vue/es/tag";
import dayjs from "dayjs";
import DownOutlined from "@ant-design/icons-vue/es/icons/DownOutlined";
import HttpUtil from "@/util/HttpUtil";
import { useGlobalConfigStore } from "@/store/globalConfig";
import { logoutClear } from "@/store/index";

export default {
  name: "AdminUser",
  components: {
    ADropdown,
    AMenu,
    AMenuItem,
    AAlert,
    AButton,
    ADescriptions,
    ADescriptionsItem,
    ADivider,
    ADrawer,
    AEmpty,
    AForm,
    AFormItem,
    AInput,
    AInputPassword,
    AInputSearch,
    ASpin,
    ATable,
    ATag,
    DownOutlined,
  },
  data() {
    const validateProfileConfirm = (rule, value, callback) => {
      if (!value) {
        callback(new Error("请再次输入初始密码"));
      } else if (value !== this.profileForm.password) {
        callback(new Error("两次输入的密码不一致"));
      } else {
        callback();
      }
    };
    const validatePasswordConfirm = (rule, value, callback) => {
      if (!value) {
        callback(new Error("请再次输入新密码"));
      } else if (value !== this.passwordForm.password) {
        callback(new Error("两次输入的密码不一致"));
      } else {
        callback();
      }
    };
    return {
      keyword: "",
      searchedKeyword: "",
      list: [],
      listRequest: 0,
      listFailed: false,
      loading: false,
      pagination: {
        current: 1,
        pageSize: 10,
        total: 0,
        showSizeChanger: true,
        showTotal: (total) => `共 ${total} 条`,
      },
      columns: [
        { title: "头像", dataIndex: "icon", width: 72 },
        { title: "用户名", dataIndex: "username", width: 140 },
        { title: "邮箱", dataIndex: "email", width: 200, ellipsis: true },
        { title: "状态", dataIndex: "status", width: 90 },
        { title: "身份", dataIndex: "isAdmin", width: 100 },
        { title: "注册时间", dataIndex: "createTime", width: 160 },
        { title: "最近登录", dataIndex: "lastLoginTime", width: 160 },
        { title: "操作", dataIndex: "operation", width: 280 },
      ],
      detailVisible: false,
      detailLoading: false,
      detail: {},
      currentUser: {},
      profileVisible: false,
      profileSaving: false,
      profileMode: "create",
      editingUserId: null,
      profileForm: { username: "", email: "", password: "", confirm: "" },
      profileRules: {
        username: [
          { required: true, whitespace: true, message: "请输入用户名", trigger: "blur" },
          { pattern: /^[a-zA-Z0-9_]{1,20}$/, message: "用户名为1-20位字母、数字或下划线组合", trigger: "blur" },
        ],
        email: [
          { required: true, whitespace: true, message: "请输入邮箱", trigger: "blur" },
          { type: "email", message: "请输入有效邮箱地址", trigger: "blur" },
          { max: 40, message: "邮箱最多40个字符", trigger: "blur" },
        ],
        password: [
          { required: true, message: "请输入初始密码", trigger: "blur" },
          { pattern: /^\w{6,18}$/, message: "密码为6-18位组合", trigger: "blur" },
        ],
        confirm: [{ validator: validateProfileConfirm, trigger: "blur" }],
      },
      passwordVisible: false,
      passwordSaving: false,
      passwordForm: { password: "", confirm: "" },
      passwordRules: {
        password: [
          { required: true, whitespace: true, message: "请输入新密码", trigger: "blur" },
          { pattern: /^\w{6,18}$/, message: "密码为6-18位数字、字母或下划线", trigger: "blur" },
        ],
        confirm: [{ validator: validatePasswordConfirm, trigger: "blur" }],
      },
    };
  },
  computed: {
    emptyText() {
      if (this.listFailed) return "用户列表加载失败，请重新搜索";
      return this.searchedKeyword ? "未找到匹配结果，请调整关键词" : "暂无用户数据";
    },
    detailTitle() {
      return this.currentUser.username ? `用户详情 - ${this.currentUser.username}` : "用户详情";
    },
    profileTitle() {
      return this.profileMode === "create" ? "新增用户" : "编辑用户";
    },
  },
  created() {
    this.loadList();
  },
  methods: {
    async loadList() {
      const request = ++this.listRequest;
      this.loading = true;
      this.listFailed = false;
      try {
        const data = await HttpUtil.get("/user/manage/page", {
          pageNum: this.pagination.current,
          pageSize: this.pagination.pageSize,
          keyword: this.searchedKeyword,
        });
        if (request !== this.listRequest) return;
        this.list = data.list || [];
        this.pagination.total = Number(data.total) || 0;
      } catch (err) {
        if (request !== this.listRequest) return;
        this.list = [];
        this.pagination.total = 0;
        this.listFailed = true;
        console.error(err);
      } finally {
        if (request === this.listRequest) this.loading = false;
      }
    },
    search() {
      this.searchedKeyword = this.keyword.trim();
      this.pagination.current = 1;
      this.loadList();
    },
    tableChange(pager) {
      this.pagination.current = pager.current;
      this.pagination.pageSize = pager.pageSize;
      this.loadList();
    },
    formatTime(time) {
      return time ? dayjs(Number(time)).format("YYYY-MM-DD HH:mm:ss") : "-";
    },
    handleMore(key, record) {
      if (key === "toggle") {
        this.toggleStatus(record);
      } else if (key === "resetPassword") {
        this.openResetPassword(record);
      } else if (key === "delete") {
        this.deleteUser(record);
      }
    },
    openCreate() {
      this.profileMode = "create";
      this.editingUserId = null;
      this.profileForm = { username: "", email: "", password: "", confirm: "" };
      this.profileVisible = true;
      this.clearProfileValidation();
    },
    openEdit(record) {
      this.profileMode = "edit";
      this.editingUserId = record.userId;
      this.profileForm = {
        username: record.username,
        email: record.email,
        password: "",
        confirm: "",
      };
      this.profileVisible = true;
      this.clearProfileValidation();
    },
    clearProfileValidation() {
      this.$nextTick(() => this.$refs.profileFormRef?.clearValidate());
    },
    async saveProfile() {
      if (this.profileSaving) return;
      this.profileSaving = true;
      try {
        await this.$refs.profileFormRef.validate();
      } catch {
        this.profileSaving = false;
        return;
      }
      const { username, email, password } = this.profileForm;
      try {
        if (this.profileMode === "create") {
          await HttpUtil.put("/user/manage", null, { username, email, password });
          this.$message.success("创建成功");
          this.profileVisible = false;
          this.keyword = username;
          this.searchedKeyword = this.keyword;
          this.pagination.current = 1;
          await this.loadList();
        } else {
          const userId = this.editingUserId;
          await HttpUtil.post("/user/manage", null, { userId, username, email });
          this.syncEditedProfile(userId, username, email);
          this.$message.success("保存成功");
          this.profileVisible = false;
          await this.loadList();
        }
      } catch (err) {
        console.error(err);
      } finally {
        this.profileSaving = false;
      }
    },
    syncEditedProfile(userId, username, email) {
      if (this.detailVisible && this.detail.userId === userId) {
        this.detail.username = username;
        this.detail.email = email;
      }
      if (this.currentUser.userId === userId) {
        this.currentUser.username = username;
        this.currentUser.email = email;
      }
      const globalConfig = useGlobalConfigStore();
      if (globalConfig.userInfo && globalConfig.userInfo.userId === userId) {
        globalConfig.userInfo.username = username;
        globalConfig.userInfo.email = email;
      }
    },
    async openDetail(record) {
      this.currentUser = record;
      this.detail = {};
      this.detailVisible = true;
      this.detailLoading = true;
      try {
        const detail = await HttpUtil.get("/user/manage/detail", { userId: record.userId });
        if (this.currentUser.userId === record.userId) this.detail = detail;
      } catch (err) {
        if (this.currentUser.userId === record.userId) this.detailVisible = false;
        console.error(err);
      } finally {
        if (this.currentUser.userId === record.userId) this.detailLoading = false;
      }
    },
    toggleStatus(record) {
      const status = record.status === 1 ? 0 : 1;
      this.$confirm({
        title: `确认${status === 0 ? "禁用" : "启用"}用户 ${record.username}（ID ${record.userId}）？`,
        content: status === 0 ? "禁用后该用户将立即无法使用，已登录状态最长 60 秒内失效" : "",
        onOk: async () => {
          await HttpUtil.post("/user/manage/status", null, { userId: record.userId, status });
          this.$message.success("操作成功");
          await this.loadList();
        },
      });
    },
    toggleAdmin(record) {
      const isAdmin = !record.isAdmin;
      this.$confirm({
        title: `确认${isAdmin ? "授予" : "撤销"} ${record.username}（ID ${record.userId}）的管理员身份？`,
        content: isAdmin ? "授予后该账号将拥有全部管理后台权限。" : "撤销后该账号将无法访问管理后台；最后一名可登录管理员不能被撤销。",
        onOk: async () => {
          await HttpUtil.post("/user/manage/admin", null, { userId: record.userId, isAdmin });
          const globalConfig = useGlobalConfigStore();
          if (globalConfig.userInfo && globalConfig.userInfo.userId === record.userId) {
            globalConfig.userInfo.isAdmin = isAdmin;
            if (!isAdmin) await this.$router.replace("/");
            this.$message.success("操作成功");
            return;
          }
          this.$message.success("操作成功");
          await this.loadList();
        },
      });
    },
    openResetPassword(record) {
      this.currentUser = record;
      this.passwordForm = { password: "", confirm: "" };
      this.passwordVisible = true;
    },
    deleteUser(record) {
      const globalConfig = useGlobalConfigStore();
      const deletingSelf = globalConfig.userInfo?.userId === record.userId;
      this.$confirm({
        title: `确认永久删除用户 ${record.username}（ID ${record.userId}）？`,
        content: "账号、书签、目录、首页 Pin、个人搜索引擎设置和通知记录将永久删除，反馈内容保留但解除账号关联。此操作不可恢复。",
        okText: "永久删除",
        okType: "danger",
        cancelText: "取消",
        onOk: async () => {
          await HttpUtil.delete("/user/manage", { userId: record.userId });
          this.$message.success("删除成功");
          if (this.detail.userId === record.userId) {
            this.detailVisible = false;
            this.detail = {};
          }
          if (this.profileVisible && this.editingUserId === record.userId) {
            this.profileVisible = false;
            this.editingUserId = null;
          }
          if (this.passwordVisible && this.currentUser.userId === record.userId) {
            this.passwordVisible = false;
          }
          if (this.currentUser.userId === record.userId) {
            this.currentUser = {};
          }
          if (deletingSelf) {
            await logoutClear();
            await this.$router.replace("/public/login");
            return;
          }
          this.pagination.total = Math.max(0, this.pagination.total - 1);
          if (this.list.length === 1 && this.pagination.current > 1) {
            this.pagination.current -= 1;
          }
          await this.loadList();
        },
      });
    },
    async savePassword() {
      if (this.passwordSaving) return;
      this.passwordSaving = true;
      try {
        await this.$refs.passwordFormRef.validate();
      } catch {
        this.passwordSaving = false;
        return;
      }
      try {
        await HttpUtil.post("/user/manage/resetPassword", null, { userId: this.currentUser.userId, password: this.passwordForm.password });
        this.$message.success("重置成功");
        this.passwordVisible = false;
        await this.loadList();
      } catch (err) {
        console.error(err);
      } finally {
        this.passwordSaving = false;
      }
    },
  },
};
</script>

<style lang="less" scoped>
@titleColor: #1f2937;
@mutedColor: rgba(0, 0, 0, 0.45);
@primaryColor: #1677ff;
@borderColor: #eef1f6;
@headerBgColor: #fafbfc;
@hoverBgColor: #f8fafc;

.main {
  width: 100%;

  .pageHeader {
    margin-bottom: 0.16rem;

    .title {
      margin: 0;
      font-size: 0.2rem;
      font-weight: 600;
      line-height: 1.35;
      color: @titleColor;
    }

    .desc {
      margin: 0.04rem 0 0;
      font-size: 0.13rem;
      color: @mutedColor;
    }
  }

  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.08rem;
    margin-bottom: 0.16rem;

    .searchInput {
      width: 3rem;
      max-width: 100%;
    }
  }

  .tableWrap {
    min-height: 4.8rem;
  }

  :deep(.ant-table) {
    font-size: 0.13rem;
  }

  :deep(.ant-table-thead > tr > th) {
    padding: 0.1rem 0.12rem;
    font-weight: 600;
    color: #4b5563;
    background-color: @headerBgColor;
    border-bottom: 1px solid @borderColor;
  }

  :deep(.ant-table-tbody > tr > td) {
    padding: 0.1rem 0.12rem;
    border-bottom: 1px solid @borderColor;
  }

  :deep(.ant-table-tbody > tr:last-child > td) {
    border-bottom: none;
  }

  :deep(.ant-table-tbody > tr.ant-table-row:hover > td) {
    background-color: @hoverBgColor;
  }

  .actionLink {
    color: @primaryColor;
  }

  .moreLink {
    display: inline-flex;
    align-items: center;
    gap: 0.02rem;
    color: @primaryColor;
  }

  .moreIcon {
    font-size: 0.1rem;
  }

  .emptyState {
    margin: 0.32rem 0;
  }
}

// 弹窗与抽屉内容会 teleport 到 body，相关样式不能嵌在 .main 内
.userIcon {
  display: block;
  width: 0.3rem;
  height: 0.3rem;
  border-radius: 50%;
}

.statusTag {
  margin-inline-end: 0;
  padding: 0 0.08rem;
  font-size: 0.12rem;
  line-height: 0.2rem;
  border-radius: 0.04rem;

  &.enabled {
    color: #3f7d3a;
    background-color: #f0f9eb;
    border-color: #d7ecd0;
  }

  &.disabled {
    color: #c0392b;
    background-color: #fdf2f2;
    border-color: #f8d7d5;
  }
}

.adminTag {
  margin-inline-end: 0;
  color: rgba(0, 0, 0, 0.55);
  background-color: #f5f5f5;
  border-color: #e5e7eb;

  &.admin {
    color: @primaryColor;
    background-color: #eff6ff;
    border-color: #d6e6ff;
  }
}

.passwordTip {
  margin-bottom: 0.16rem;
}

.dialogForm {
  :deep(.ant-form-item) {
    margin-bottom: 0.16rem;
  }
}
</style>
