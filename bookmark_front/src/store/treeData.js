import { defineStore } from "pinia";
import localforage from "localforage";
import { Modal } from "ant-design-vue";
import HttpUtil from "../util/HttpUtil";
import { checkJwtValid } from "@/util/UserUtil";
import { useGlobalConfigStore } from "./globalConfig";
import {
  createClientSnapshot,
  isInvalidSnapshotResponseError,
  isRefreshRequestCurrent,
  loadSnapshot,
  removeLegacySnapshot,
  removeSnapshot,
  saveSnapshot,
  shouldAdoptStoredSnapshot,
  shouldApplyServerSnapshot,
} from "./bookmarkSnapshot";
import { closeSnapshotChannel, createSnapshotChannel, publishSnapshotNotification, shouldReadNotifiedSnapshot } from "./bookmarkSnapshotSync";

/**书签版本检查间隔 */
const CHECK_INTERVAL = 5 * 60 * 1000;
/**不支持跨标签页消息时，本地缓存数据对比间隔 */
const LOCAL_DATA_CHECK_INTERVAL = 2000;
/**新增、编辑、删除后的合并刷新窗口 */
const SNAPSHOT_REFRESH_DELAY = 800;

/**
 * 写入本地缓存前深拷贝,Pinia 响应式代理无法被 IndexedDB 结构化克隆
 */
function toStorable(value) {
  return value == null ? value : JSON.parse(JSON.stringify(value));
}

/**
 * 将服务端树转换为界面使用的树，不修改原始快照。
 */
function prepareTreeData(rawTreeData) {
  const treeData = toStorable(rawTreeData);
  if (!treeData[""]) {
    treeData[""] = [];
  }
  Object.values(treeData).forEach((item) =>
    item.forEach((item1) => {
      item1.isLeaf = item1.type === 0;
      item1.class = "treeNodeItem";
    }),
  );
  return treeData;
}

function findNodeById(treeData, bookmarkId) {
  for (const list of Object.values(treeData)) {
    const node = list.find((item) => item.bookmarkId === bookmarkId);
    if (node) {
      return node;
    }
  }
  return null;
}

function isCurrentAccount(sessionId, owner) {
  const globalConfig = useGlobalConfigStore();
  return globalConfig.isSessionActive(sessionId) && globalConfig.userInfo?.userId === owner;
}

/**
 * 版本检查定时调度
 */
let timer = null;
/**
 * 检查本地版本是否有更新
 */
let checkLocalDataTimer = null;
/**
 * 合并本地变更后的刷新任务
 */
let snapshotRefreshTimer = null;
/**
 * 刷新书签确认弹窗是否展示
 */
let toastShow = false;
let refreshModal = null;
let refreshSequence = 0;
let snapshotStorageQueue = Promise.resolve();
let pendingSnapshotWrite = null;
let snapshotChannel = null;

function clearTimers() {
  if (timer != null) {
    clearInterval(timer);
    timer = null;
  }
  if (checkLocalDataTimer != null) {
    clearInterval(checkLocalDataTimer);
    checkLocalDataTimer = null;
  }
  if (snapshotRefreshTimer != null) {
    clearTimeout(snapshotRefreshTimer);
    snapshotRefreshTimer = null;
  }
}

function queueSnapshotStorage(task) {
  const result = snapshotStorageQueue.catch(() => {}).then(task);
  snapshotStorageQueue = result;
  return result;
}

function closeSharedSnapshotChannel() {
  closeSnapshotChannel(snapshotChannel);
  snapshotChannel = null;
}

function startSharedSnapshotChannel(store, sessionId, owner) {
  closeSharedSnapshotChannel();
  const channel = createSnapshotChannel((notification) => {
    if (
      snapshotChannel !== channel ||
      !isCurrentAccount(sessionId, owner) ||
      store.owner !== owner ||
      !store.isInit ||
      !shouldReadNotifiedSnapshot(notification, owner, store.version, store.pendingSync, store.activeMutations)
    ) {
      return;
    }
    store.checkLocalData(notification.version).catch(() => {});
  });
  if (channel == null) {
    return null;
  }
  snapshotChannel = channel;
  return channel;
}

function notifySnapshotWrite(owner, version) {
  publishSnapshotNotification(snapshotChannel, owner, version);
}

export const useTreeDataStore = defineStore("treeData", {
  state: () => ({
    //全部书签数据
    totalTreeData: {},
    //当前快照版本
    version: null,
    //当前快照所属账号
    owner: null,
    //是否已经初始化书签数据
    isInit: false,
    // 是否正在加载数据
    isIniting: false,
    initError: null,
    showRefreshToast: false,
    // 首页固定的书签
    homePinList: [],
    // 首页固定书签id Map
    homePinBookmarkIdMap: {},
    //本地乐观变更是否仍待服务端快照确认
    pendingSync: false,
    //每次本地乐观变更递增，用于丢弃并发刷新响应
    localChangeSequence: 0,
    //内存树与版本已对应，但写入本地快照失败时为true
    cacheWritePending: false,
    //进行中的非幂等本地操作，期间禁止后台刷新覆盖乐观更新
    activeMutations: 0,
  }),
  getters: {
    /**
     * 通过id获取书签数据
     */
    getById: (state) => (id) => {
      let arr = Object.values(state.totalTreeData);
      for (let i in arr) {
        for (let j in arr[i]) {
          if (arr[i][j].bookmarkId === id) {
            return arr[i][j];
          }
        }
      }
      return null;
    },
  },
  actions: {
    //登录前初始化
    noLoginInit() {},
    /**
     * 只有 currentUserInfo 成功校验身份后才调用。
     */
    async loginInit(sessionId, owner) {
      if (!isCurrentAccount(sessionId, owner)) {
        return;
      }
      if (this.owner === owner && this.isInit && !this.isIniting) {
        return;
      }
      this.isIniting = true;
      this.initError = null;
      this.totalTreeData = {};
      this.version = null;
      this.owner = owner;
      this.pendingSync = false;
      this.cacheWritePending = false;
      // 初始回填若发现新版本，也要通知已经打开的同类标签页。
      const initChannel = startSharedSnapshotChannel(this, sessionId, owner);
      this.activeMutations = 0;
      pendingSnapshotWrite = null;
      let hasCachedData = false;
      try {
        let cached = null;
        try {
          await removeLegacySnapshot(localforage);
          cached = await loadSnapshot(localforage, owner);
        } catch {
          //缓存读取失败时继续从服务端回填，后续检查仍可重试。
        }
        if (!isCurrentAccount(sessionId, owner)) {
          return;
        }
        if (cached) {
          hasCachedData = true;
          this.totalTreeData = prepareTreeData(cached.treeData);
          this.version = cached.version;
        }
        try {
          await this.treeDataCheck(true);
        } catch (error) {
          if (!hasCachedData || isInvalidSnapshotResponseError(error)) {
            throw error;
          }
          //保留同账号最后可用快照，定时检查会再次尝试服务端。
        }
        if (!isCurrentAccount(sessionId, owner)) {
          return;
        }
        this.isInit = true;
        this.startTimers(sessionId, owner);
        this.refreshHomePinList().catch(() => {});
      } catch (error) {
        if (snapshotChannel === initChannel) {
          closeSharedSnapshotChannel();
        }
        if (isCurrentAccount(sessionId, owner)) {
          this.initError = error;
          this.isInit = false;
        }
        throw error;
      } finally {
        if (isCurrentAccount(sessionId, owner)) {
          this.isIniting = false;
        }
      }
    },
    startTimers(sessionId, owner) {
      clearTimers();
      const sharedSnapshotChannel = startSharedSnapshotChannel(this, sessionId, owner);
      timer = setInterval(() => {
        if (isCurrentAccount(sessionId, owner)) {
          this.treeDataCheck(false).catch(() => {});
        }
      }, CHECK_INTERVAL);
      if (sharedSnapshotChannel == null) {
        checkLocalDataTimer = setInterval(() => {
          if (isCurrentAccount(sessionId, owner)) {
            this.checkLocalData().catch(() => {});
          }
        }, LOCAL_DATA_CHECK_INTERVAL);
      }
    },
    /**
     * 清空当前会话内存、计时器和旧弹窗，不触碰持久化快照。
     */
    resetSession() {
      clearTimers();
      closeSharedSnapshotChannel();
      refreshSequence += 1;
      toastShow = false;
      if (refreshModal) {
        refreshModal.destroy();
        refreshModal = null;
      }
      this.totalTreeData = {};
      this.version = null;
      this.owner = null;
      this.showRefreshToast = false;
      this.isInit = false;
      this.isIniting = false;
      this.initError = null;
      this.homePinList = [];
      this.homePinBookmarkIdMap = {};
      this.pendingSync = false;
      this.localChangeSequence += 1;
      this.cacheWritePending = false;
      this.activeMutations = 0;
      pendingSnapshotWrite = null;
    },
    async removeCachedSnapshot(owner) {
      await queueSnapshotStorage(() => removeSnapshot(localforage, owner));
    },
    /**
     * 确保数据加载完毕
     */
    ensureDataOk(sessionId, owner) {
      return new Promise((resolve, reject) => {
        let checkTimer = setInterval(() => {
          if (sessionId != null && !isCurrentAccount(sessionId, owner)) {
            clearInterval(checkTimer);
            reject(new Error("书签初始化会话已失效"));
          } else if (this.isInit && this.isIniting === false) {
            clearInterval(checkTimer);
            resolve();
          } else if (this.initError && this.isIniting === false) {
            clearInterval(checkTimer);
            reject(this.initError);
          }
        }, 50);
      });
    },
    /**
     * 读取同账号、同版本的完整服务端快照。失败时保留当前可用树。
     */
    async refresh() {
      const globalConfig = useGlobalConfigStore();
      const sessionId = globalConfig.sessionId;
      const owner = this.owner;
      if (owner == null || !isCurrentAccount(sessionId, owner) || this.activeMutations > 0) {
        return false;
      }
      const localChangeSequence = this.localChangeSequence;
      const requestSequence = ++refreshSequence;
      const response = await HttpUtil.get("/bookmark/currentUser/snapshot");
      if (
        !isRefreshRequestCurrent({
          sessionMatches: isCurrentAccount(sessionId, owner),
          requestSequence,
          currentRequestSequence: refreshSequence,
          startLocalChangeSequence: localChangeSequence,
          currentLocalChangeSequence: this.localChangeSequence,
          activeMutations: this.activeMutations,
        })
      ) {
        return false;
      }
      const snapshot = createClientSnapshot(response, owner);
      if (!shouldApplyServerSnapshot(snapshot, owner, this.version)) {
        return false;
      }
      const treeData = prepareTreeData(snapshot.treeData);
      //先更新对应数据，再将该版本标记为已同步。
      this.totalTreeData = treeData;
      this.version = snapshot.version;
      this.owner = snapshot.owner;
      this.pendingSync = false;
      this.cacheWritePending = true;
      const snapshotWrite = {
        owner,
        version: snapshot.version,
        //原始 HTTP 快照未进入响应式状态，界面使用的是 prepareTreeData 生成的副本。
        treeData: snapshot.treeData,
      };
      pendingSnapshotWrite = snapshotWrite;
      try {
        await queueSnapshotStorage(() => saveSnapshot(localforage, owner, snapshot.version, snapshotWrite.treeData));
        if (isCurrentAccount(sessionId, owner) && requestSequence === refreshSequence && pendingSnapshotWrite === snapshotWrite) {
          this.cacheWritePending = false;
          pendingSnapshotWrite = null;
          notifySnapshotWrite(owner, snapshot.version);
        }
      } catch {
        //内存中的版本和树已经对应，保留失败标记供后续检查重试写入。
        if (isCurrentAccount(sessionId, owner) && requestSequence === refreshSequence && pendingSnapshotWrite === snapshotWrite) {
          this.cacheWritePending = true;
        }
      }
      this.refreshHomePinList().catch(() => {});
      return true;
    },
    async refreshHomePinList() {
      const globalConfig = useGlobalConfigStore();
      const sessionId = globalConfig.sessionId;
      const owner = this.owner;
      if (owner == null || !isCurrentAccount(sessionId, owner)) {
        return;
      }
      const list = await HttpUtil.get("/home/pin");
      if (!isCurrentAccount(sessionId, owner) || this.owner !== owner) {
        return;
      }
      this.homePinList = list;
      let map = {};
      list.filter((item) => item.id).forEach((item) => (map[item.bookmarkId] = true));
      this.homePinBookmarkIdMap = map;
    },
    markLocalChange() {
      this.localChangeSequence += 1;
      this.pendingSync = true;
    },
    beginMutation() {
      this.activeMutations += 1;
    },
    endMutation() {
      if (this.activeMutations > 0) {
        this.activeMutations -= 1;
      }
    },
    scheduleSnapshotRefresh(delay = SNAPSHOT_REFRESH_DELAY) {
      if (this.owner == null) {
        return;
      }
      if (snapshotRefreshTimer != null) {
        clearTimeout(snapshotRefreshTimer);
      }
      snapshotRefreshTimer = setTimeout(() => {
        snapshotRefreshTimer = null;
        this.refresh().catch(() => {
          //失败时保留同账号本地树，下一次版本检查或用户重试继续收敛。
        });
      }, delay);
    },
    /**
     * 移动节点
     */
    async moveNode(info) {
      let data = this.totalTreeData;
      const target = findNodeById(data, info.node.dataRef.bookmarkId);
      const current = findNodeById(data, info.dragNode.dataRef.bookmarkId);
      if (current == null || target == null) {
        throw new Error("书签节点已被刷新");
      }
      //从原来位置中删除当前节点
      let currentList = data[current.path];
      currentList.splice(
        currentList.findIndex((item) => item.bookmarkId === current.bookmarkId),
        1,
      );
      //请求体
      const body = {
        bookmarkId: current.bookmarkId,
        sourcePath: current.path,
        targetPath: "",
        //-1 表示排在最后
        sort: -1,
      };
      if (info.dropToGap) {
        body.targetPath = target.path;
        //移动到目标节点的上面或者下面
        let targetList = data[target.path];
        //目标节点index
        let index = targetList.indexOf(target);
        //移动节点相对于目标节点位置的增量
        let addIndex = info.dropPosition > index ? 1 : 0;
        body.sort = target.sort + addIndex;
        targetList.splice(index + addIndex, 0, current);
        for (let i = index + 1; i < targetList.length; i++) {
          targetList[i].sort += 1;
        }
      } else {
        //移动到一个文件夹下面
        body.targetPath = target.path + "." + target.bookmarkId;
        let targetList = data[body.targetPath];
        if (!targetList) {
          targetList = [];
          data[body.targetPath] = targetList;
        }
        body.sort = targetList.length > 0 ? targetList[targetList.length - 1].sort + 1 : 1;
        targetList.push(current);
      }
      //更新节点的path和对应子节点path
      current.path = body.targetPath;
      current.sort = body.sort;
      //如果为文件夹还要更新所有子书签的path
      if (body.sourcePath !== body.targetPath) {
        let keys = Object.keys(data);
        //旧路径
        let oldPath = body.sourcePath + "." + current.bookmarkId;
        //新路径
        let newPath = body.targetPath + "." + current.bookmarkId;
        keys.forEach((item) => {
          if (!item.startsWith(oldPath)) {
            return;
          }
          let newPathStr = item.replace(oldPath, newPath);
          let list = data[item];
          delete data[item];
          data[newPathStr] = list;
          list.forEach((item1) => (item1.path = newPathStr));
        });
      }
      this.markLocalChange();
      return body;
    },
    /**
     * 新增书签、文件夹
     */
    async addNode({ sourceNode, targetNode }) {
      const currentNode = findNodeById(this.totalTreeData, targetNode.bookmarkId);
      if (currentNode) {
        Object.assign(currentNode, targetNode);
        currentNode.isLeaf = currentNode.type === 0;
        currentNode.class = "treeNodeItem";
      } else {
        const parentPath = targetNode.path ?? "";
        if (!this.totalTreeData[parentPath]) {
          this.totalTreeData[parentPath] = [];
        }
        const parentList = this.totalTreeData[parentPath];
        if (!parentList.some((item) => item.bookmarkId === targetNode.bookmarkId)) {
          parentList.push(targetNode);
        }
        if (sourceNode !== null) {
          const currentSource = findNodeById(this.totalTreeData, sourceNode.bookmarkId);
          if (currentSource) {
            currentSource.children = parentList;
          }
        }
        targetNode.isLeaf = targetNode.type === 0;
        targetNode.class = "treeNodeItem";
      }
      const folderPath = `${targetNode.path ?? ""}.${targetNode.bookmarkId}`;
      if (targetNode.type === 1 && !this.totalTreeData[folderPath]) {
        this.totalTreeData[folderPath] = [];
      }
      this.markLocalChange();
      this.scheduleSnapshotRefresh();
    },
    /**
     * 删除节点数据
     */
    async deleteData({ pathList, bookmarkIdList }) {
      //待删除的书签
      let bookmarkIdSet = new Set();
      bookmarkIdList.forEach((item) => bookmarkIdSet.add(item));
      //删除子节点
      pathList.forEach((item) => {
        delete this.totalTreeData[item];
        Object.keys(this.totalTreeData)
          .filter((key) => key.startsWith(item + "."))
          .forEach((key) => delete this.totalTreeData[key]);
        bookmarkIdSet.add(parseInt(item.split(".").reverse()[0]));
      });
      //删除直接选中的节点
      Object.keys(this.totalTreeData).forEach((item) => {
        let list = this.totalTreeData[item];
        for (let i = list.length - 1; i >= 0; i--) {
          if (bookmarkIdSet.has(list[i].bookmarkId)) {
            list.splice(i, 1);
          }
        }
      });
      this.markLocalChange();
      this.scheduleSnapshotRefresh();
    },
    /**
     * 编辑书签节点
     */
    async editNode(updatedBookmark) {
      const currentNode = findNodeById(this.totalTreeData, updatedBookmark.bookmarkId);
      if (currentNode) {
        currentNode.name = updatedBookmark.name;
        currentNode.url = updatedBookmark.url;
        currentNode.icon = updatedBookmark.icon;
        currentNode.searchKey = updatedBookmark.searchKey;
      }
      this.markLocalChange();
      this.scheduleSnapshotRefresh();
    },
    async retryPendingSnapshotWrite(sessionId, owner) {
      if (!this.cacheWritePending || this.version == null) {
        return true;
      }
      const snapshotWrite = pendingSnapshotWrite;
      if (snapshotWrite?.owner !== owner || snapshotWrite?.version !== this.version) {
        return false;
      }
      try {
        await queueSnapshotStorage(() => saveSnapshot(localforage, snapshotWrite.owner, snapshotWrite.version, snapshotWrite.treeData));
        if (pendingSnapshotWrite === snapshotWrite && isCurrentAccount(sessionId, owner)) {
          this.cacheWritePending = false;
          pendingSnapshotWrite = null;
          notifySnapshotWrite(owner, snapshotWrite.version);
        }
        return true;
      } catch {
        return false;
      }
    },
    /**
     * 检查书签缓存是否最新。版本只用于决定是否读取完整快照，不单独写入缓存。
     */
    async treeDataCheck(isFirst) {
      const globalConfig = useGlobalConfigStore();
      const sessionId = globalConfig.sessionId;
      const owner = this.owner;
      if (owner == null || toastShow || !isCurrentAccount(sessionId, owner) || !checkJwtValid(globalConfig.token)) {
        return;
      }
      //失败时保留失败标记，下一次检查继续重试。
      await this.retryPendingSnapshotWrite(sessionId, owner);
      const realVersion = await HttpUtil.get("/user/version");
      if (!isCurrentAccount(sessionId, owner)) {
        return;
      }
      if (this.pendingSync || realVersion !== this.version) {
        if (this.showRefreshToast && !isFirst && !this.pendingSync) {
          const store = this;
          toastShow = true;
          refreshModal = Modal.confirm({
            title: "书签数据有更新，是否立即刷新？",
            cancelText: "稍后提醒",
            closable: false,
            keyboard: false,
            maskClosable: false,
            async onOk() {
              toastShow = false;
              refreshModal = null;
              if (isCurrentAccount(sessionId, owner)) {
                await store.refresh();
              }
            },
            onCancel() {
              toastShow = false;
              refreshModal = null;
            },
          });
        } else {
          await this.refresh();
        }
      }
    },
    /**
     * 检查当前账号的原子快照是否被其他标签页更新。
     */
    async checkLocalData(expectedVersion = null) {
      const globalConfig = useGlobalConfigStore();
      const sessionId = globalConfig.sessionId;
      const owner = this.owner;
      if (
        owner == null ||
        !isCurrentAccount(sessionId, owner) ||
        this.activeMutations > 0 ||
        this.pendingSync ||
        (expectedVersion != null && this.version != null && expectedVersion <= this.version)
      ) {
        return;
      }
      await this.retryPendingSnapshotWrite(sessionId, owner);
      const snapshot = await loadSnapshot(localforage, owner);
      if (
        !isCurrentAccount(sessionId, owner) ||
        this.activeMutations > 0 ||
        (expectedVersion != null && (snapshot == null || snapshot.version < expectedVersion)) ||
        !shouldAdoptStoredSnapshot(snapshot, owner, this.version, this.pendingSync)
      ) {
        return;
      }
      this.totalTreeData = prepareTreeData(snapshot.treeData);
      this.version = snapshot.version;
      this.owner = snapshot.owner;
      this.cacheWritePending = false;
      pendingSnapshotWrite = null;
      this.refreshHomePinList().catch(() => {});
    },
  },
});
