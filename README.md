# pveRH-mod-manager

《植物大战僵尸融合版》Windows 桌面管理器。使用 Microsoft Edge WebView2 显示内嵌页面，管理 BepInEx 框架、植物和僵尸 MOD、修改器。

同一 Go 1.27.4 模块 `pveRH-mod-manager` 还提供独立的 Windows 和 Linux 资源服务，用于按作者整理 MOD、查询和下载。两个程序分别构建和运行。

[资源服务用法](docs/server/usage.md) · [开发提示词](docs/项目提示词.md) · [项目约定](AGENTS.md) · [文档索引](docs/README.md) · [开发与联调](docs/07_integration_guide.md)

![本地 MOD 列表，使用临时示例数据](docs/manager-preview.png)

## 快速开始

### Windows 管理器

从 [Releases](https://github.com/zzcabc/pveRH-mod-manager/releases/latest) 下载 `pveRH-mod-manager.exe`。Windows 需要安装 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。已有运行时的机器可直接双击新版 EXE。自行构建时在仓库根目录执行以下命令。

```powershell
# 构建到独立目录
go build -buildvcs=false -ldflags="-H=windowsgui" -o .\build\pveRH-mod-manager.exe ./cmd/manager

# 打开管理器窗口
.\build\pveRH-mod-manager.exe
```

管理器先监听 `127.0.0.1:19527`，再在自己的 WebView2 窗口中加载页面，无需另开浏览器。关闭主窗口后停止接受新请求，等待已开始的文件操作结束后退出。资源服务单独运行，不受关窗影响。

启动时若提示端口占用，先确认是否已有管理器在运行。若提示缺少运行时，请安装或修复 WebView2 Runtime。WebView2 用户数据保存在 `%LOCALAPPDATA%\pveRH-mod-manager\WebView2`，游戏配置保存在 EXE 旁。

上面的启动命令会使用 `build/config.json`。新版读取自身所在目录的 `config.json`，首次运行缺少该文件时会创建默认配置。沿用旧设置时，请先备份原配置，再在首次启动前将它复制到尚无配置的新 EXE 目录。只使用本机样例时请看[临时联调环境](docs/07_integration_guide.md#准备临时环境)。

`-buildvcs=false` 省略 Git 版本信息。调试时去掉 `-ldflags="-H=windowsgui"` 可在终端查看日志。需要精简桌面构建产物时可使用以下命令。

```powershell
go build -buildvcs=false -ldflags="-H=windowsgui -s -w" -o .\build\pveRH-mod-manager.exe ./cmd/manager
```

### 独立资源服务

在仓库根目录按目标平台选择一条构建命令。服务端无需安装 WebView2，也无需启动管理器。

```powershell
# Windows
go build -buildvcs=false -o .\build\pveRH-mod-server.exe ./cmd/server
```

```sh
# Linux
go build -buildvcs=false -o ./build/pveRH-mod-server ./cmd/server
```

使用 `-dir <包含作者目录的标准库> -listen 127.0.0.1:19999` 启动服务。本机联调时在管理器「设置」中把服务器地址改为 `http://127.0.0.1:19999`。整理原始库、生成下载链接与服务端 API 见[服务端说明](docs/server/usage.md)。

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

[源码索引](docs/.project-map.md)按任务列出调用链和文件位置。

```text
├── go.mod                  # 两个入口共用的模块
├── cmd/manager/            # 桌面窗口、本地 API、配置和安装记录
├── cmd/server/             # HTTP 资源服务、CLI 整理和作者规则
├── internal/modlib/        # MOD 清单、目录扫描与主文件识别
├── internal/archiveutil/   # ZIP 条目名和相对路径处理
├── assets.go               # 仅管理器引用的嵌入资源
├── gamefile.json           # 框架文件清单，支持外部覆盖
├── frontend/               # 内嵌页面、脚本、样式和插画
├── tests/catalog.test.mjs  # 列表匹配与操作目标回归
└── docs/                   # 开发指南与服务端作者映射
```

在仓库根目录运行回归检查。修改 `frontend/` 或内嵌清单后重新构建管理器。

```powershell
go test ./...
node --check frontend/main.js
node --check frontend/catalog.js
node --test tests/catalog.test.mjs
```

## 管理器本地 API 端点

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

首次运行自动生成 `config.json`，游戏和 MOD 目录数组默认为空。下例展示添加演示目录、连接本机资源服务后的配置。`server_url` 可在页面上修改。已有非空值时继续使用该值，缺省或为空时使用 `https://pvzrhmod.zhaocheng.cc:8443`。`download_path` 当前未用于在线安装。

```json
{
  "game_path": [
    {"path": "D:\\PvZRH-Demo\\game", "version": "3.7"}
  ],
  "mod_path": ["D:\\PvZRH-Demo\\library"],
  "download_path": "",
  "server_url": "http://127.0.0.1:19999"
}
```

## 依赖

- 构建使用 Go 1.27.4 或更高版本。Windows 窗口使用 [go-webview2](https://github.com/jchv/go-webview2)，无需 CGO。
- Windows 上用 WebView2 Runtime 渲染页面，文件夹选择器使用 PowerShell。
- 构建管理器时需要仓库中的 `gamefile.json`。运行时优先读取 EXE 目录和当前工作目录中的外部清单，找不到可读文件时使用内嵌副本。
