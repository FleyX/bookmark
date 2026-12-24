<template>
  <div>
    <a-button type="primary" :disabled="busy || loadFailed || !!currentEditCache" @click="addOne">新增</a-button>
    <a-button v-if="loadFailed" :disabled="busy" @click="getData()">重试</a-button>
    <a-table row-key="id" :loading="busy" class="engines" :columns="columns" :data-source="list" :pagination="false">
      <template #bodyCell="{ column, record, text }">
        <strong class="mobileLabel">{{ column.title }}</strong>
        <template v-if="column.dataIndex === 'name' || column.dataIndex === 'url'">
          <div>
            <a-input v-if="record.isEdit" :disabled="busy" v-model:value="record[column.dataIndex]" />
            <template v-else>{{ text }}</template>
          </div>
        </template>

        <template v-else-if="column.dataIndex === 'icon'">
          <div>
            <a-select v-if="record.isEdit" v-model:value="record.icon" :disabled="busy" style="width: 100%">
              <a-select-option v-for="item in iconList" :key="item.icon" :value="item.icon">
                <my-icon :type="item.icon" />
                {{ item.label }}
              </a-select-option>
            </a-select>
            <template v-else>
              <my-icon style="font-size: 1.2em" :type="text" />
              {{ iconList.find((item) => item.icon === text)?.label }}
            </template>
          </div>
        </template>

        <template v-else-if="column.dataIndex === 'checked'">
          <span>{{ text === 1 ? "是" : "否" }}</span>
        </template>

        <template v-else-if="column.dataIndex === 'operation'">
          <div class="editable-row-operations">
            <span v-if="record.isEdit">
              <a @click="() => save(record.id)">保存</a>
              &nbsp;
              <a @click="() => cancel(record.id)">取消</a>
            </span>
            <div v-else>
              <a :disabled="!!currentEditCache || busy" @click="() => edit(record.id)">编辑</a>
              &nbsp;
              <a-popconfirm
                :disabled="!!currentEditCache || busy"
                title="确认删除吗?"
                ok-text="是"
                cancel-text="否"
                @confirm="() => deleteOne(record.id)">
                <a :disabled="!!currentEditCache || busy">删除</a>
              </a-popconfirm>
              &nbsp;
              <a :disabled="!!currentEditCache || busy || record.checked === 1" @click="() => setDefault(record.id)">设为默认</a>
            </div>
          </div>
        </template>
      </template>
    </a-table>
  </div>
</template>
<script>
import AButton from "ant-design-vue/es/button";
import AInput from "ant-design-vue/es/input";
import APopconfirm from "ant-design-vue/es/popconfirm";
import ASelect, { SelectOption as ASelectOption } from "ant-design-vue/es/select";
import ATable from "ant-design-vue/es/table";
import HttpUtil from "@/util/HttpUtil";

export default {
  components: { AButton, AInput, APopconfirm, ASelect, ASelectOption, ATable },
  name: "manageSearchEngine",
  data() {
    return {
      list: [],
      busy: false,
      loadFailed: false,
      currentEditCache: null,
      iconList: [
        { icon: "icon-baidu", label: "百度" },
        { icon: "icon-bing", label: "必应" },
        { icon: "icon-google", label: "谷歌" },
        { icon: "icon-yandex", label: "yandex" },
        { icon: "icon-sogou", label: "搜狗" },
        { icon: "icon-yahoo", label: "雅虎" },
        { icon: "icon-qita", label: "其他" },
      ],
      columns: [
        {
          title: "名称",
          dataIndex: "name",
          width: "10em",
        },
        {
          title: "图标",
          dataIndex: "icon",
          width: "8em",
        },
        {
          title: "路径(%s 会被替换为搜索内容)",
          dataIndex: "url",
        },
        {
          title: "默认",
          dataIndex: "checked",
          width: "5em",
        },
        {
          title: "操作",
          width: "15em",
          dataIndex: "operation",
        },
      ],
    };
  },
  async created() {
    await this.getData();
  },
  methods: {
    addOne() {
      if (this.currentEditCache || this.busy) return;
      this.currentEditCache = { id: -1 };
      this.list.unshift({ id: -1, icon: "icon-qita", name: "", url: "", checked: 0, isEdit: true });
    },
    edit(id) {
      if (this.currentEditCache || this.busy) return;
      const target = this.list.find((item) => item.id === id);
      this.currentEditCache = { ...target };
      target.isEdit = true;
    },
    save(id) {
      const { name, icon, url } = this.list.find((item) => item.id === id);
      return this.getData(id > 0 ? "edit" : "insert", { id, name, icon, url });
    },
    cancel(id) {
      if (this.busy) return;
      const index = this.list.findIndex((item) => item.id === id);
      if (id < 0) this.list.splice(index, 1);
      else this.list[index] = this.currentEditCache;
      this.currentEditCache = null;
    },
    deleteOne(id) {
      if (!this.currentEditCache) return this.getData("delete", { id });
    },
    setDefault(id) {
      if (!this.currentEditCache) return this.getData("setChecked", { id });
    },
    async getData(action, body) {
      if (this.busy) return;
      this.busy = true;
      try {
        if (action) {
          await HttpUtil.post("/searchEngine/" + action, null, body);
          this.currentEditCache = null;
          this.list = [];
        }
        this.list = await HttpUtil.get("/searchEngine/list");
        this.loadFailed = false;
      } catch {
        // 保存失败保留草稿。保存后读取失败只重试查询。
        this.loadFailed = !this.currentEditCache;
      } finally {
        this.busy = false;
      }
    },
  },
};
</script>

<style lang="less" scoped>
.mobileLabel {
  display: none;
}

.engines :deep(td) {
  overflow-wrap: anywhere;
}

@media (max-width: 900px) {
  .engines {
    :deep(colgroup),
    :deep(thead) {
      display: none;
    }
    :deep(.ant-table-row) {
      display: block;
      padding: 0.12rem 0;
      border-bottom: 1px solid #ddd;

      > td {
        display: grid;
        grid-template-columns: 0.56rem minmax(0, 1fr);
        align-items: center;
        padding: 0.04rem;
        border: none;
      }

      > td:nth-child(3) {
        grid-template-columns: minmax(0, 1fr);
      }
    }
    .mobileLabel {
      display: block;
    }
  }
}
</style>
