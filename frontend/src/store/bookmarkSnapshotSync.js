/**
 * 跨标签页只同步快照元数据。接收方收到通知后自行读取并校验完整快照，
 * 避免每个空闲标签页周期性反序列化整棵书签树。
 */
export const BOOKMARK_SNAPSHOT_CHANNEL = "bookmark-snapshot-sync";
export const BOOKMARK_SNAPSHOT_MESSAGE = "bookmark-snapshot-updated";

function isValidNotification(notification) {
  return (
    notification != null &&
    typeof notification === "object" &&
    notification.type === BOOKMARK_SNAPSHOT_MESSAGE &&
    Number.isInteger(notification.owner) &&
    notification.owner > 0 &&
    Number.isInteger(notification.version) &&
    notification.version >= 0
  );
}

export function createSnapshotNotification(owner, version) {
  const notification = { type: BOOKMARK_SNAPSHOT_MESSAGE, owner, version };
  if (!isValidNotification(notification)) {
    throw new Error("书签快照通知格式无效");
  }
  return notification;
}

/**
 * 只有当前账号、未提交本地变更且通知版本更新时才需要读取完整快照。
 */
export function shouldReadNotifiedSnapshot(notification, owner, currentVersion, pendingSync, activeMutations) {
  return (
    isValidNotification(notification) &&
    notification.owner === owner &&
    !pendingSync &&
    activeMutations === 0 &&
    (currentVersion == null || notification.version > currentVersion)
  );
}

export function createSnapshotChannel(onNotification) {
  if (typeof window === "undefined" || typeof window.BroadcastChannel !== "function") {
    return null;
  }
  try {
    const channel = new window.BroadcastChannel(BOOKMARK_SNAPSHOT_CHANNEL);
    channel.onmessage = (event) => {
      if (isValidNotification(event?.data)) {
        onNotification(event.data);
      }
    };
    return channel;
  } catch {
    return null;
  }
}

/**
 * 只能在快照写入成功后调用。通知本身不携带书签内容。
 */
export function publishSnapshotNotification(channel, owner, version) {
  if (channel == null) {
    return false;
  }
  try {
    channel.postMessage(createSnapshotNotification(owner, version));
    return true;
  } catch {
    return false;
  }
}

export function closeSnapshotChannel(channel) {
  if (channel == null) {
    return;
  }
  try {
    channel.close();
  } catch {
    // 已关闭的通道无需再次处理。
  }
}
