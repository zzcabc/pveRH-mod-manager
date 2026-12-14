import { buildCatalog, buildOnlineCatalog, matchesSearch } from './catalog.js';

const $ = selector => document.querySelector(selector);
const categories = document.querySelectorAll('[data-category]');
const onlineFilters = document.querySelectorAll('#onlineVer, #onlineAuthor, #onlineType');
const game = () => config.game_path[$('#gamePath').value];
const gamePath = () => game()?.path || '';
const modPath = () => config.mod_path[$('#modPath').value] || '';
const version = () => $('#version').value;
const query = params => new URLSearchParams(params).toString();
const authorOrder = new Intl.Collator('zh-CN');

let config;
let catalog;
let frameworkInstalled;
let modifier;
let onlineMods;
let localScan = 0;
let onlineScan = 0;
let noticeTimer;

async function api(url, body) {
  const response = await fetch(url, body === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body)
  });
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error || response.statusText);
  }
  return response.json();
}

function notify(message, error = false) {
  const notice = $('#notice');
  clearTimeout(noticeTimer);
  notice.hidden = !message;
  notice.classList.toggle('error', error);
  notice.textContent = message;
  if (message) noticeTimer = setTimeout(() => notice.hidden = true, error ? 7000 : 2600);
}

// 写盘过程中锁定目标目录，避免重复提交或把完成结果显示在另一个游戏下。
async function run(action) {
  const app = $('#app');
  if (app.inert) return;
  const trigger = document.activeElement;
  app.inert = true;
  notify('');
  try {
    await action();
  } catch (error) {
    if (error.message !== '未选择目录') notify(error.message, true);
  } finally {
    app.inert = false;
    if (trigger.isConnected) trigger.focus({ preventScroll: true });
  }
}

function ask(title, detail, label, withVersion = false) {
  return showDialog({ title, detail, label, withVersion });
}

function showDialog({ title, detail, label = '', withVersion = false, files = [] }) {
  const dialog = $('dialog');
  const input = $('#gameVersion');
  const list = $('#dialogFiles');
  list.hidden = !files.length;
  list.replaceChildren(...files.map(file => element('li', '', file)));
  list.scrollTop = 0;
  $('#dialogTitle').textContent = title;
  $('#dialogText').textContent = detail;
  $('#cancel').textContent = label ? '取消' : '关闭';
  $('#confirm').hidden = !label;
  $('#confirm').textContent = label;
  $('#confirm').className = withVersion ? 'primary' : 'danger';
  input.value = '';
  input.hidden = !withVersion;
  input.required = withVersion;
  dialog.returnValue = '';
  dialog.showModal();
  if (withVersion) input.focus();
  return new Promise(resolve => {
    dialog.onclose = () => resolve(dialog.returnValue === 'ok'
      ? (withVersion ? input.value.trim() : true) : null);
  });
}

function showView(id) {
  for (const panel of document.querySelectorAll('main section')) panel.hidden = panel.id !== id;
  for (const tab of document.querySelectorAll('nav button')) {
    if (tab.dataset.view === id) tab.setAttribute('aria-current', 'page');
    else tab.removeAttribute('aria-current');
  }
  $('#localVersion').hidden = id === 'online';
  $('#onlineVersion').hidden = id !== 'online';
  if (id === 'online' && onlineMods === undefined) refreshOnline(true);
}

function fillSelect(select, items, emptyLabel, value = select.value) {
  const options = items.map(text => new Option(text, text));
  if (emptyLabel) options.unshift(new Option(emptyLabel, ''));
  select.replaceChildren(...options);
  if (items.includes(value)) select.value = value;
}

function element(tag, className, text) {
  const node = document.createElement(tag);
  node.className = className;
  if (text) node.textContent = text;
  return node;
}

function icon(name, className = 'icon') {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  const use = document.createElementNS(ns, 'use');
  use.setAttribute('href', 'icons.svg#' + name);
  svg.setAttribute('class', className);
  svg.setAttribute('aria-hidden', 'true');
  svg.append(use);
  return svg;
}

function emptyList(list, title, message, label, action) {
  const li = element('li', 'empty');
  const img = new Image();
  img.src = 'sprout.svg';
  img.alt = '';
  li.append(img, element('h3', '', title));
  if (message) li.append(element('p', '', message));
  if (label) {
    const button = element('button', 'primary', label);
    button.onclick = action;
    li.append(button);
  }
  list.replaceChildren(li);
}

const reinstallHint = '文件清单已变化，请先移除原包，再安装当前包。';

function fileDetails(row, online) {
  const line = element('span', 'file');
  if (row.files?.length) {
    const preview = element('button', 'manifest', row.files.length + ' 个文件');
    preview.title = '查看「' + row.name + '」的文件清单';
    preview.setAttribute('aria-label', preview.title);
    preview.onclick = () => run(() => showDialog({
      title: row.name,
      detail: (row.manifestChanged ? '原包有 ' + row.item.files.length + ' 个文件。' + reinstallHint + '\n' : '') +
        (online ? '在线包内路径' : '相对于游戏 BepInEx 目录的路径') + ' · ' + preview.textContent,
      files: row.files
    }));
    line.append(preview);
  } else if (row.installed) {
    line.append(element('span', 'legacy', '旧插件'));
  }
  line.append(element('span', 'filename', row.manifestChanged ? '请先移除原包再安装' : row.file));
  return line;
}

function confirmRemoval({ item, name, file, author, manifestChanged }) {
  if (item.package_id) {
    const target = item.game_path.replace(/[\\/]$/, '') + '\\BepInEx';
    return showDialog({
      title: '移除整包「' + item.display_name + '」？',
      detail: [item.author, item.version, item.category].filter(Boolean).join(' · ') + '\n' +
        '安装位置　' + target + '\n' +
        (manifestChanged ? reinstallHint + '\n' : '') +
        '将移除本包新增的文件，保留其他 MOD 仍在使用的共享文件，保留或还原安装前已有的文件。\n' +
        '安装清单 · ' + item.files.length + ' 个文件',
      label: '确认移除', files: item.files
    });
  }
  const match = author ? '当前资源库按同名文件匹配到「' + name + '」 · ' + author + '。\n' : '';
  return ask('移除「' + file + '」？', match + '将删除游戏中的以下文件或目录\n' + item.source_path, '确认移除');
}

// 事件闭包只持有当前行。显示名、分类可以补全，提交时始终使用原始 item。
function modRow(row, online = false) {
  const { name, category, author, version, installed, file, item } = row;
  const kind = category === '植物MOD' ? 'plant' : category === '僵尸MOD' ? 'zombie' : '';
  const li = element('li', 'mod-row ' + kind);
  const identity = element('div', 'identity');
  const details = document.createElement('div');
  details.append(element('span', 'name', name), fileDetails(row, online));
  identity.title = [name, item.source_path || file].join('\n');
  const art = kind === 'plant' ? 'sprout-art' : 'grave-art';
  identity.append(kind ? icon(art, 'art') : icon('cube', 'icon art'), details);
  const type = element('span', 'kind', kind ? category.slice(0, 2) : category);
  type.title = category;
  const by = element('span', 'author', author || '—');
  by.title = author;
  const summary = [type.textContent, version].filter(Boolean);
  if (summary.length) by.prepend(element('span', 'compact', summary.join(' · ') + ' · '));
  li.append(identity, type, by, element('span', 'ver', version || '—'));

  const status = element('span', 'status', installed ? '已安装' : '未安装');
  if (row.manifestChanged) {
    status.className = 'status changed';
    status.textContent = '清单有变';
    status.title = reinstallHint;
  } else if (installed) {
    status.className = 'status ready';
    status.prepend(icon('check'));
  }
  li.append(status);
  const label = installed ? '移除' : online ? '下载安装' : '安装';
  const button = element('button', installed ? 'danger' : 'primary', label);
  button.prepend(icon(installed ? 'bin' : online ? 'cloud' : 'plus'));
  button.title = label + ' ' + name;
  button.setAttribute('aria-label', button.title);
  button.onclick = () => run(async () => {
    const path = gamePath();
    if (!path) {
      showView('settings');
      notify('请先添加游戏目录');
      return;
    }
    if (installed) {
      if (!await confirmRemoval(row)) return;
      await api('/api/mods/uninstall', item);
    } else if (online) {
      notify('正在下载「' + name + '」…');
      clearTimeout(noticeTimer);
      await api('/api/online/install', { game_path: path, info: item });
    } else {
      await api('/api/mods/install', { game_path: path, item });
    }
    notify((installed ? '已移除' : '已安装') + '「' + name + '」');
    await refreshLocal();
  });
  li.append(button);
  return li;
}

function resetFilters() {
  $('#localSearch').value = $('#authorFilter').value = $('#statusFilter').value = '';
  selectCategory('');
}

function selectCategory(category) {
  for (const button of categories) button.setAttribute('aria-pressed', button.dataset.category === category);
  renderLocal();
}

function renderLocal() {
  if (!catalog) return;
  const list = $('#localList');
  const author = $('#authorFilter').value;
  const status = $('#statusFilter').value;
  const keyword = $('#localSearch').value.toLowerCase().trim();
  const filtered = catalog.filter(row =>
    (!author || row.author === author) &&
    (!status || row.installed === (status === 'installed')) &&
    (!keyword || matchesSearch(row, keyword)));
  let rows;
  for (const button of categories) {
    const category = button.dataset.category;
    const matches = category ? filtered.filter(row => row.category === category) : filtered;
    button.querySelector('span').textContent = matches.length;
    if (button.getAttribute('aria-pressed') === 'true') rows = matches;
  }
  list.parentElement.scrollTop = 0;
  if (rows.length) {
    list.replaceChildren(...rows.map(row => modRow(row)));
  } else if (catalog.length) {
    emptyList(list, '没有符合条件的 MOD', '试试其他分类、作者或关键词。', '清除筛选', resetFilters);
  } else if (!$('#libraryWarning').hidden) {
    emptyList(list, '未找到已安装的 MOD', '', '重新扫描', () => refreshLocal());
  } else if (!gamePath() || !modPath()) {
    emptyList(list, '先选择' + (!gamePath() ? '游戏' : 'MOD') + '目录',
      '游戏目录是安装位置，MOD 目录是本地资源库。', '打开设置', () => showView('settings'));
  } else {
    emptyList(list, '没有找到本地 MOD', '检查 MOD 目录和本地版本，或浏览在线资源。', '浏览在线 MOD', () => showView('online'));
  }
}

// 目录和版本可能连续切换。只有最新一次扫描可以更新当前页面。
async function refreshLocal(preferred = version()) {
  const scan = ++localScan;
  const path = gamePath();
  const library = modPath();
  const list = $('#localList');
  const scrollTop = list.parentElement.scrollTop;
  const onlineList = $('#onlineList');
  const onlineTop = onlineList.parentElement.scrollTop;
  const refresh = $('#refreshLocal');
  const warning = $('#libraryWarning');
  warning.hidden = true;
  catalog = null;
  refresh.setAttribute('aria-busy', 'true');
  emptyList(list, '正在扫描 MOD…');
  if (onlineMods) emptyList(onlineList, '正在核对安装记录…');
  setTools();
  try {
    const versions = library ? (await api('/api/versions') || []) : [];
    if (scan !== localScan) return;
    if (game()?.version && !versions.includes(game().version)) versions.unshift(game().version);
    fillSelect($('#version'), versions, versions.length ? '' : '暂无版本', preferred);
    $('#version').disabled = !versions.length;

    const ver = version();
    const params = query({ modPath: library, version: ver });
    const [local, installed, framework, pack] = await Promise.allSettled([
      library && ver ? api('/api/mods/local?' + params) : null,
      path ? api('/api/mods/installed?' + query({ path })) : null,
      path ? api('/api/bepinex/check?' + query({ path })) : null,
      library && ver ? api('/api/modifier/find?' + params) : null
    ]);
    if (scan !== localScan) return;
    setTools(framework.value ?? null, pack.value ?? null);
    // 缺少资源库时仍可管理已安装项。无法核对安装目标时不能把全部资源当作未安装。
    if (installed.status === 'rejected') throw installed.reason;
    if (local.status === 'rejected') {
      warning.textContent = '资源库读取失败，仅显示已安装项。' + local.reason.message;
      warning.hidden = false;
    }
    catalog = buildCatalog(local.value, installed.value);
    catalog.sort((a, b) => authorOrder.compare(a.author, b.author));
    const authors = [...new Set(catalog.map(row => row.author).filter(Boolean))];
    fillSelect($('#authorFilter'), authors, '全部作者');
    renderLocal();
    list.parentElement.scrollTop = scrollTop;
  } catch (error) {
    if (scan !== localScan) return;
    if (modifier === undefined) setTools(null, null);
    for (const button of categories) button.querySelector('span').textContent = '0';
    emptyList(list, '本地扫描失败', error.message, '重新扫描', () => refreshLocal());
  } finally {
    if (scan === localScan) {
      refresh.removeAttribute('aria-busy');
      renderOnline();
      onlineList.parentElement.scrollTop = onlineTop;
    }
  }
}

function setTools(framework, pack) {
  frameworkInstalled = framework?.installed;
  const ready = frameworkInstalled !== undefined;
  let status = frameworkInstalled ? '已安装' : '未安装';
  if (!gamePath()) status = '未配置';
  else if (!ready) status = framework === undefined ? '检测中' : '检测失败';
  $('#framework').dataset.ready = String(frameworkInstalled);
  $('#bepinexStatus').textContent = status;
  $('#frameworkDetail').textContent = !gamePath() ? '请先在设置中添加游戏目录。'
    : status + ' · ' + gamePath();
  const toggle = $('#btnBepInEx');
  toggle.textContent = frameworkInstalled ? '卸载 BepInEx' : '安装 BepInEx';
  toggle.className = frameworkInstalled ? 'danger' : 'primary';
  toggle.disabled = !ready;

  modifier = pack;
  let detail = pack ? pack.author + ' · ' + pack.file_name : '未找到匹配当前版本的修改器。';
  if (!modPath()) detail = '请先在设置中添加 MOD 目录。';
  else if (pack === undefined) detail = '正在查找修改器…';
  $('#modifierStatus').textContent = detail;
  $('#btnModifier').disabled = !pack || !gamePath();
}

async function toggleBepInEx() {
  const remove = frameworkInstalled;
  const path = gamePath();
  if (remove && !await ask('卸载 BepInEx？',
    '这会删除框架文件和整个 BepInEx 目录，包括已安装的 MOD。\n' + path, '确认卸载')) return;
  await api('/api/bepinex/' + (remove ? 'uninstall' : 'install') + '?' + query({ path }));
  notify(remove ? '已卸载 BepInEx' : '已安装 BepInEx');
  await refreshLocal();
}

async function refreshOnline(reloadFilters = false) {
  const scan = ++onlineScan;
  const list = $('#onlineList');
  const refresh = $('#refreshOnline');
  const ver = $('#onlineVer');
  const author = $('#onlineAuthor');
  onlineMods = null;
  if (!config.server_url) {
    emptyList(list, '尚未设置服务器地址', '', '打开设置', () => showView('settings'));
    return;
  }
  refresh.setAttribute('aria-busy', 'true');
  emptyList(list, '正在读取在线 MOD…');
  try {
    if (reloadFilters) {
      for (const filter of onlineFilters) filter.disabled = true;
      const [versions, authors] = await Promise.all([api('/api/online/versions'), api('/api/online/authors')]);
      if (scan !== onlineScan) return;
      const preferred = ver.options.length === 1 ? version() : ver.value;
      fillSelect(ver, versions || [], '全部版本', preferred);
      fillSelect(author, authors || [], '全部作者');
      for (const filter of onlineFilters) filter.disabled = false;
    }
    const params = query({ ver: ver.value, author: author.value, type: $('#onlineType').value });
    const data = await api('/api/online/mods?' + params);
    if (scan !== onlineScan) return;
    onlineMods = data || [];
    renderOnline();
  } catch (error) {
    if (scan === onlineScan) emptyList(list, '无法加载在线 MOD', error.message, '重试', () => refreshOnline(true));
  } finally {
    if (scan === onlineScan) {
      for (const filter of onlineFilters) filter.disabled = false;
      refresh.removeAttribute('aria-busy');
    }
  }
}

function renderOnline() {
  if (!onlineMods) return;
  const list = $('#onlineList');
  if (!catalog) {
    if ($('#refreshLocal').hasAttribute('aria-busy')) emptyList(list, '正在核对安装记录…');
    else emptyList(list, '无法核对安装记录', '请检查游戏目录后重试。', '重新扫描', () => refreshLocal());
    return;
  }
  const status = $('#onlineStatus').value;
  const keyword = $('#onlineSearch').value.trim().toLowerCase();
  const rows = buildOnlineCatalog(onlineMods, catalog).filter(row =>
    (!status || row.installed === (status === 'installed')) && (!keyword || matchesSearch(row, keyword)));
  list.parentElement.scrollTop = 0;
  if (rows.length) list.replaceChildren(...rows.map(row => modRow(row, true)));
  else emptyList(list, '没有符合条件的在线 MOD', '请调整版本、作者、分类、安装状态或搜索内容。');
}

function updateFolders() {
  const gameDir = gamePath();
  const plugins = gameDir && gameDir + '\\BepInEx\\plugins';
  $('#openGame bdi').textContent = gameDir || '未选择';
  for (const [id, dir] of [['#openGame', gameDir], ['#openMods', modPath()], ['#openPlugins', plugins]]) {
    const button = $(id);
    button.disabled = !dir;
    button.title = dir;
    button.onclick = () => run(() => api('/api/open-dir?' + query({ path: dir })));
  }
  $('#gamePath').title = gameDir;
  $('#modPath').title = modPath();
  return refreshLocal(game()?.version || '');
}

function fillPaths(select, paths, placeholder) {
  select.replaceChildren(...paths.map((path, index) => new Option(path, index)));
  if (!paths.length) select.add(new Option(placeholder, ''));
  select.disabled = !paths.length;
}

function renderPaths() {
  fillPaths($('#gamePath'), config.game_path.map(g => g.path + '  [' + g.version + ']'), '请选择游戏目录');
  fillPaths($('#modPath'), config.mod_path, '请选择 MOD 目录');
}

async function saveConfig(changes) {
  const next = { ...config, ...changes };
  await api('/api/config', next);
  config = next;
}

async function addFolder(isGame) {
  const { path } = await api('/api/select-folder');
  if (!path) return;
  const gameSelect = $('#gamePath');
  const modSelect = $('#modPath');
  const oldGame = gameSelect.value;
  const oldMod = modSelect.value;
  if (isGame) {
    const ver = await ask('添加游戏目录', path, '添加目录', true);
    if (!ver) return;
    await saveConfig({ game_path: [...config.game_path, { path, version: ver }] });
  } else {
    await saveConfig({ mod_path: [...config.mod_path, path] });
  }
  renderPaths();
  gameSelect.value = isGame ? config.game_path.length - 1 : oldGame;
  modSelect.value = isGame ? oldMod : config.mod_path.length - 1;
  await updateFolders();
}

function bindEvents() {
  $('#cancel').onclick = () => $('dialog').close('cancel');
  for (const button of document.querySelectorAll('[data-view]')) {
    button.onclick = () => showView(button.dataset.view);
  }
  for (const button of categories) button.onclick = () => selectCategory(button.dataset.category);
  $('#localSearch').oninput = renderLocal;
  $('#statusFilter').onchange = $('#authorFilter').onchange = renderLocal;
  $('#refreshLocal').onclick = $('#version').onchange = () => refreshLocal();
  $('#onlineSearch').oninput = renderOnline;
  $('#onlineStatus').onchange = renderOnline;
  $('#refreshOnline').onclick = () => {
    refreshLocal();
    refreshOnline(true);
  };
  for (const select of onlineFilters) select.onchange = () => refreshOnline();
  $('#btnBepInEx').onclick = () => run(toggleBepInEx);
  $('#btnModifier').onclick = () => run(async () => {
    await api('/api/modifier/install', { game_path: gamePath(), pack: modifier });
    notify('已安装高数修改器');
    await refreshLocal();
  });
  $('#gamePath').onchange = $('#modPath').onchange = updateFolders;
  $('#addGame').onclick = () => run(() => addFolder(true));
  $('#addMod').onclick = () => run(() => addFolder(false));
  $('#serverForm').onsubmit = event => {
    event.preventDefault();
    run(async () => {
      await saveConfig({ server_url: $('#serverUrl').value.trim() });
      ++onlineScan;
      onlineMods = undefined;
      for (const filter of onlineFilters) filter.disabled = false;
      $('#refreshOnline').removeAttribute('aria-busy');
      fillSelect($('#onlineVer'), [], '全部版本');
      fillSelect($('#onlineAuthor'), [], '全部作者');
      notify('服务器地址已保存');
    });
  };
}

async function init() {
  try {
    config = await api('/api/config');
    config.game_path ??= [];
    config.mod_path ??= [];
    renderPaths();
    $('#serverUrl').value = config.server_url || '';
    bindEvents();
    await updateFolders();
  } catch (error) {
    emptyList($('#localList'), '无法加载配置', error.message, '重新加载', () => location.reload());
  }
}

init();
