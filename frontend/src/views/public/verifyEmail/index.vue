<template>
  <a-result :status="status" :title="title">
    <template #extra>
      <a-button v-if="status === 'info'" type="primary" :loading="loading" @click="verify">确认更换邮箱</a-button>
      <a href="/manage/personSpace/userInfo">返回个人中心</a>
    </template>
  </a-result>
</template>

<script>
import AButton from "ant-design-vue/es/button";
import AResult from "ant-design-vue/es/result";
import HttpUtil from "@/util/HttpUtil";

export default {
  components: { AButton, AResult },
  name: "VerifyEmail",
  data() {
    return { status: this.$route.query.key ? "info" : "error", loading: false };
  },
  computed: {
    title() {
      return { info: "验证新邮箱", success: "邮箱已更新", error: "邮箱验证失败，请重新申请" }[this.status];
    },
  },
  methods: {
    async verify() {
      if (this.loading) return;
      this.loading = true;
      try {
        await HttpUtil.get("/baseInfo/verifyEmail", { secret: this.$route.query.key });
        this.status = "success";
      } catch (error) {
        if (error.response || !error.isAxiosError) this.status = "error";
      } finally {
        this.loading = false;
      }
    },
  },
};
</script>

<style lang="less" scoped>
a {
  margin-left: 0.12rem;
}
</style>
