import { reactive } from "/vue.js";

const SCALES = [1_000, 10_000, 50_000];
const WARMUP = 3;
const SAMPLES = 20;
const SEARCH_WARMUP = 10;
const SEARCH_SAMPLES = 100;
const SEARCH_LIMIT = 12;
const USER_ID = 73007;

const status = document.getElementById("status");
function updateStatus(message) {
  status.textContent = message;
}

function percentile(sorted, value) {
  if (sorted.length === 0) return null;
  const index = Math.min(sorted.length - 1, Math.ceil((value / 100) * sorted.length) - 1);
  return sorted[index];
}

function summarize(samples) {
  const sorted = [...samples].sort((left, right) => left - right);
  return {
    samples: sorted.length,
    p50: percentile(sorted, 50),
    p95: percentile(sorted, 95),
  };
}

function generateFixture(bookmarkCount, scaleIndex) {
  const folderCount = Math.max(10, Math.min(200, Math.ceil(bookmarkCount / 500)));
  const treeData = { "": [] };
  const folders = [];
  for (let folderIndex = 0; folderIndex < folderCount; folderIndex += 1) {
    const folderId = scaleIndex * 1_000_000 + folderIndex + 1;
    const folder = {
      bookmarkId: folderId,
      type: 1,
      userId: USER_ID,
      path: "",
      name: `性能目录 ${folderIndex + 1}`,
      url: "",
      icon: "",
      iconUrl: null,
      sort: folderIndex + 1,
      searchKey: `性能目录${folderIndex + 1}||xingnengmulu${folderIndex + 1}||xnml${folderIndex + 1}||`,
      addTime: 1700000000000 + folderIndex,
      createTime: 1700000000000 + folderIndex,
      visitNum: 0,
      children: [],
    };
    treeData[""].push(folder);
    const folderPath = `.${folderId}`;
    treeData[folderPath] = [];
    folders.push({ id: folderId, path: folderPath });
  }
  const bookmarks = [];
  for (let bookmarkIndex = 0; bookmarkIndex < bookmarkCount; bookmarkIndex += 1) {
    const folder = folders[bookmarkIndex % folders.length];
    const bookmarkId = scaleIndex * 10_000_000 + bookmarkIndex + 1;
    const sort = Math.floor(bookmarkIndex / folders.length) + 1;
    const name = `合成书签 ${bookmarkIndex + 1}`;
    const url = `https://example.com/bookmark/${scaleIndex}/${bookmarkIndex + 1}`;
    const bookmark = {
      bookmarkId,
      type: 0,
      userId: USER_ID,
      path: folder.path,
      name,
      url,
      icon: "",
      iconUrl: null,
      sort,
      searchKey: `${name}||hechengshuqian${bookmarkIndex + 1}||hc${bookmarkIndex + 1}||${url}`,
      addTime: 1700000000000 + bookmarkIndex,
      createTime: 1700000000000 + bookmarkIndex,
      visitNum: bookmarkIndex % 17,
      children: null,
    };
    treeData[folder.path].push(bookmark);
    bookmarks.push(bookmark);
  }
  const lastBookmark = bookmarks[bookmarks.length - 1];
  lastBookmark.url += "/late-target";
  lastBookmark.searchKey += "/late-target";
  return { treeData, bookmarkCount, folderCount };
}

function prepareTreeData(rawTreeData) {
  const treeData = rawTreeData == null ? rawTreeData : JSON.parse(JSON.stringify(rawTreeData));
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

function legacySearch(treeData, content) {
  const result = [];
  const arrays = Object.values(treeData);
  for (let outerIndex = 0; outerIndex < arrays.length; outerIndex += 1) {
    const list = arrays[outerIndex];
    for (let innerIndex = 0; innerIndex < list.length; innerIndex += 1) {
      const item = list[innerIndex];
      if (item.type === 1) continue;
      if (item.searchKey.indexOf(content) > -1) {
        result.push(item);
        if (result.length >= SEARCH_LIMIT) return result;
      }
    }
  }
  return result;
}

async function runScale(scale, scaleIndex, options) {
  updateStatus(`Generating ${scale.toLocaleString()} bookmarks...`);
  const { treeData, bookmarkCount, folderCount } = generateFixture(scale, scaleIndex);
  const payload = { userId: USER_ID, version: scaleIndex + 1, treeData };
  const payloadJson = JSON.stringify(payload);
  const payloadBytes = new TextEncoder().encode(payloadJson).byteLength;
  const parsedForSearch = reactive(prepareTreeData(treeData));
  const searchModule = options.mode === "current" ? await import(`/src/util/BookmarkSearchUtil.js?v=${Date.now()}`) : null;
  const searchCache = searchModule?.createBookmarkSearchCache();

  const metadata = {
    bookmarks: bookmarkCount,
    directories: folderCount,
    payloadBytes,
    rawJsonMiB: Number((payloadBytes / 1024 / 1024).toFixed(2)),
  };

  updateStatus(`Measuring response parse for ${bookmarkCount.toLocaleString()} bookmarks...`);
  const parseSamples = [];
  for (let index = 0; index < WARMUP; index += 1) JSON.parse(payloadJson);
  for (let index = 0; index < SAMPLES; index += 1) {
    const start = performance.now();
    JSON.parse(payloadJson);
    parseSamples.push(performance.now() - start);
  }

  updateStatus(`Measuring tree preparation for ${bookmarkCount.toLocaleString()} bookmarks...`);
  const prepareSamples = [];
  for (let index = 0; index < WARMUP; index += 1) prepareTreeData(treeData);
  for (let index = 0; index < SAMPLES; index += 1) {
    const start = performance.now();
    prepareTreeData(treeData);
    prepareSamples.push(performance.now() - start);
  }

  const driverName = `ticket07-${options.mode}-${Date.now()}-${scaleIndex}`;
  const storage = localforage.createInstance({ name: driverName, storeName: "snapshots" });
  await storage.clear();
  const storageKey = `bookmarkSnapshot:${USER_ID}`;
  const readSamples = [];
  const writeSamples = [];
  const refreshSamples = [];
  for (let index = 0; index < WARMUP; index += 1) {
    await storage.setItem(storageKey, payload);
    await storage.getItem(storageKey);
  }
  for (let index = 0; index < SAMPLES; index += 1) {
    updateStatus(`Measuring IndexedDB write/read ${index + 1}/${SAMPLES} at ${bookmarkCount.toLocaleString()} bookmarks...`);

    let start = performance.now();
    await storage.setItem(storageKey, payload);
    writeSamples.push(performance.now() - start);

    start = performance.now();
    await storage.getItem(storageKey);
    readSamples.push(performance.now() - start);
  }
  async function refreshTree() {
    const start = performance.now();
    const parsed = JSON.parse(payloadJson);
    const prepared = prepareTreeData(parsed.treeData);
    await storage.setItem(storageKey, { schema: 1, owner: USER_ID, version: parsed.version, treeData: parsed.treeData });
    await storage.getItem(storageKey);
    if (prepared[""].length === 0) throw new Error("prepared tree unexpectedly empty");
    return performance.now() - start;
  }
  for (let index = 0; index < WARMUP; index += 1) await refreshTree();
  for (let index = 0; index < SAMPLES; index += 1) {
    updateStatus(`Measuring end-to-end refresh ${index + 1}/${SAMPLES} at ${bookmarkCount.toLocaleString()} bookmarks...`);
    refreshSamples.push(await refreshTree());
  }

  const queries = {
    common: "合成书签",
    late: "late-target",
    noHit: "definitely-not-found-token",
  };
  const searchSamples = {};
  for (const [name, query] of Object.entries(queries)) {
    const samples = [];
    if (options.mode === "current") {
      for (let index = 0; index < SEARCH_WARMUP; index += 1) searchCache.search(parsedForSearch, 1, query);
      for (let index = 0; index < SEARCH_SAMPLES; index += 1) {
        const start = performance.now();
        searchCache.search(parsedForSearch, 1, query);
        samples.push(performance.now() - start);
      }
    } else {
      for (let index = 0; index < SEARCH_WARMUP; index += 1) legacySearch(parsedForSearch, query);
      for (let index = 0; index < SEARCH_SAMPLES; index += 1) {
        const start = performance.now();
        legacySearch(parsedForSearch, query);
        samples.push(performance.now() - start);
      }
    }
    searchSamples[name] = summarize(samples);
  }

  let indexBuild = null;
  if (options.mode === "current") {
    const samples = [];
    for (let index = 0; index < WARMUP; index += 1) searchModule.createBookmarkSearchIndex(parsedForSearch);
    for (let index = 0; index < SAMPLES; index += 1) {
      const start = performance.now();
      searchModule.createBookmarkSearchIndex(parsedForSearch);
      samples.push(performance.now() - start);
    }
    indexBuild = summarize(samples);
  }

  const result = {
    ...metadata,
    parse: summarize(parseSamples),
    prepareTree: summarize(prepareSamples),
    indexedDbWrite: { ...summarize(writeSamples), driver: storage.driver() },
    indexedDbRead: { ...summarize(readSamples), driver: storage.driver() },
    endToEndRefresh: summarize(refreshSamples),
    search: searchSamples,
    searchMethod: options.mode === "current" ? "cached flat candidate index" : "Object.values(treeData) per keystroke",
    indexBuild,
  };
  await storage.dropInstance();
  return result;
}

window.runBookmarkBenchmark = async function runBookmarkBenchmark(options) {
  const results = [];
  for (let index = 0; index < SCALES.length; index += 1) {
    results.push(await runScale(SCALES[index], index, options));
  }
  updateStatus("Benchmark complete");
  return {
    generatedAt: new Date().toISOString(),
    mode: options.mode,
    environment: {
      userAgent: navigator.userAgent,
      hardwareConcurrency: navigator.hardwareConcurrency,
      deviceMemoryGiB: navigator.deviceMemory ?? null,
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    },
    settings: {
      warmup: WARMUP,
      samples: SAMPLES,
      searchWarmup: SEARCH_WARMUP,
      searchSamples: SEARCH_SAMPLES,
      searchLimit: SEARCH_LIMIT,
      scales: SCALES,
      queryPatterns: ["common hit (stops after 12)", "late hit (scans to final bookmark)", "no hit (scans all bookmarks)"],
    },
    results,
  };
};
