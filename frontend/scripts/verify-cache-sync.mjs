import assert from "node:assert/strict";
import { registerHooks } from "node:module";

class MemoryStorage {
  constructor() {
    this.data = new Map();
    this.reads = 0;
    this.failWrites = false;
  }
  async getItem(key) {
    this.reads += 1;
    return this.data.get(key) ?? null;
  }
  async setItem(key, value) {
    if (this.failWrites) {
      throw new Error("simulated write failure");
    }
    this.data.set(key, structuredClone(value));
  }
  async removeItem(key) {
    this.data.delete(key);
  }
  clear() {
    this.data.clear();
    this.reads = 0;
    this.failWrites = false;
  }
}

class FakeBroadcastChannel {
  static instances = [];

  constructor(name) {
    this.name = name;
    this.published = [];
    this.closed = false;
    this.onmessage = null;
    FakeBroadcastChannel.instances.push(this);
  }

  postMessage(message) {
    if (this.closed) throw new Error("channel closed");
    this.published.push(structuredClone(message));
  }

  close() {
    this.closed = true;
  }

  emit(message) {
    if (!this.closed) this.onmessage({ data: structuredClone(message) });
  }
}

const storage = new MemoryStorage();
const globalStores = new Map();
const httpState = {
  version: 1,
  snapshotResponses: [],
  pinReads: 0,
  pinResponses: [],
  versionReads: 0,
  async get(url) {
    if (url === "/common/config/global") return {};
    if (url === "/home/pin") {
      this.pinReads++;
      return this.pinResponses.shift() ?? [];
    }
    if (url === "/user/version") {
      this.versionReads++;
      return this.version;
    }
    if (url === "/bookmark/currentUser/snapshot") {
      assert.ok(this.snapshotResponses.length > 0, "snapshot response queue is empty");
      return this.snapshotResponses.shift();
    }
    throw new Error(`unexpected GET ${url}`);
  },
};

globalThis.__cacheTestStores = globalStores;
globalThis.__cacheTestHttp = httpState;
globalThis.__cacheTestStorage = storage;
let reloads = 0;
globalThis.window = Object.assign(new EventTarget(), {
  jwtToken: null,
  BroadcastChannel: FakeBroadcastChannel,
  location: { reload: () => reloads++ },
});
globalThis.document = Object.assign(new EventTarget(), { body: { hidden: false } });
Object.defineProperty(globalThis, "navigator", { value: { userAgent: "" }, configurable: true });

const mockSources = {
  "mock:pinia": `
    const stores = globalThis.__cacheTestStores;
    export function defineStore(id, options) {
      return () => {
        if (!stores.has(id)) {
          const store = options.state();
          Object.assign(store, options.actions || {});
          stores.set(id, store);
        }
        return stores.get(id);
      };
    }
    export function createPinia() { return {}; }
  `,
  "mock:localforage": `export default globalThis.__cacheTestStorage;`,
  "mock:http": `
    const http = globalThis.__cacheTestHttp;
    export default {
      get: (...args) => http.get(...args),
      post: async () => { throw new Error("unexpected POST"); },
      put: async () => { throw new Error("unexpected PUT"); },
      delete: async () => { throw new Error("unexpected DELETE"); },
    };
  `,
  "mock:antd": `
    export default { confirm: () => ({ destroy() {} }), warning() { throw new Error("unexpected warning"); } };
  `,
  "mock:user": `export function checkJwtValid(token) { return Boolean(token); }`,
};

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === "pinia") return { url: "mock:pinia", shortCircuit: true };
    if (specifier === "localforage") return { url: "mock:localforage", shortCircuit: true };
    if (["ant-design-vue/es/message", "ant-design-vue/es/modal"].includes(specifier)) return { url: "mock:antd", shortCircuit: true };
    if (specifier === "../util/HttpUtil" || specifier === "@/util/HttpUtil") return { url: "mock:http", shortCircuit: true };
    if (specifier === "@/util/UserUtil" || specifier === "../util/UserUtil") return { url: "mock:user", shortCircuit: true };
    if (specifier.startsWith(".") && !specifier.endsWith(".js")) {
      return nextResolve(`${specifier}.js`, context);
    }
    return nextResolve(specifier, context);
  },
  load(url, context, nextLoad) {
    if (mockSources[url]) return { format: "module", source: mockSources[url], shortCircuit: true };
    return nextLoad(url, context);
  },
});

const { pinia, waitForNoLogin } = await import("../src/store/index.js");
const { useGlobalConfigStore, SESSION_CHANGE } = await import("../src/store/globalConfig.js");
const { useTreeDataStore } = await import("../src/store/treeData.js");
const { saveSnapshot } = await import("../src/store/bookmarkSnapshot.js");
const { BOOKMARK_SNAPSHOT_MESSAGE } = await import("../src/store/bookmarkSnapshotSync.js");

await waitForNoLogin();
const globalConfig = useGlobalConfigStore(pinia);
const treeData = useTreeDataStore(pinia);
const OWNER = 7;

function activate(version = 1) {
  globalConfig.sessionId += 1;
  globalConfig.userInfo = { userId: OWNER };
  globalConfig.token = "test-token";
  globalConfig.isInit = true;
  window.jwtToken = "test-token";
  treeData.owner = OWNER;
  treeData.version = version;
  treeData.isInit = true;
  treeData.pendingSync = false;
  treeData.activeMutations = 0;
  treeData.totalTreeData = {
    "": [{ bookmarkId: 101, path: "", type: 0, userId: OWNER, name: `v${version}`, url: "https://example.com", searchKey: "test" }],
  };
  treeData.startTimers(globalConfig.sessionId, OWNER);
  return { sessionId: globalConfig.sessionId, channel: FakeBroadcastChannel.instances.at(-1) };
}

function notification(owner, version) {
  return { type: BOOKMARK_SNAPSHOT_MESSAGE, owner, version };
}

function wireSnapshot(version, name = `v${version}`) {
  return {
    userId: OWNER,
    version,
    treeData: {
      "": [{ bookmarkId: 101, path: "", type: 0, userId: OWNER, name, url: "https://example.com", searchKey: "test" }],
    },
  };
}

async function waitFor(predicate, message) {
  const deadline = Date.now() + 1000;
  while (Date.now() < deadline) {
    if (predicate()) return;
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  assert.fail(message);
}

try {
  storage.clear();
  FakeBroadcastChannel.instances.length = 0;
  globalConfig.sessionId += 1;
  globalConfig.userInfo = { userId: OWNER };
  globalConfig.token = "test-token";
  globalConfig.isInit = true;
  window.jwtToken = "test-token";
  treeData.resetSession();
  httpState.version = 1;
  httpState.snapshotResponses.push(wireSnapshot(1));
  const initialSessionId = globalConfig.sessionId;
  await treeData.loginInit(initialSessionId, OWNER);
  assert.equal(httpState.pinReads, 1, "cold login reads Pin once");
  assert.equal(httpState.versionReads, 0, "cold login uses the snapshot version");
  assert.deepEqual(
    FakeBroadcastChannel.instances[0].published.at(-1),
    notification(OWNER, 1),
    "initial snapshot write must notify tabs that were already open",
  );
  treeData.resetSession();

  await treeData.loginInit(initialSessionId, OWNER);
  assert.equal(httpState.pinReads, 2, "warm login also reads Pin once");
  assert.equal(httpState.versionReads, 1, "warm login verifies the cached version");
  const delayed = Promise.withResolvers();
  httpState.pinResponses.push(delayed.promise, []);
  const oldPins = treeData.refreshHomePinList();
  await treeData.refreshHomePinList();
  delayed.resolve([{ id: 1, bookmarkId: 101 }]);
  await oldPins;
  assert.deepEqual(treeData.homePinList, [], "late response must not restore an unpinned bookmark");
  assert.deepEqual(treeData.homePinBookmarkIdMap, {});
  treeData.resetSession();

  let active = activate(1);
  assert.equal(active.channel.name, "bookmark-snapshot-sync");
  const readsAfterStart = storage.reads;
  await new Promise((resolve) => setTimeout(resolve, 2200));
  assert.equal(storage.reads, readsAfterStart, "an idle tab with BroadcastChannel must not poll IndexedDB every 2 seconds");
  assert.deepEqual(active.channel.published, [], "starting a sync channel must not publish a fake update");

  await saveSnapshot(storage, OWNER, 2, wireSnapshot(2).treeData);
  active.channel.emit(notification(OWNER, 2));
  await waitFor(() => treeData.version === 2, "matching notification must adopt the new snapshot");
  assert.equal(storage.reads, readsAfterStart + 1, "one notification should trigger one full snapshot read");
  assert.equal(treeData.totalTreeData[""][0].name, "v2");

  treeData.pendingSync = true;
  await saveSnapshot(storage, OWNER, 3, wireSnapshot(3).treeData);
  const readsBeforePending = storage.reads;
  active.channel.emit(notification(OWNER, 3));
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(storage.reads, readsBeforePending, "pending local changes must block notification reads");
  assert.equal(treeData.version, 2);
  treeData.pendingSync = false;

  active.channel.emit(notification(OWNER + 1, 3));
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(storage.reads, readsBeforePending, "foreign-account notification must be ignored");

  await saveSnapshot(storage, OWNER, 3, wireSnapshot(3).treeData);
  active.channel.emit(notification(OWNER, 2));
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(storage.reads, readsBeforePending, "stale notification must be ignored before reading the snapshot");

  treeData.version = 1;
  const readsBeforeExactVersion = storage.reads;
  active.channel.emit(notification(OWNER, 4));
  await waitFor(() => storage.reads === readsBeforeExactVersion + 1, "newer notification should read the stored snapshot");
  assert.equal(treeData.version, 1, "a snapshot older than the notification must not be adopted");
  active.channel.emit(notification(OWNER, 2));
  await waitFor(() => treeData.version === 3, "a newer stored snapshot must be adopted even if notifications arrive out of order");

  const readsBeforeSessionChange = storage.reads;
  globalConfig.sessionId += 1;
  active.channel.emit(notification(OWNER, 3));
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(storage.reads, readsBeforeSessionChange, "notification from an old session must be ignored");

  treeData.resetSession();
  active = activate(2);
  const newChannel = active.channel;
  const readsBeforeOldChannel = storage.reads;
  FakeBroadcastChannel.instances[0].emit(notification(OWNER, 3));
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(storage.reads, readsBeforeOldChannel, "an old channel callback must not affect a new session");
  assert.equal(newChannel.closed, false);

  treeData.resetSession();
  active = activate(1);
  await saveSnapshot(storage, OWNER, 1, wireSnapshot(1).treeData);
  httpState.snapshotResponses.push(wireSnapshot(2));
  assert.equal(await treeData.refresh(), true);
  assert.deepEqual(
    active.channel.published.at(-1),
    notification(OWNER, 2),
    "successful snapshot write must publish exactly owner and version metadata",
  );

  storage.failWrites = true;
  const publishedBeforeFailure = active.channel.published.length;
  httpState.snapshotResponses.push(wireSnapshot(3));
  assert.equal(await treeData.refresh(), true);
  assert.equal(active.channel.published.length, publishedBeforeFailure, "failed snapshot write must not publish an update");

  treeData.resetSession();
  window.BroadcastChannel = undefined;
  active = activate(3);
  const readsBeforeFallbackPoll = storage.reads;
  await new Promise((resolve) => setTimeout(resolve, 2200));
  assert.ok(storage.reads > readsBeforeFallbackPoll, "browsers without BroadcastChannel must retain the 2-second full-snapshot compatibility check");

  storage.failWrites = false;
  await storage.setItem("token", "other-tab-token");
  window.dispatchEvent(Object.assign(new Event("storage"), { key: SESSION_CHANGE }));
  await waitFor(() => reloads === 1, "a session change in another tab must reload this tab");
  assert.equal(document.body.hidden, true, "the previous account must be hidden before reload");
  assert.equal(window.jwtToken, null);
  assert.equal(treeData.owner, null);
  assert.deepEqual(treeData.totalTreeData, {});

  console.log(
    "cache sync checks passed: no idle polling with BroadcastChannel, fallback polling, metadata-only adoption, stale/foreign/session guards, pending changes, success-only publish",
  );
} finally {
  treeData.resetSession();
}
