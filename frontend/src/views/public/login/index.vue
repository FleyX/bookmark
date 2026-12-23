<template>
  <div>
    <PublicSwitch current="login" />
    <a-spin class="form" :delay="100" :spinning="loading">
      <a-form ref="loginForm" :model="form" :rules="rules">
        <a-form-item name="str">
          <a-input v-model:value="form.str" placeholder="邮箱/用户名">
            <template #prefix>
              <UserOutlined style="color: rgba(0, 0, 0, 0.25)" />
            </template>
          </a-input>
        </a-form-item>
        <a-form-item name="password">
          <a-input v-model:value="form.password" placeholder="密码" type="password">
            <template #prefix>
              <LockOutlined style="color: rgba(0, 0, 0, 0.25)" />
            </template>
          </a-input>
        </a-form-item>
        <div class="reset">
          <a-checkbox v-model:checked="form.rememberMe">记住我</a-checkbox>
          <router-link to="resetPassword" replace>重置密码</router-link>
        </div>

        <a-form-item>
          <div class="btns">
            <a-button type="primary" block :loading="loading" @click="submit">登录</a-button>
          </div>
          <div v-if="githubClientId" class="thirdPart">
            <span>第三方登陆</span>
            <a-tooltip title="github登陆" class="oneIcon" placement="bottom">
              <GithubOutlined @click="toGithub" style="font-size: 1.4em" />
            </a-tooltip>
          </div>
        </a-form-item>
      </a-form>
    </a-spin>
  </div>
</template>

<script>
import ATooltip from "ant-design-vue/es/tooltip";
import AButton from "ant-design-vue/es/button";
import ACheckbox from "ant-design-vue/es/checkbox";
import AForm, { FormItem as AFormItem } from "ant-design-vue/es/form";
import AInput from "ant-design-vue/es/input";
import ASpin from "ant-design-vue/es/spin";
import PublicSwitch from "@/components/public/Switch.vue";
import HttpUtil from "@/util/HttpUtil.js";
import { replaceSession } from "@/store/index";
import { useGlobalConfigStore } from "@/store/globalConfig";
import GithubOutlined from "@ant-design/icons-vue/es/icons/GithubOutlined";
import LockOutlined from "@ant-design/icons-vue/es/icons/LockOutlined";
import UserOutlined from "@ant-design/icons-vue/es/icons/UserOutlined";

export default {
  name: "Login",
  components: { ATooltip, AButton, ACheckbox, AForm, AFormItem, AInput, ASpin, PublicSwitch, GithubOutlined, LockOutlined, UserOutlined },
  data() {
    return {
      form: {
        str: "",
        password: "",
        rememberMe: false,
      },
      rules: {
        str: [
          { required: true, message: "请输入用户名", trigger: "blur" },
          { min: 1, max: 50, message: "最短1，最长50", trigger: "change" },
        ],
        password: [
          { required: true, message: "请输入密码", trigger: "blur" },
          { pattern: "^\\w{6,18}$", message: "密码为6-18位数字,字母,下划线组合", trigger: "change" },
        ],
      },
      loading: false, //是否加载中
      oauthState: null,
      page: null, //oauth打开的页面实例
    };
  },
  computed: {
    githubClientId() {
      return useGlobalConfigStore().serverConfig.map?.githubClientId || (import.meta.env.DEV && import.meta.env.VITE_GITHUB_CLIENT_ID);
    },
  },
  created() {
    window.addEventListener("storage", this.storageDeal);
  },
  unmounted() {
    window.removeEventListener("storage", this.storageDeal);
    this.page?.close();
  },
  methods: {
    async completeLogin(token) {
      await replaceSession(token);
      const { redirect, to } = this.$route.query;
      let target = redirect;
      if (!target && to) {
        try {
          target = atob(to);
        } catch {
          target = "/";
        }
      }
      await this.$router.replace(typeof target === "string" && /^\/(?![/\\])/.test(target) ? target : "/");
    },
    async submit() {
      if (this.loading) return;
      this.loading = true;
      try {
        await this.$refs.loginForm.validate();
        const token = await HttpUtil.post("/user/login", null, this.form);
        await this.completeLogin(token);
      } catch {
        // 表单及 HttpUtil 已展示具体错误。
      } finally {
        this.loading = false;
      }
    },
    toGithub() {
      if (this.loading) return;
      this.page?.close();
      this.oauthState = window.crypto.getRandomValues(new Uint32Array(4)).join("-");
      const query = new window.URLSearchParams({
        client_id: this.githubClientId,
        redirect_uri: window.location.origin + "/public/oauth/github",
        state: this.oauthState,
      });
      this.page = window.open("https://github.com/login/oauth/authorize?" + query);
      if (!this.page) this.$message.error("无法打开 GitHub，请允许弹窗后重试");
    },
    async storageDeal(event) {
      if (event.key !== "oauthMessage" || !event.newValue || !this.oauthState) return;
      let form;
      try {
        form = JSON.parse(event.newValue);
      } catch {
        return;
      }
      if (form?.state !== this.oauthState) return;
      this.oauthState = null;
      this.page?.close();
      window.localStorage.removeItem("oauthMessage");
      if (!form.code) {
        this.$message.error("已取消 GitHub 授权，可重新登录");
        return;
      }
      if (this.loading) return;
      try {
        this.loading = true;
        form.rememberMe = this.form.rememberMe;
        const token = await HttpUtil.post("/user/oAuthLogin", null, form);
        await this.completeLogin(token);
      } catch {
        // 失败后保留登录表单，可重新授权。
      } finally {
        this.loading = false;
      }
    },
  },
};
</script>

<style lang="less" scoped>
.form {
  margin: 0.3rem;
  margin-bottom: 0.1rem;

  .reset {
    display: flex;
    justify-content: space-between;
  }
}

.thirdPart {
  display: flex;
  justify-content: space-between;
  font-size: 1.2em;
  align-items: center;
}
</style>
