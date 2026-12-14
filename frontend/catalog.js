const categories = ['植物MOD', '僵尸MOD'];

function filesOf(source) {
  return source.dll_names?.length ? source.dll_names : [source.dir_name];
}

// 旧扫描只返回 plugins 的直属项。不能把嵌套 DLL 的文件名当成直属插件。
function legacyTargets(source) {
  if (!source.files?.length) return filesOf(source);
  const folder = 'plugins/' + source.dir_name.toLowerCase() + '/';
  if (!source.dll_names?.length && source.files.every(path => path.toLowerCase().startsWith(folder))) {
    return [source.dir_name];
  }
  return source.files.filter(path => /^plugins\/[^/]+\.dll$/i.test(path)).map(path => path.slice('plugins/'.length));
}

function manifestChanged(record, targets, count) {
  if (!record?.files?.length) return false;
  // 旧响应只有包内原始路径，不能直接与安装目标比较。
  if (!targets?.length) return count !== undefined && count !== record.files.length;
  if (targets.length !== record.files.length) return true;
  const installed = new Set(record.files.map(path => path.toLowerCase()));
  return targets.some(path => !installed.has(path.toLowerCase()));
}

// 展示信息可由资源库补全，操作对象必须始终来自对应的扫描结果。
function row(item, installed, file, metadata = item) {
  return {
    item, installed, file,
    ...(item.files?.length && { files: item.files }),
    name: metadata.display_name,
    category: metadata.category,
    author: metadata.author,
    version: metadata.version
  };
}

export function buildCatalog(local, installed) {
  const sourceByFile = new Map();
  for (const items of Object.values(local ?? {})) {
    for (const source of items ?? []) {
      for (const file of legacyTargets(source)) {
        const key = file.toLowerCase();
        // 不同包可能包含同名 DLL，无法仅凭文件名判断来自哪个包。
        sourceByFile.set(key, sourceByFile.has(key) ? null : source);
      }
    }
  }

  const managed = new Map();
  const looseFiles = new Set();
  const matched = new Map();
  const unmatched = [];
  for (const items of Object.values(installed ?? {})) {
    for (const item of items ?? []) {
      const file = item.source_path.split(/[\\/]/).pop();
      // 每个受管包只对应一条记录。共享文件不能证明另一个包已安装。
      if (item.package_id) {
        managed.set(item.package_id, row(item, true, file));
        continue;
      }
      const key = file.toLowerCase();
      looseFiles.add(key);
      const source = sourceByFile.get(key);
      if (source && categories.includes(source.category)) {
        if (!matched.has(source)) matched.set(source, []);
        matched.get(source).push(row(item, true, file, source));
      } else {
        unmatched.push(row(item, true, file));
      }
    }
  }

  const rows = [];
  for (const category of new Set([...categories, ...Object.keys(local ?? {})])) {
    for (const source of local?.[category] ?? []) {
      const files = filesOf(source);
      const legacy = matched.get(source);
      if (legacy) rows.push(...legacy);
      if (managed.has(source.package_id)) {
        const entry = managed.get(source.package_id);
        entry.manifestChanged = manifestChanged(entry.item, source.files);
        if (entry.manifestChanged) entry.files = source.files;
        rows.push(entry);
        managed.delete(source.package_id);
      } else if (source.package_id) {
        // 旧插件只证明单文件的存在，不能将整包内的其余文件视为已安装。
        if (!legacy || source.files?.length !== 1) rows.push(row(source, false, files[0]));
      } else if (categories.includes(category) && !legacyTargets(source).some(file => looseFiles.has(file.toLowerCase()))) {
        rows.push(row(source, false, files.join('、')));
      }
    }
    if (categories.includes(category)) rows.push(...unmatched.filter(entry => entry.category === category));
  }
  // 即使当前库或版本已切换，也要保留所有可移除的整包。
  rows.push(...managed.values());
  return rows;
}

export function buildOnlineCatalog(resources, catalog) {
  const records = new Map();
  for (const { item, installed } of catalog) {
    if (installed && item.package_id) records.set(item.package_id, item);
  }
  return resources.map(info => {
    const record = records.get(info.package_id);
    const files = info.files?.length ? info.files.map(file => file.path) : [info.file_name];
    return {
      item: record || info, installed: !!record, name: info.name_cn || info.name_en || info.file_name,
      category: info.mod_type, author: info.author, version: info.game_ver,
      file: info.file_name, files, manifestChanged: manifestChanged(record, info.install_paths, files.length),
      englishName: info.name_en
    };
  });
}

export function matchesSearch(row, keyword) {
  const contains = value => value?.toLowerCase().includes(keyword);
  return [row.name, row.file, row.item.dir_name, row.englishName, row.item.display_name].some(contains)
    || row.files?.some(contains) || (row.installed && row.item.files?.some(contains)) || false;
}
