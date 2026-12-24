<template>
  <div v-if="userInfo" class="userInfo">
    <div class="icon">
      <img :src="userInfo.icon" class="full" />
      <label class="full">
        <input type="file" :disabled="saving" accept=".png,.jpg,.jpeg,.gif,.webp,.bmp,.ico,.avif" style="display: none" @change="changeIcon" />
        <div class="full changeIcon">
          <span>编辑</span>
        </div>
      </label>
    </div>
    <div class="baseInfo">
      <div class="item">
        <a-tooltip title="点击修改" v-if="currentAction != 'name'">
          <span style="font-size: 2em; cursor: pointer" @click="edit('name')">{{ userInfo.username }}</span>
        </a-tooltip>
        <div class="inputGroup" v-else-if="currentAction === 'name'">
          <a-input type="text" v-model:value="name" placeholder="修改昵称" />
          <div style="padding-top: 0.2em">
            <a-button style="margin-right: 2em" :disabled="saving" @click="edit(null)">取消</a-button>
            <a-button type="primary" :loading="saving" @click="submit">确定</a-button>
          </div>
        </div>
      </div>

      <div class="item">
        <span style="width: 5em">密码</span>
        <a-tooltip title="点击修改" v-if="currentAction != 'password'">
          <span style="cursor: pointer" @click="edit('password')">{{ userInfo.noPassword ? "设置密码" : "**********" }}</span>
        </a-tooltip>
        <div class="inputGroup" v-else-if="currentAction === 'password'">
          <a-input type="password" v-model:value="oldPassword" placeholder="旧密码(如无置空)" />
          <a-input type="password" v-model:value="password" placeholder="新密码" />
          <a-input type="password" v-model:value="rePassword" placeholder="重复新密码" />
          <div style="padding-top: 0.2em">
            <a-button style="margin-right: 2em" :disabled="saving" @click="edit(null)">取消</a-button>
            <a-button type="primary" :loading="saving" @click="submit">确定</a-button>
          </div>
        </div>
      </div>

      <div class="item">
        <span style="width: 5em">邮箱</span>
        <a-tooltip title="点击修改" v-if="currentAction != 'email'">
          <span style="cursor: pointer" @click="edit('email')">{{ userInfo.email || "设置邮箱" }}</span>
        </a-tooltip>
        <div class="inputGroup" v-else-if="currentAction === 'email'">
          <a-input type="password" v-model:value="oldPassword" placeholder="旧密码" />
          <a-input type="email" v-model:value="email" placeholder="email" />
          <div style="padding-top: 0.2em">
            <a-button style="margin-right: 2em" :disabled="saving" @click="edit(null)">取消</a-button>
            <a-button type="primary" :loading="saving" @click="submit">确定</a-button>
          </div>
        </div>
      </div>

      <div class="item">
        <a-tooltip title="搜索框默认搜索引擎">
          <span style="width: 5em">搜索</span>
        </a-tooltip>
        <div @click="showSearchEngineManage = true" style="cursor: pointer; color: blue">管理搜索引擎</div>
      </div>
    </div>

    <a-modal v-model:open="showSearchEngineManage" title="管理搜索引擎" :footer="null" width="10rem" :destroy-on-close="true">
      <manage-search-engine />
    </a-modal>
  </div>
</template>

<script>
import ATooltip from "ant-design-vue/es/tooltip";
import AButton from "ant-design-vue/es/button";
import AInput from "ant-design-vue/es/input";
import manageSearchEngine from "./components/manageSearchEngine.vue";
import { mapState } from "pinia";
import HttpUtil from "@/util/HttpUtil";
import { useGlobalConfigStore } from "@/store/globalConfig";

export default {
  name: "PersonSpace",
  components: { ATooltip, AButton, AInput, manageSearchEngine },
  data() {
    return {
      saving: false,
      currentAction: null, //当前操作,name,password,email
      name: "",
      oldPassword: "",
      password: "",
      rePassword: "",
      email: "",
      showSearchEngineManage: false,
    };
  },
  computed: {
    ...mapState(useGlobalConfigStore, ["userInfo"]),
  },
  methods: {
    edit(action) {
      if (this.saving) return;
      if (action === "email" && this.userInfo.noPassword) {
        this.$message.info("请先设置密码，再更换邮箱");
        return;
      }
      this.currentAction = action;
      this.name = this.userInfo.username;
      this.email = this.userInfo.email;
      this.oldPassword = this.password = this.rePassword = "";
    },
    async changeIcon(e) {
      let file = e.target.files[0];
      e.target.value = "";
      if (!file || this.saving) return;
      if (file.size > 200 * 1024) {
        this.$message.error("文件大小请勿超过200KB");
        return;
      }
      let formData = new FormData();
      formData.append("file", file);
      this.saving = true;
      try {
        const icon = await HttpUtil.post("/user/icon", null, formData, true);
        this.userInfo.icon = icon;
      } catch {
        // HttpUtil 已提示上传失败，允许重新选择同一文件。
      } finally {
        this.saving = false;
      }
    },
    async submit() {
      if (this.saving) return;
      let url, body;
      if (this.currentAction === "name") {
        url = "/baseInfo/username";
        body = { username: this.name };
      } else if (this.currentAction === "password") {
        if (this.password !== this.rePassword) {
          this.$message.error("新密码两次输入不一致");
          return;
        }
        url = "/baseInfo/password";
        body = {
          oldPassword: this.oldPassword,
          password: this.password,
        };
      } else if (this.currentAction === "email") {
        url = "/baseInfo/email";
        body = { oldPassword: this.oldPassword, email: this.email };
      }
      this.saving = true;
      try {
        await HttpUtil.post(url, null, body);
        if (this.currentAction === "name") this.userInfo.username = body.username;
        if (this.currentAction === "password") this.userInfo.noPassword = false;
        this.$message.success(this.currentAction === "email" ? "验证邮件已发送，请在24小时内前往新邮箱确认" : "操作成功");
      } catch {
        // 保留输入，供用户修改后重试。
        return;
      } finally {
        this.saving = false;
      }
      this.edit(null);
    },
  },
};
</script>

<style lang="less" scoped>
.userInfo {
  min-width: 50%;
  max-width: 30em;
  margin: 0 auto;
  display: flex;

  .icon {
    position: relative;
    flex-shrink: 0;
    border-radius: 5px;
    margin-right: 1em;
    cursor: pointer;
    @media (min-width: 768px) {
      width: 150px;
      height: 150px;
    }
    @media (max-width: 768px) {
      width: 75px;
      height: 75px;
    }

    .full {
      position: absolute;
      width: 100%;
      height: 100%;
    }

    .changeIcon {
      background-color: transparent;
      color: rgba(173, 166, 166, 0);
      display: flex;
      justify-content: center;
      align-items: center;
      font-size: 2em;
    }

    .changeIcon:hover {
      // background-color: rbga(173, 166, 166, 1);
      background-color: rgba(173, 166, 166, 0.8) !important;
      color: white;
    }
  }

  .item {
    font-size: 1.5em;
    padding-top: 1em;
    padding-bottom: 1em;
    border-bottom: 1px solid #ebebeb;

    display: flex;

    .inputGroup {
      flex: 1;
      min-width: 0;
    }
  }

  .baseInfo {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  @media (max-width: 768px) {
    flex-direction: column;

    .icon {
      margin: 0 auto;

      .changeIcon {
        align-items: end;
        color: white;
        font-size: 0.14rem;
        background: linear-gradient(transparent 65%, #0009);
      }
    }

    .item {
      font-size: 0.16rem;
    }
  }
}
</style>
