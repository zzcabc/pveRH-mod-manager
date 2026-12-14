# pveRH-mod-manager

《植物大战僵尸融合版》Windows 桌面管理器。使用 Microsoft Edge WebView2 显示内嵌页面，管理 BepInEx 框架、植物和僵尸 MOD、修改器。

[联合开发提示词](docs/项目提示词.md) · [项目约定](AGENTS.md) · [文档索引](docs/README.md) · [开发与联调](docs/07_integration_guide.md)

![本地 MOD 列表，使用临时示例数据](docs/manager-preview.png)

## 快速开始

Windows 需要安装 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。已有运行时的机器可直接双击新版 EXE。自行构建时在仓库根目录执行以下命令。

```powershell
# 构建到独立目录
go build -buildvcs=false -ldflags="-H=windowsgui" -o .\build\pveRH-mod-manager.exe .

# 打开管理器窗口
.\build\pveRH-mod-manager.exe
```

管理器先监听 `127.0.0.1:19527`，再在自己的 WebView2 窗口中加载页面，无需另开浏览器。关闭主窗口后停止接受新请求，等待已开始的文件操作结束后退出。资源服务单独运行，不受关窗影响。

启动时若提示端口占用，先确认是否已有管理器在运行。若提示缺少运行时，请安装或修复 WebView2 Runtime。WebView2 用户数据保存在 `%LOCALAPPDATA%\pveRH-mod-manager\WebView2`，游戏配置保存在 EXE 旁。

示例保留仓库根目录的旧 EXE。新版读取自身所在目录的 `config.json`，首次运行缺少该文件时会创建默认配置。沿用旧设置时，在首次启动前将原配置复制到新 EXE 旁。只使用本机样例时请看[临时联调环境](docs/07_integration_guide.md#准备临时环境)。

`-buildvcs=false` 省略 Git 版本信息。调试时去掉 `-ldflags="-H=windowsgui"` 可在终端查看日志。需要精简桌面构建产物时可使用以下命令。

```powershell
go build -buildvcs=false -ldflags="-H=windowsgui -s -w" -o .\build\pveRH-mod-manager.exe .
```

## 使用管理器

首次打开时，前往「设置」添加游戏目录并填写游戏版本，再添加包含作者文件夹的 MOD 目录。已有多个目录时可以在这里切换。底栏的三个快捷按钮可分别打开游戏、资源库和已安装插件目录。

| 页面 | 常用操作 |
|---|---|
| 本地 MOD | 选「全部」「植物」或「僵尸」，可按作者、安装状态筛选，或搜索名称和文件名。右侧按钮操作当前行，刷新按钮重新扫描磁盘。 |
| 在线 MOD | 打开页面时加载远端列表。选择在线版本、作者和分类，按文件名搜索，点击「N 个文件」预览包内路径。点击「下载安装」安装整包，可在这里直接移除。 |
| 游戏工具 | 检查、安装或卸载 BepInEx，安装匹配的高数修改器。点击导航栏的框架状态也能进入。 |
| 设置 | 添加、切换目录，修改服务器地址后点击「保存地址」。 |

![在线 MOD 的文件数、分类和安装状态](docs/online-preview.png)

**一个 MOD 在列表中占一行。** 管理器先下载并检查每个文件的长度，再写入游戏目录。会保留插件、依赖、配置和皮肤的相对层级。旧服务只返回 `url` 时仍按单文件安装。整包清单由新版资源服务提供，需要在服务器上同时备好程序和整理好的资源库。

- 移除前核对确认框中的游戏目录和实际安装清单。其他 MOD 仍在使用的文件会保留。安装前已有的文件会保留或从备份还原。已安装文件被手动改动时，先备份并核对提示的目标。
- 安装记录和原件备份存放在 `BepInEx/.pverh-mod-manager/`，请随游戏目录一同保留。服务离线或移走资源库时，仍可从「本地 MOD → 全部」移除。看到「清单有变」时，先移除旧包再安装新版。
- 无安装记录的旧插件继续按实际路径单独移除。**卸载 BepInEx 会删除整个框架目录，包含已安装的 MOD 和安装记录。** 框架 ZIP 放在 MOD 库根、作者根目录或管理器 EXE 旁即可。

## 项目结构

```
├── main.go              # 入口
├── app.go               # HTTP 服务器 + API
├── desktop_windows.go   # WebView2 窗口、错误提示和关窗收尾
├── desktop_other.go     # 非 Windows 平台保留原有浏览器入口
├── config.go            # 配置读写 + 版本检测
├── bepinex.go           # BepInEx 检测/安装/卸载
├── mod.go               # 本地 MOD 扫描/安装/卸载
├── modifier.go          # 修改器扫描/安装
├── online.go            # 在线查询、整包暂存及长度检查
├── package_input.go     # 本地和在线共用的目标路径规则
├── package_store.go     # 安装清单、文件归属、原件恢复
├── package_files.go     # 临时文件、备份与失败回滚
├── package_archive.go   # 框架和修改器与 MOD 共用文件的处理
├── utils.go             # 工具函数（解压、复制、文件夹选择器）
├── gamefile.json        # 内嵌的框架文件清单，支持外部覆盖
├── frontend/            # Web 前端（嵌入 exe）
│   ├── index.html
│   ├── catalog.js       # 匹配本地资源和已安装文件
│   ├── main.js
│   ├── *.svg            # 内嵌插画和图标
│   └── style.css
├── *_test.go            # 下载、安装、共享文件与移除回归测试
├── tests/catalog.test.mjs  # 列表匹配与操作目标的回归测试
└── docs/
    ├── README.md
    ├── 项目提示词.md
    ├── 07_integration_guide.md
    ├── 项目介绍.md
    └── 设计理解.md
```

## API 端点

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/` | Web 前端 |
| GET/POST | `/api/config` | 读写配置 |
| GET | `/api/versions` | 版本列表 |
| GET | `/api/bepinex/check?path=` | BepInEx 状态 |
| GET | `/api/bepinex/install?path=` | 安装 BepInEx |
| GET | `/api/bepinex/uninstall?path=` | 卸载 BepInEx |
| GET | `/api/mods/local?modPath=&version=` | 本地 MOD 列表 |
| GET | `/api/mods/installed?path=` | 已安装 MOD |
| POST | `/api/mods/install` | 安装 MOD |
| POST | `/api/mods/uninstall` | 卸载 MOD |
| GET | `/api/mods/uninstall-all?path=` | 全部卸载 |
| GET | `/api/modifier/find?modPath=&version=` | 查找修改器 |
| POST | `/api/modifier/install` | 安装修改器 |
| GET | `/api/online/versions` | 在线版本 |
| GET | `/api/online/authors` | 在线作者 |
| GET | `/api/online/mods` | 在线 MOD |
| POST | `/api/online/install` | 下载安装在线 MOD |
| GET | `/api/select-folder` | 系统文件夹选择器 |
| GET | `/api/open-dir?path=` | 打开目录 |

## 配置文件

首次运行自动生成 `config.json`，游戏和 MOD 目录数组默认为空。下例展示添加目录后的配置。`server_url` 可在页面上修改，`download_path` 当前未用于在线安装。

```json
{
  "game_path": [
    {"path": "D:\\Game\\植物大战僵尸融合版3.7Mod", "version": "3.7"}
  ],
  "mod_path": ["D:\\Game\\PVERH-MOD"],
  "download_path": "",
  "server_url": "https://pvzrh.zhaocheng.cc:8443"
}
```

## 依赖

- 构建使用 Go 1.27.4 或更高版本。Windows 窗口使用 [go-webview2](https://github.com/jchv/go-webview2)，无需 CGO。
- Windows 上用 WebView2 Runtime 渲染页面，文件夹选择器使用 PowerShell。
- 构建时需要仓库中的 `gamefile.json`。运行时优先读取 EXE 目录和当前工作目录中的外部清单，找不到可读文件时使用内嵌副本。
