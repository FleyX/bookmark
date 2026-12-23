<template>
  <div class="main">
    <header class="pageHeader">
      <h1 class="title">书签运维</h1>
    </header>

    <section class="operationGrid">
      <a-card class="operationCard" :bordered="false">
        <div class="operationHeader">
          <div class="operationTitle">
            <h2>全量图标更新</h2>
            <p>后台将为所有用户补全缺失的书签图标，已有图标保持不变。</p>
          </div>
          <a-tag :color="iconStatusMeta.color">{{ iconStatusMeta.text }}</a-tag>
        </div>
        <a-button type="primary" :loading="iconSubmitting" :disabled="iconSubmitting" @click="submitIconUpdate">
          {{ iconSubmitting ? "提交中" : "提交全量更新" }}
        </a-button>
      </a-card>

      <a-card class="operationCard" :bordered="false">
        <div class="operationHeader">
          <div class="operationTitle">
            <h2>全量重建拼音检索数据</h2>
            <p>根据现有书签重新生成拼音检索数据，执行期间请勿重复提交。</p>
          </div>
          <a-tag :color="pinyinStatusMeta.color">{{ pinyinStatusMeta.text }}</a-tag>
        </div>
        <a-button type="primary" :loading="pinyinRunning" :disabled="pinyinRunning" @click="rebuildPinyin">
          {{ pinyinRunning ? "重建中" : "开始全量重建" }}
        </a-button>
      </a-card>
    </section>

    <section class="checkSection">
      <div class="sectionHeader">
        <div class="sectionTitle">
          <div class="titleLine">
            <h2>问题书签检查</h2>
            <a-tag :color="inspectionStatusMeta.color">{{ inspectionStatusMeta.text }}</a-tag>
          </div>
          <p>检查父目录缺失的书签。检查阶段只读取数据，不执行任何删除。</p>
        </div>
        <div class="sectionActions">
          <a-button :loading="isChecking" :disabled="isCleaning || cleanupConfirming" @click="checkBadBookmarks">
            {{ isChecking ? "检查中" : inspectionStatus === "unchecked" ? "检查问题书签" : "重新检查" }}
          </a-button>
          <a-button danger :loading="isCleaning" :disabled="!canClean || cleanupConfirming || isChecking || isCleaning" @click="confirmCleanup">
            {{ isCleaning ? "清理中" : cleanupStatus === "failed" ? "重试清理" : "清理问题书签" }}
          </a-button>
        </div>
      </div>

      <a-alert
        v-if="inspectionStatus === 'failed'"
        class="statusAlert"
        type="error"
        show-icon
        message="问题书签检查失败"
        description="本次检查未产生可清理结果，请检查网络或稍后重试。" />
      <a-alert
        v-else-if="cleanupStatus === 'failed'"
        class="statusAlert"
        type="error"
        show-icon
        message="问题书签清理失败"
        description="本次检查结果仍保留，可以重试清理，或重新检查全站。" />
      <a-alert
        v-else-if="cleanupStatus === 'success'"
        class="statusAlert"
        type="success"
        show-icon
        message="问题书签清理完成"
        description="如需再次清理，请重新执行检查并确认最新影响范围。" />
      <a-alert
        v-else-if="inspectionStatus === 'empty'"
        class="statusAlert"
        type="info"
        show-icon
        message="检查完成，未发现问题书签"
        description="本次检查没有发现父目录缺失的书签。" />

      <div class="resultSummary" v-if="showResultSummary">
        <div class="statItem">
          <span class="statValue">{{ affectedAccountCount }}</span>
          <span class="statLabel">受影响账号数</span>
        </div>
        <div class="statDivider" aria-hidden="true"></div>
        <div class="statItem">
          <span class="statValue">{{ issuePathCount }}</span>
          <span class="statLabel">问题路径数</span>
        </div>
      </div>

      <div v-if="isChecking" class="loadingState">
        <a-spin />
        <span>正在检查全站书签，请稍候…</span>
      </div>
      <div v-else class="resultArea">
        <a-empty v-if="inspectionStatus === 'unchecked'" description="尚未检查问题书签" />
        <a-collapse v-else-if="badBookmarkGroups.length" v-model:activeKey="activeResultKeys">
          <a-collapse-panel
            v-for="group in badBookmarkGroups"
            :key="group.userId"
            :header="`账号 ${group.userId}（${group.paths.length} 个问题路径）`">
            <ul class="pathList">
              <li v-for="path in group.paths" :key="path">
                <code>{{ path }}</code>
              </li>
            </ul>
          </a-collapse-panel>
        </a-collapse>
      </div>
    </section>
  </div>
</template>

<script>
import AAlert from "ant-design-vue/es/alert";
import AButton from "ant-design-vue/es/button";
import ACard from "ant-design-vue/es/card";
import ACollapse, { CollapsePanel as ACollapsePanel } from "ant-design-vue/es/collapse";
import AEmpty from "ant-design-vue/es/empty";
import ASpin from "ant-design-vue/es/spin";
import ATag from "ant-design-vue/es/tag";
import HttpUtil from "@/util/HttpUtil";

export default {
  components: { AAlert, AButton, ACard, ACollapse, ACollapsePanel, AEmpty, ASpin, ATag },
  name: "AdminBookmarkOps",
  data() {
    return {
      iconStatus: "idle",
      pinyinStatus: "idle",
      inspectionStatus: "unchecked",
      cleanupStatus: "idle",
      cleanupConfirming: false,
      badBookmarkGroups: [],
      activeResultKeys: [],
    };
  },
  computed: {
    iconSubmitting() {
      return this.iconStatus === "submitting";
    },
    iconStatusMeta() {
      const statusMap = {
        idle: { color: "default", text: "未提交" },
        submitting: { color: "processing", text: "提交中" },
        submitted: { color: "success", text: "任务已提交" },
        failed: { color: "error", text: "提交失败" },
      };
      return statusMap[this.iconStatus];
    },
    pinyinRunning() {
      return this.pinyinStatus === "running";
    },
    pinyinStatusMeta() {
      const statusMap = {
        idle: { color: "default", text: "未执行" },
        running: { color: "processing", text: "执行中" },
        success: { color: "success", text: "重建完成" },
        failed: { color: "error", text: "执行失败" },
      };
      return statusMap[this.pinyinStatus];
    },
    isChecking() {
      return this.inspectionStatus === "checking";
    },
    isCleaning() {
      return this.cleanupStatus === "running";
    },
    canClean() {
      return this.inspectionStatus === "success" && this.badBookmarkGroups.length > 0 && this.cleanupStatus !== "success";
    },
    inspectionStatusMeta() {
      if (this.cleanupStatus === "success") {
        return { color: "success", text: "已清理" };
      }
      if (this.cleanupStatus === "failed") {
        return { color: "error", text: "清理失败" };
      }
      if (this.cleanupStatus === "running") {
        return { color: "processing", text: "清理中" };
      }
      const statusMap = {
        unchecked: { color: "default", text: "未检查" },
        checking: { color: "processing", text: "检查中" },
        success: { color: "success", text: "检查完成" },
        empty: { color: "default", text: "无结果" },
        failed: { color: "error", text: "检查失败" },
      };
      return statusMap[this.inspectionStatus];
    },
    affectedAccountCount() {
      return this.badBookmarkGroups.length;
    },
    issuePathCount() {
      return this.badBookmarkGroups.reduce((total, group) => total + group.paths.length, 0);
    },
    showResultSummary() {
      return ["success", "empty"].includes(this.inspectionStatus) || this.cleanupStatus === "success";
    },
  },
  methods: {
    async submitIconUpdate() {
      if (this.iconSubmitting) {
        return;
      }
      this.iconStatus = "submitting";
      try {
        await HttpUtil.post("/user/updateAllUserIcon", null, {});
        this.iconStatus = "submitted";
        this.$message.success("任务已提交");
      } catch (err) {
        this.iconStatus = "failed";
        console.error(err);
      }
    },
    async rebuildPinyin() {
      if (this.pinyinRunning) {
        return;
      }
      this.pinyinStatus = "running";
      try {
        await HttpUtil.post("/bookmark/allPinyinCreate", null, {});
        this.pinyinStatus = "success";
        this.$message.success("全量拼音检索数据重建完成");
      } catch (err) {
        this.pinyinStatus = "failed";
        console.error(err);
      }
    },
    async checkBadBookmarks() {
      if (this.isChecking || this.isCleaning || this.cleanupConfirming) {
        return;
      }
      this.inspectionStatus = "checking";
      this.cleanupStatus = "idle";
      this.badBookmarkGroups = [];
      this.activeResultKeys = [];
      try {
        const data = await HttpUtil.post("/user/dealAllUserBookmark", null, { delete: false });
        this.setBadBookmarkResult(data);
        this.inspectionStatus = this.badBookmarkGroups.length ? "success" : "empty";
        this.$message.success("问题书签检查完成");
      } catch (err) {
        this.inspectionStatus = "failed";
        console.error(err);
      }
    },
    confirmCleanup() {
      if (!this.canClean || this.isCleaning || this.cleanupConfirming) {
        return;
      }
      this.cleanupConfirming = true;
      this.$confirm({
        title: "确认清理问题书签？",
        content: "清理会重新检查全站问题书签，并删除父目录缺失的问题书签。返回的问题路径数不代表删除的书签条数。此操作不可恢复，是否继续？",
        okText: "确认清理",
        okType: "danger",
        cancelText: "取消",
        onOk: async () => {
          try {
            await this.cleanBadBookmarks();
          } finally {
            this.cleanupConfirming = false;
          }
        },
        onCancel: () => {
          this.cleanupConfirming = false;
        },
      });
    },
    async cleanBadBookmarks() {
      if (!this.canClean || this.isCleaning) {
        return;
      }
      this.cleanupStatus = "running";
      try {
        const data = await HttpUtil.post("/user/dealAllUserBookmark", null, { delete: true });
        this.setBadBookmarkResult(data);
        this.inspectionStatus = this.badBookmarkGroups.length ? "success" : "empty";
        this.cleanupStatus = "success";
        this.$message.success("问题书签清理完成");
      } catch (err) {
        this.cleanupStatus = "failed";
        console.error(err);
      }
    },
    setBadBookmarkResult(data) {
      if (!data || typeof data !== "object" || Array.isArray(data)) {
        this.badBookmarkGroups = [];
        this.activeResultKeys = [];
        return;
      }
      const groups = Object.entries(data)
        .map(([userId, paths]) => ({
          userId,
          paths: Array.isArray(paths) ? [...new Set(paths.filter((path) => typeof path === "string"))] : [],
        }))
        .filter((group) => group.paths.length > 0)
        .sort((left, right) => {
          const leftId = Number(left.userId);
          const rightId = Number(right.userId);
          if (Number.isFinite(leftId) && Number.isFinite(rightId)) {
            return leftId - rightId;
          }
          return String(left.userId).localeCompare(String(right.userId));
        });
      this.badBookmarkGroups = groups;
      this.activeResultKeys = [];
    },
  },
};
</script>

<style lang="less" scoped>
@titleColor: #1f2937;
@mutedColor: rgba(0, 0, 0, 0.45);
@primaryColor: #1677ff;
@borderColor: #eef1f6;
@surfaceColor: #fff;
@subtleBgColor: #f8fafc;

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
  }
}

.operationGrid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.16rem;
  margin-bottom: 0.16rem;
}

.operationCard,
.checkSection {
  border: 1px solid @borderColor;
  border-radius: 0.08rem;
  background-color: @surfaceColor;
}

.operationCard {
  :deep(.ant-card-body) {
    height: 100%;
  }
}

.operationHeader,
.sectionHeader {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.16rem;
}

.operationCard :deep(.ant-card-body),
.checkSection {
  padding: 0.18rem;
}

.operationTitle,
.sectionTitle {
  min-width: 0;

  h2 {
    margin: 0;
    font-size: 0.16rem;
    font-weight: 600;
    line-height: 1.4;
    color: @titleColor;
  }

  p {
    margin: 0.06rem 0 0.14rem;
    font-size: 0.13rem;
    line-height: 1.6;
    color: @mutedColor;
  }
}

.operationHeader {
  min-height: 0.78rem;
}

.titleLine {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.08rem;
}

.sectionActions {
  flex: 0 0 auto;
  display: flex;
  flex-wrap: wrap;
  gap: 0.08rem;
}

.statusAlert {
  margin-top: 0.14rem;
}

.resultSummary {
  display: flex;
  align-items: center;
  gap: 0.24rem;
  margin-top: 0.16rem;
  padding: 0.14rem 0.18rem;
  background-color: @subtleBgColor;
  border-radius: 0.06rem;
}

.statItem {
  display: flex;
  align-items: baseline;
  gap: 0.08rem;
}

.statValue {
  font-size: 0.22rem;
  font-weight: 600;
  line-height: 1;
  color: @primaryColor;
}

.statLabel {
  font-size: 0.13rem;
  color: @mutedColor;
}

.statDivider {
  width: 1px;
  height: 0.24rem;
  background-color: @borderColor;
}

.loadingState {
  min-height: 1.4rem;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.1rem;
  font-size: 0.13rem;
  color: @mutedColor;
}

.resultArea {
  min-height: 1.4rem;
  padding-top: 0.14rem;

  :deep(.ant-empty) {
    margin: 0.24rem 0;
  }

  :deep(.ant-collapse) {
    border: 1px solid @borderColor;
    background-color: @surfaceColor;
  }

  :deep(.ant-collapse-item:last-child) {
    border-bottom: none;
  }
}

.pathList {
  max-height: 4.8rem;
  margin: 0;
  padding-left: 0.22rem;
  overflow-y: auto;

  li {
    padding: 0.04rem 0;
    font-size: 0.12rem;
    line-height: 1.5;
    color: #4b5563;
    overflow-wrap: anywhere;
  }

  code {
    color: inherit;
    background-color: transparent;
  }
}

@media screen and (max-width: 900px) {
  .operationGrid {
    grid-template-columns: 1fr;
  }
}

@media screen and (max-width: 768px) {
  .sectionHeader {
    flex-direction: column;
  }

  .sectionActions {
    width: 100%;
  }

  .resultSummary {
    align-items: flex-start;
    flex-direction: column;
    gap: 0.12rem;
  }

  .statDivider {
    display: none;
  }
}
</style>
