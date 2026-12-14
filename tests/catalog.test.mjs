import test from 'node:test';
import assert from 'node:assert/strict';
import { buildCatalog, buildOnlineCatalog, matchesSearch } from '../frontend/catalog.js';

const plant = '植物MOD';
const zombie = '僵尸MOD';

function source(category, author, name, ...dlls) {
  return Object.freeze({
    category, author, display_name: name, dir_name: name, version: '3.7',
    dll_names: dlls.length ? dlls : null, source_path: `D:\\库\\${author}\\3.7\\${category}\\${name}`
  });
}

function plugin(file, category = plant) {
  const name = file.replace(/\.dll$/i, '');
  return Object.freeze({
    category, author: '', version: '', display_name: name, dir_name: name,
    dll_names: null, source_path: `D:\\游戏\\BepInEx\\plugins\\${file}`
  });
}

test('同一作者的植物和僵尸各自保留安装来源，筛选后的移除项保留对应游戏路径', () => {
  const pea = source(plant, '甲', '豌豆', 'pea.dll');
  const nut = source(plant, '乙', '坚果', 'nut.dll');
  const cone = source(zombie, '乙', '路障', 'cone.dll');
  const local = { [plant]: [pea, nut], [zombie]: [cone] };
  const byAuthor = rows => rows.filter(row => row.author === '乙');
  const available = byAuthor(buildCatalog(local, null));
  assert.equal(available.length, 2);
  assert.equal(available[0].item, nut);
  assert.equal(available[1].item, cone);
  assert.ok(available.every(row => !row.installed));

  const first = plugin('pea.dll');
  const second = plugin('nut.dll');
  const target = plugin('Cone.DLL');
  const installed = byAuthor(buildCatalog(local, { [plant]: [target, first, second] }));
  assert.equal(installed.length, 2);
  assert.equal(installed[0].item, second);
  assert.equal(installed[1].item, target);
  assert.deepEqual(installed[1], {
    item: target, installed: true, category: zombie, author: '乙',
    version: '3.7', name: '路障', file: 'Cone.DLL'
  });
});

test('无 DLL 目录按目录名匹配，路径兼容正斜线', () => {
  const pack = source(zombie, '甲', 'BOSS');
  const folder = { ...plugin('boss'), source_path: 'D:/游戏/BepInEx/plugins/boss' };
  const rows = buildCatalog({ [zombie]: [pack] }, { [plant]: [folder] });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].item, folder);
  assert.equal(rows[0].category, zombie);
  assert.equal(rows[0].file, 'boss');
});

test('多个 DLL 逐项对应实际安装文件，部分移除后不重复显示安装按钮', () => {
  const pack = source(zombie, '甲', '双子', 'a.dll', 'b.dll');
  const a = plugin('a.dll');
  const b = plugin('b.dll', '其他');
  const local = { [zombie]: [pack] };
  const rows = buildCatalog(local, { [plant]: [a], 其他: [b] });
  assert.deepEqual(rows.map(row => row.file), ['a.dll', 'b.dll']);
  assert.equal(rows[0].item, a);
  assert.equal(rows[1].item, b);
  assert.ok(rows.every(row => row.installed && row.category === zombie));
  const remaining = buildCatalog(local, { 其他: [b] });
  assert.equal(remaining.length, 1);
  assert.equal(remaining[0].item, b);
});

test('重名 DLL 不套用任意一方的分类、作者或名称', () => {
  const local = {
    [plant]: [source(plant, '甲', '坚果', 'same.dll')],
    [zombie]: [source(zombie, '乙', '铁桶', 'SAME.dll')]
  };
  const actual = plugin('same.dll', zombie);
  const rows = buildCatalog(local, { [zombie]: [actual] });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].item, actual);
  assert.equal(rows[0].author, '');
  assert.equal(rows[0].category, zombie);
  assert.equal(rows[0].name, 'same');

  const other = source('皮肤MOD', '丙', '其他包', 'same.dll');
  const mixed = buildCatalog({ [plant]: local[plant], 皮肤MOD: [other] }, { [zombie]: [actual] });
  assert.deepEqual(mixed, rows);
});

test('无本地库时按已有分类展示插件，空输入和无关分类不产生行', () => {
  const actual = plugin('zombie.dll', zombie);
  const rows = buildCatalog(null, { [zombie]: [actual], 皮肤MOD: [plugin('skin.dll', '皮肤MOD')] });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].item, actual);
  assert.equal(rows[0].installed, true);
  assert.deepEqual(buildCatalog(null, null), []);
});

function installedPackage(pack) {
  return Object.freeze({
    ...pack, game_path: 'D:\\游戏', source_path: 'D:\\游戏\\BepInEx\\' + pack.files.at(-1).replaceAll('/', '\\')
  });
}

const twin = Object.freeze({
  ...source(zombie, '甲', '双子', 'shared.dll', 'twin.dll'), package_id: 'twin',
  files: ['core/lib.dll', 'plugins/sub/config.json', 'plugins/twin.dll', 'plugins/shared.dll']
});

test('共享的插件和 core 不影响其他包的安装状态，移除只使用对应的整包记录', () => {
  const other = { ...source(plant, '乙', '豌豆', 'shared.dll'), package_id: 'pea',
    files: ['core/lib.dll', 'plugins/shared.dll'] };
  const record = installedPackage(twin);
  const local = { [plant]: [other], [zombie]: [twin] };
  const rows = buildCatalog(local, { [zombie]: [record] });
  assert.equal(rows.length, 2);
  assert.equal(rows.find(row => !row.installed).item, other);
  assert.equal(rows.find(row => row.installed).item, record);
  assert.equal(rows.find(row => row.installed).files.length, 4);
  const both = buildCatalog(local, { [zombie]: [record], [plant]: [installedPackage(other)] });
  assert.equal(both.length, 2);
  assert.ok(both.every(row => row.installed));
});

test('没有本地资源时仍显示非植物和僵尸的受管包，旧插件保留单项操作', () => {
  const skin = installedPackage({ ...twin, package_id: 'skin', category: '皮肤MOD' });
  const loose = plugin('loose.dll');
  const rows = buildCatalog(null, { 皮肤MOD: [skin], [plant]: [loose] });
  assert.equal(rows.length, 2);
  assert.equal(rows.find(row => row.category === '皮肤MOD').item, skin);
  assert.equal(rows.find(row => row.category === plant).item, loose);
});

test('在线安装提交原始下载信息，安装后按包标识切换为当前游戏的移除对象', () => {
  const info = Object.freeze({
    game_ver: '3.7', author: '甲', mod_type: zombie, name_cn: '双子', name_en: 'Twin',
    file_name: 'twin.dll', url: '/twin.dll', package_id: 'twin',
    files: [{ path: 'twin.dll', url: '/twin.dll', size: 8 }, { path: 'sub/Config.json', url: '/cfg', size: 4 }]
  });
  const [available] = buildOnlineCatalog([info], []);
  assert.equal(available.item, info);
  assert.equal(available.installed, false);
  assert.deepEqual(available.files, ['twin.dll', 'sub/Config.json']);
  assert.ok(matchesSearch(available, 'config.json'));
  const record = installedPackage(twin);
  const catalog = buildCatalog(null, { [zombie]: [record] });
  const other = { ...info, game_ver: '通用', package_id: 'twin-generic' };
  const [installed, generic] = buildOnlineCatalog([info, other], catalog);
  assert.equal(installed.item, record);
  assert.equal(installed.installed, true);
  assert.ok(matchesSearch(installed, 'core/lib.dll'));
  assert.ok(matchesSearch(catalog[0], 'sub/config'));
  assert.equal(generic.item, other);
  assert.equal(generic.installed, false);
  assert.equal(buildOnlineCatalog([info], [])[0].item, info);
});

test('旧服务无清单时使用单文件，散装同名插件不能冒充整包', () => {
  const info = { file_name: 'twin.dll', url: '/twin.dll', package_id: 'twin' };
  const loose = plugin('twin.dll');
  const catalog = buildCatalog({ [zombie]: [twin] }, { [plant]: [loose] });
  assert.equal(catalog.find(row => row.installed).item, loose);
  assert.equal(catalog.find(row => !row.installed).item, twin);
  const [available] = buildOnlineCatalog([info], catalog);
  assert.deepEqual(available.files, ['twin.dll']);
  assert.equal(available.item, info);
  assert.equal(available.installed, false);
});

test('嵌套 DLL 不会误认同名直属插件，直属 DLL 和旧式整目录仍可匹配', () => {
  const pack = { ...source(zombie, '甲', '炸弹', 'Bomb.dll'), package_id: 'bomb', files: ['plugins/nested/Bomb.dll'] };
  const loose = plugin('Bomb.dll');
  const rows = buildCatalog({ [zombie]: [pack] }, { [plant]: [loose] });
  assert.equal(rows.length, 2);
  assert.equal(rows.find(row => !row.installed).item, pack);
  assert.equal(rows.find(row => row.installed).item, loose);
  assert.equal(rows.find(row => row.installed).name, 'Bomb');
  const direct = { ...pack, files: ['Plugins/BOMB.DLL'] };
  const matched = buildCatalog({ [zombie]: [direct] }, { [plant]: [loose] });
  assert.equal(matched.length, 1);
  assert.equal(matched[0].item, loose);
  assert.equal(matched[0].name, '炸弹');
  const folder = { ...source(zombie, '甲', 'BOSS'), package_id: 'boss', files: ['plugins/BOSS/a.png'] };
  const legacy = plugin('boss');
  const folders = buildCatalog({ [zombie]: [folder] }, { [plant]: [legacy] });
  assert.equal(folders.length, 1);
  assert.equal(folders[0].item, legacy);
  assert.equal(folders[0].category, zombie);
});

test('同包由旧服务单文件升级到整包时标注清单变化，仅按原安装记录移除', () => {
  const old = installedPackage({ ...twin, files: ['plugins/twin.dll'] });
  const local = buildCatalog({ [zombie]: [twin] }, { [zombie]: [old] });
  const info = { package_id: 'twin', file_name: 'twin.dll', files: [{ path: 'twin.dll' }, { path: 'sub/new.json' }] };
  const [online] = buildOnlineCatalog([info], local);
  for (const row of [local[0], online]) {
    assert.equal(row.manifestChanged, true);
    assert.equal(row.installed, true);
    assert.equal(row.item, old);
    assert.deepEqual(row.item.files, ['plugins/twin.dll']);
  }
  assert.deepEqual(local[0].files, twin.files);
  assert.ok(matchesSearch(online, 'new.json'));
});

test('对比同包目标路径时识别等量替换，忽略顺序、大小写及在线包内路径差异', () => {
  const record = installedPackage(twin);
  const same = twin.files.map(path => path.toUpperCase()).reverse();
  const moved = [...same.slice(1), 'plugins/other.dll'];
  const local = buildCatalog({ [zombie]: [{ ...twin, files: moved }] }, { [zombie]: [record] });
  assert.equal(local[0].manifestChanged, true);
  const info = { package_id: 'twin', files: twin.files.map(path => ({ path: 'BepInEx/' + path })) };
  const [current, changed] = buildOnlineCatalog([{ ...info, install_paths: same }, { ...info, install_paths: moved }], local);
  assert.equal(current.manifestChanged, false);
  assert.equal(changed.manifestChanged, true);
  assert.equal(changed.item, record);
  const unchanged = buildCatalog({ [zombie]: [{ ...twin, files: same }] }, { [zombie]: [record] });
  assert.equal(unchanged[0].manifestChanged, false);
});
