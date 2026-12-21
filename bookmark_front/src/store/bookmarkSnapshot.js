/**
 * 书签快照仅在服务端成功读取后写入。owner、version 和 treeData 必须在同一个存储项中，
 * 避免多标签页或账号切换时读到来自不同请求的数据。
 */
export const BOOKMARK_SNAPSHOT_SCHEMA = 1;
export const LEGACY_TREE_DATA_KEY = "totalTreeData";
export const LEGACY_VERSION_KEY = "version";
const INVALID_SNAPSHOT_RESPONSE = "INVALID_SNAPSHOT_RESPONSE";

const SNAPSHOT_KEY_PREFIX = "bookmarkSnapshot:";

export function getSnapshotKey(userId) {
  return `${SNAPSHOT_KEY_PREFIX}${userId}`;
}

export function isValidUserId(userId) {
  return Number.isInteger(userId) && userId > 0;
}

export function isTreeDataValid(treeData) {
  return treeData != null && typeof treeData === "object" && !Array.isArray(treeData) && Object.values(treeData).every(Array.isArray);
}

export function isInvalidSnapshotResponseError(error) {
  return error?.code === INVALID_SNAPSHOT_RESPONSE;
}

export function isSnapshotValid(snapshot, owner) {
  return (
    snapshot != null &&
    typeof snapshot === "object" &&
    snapshot.schema === BOOKMARK_SNAPSHOT_SCHEMA &&
    snapshot.owner === owner &&
    isValidUserId(snapshot.owner) &&
    Number.isInteger(snapshot.version) &&
    snapshot.version >= 0 &&
    isTreeDataValid(snapshot.treeData)
  );
}

/**
 * 服务端 VO 使用 userId，本地快照使用 owner，二者只在这里显式转换。
 */
export function createClientSnapshot(serverSnapshot, owner) {
  if (
    serverSnapshot == null ||
    typeof serverSnapshot !== "object" ||
    serverSnapshot.userId !== owner ||
    !isValidUserId(serverSnapshot.userId) ||
    !Number.isInteger(serverSnapshot.version) ||
    serverSnapshot.version < 0 ||
    !isTreeDataValid(serverSnapshot.treeData)
  ) {
    const error = new Error("书签快照响应格式无效");
    error.code = INVALID_SNAPSHOT_RESPONSE;
    throw error;
  }
  return {
    schema: BOOKMARK_SNAPSHOT_SCHEMA,
    owner: serverSnapshot.userId,
    version: serverSnapshot.version,
    treeData: serverSnapshot.treeData,
  };
}

/**
 * 读取并校验指定账号的快照。版本 0 是有效版本。
 */
export async function loadSnapshot(storage, owner) {
  if (!isValidUserId(owner)) {
    return null;
  }
  const snapshot = await storage.getItem(getSnapshotKey(owner));
  return isSnapshotValid(snapshot, owner) ? snapshot : null;
}

/**
 * 使用一次 setItem 原子写入完整快照。
 */
export async function saveSnapshot(storage, owner, version, treeData) {
  const snapshot = {
    schema: BOOKMARK_SNAPSHOT_SCHEMA,
    owner,
    version,
    treeData,
  };
  if (!isSnapshotValid(snapshot, owner)) {
    throw new Error("书签快照格式无效");
  }
  await storage.setItem(getSnapshotKey(owner), snapshot);
  return snapshot;
}

export async function removeSnapshot(storage, owner) {
  if (!isValidUserId(owner)) {
    return;
  }
  await storage.removeItem(getSnapshotKey(owner));
}

export async function removeLegacySnapshot(storage) {
  await storage.removeItem(LEGACY_TREE_DATA_KEY);
  await storage.removeItem(LEGACY_VERSION_KEY);
}

/**
 * 多标签页轮询只接受同账号、尚未发生本地待同步变更且版本更新的快照。
 */
export function shouldAdoptStoredSnapshot(snapshot, owner, currentVersion, pendingSync) {
  if (!isSnapshotValid(snapshot, owner) || pendingSync) {
    return false;
  }
  return currentVersion == null || snapshot.version > currentVersion;
}

/**
 * 服务端响应只接受当前账号，且不能倒退当前已展示的版本。
 */
export function shouldApplyServerSnapshot(snapshot, owner, currentVersion) {
  if (!isSnapshotValid(snapshot, owner)) {
    return false;
  }
  return currentVersion == null || snapshot.version >= currentVersion;
}

/**
 * 请求是否仍属于当前会话。被后续刷新替代、账号切换、本地变更或写入期间的响应应静默丢弃。
 */
export function isRefreshRequestCurrent({
  sessionMatches,
  requestSequence,
  currentRequestSequence,
  startLocalChangeSequence,
  currentLocalChangeSequence,
  activeMutations,
}) {
  return (
    sessionMatches && requestSequence === currentRequestSequence && startLocalChangeSequence === currentLocalChangeSequence && activeMutations === 0
  );
}
