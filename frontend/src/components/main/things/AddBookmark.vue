<template>
  <div>
    <a-form ref="addForm" :model="form" :rules="rules" :label-col="labelCol" :wrapper-col="wrapperCol">
      <a-form-item v-if="isAdd && !addType" name="type" label="类别">
        <a-radio-group v-model:value="form.type" :options="options" :disabled="loading" />
      </a-form-item>
      <template v-if="form.type !== 'file'">
        <a-form-item name="name" label="名称" :required="false">
          <a-input ref="inputName" v-model:value="form.name" placeholder="名称" @pressEnter="submit" />
        </a-form-item>
        <a-form-item v-if="form.type === 'bookmark'" name="url" label="URL">
          <a-input v-model:value="form.url" placeholder="url" @pressEnter="submit" />
        </a-form-item>
        <div class="btns">
          <a-button type="primary" :loading="loading" :disabled="loading" @click="submit">提交</a-button>
        </div>
      </template>
      <div v-else>
        <a-upload-dragger name="file" :disabled="loading" :show-upload-list="false" accept=".html,.htm,.db3" :before-upload="uploadFile">
          <p class="ant-upload-drag-icon">
            <InboxOutlined />
          </p>
          <p class="ant-upload-text">{{ loading ? "正在导入，请稍候" : "单击选中或者拖拽文件到此处" }}</p>
        </a-upload-dragger>
      </div>
    </a-form>
  </div>
</template>

<script>
import AButton from "ant-design-vue/es/button";
import AForm, { FormItem as AFormItem } from "ant-design-vue/es/form";
import AInput from "ant-design-vue/es/input";
import { RadioGroup as ARadioGroup } from "ant-design-vue/es/radio";
import { UploadDragger as AUploadDragger } from "ant-design-vue/es/upload";
import InboxOutlined from "@ant-design/icons-vue/es/icons/InboxOutlined";
import HttpUtil from "@/util/HttpUtil";
import { useTreeDataStore } from "@/store/treeData";
const options = [
  { label: "书签", value: "bookmark" },
  { label: "文件夹", value: "folder" },
  { label: "导入", value: "file" },
];
export default {
  name: "addBookmark",
  components: { AButton, AForm, AFormItem, AInput, ARadioGroup, AUploadDragger, InboxOutlined },
  props: {
    isAdd: Boolean, //是否新增
    addType: String, //新增的类别
    targetNode: Object,
  },
  data() {
    return {
      labelCol: { span: 4 },
      wrapperCol: { span: 20 },
      options,
      loading: false,
      form: {
        type: "bookmark",
        name: "",
        url: "",
        path: "",
        file: null,
      },
      rules: {
        name: [{ required: true, whitespace: true, min: 1, max: 2000, message: "名称长度为1-2000", trigger: "change" }],
        url: [{ required: true, whitespace: true, min: 1, message: "不能为空", trigger: "change" }],
      },
    };
  },
  created() {
    if (this.isAdd) {
      this.form.type = this.addType ? this.addType : "bookmark";
    } else {
      this.form.type = this.targetNode.type == 0 ? "bookmark" : "folder";
      this.form.name = this.targetNode.name;
      this.form.url = this.form.type === "bookmark" ? this.targetNode.url : "";
    }
    this.form.path = !this.targetNode ? "" : this.targetNode.path + (this.isAdd ? "." + this.targetNode.bookmarkId : "");

    this.$nextTick(() => {
      if (this.$refs.inputName) {
        this.$refs.inputName.focus();
      }
    });
  },
  methods: {
    /**
     * 文件提交不走这儿
     */
    async submit() {
      if (this.loading) {
        return;
      }
      this.loading = true;
      try {
        const form = this.$refs.addForm;
        await form.validate();
        if (this.$refs.addForm !== form) {
          return;
        }
        const body = { ...this.form, type: this.form.type === "bookmark" ? 0 : 1 };
        let res = null;
        if (this.isAdd) {
          res = await HttpUtil.put("/bookmark", null, body);
          await useTreeDataStore().addNode({ sourceNode: this.targetNode, targetNode: res });
        } else {
          body.bookmarkId = this.targetNode.bookmarkId;
          // 未编辑的字段不覆盖其他标签页同时修改的内容。
          if (body.name === this.targetNode.name) {
            body.name = null;
          }
          if (body.url === this.targetNode.url) {
            body.url = null;
          }
          const updatedBookmark = await HttpUtil.post("/bookmark/updateOne", { detail: true }, body);
          await useTreeDataStore().editNode(updatedBookmark);
        }
        this.$message.success("操作成功");
        this.$emit("close", this.form.type, res);
      } catch {
        // 表单或 HttpUtil 已显示错误，保留输入供重试。
      } finally {
        this.loading = false;
      }
    },
    async uploadFile(file) {
      if (this.loading) {
        return false;
      }
      this.loading = true;
      const body = new FormData();
      body.append("file", file);
      body.append("path", this.form.path);
      try {
        await HttpUtil.post("/bookmark/uploadBookmarkFile", null, body, true);
        this.$message.success("导入成功");
        this.$emit("close", "file");
      } catch {
        // HttpUtil 已提示失败或跳转登录，保留表单供重试。
      } finally {
        this.loading = false;
      }
      return false;
    },
  },
};
</script>

<style lang="less" scoped>
.btns {
  display: flex;
  justify-content: center;
  margin-top: 0.2rem;
}
</style>
