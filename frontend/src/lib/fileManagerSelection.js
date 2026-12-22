export function selectAllFiles(files) {
  return new Set(files.filter((file) => !file.is_parent).map((file) => file.path));
}

export function reconcileSelection(files, selected) {
  const valid = selectAllFiles(files);
  return new Set([...selected].filter((path) => valid.has(path)));
}

export function selectFile(files, selected, file, options = {}, anchor = null) {
  if (!file || file.is_parent) return { selected: new Set(selected), anchor };
  const additive = options.ctrlKey || options.metaKey || options.toggle;
  const selectable = files.filter((item) => !item.is_parent);
  const start = selectable.findIndex((item) => item.path === anchor);
  const end = selectable.findIndex((item) => item.path === file.path);
  if (options.shiftKey && start >= 0 && end >= 0) {
    const next = additive ? new Set(selected) : new Set();
    selectable.slice(Math.min(start, end), Math.max(start, end) + 1).forEach((item) => next.add(item.path));
    return { selected: next, anchor };
  }
  const next = additive ? new Set(selected) : new Set();
  if (additive && next.has(file.path)) next.delete(file.path);
  else next.add(file.path);
  return { selected: next, anchor: file.path };
}

export function selectionForContextMenu(selected, file) {
  if (!file || file.is_parent) return new Set();
  return selected.has(file.path) ? new Set(selected) : new Set([file.path]);
}

export function selectedDownloadPaths(files, selected) {
  return files.filter((file) => !file.is_parent && !file.is_dir && selected.has(file.path)).map((file) => file.path);
}

export async function downloadSelectedFiles({ files, selected, sessionId, selectDirectory, download, subscribe }) {
  const paths = selectedDownloadPaths(files, selected);
  if (!paths.length) return;
  const directory = await selectDirectory();
  if (!directory) return;
  const ids = await download(sessionId, paths, directory);
  ids.forEach((id) => subscribe(id));
}
