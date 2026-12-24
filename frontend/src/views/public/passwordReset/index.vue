<template>
  <div>
    <PublicSwitch current="reset" />
    <div class="form">
      <a-form ref="resetPassword" :model="form" :rules="rules">
        <a-form-item name="email">
          <a-input v-model:value="form.email" placeholder="邮箱">
            <template #prefix>
              <MailOutlined style="color: rgba(0, 0, 0, 0.25)" />
            </template>
          </a-input>
        </a-form-item>
        <a-form-item name="password">
          <a-input v-model:value="form.password" placeholder="新密码" type="password">
            <template #prefix>
              <LockOutlined style="color: rgba(0, 0, 0, 0.25)" />
            </template>
          </a-input>
        </a-form-item>
        <a-form-item name="repeatPass">
          <a-input v-model:value="form.repeatPass" placeholder="重复新密码" type="password">
            <template #prefix>
              <LockOutlined style="color: rgba(0, 0, 0, 0.25)" />
            </template>
          </a-input>
        </a-form-item>
        <a-form-item name="authCode">
          <div class="authCodeGroup">
            <a-input v-model:value="form.authCode" placeholder="验证码" />
            <a-button @click="getAuthCode" :disabled="countDown > 0">{{ countDown == 0 ? "获取验证码" : countDown + "秒后重试" }}</a-button>
          </div>
        </a-form-item>

        <a-form-item>
          <div class="btns">
            <a-button type="primary" block :loading="loading" @click="submit">重置</a-button>
            <router-link to="login" replace>返回登陆</router-link>
          </div>
        </a-form-item>
      </a-form>
    </div>
  </div>
</template>

<script>
import AButton from "ant-design-vue/es/button";
import AForm, { FormItem as AFormItem } from "ant-design-vue/es/form";
import AInput from "ant-design-vue/es/input";
import { logoutClear } from "@/store/index";
import PublicSwitch from "@/components/public/Switch.vue";
import httpUtil from "@/util/HttpUtil.js";
import LockOutlined from "@ant-design/icons-vue/es/icons/LockOutlined";
import MailOutlined from "@ant-design/icons-vue/es/icons/MailOutlined";

export default {
  name: "ResetPassword",
  components: { AButton, AForm, AFormItem, AInput, PublicSwitch, LockOutlined, MailOutlined },
  data() {
    let repeatPass = (rule, value, cb) => {
      if (value === "") {
        cb(new Error("请再次输入密码"));
      } else if (value !== this.form.password) {
        cb(new Error("两次密码不一致"));
      } else {
        cb();
      }
    };
    return {
      countDown: 0, //小于等于0说明可点击获取验证码
      timer: null,
      loading: false,
      form: {
        email: "",
        password: "",
        repeatPass: "",
        authCode: "",
      },
      rules: {
        authCode: [{ required: true, min: 6, max: 6, message: "请输入6位验证码", trigger: "change" }],
        email: [
          { required: true, message: "请输入邮箱", trigger: "blur" },
          { max: 40, message: "邮箱最长40位", trigger: "change" },
          {
            pattern:
              /^(([^<>()[\]\\.,;:\s@"]+(\.[^<>()[\]\\.,;:\s@"]+)*)|(".+"))@((\[[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\])|(([a-zA-Z\-0-9]+\.)+[a-zA-Z]{2,}))$/,
            message: "请输入正确的邮箱",
            trigger: "change",
          },
        ],
        password: [
          { required: true, message: "请输入密码", trigger: "blur" },
          { pattern: "^\\w{6,18}$", message: "密码为6-18位数字,字母,下划线组合", trigger: "change" },
        ],
        repeatPass: [{ validator: repeatPass, trigger: "change" }],
      },
    };
  },
  beforeUnmount() {
    clearInterval(this.timer);
  },
  methods: {
    async getAuthCode() {
      try {
        await this.$refs.resetPassword.validate("email");
      } catch {
        return;
      }
      if (this.countDown > 0) return;
      try {
        this.countDown = 60;
        if (this.timer != null) {
          clearInterval(this.timer);
        }
        this.timer = setInterval(() => {
          if (this.countDown > 0) {
            this.countDown = this.countDown - 1;
          } else {
            clearInterval(this.timer);
          }
        }, 1000);
        await httpUtil.get("/user/authCode", { email: this.form.email });
        this.$message.success("发送成功，请查收(注意垃圾箱)");
      } catch {
        this.countDown = 0;
      }
    },
    async submit() {
      if (this.loading) return;
      this.loading = true;
      try {
        await this.$refs.resetPassword.validate();
        await httpUtil.post("/user/resetPassword", null, this.form);
        if (window.jwtToken) {
          // 仅重置了当前账号时才会失效，通知其他标签页同步清理。
          const current = await httpUtil.get("/user/currentUserInfo", null, false).catch(() => null);
          if (current === undefined) await logoutClear();
        }
        this.$message.success("重置成功");
        await this.$router.replace("login");
      } catch {
        // 失败后保留输入，允许直接重试。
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
  .reset {
    display: flex;
    justify-content: space-between;
  }
  .authCodeGroup {
    display: flex;
    justify-content: space-between;
    input {
      min-width: 0;
    }
  }
  .btns {
    display: flex;
    flex-direction: column;
    align-items: center;
  }
}
</style>
