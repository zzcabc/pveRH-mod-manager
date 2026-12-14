# 从资源库到游戏目录

> 用三个可丢弃的样例，跟踪一个 MOD 如何被整理、列出、下载和安装。先读前两节理解边界，需要复现时从「准备临时环境」开始。

## 两个程序怎样配合

用户可以从本地 MOD 目录安装，也可以通过资源服务在线安装。两条路径共用游戏目录，读取的输入不同。

```mermaid
flowchart LR
    Raw[作者原始文件] -->|按作者格式化| Library[标准资源库]
    Library -->|本地扫描| Manager[管理器 Go 服务]
    Library -->|服务端扫描| Server[资源服务]
    UI[WebView2 窗口] -->|本地 API| Manager
    Manager -->|查询与下载| Server
    Manager -->|安装和移除| Game[游戏目录]
```

图中两个「扫描」可以读取两台机器上各自的资源库。下面让它们读取同一份临时样例，便于排除数据来源的差异。

| 位置 | 放什么 | 谁读写 |
| --- | --- | --- |
| 管理器 EXE 所在目录 | `config.json`、可选的外部 `gamefile.json` | 管理器加载配置，保存时写回 EXE 旁 |
| MOD 根目录 | 按作者、版本、分类组织的资源 | 管理器本地扫描，服务端查询或执行整理 |
| 游戏目录 | 游戏本体、框架及已安装的 MOD | 管理器安装、扫描和移除 |
| 服务端工作目录 | 未显式提供 `-dir` 时的默认资源根目录 | 服务端启动时解析为绝对路径 |

例如，「杨桃」可以包含 `MoneyStar.dll`、公共插件和两份核心库。管理器按包保存作者、版本、分类和相对路径，断开资源服务也能从游戏目录读出这条安装记录。

### 代码入口

以下未带目录的 Go 文件分别位于 `cmd/manager/` 与 `cmd/server/`。同一 Go 模块通过 `internal/modlib` 共用清单和扫描逻辑，通过 `internal/archiveutil` 处理 ZIP 条目名与路径。

- 管理器从 `cmd/manager/main.go` 进入 `LoadConfig` 和 `StartServer`。绑定 `127.0.0.1:19527` 成功后，`desktop_windows.go` 在主线程创建 WebView2 窗口，HTTP 服务在独立 goroutine 运行。页面和 18 个本地 API 同源。
- 资源服务从 `cmd/server/main.go` 解析参数。指定 `-format` 时执行 CLI 后退出，其他情况下启动 HTTP，默认监听 `:8443`。
- `-url` 只控制生成的下载地址。`http.ListenAndServe` 提供 HTTP，本机联调填写 `http://127.0.0.1:19999`。
- 根目录 `assets.go` 在编译时嵌入前端和 `gamefile.json`，仅管理器使用。修改 `frontend/` 后重新构建并重启，再检查窗口加载的页面。WebView2 用户数据位于 `%LOCALAPPDATA%\pveRH-mod-manager\WebView2`。

## 磁盘与接口约定

### 库根目录

选择直接包含作者目录的那一级。以下布局可同时供管理器的 `mod_path` 和服务端的 `-dir` 使用。

```text
library/
├── 慕容孤晴/
│   └── 慕容孤晴-3.7/
│       └── 植物MOD/
│           └── (金银钻)杨桃/
│               └── MoneyStar.dll
└── 高数羽衫/
    ├── 高数羽衫-3.7/
    │   └── 植物MOD/
    │       └── AstralGodCabbage-究极星神卷心菜/
    │           └── BepInEx/plugins/AstralGodCabbage.dll
    └── 高数羽衫-通用/
        └── 植物MOD/
            └── SmallGatlingFootball-迷你加特林校尉/
                └── SmallGatlingFootball.dll
```

如果把 `library/慕容孤晴` 选作库根，扫描器会把下一级的版本目录当作作者，导致列表缺项。

### 同一个版本号在两端的含义

| 场景 | 管理器本地 | 资源服务 |
| --- | --- | --- |
| 版本来源 | `DetectVersions` 汇总所有已配置的 MOD 根目录 | `handleVersions` 扫描服务库（传入 `-out` 时读取输出库） |
| 版本提取 | 识别 `作者-3.7`、`3.6.1` 和 `作者-通用` 等格式 | 优先去掉完整的 `作者-` 前缀，旧格式回退到连字符或裸版本解析 |
| 分类来源 | `LocalCategories` 列出可安装分类，修改器另行查询 | 按实际分类目录扫描，兼容版本直属文件（分类取文件名） |
| 查询 3.7 | 当前所选库中的 3.7 加通用 | `ver=3.7` 精确匹配 3.7 |
| 不指定版本 | 本地列表接口要求传入 `version` | 省略 `ver` 时不过滤版本 |

需要兼容旧目录时，查看 `internal/modlib` 的解析逻辑和两个入口的匹配方式。版本下拉框有某个选项，只说明扫描范围内有该版本。

### WebView2 页面、本地服务和资源服务

| 页面请求管理器 | 管理器访问资源服务 | 返回或操作 |
| --- | --- | --- |
| `GET /api/versions` | 本地操作 | 汇总本地版本 |
| `GET /api/mods/local?modPath=&version=` | 本地操作 | 按分类返回本地条目 |
| `GET /api/mods/installed?path=` | 本地操作 | 读取安装记录，补充未纳入记录的旧插件 |
| `GET /api/online/versions` | `GET /api/versions` | 在线版本 |
| `GET /api/online/authors` | `GET /api/authors` | 库根下的作者目录 |
| `GET /api/online/mods?ver=&author=&type=` | `GET /api/mods` | 转发非空筛选条件 |
| `POST /api/online/install` | 逐项请求 `files[].url` | 暂存整包并校验长度，成功后写入并刷新两页 |

本地和远端都有 `/api/versions`，排查时先看请求发往哪个端口。管理器全部本地接口见[根目录说明](../README.md)。

### 条目和请求体

`internal/modlib` 的 `ModInfo` 和 `ModFile` 定义下列 JSON 字段。管理器的在线列表接口额外返回 `package_id`，有有效清单时还会返回相对 `BepInEx/` 的 `install_paths`。

| 字段 | 来源和使用方式 |
| --- | --- |
| `game_ver` | 服务端从版本目录提取的值 |
| `author` | 作者目录名 |
| `mod_type` | 版本目录下的第一段路径，常见值为 `植物MOD` 或 `僵尸MOD` |
| `name_cn` | 通常取分类下的 MOD 目录名，可能包含英文前缀 |
| `name_en` | 结构体保留该字段，当前扫描器未赋值，样例中为空字符串 |
| `file_name` | 选出的主文件名，可能不在文件清单首位 |
| `url` | 旧客户端使用的主文件地址，以 `/` 开头时拼接 `server_url` |
| `files` | 逐文件清单。每项有 `path`（相对 MOD 目录）、`url`（完整父目录和文件名已编码）、`size`（字节数）。旧服务没有该字段时回退到单文件下载 |

管理器的写操作各有不同的请求体。单项移除要使用已安装列表返回的路径。

| 本地 POST | JSON 顶层内容 | 数据来源 |
| --- | --- | --- |
| `/api/mods/install` | `game_path`、`item` | 选中的本地 `LocalModItem` |
| `/api/mods/uninstall` | 直接提交 `LocalModItem` | 已安装列表的条目，`source_path` 指向安装目标 |
| `/api/modifier/install` | `game_path`、`pack` | 本地查找到的 `ModifierPack` |
| `/api/online/install` | `game_path`、`info` | 在线列表返回的完整条目 |

### 列表与移除目标

新版按作者、版本、分类和 MOD 原始名称生成 `package_id`。游戏内每个已安装包占一行。切换版本、资源库或关闭资源服务后，仍可在本地「全部」中找到它。用「N 个文件」查看资源清单，支持搜索包内的 DLL、配置和皮肤文件名。发现当前资源的目标路径与已装清单不一致时，界面显示「清单有变」，移除原包后再安装即可。

`frontend/main.js` 的 `modRow` 直接绑定该行。确认移除时，两个页面都提交已安装列表中的原始条目，按游戏内实际清单操作。旧插件没有包标识，按 `plugins` 直属文件或目录单独列出和移除。只有唯一的对应路径才能补全作者等展示信息，同名嵌套 DLL 不会替代直属旧插件。

## 准备临时环境

使用 Windows 上的 PowerShell 7 和 Go 1.27.4 或更高版本。管理器需要 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。下方脚本检查和列表单元测试使用 Node.js 24，无需安装前端依赖。在本仓库根目录打开终端 A。

如果终端找不到 `go`，先将本机 Go 的 `bin` 目录加入当前会话的 `Path`。本机示例为 `$env:Path = 'D:\JavaIDE\Go\bin;' + $env:Path`，其他机器按安装位置替换。

下列命令创建独立的临时目录。记录打印出的 `$demo` 路径，稍后终端 B 要用。不要覆盖根目录的旧 EXE、`pveRH-mod-manager.exe~`、`config.json` 或 `build/config.json`。`E:\Game\MOD`、`E:\Game\MOD-Formatted` 与 `D:\Downloads\PVERH-MOD-BACKUP` 只读，所有写入均在临时目录进行。

```powershell
$demo = Join-Path $env:TEMP ('pvzrh-guide-' + [guid]::NewGuid().ToString('N'))
$library = Join-Path $demo 'library'
$game = Join-Path $demo 'game'
$serverExe = Join-Path $demo 'pveRH-mod-server.exe'
$managerExe = Join-Path $demo 'pveRH-mod-manager.exe'
New-Item -ItemType Directory -Path $library, $game | Out-Null
$demo
go version
go test ./...
go build -buildvcs=false -ldflags="-H=windowsgui" -o $managerExe ./cmd/manager
go build -buildvcs=false -o $serverExe ./cmd/server
node --check frontend/main.js
node --check frontend/catalog.js
node --test tests/catalog.test.mjs
```

根目录的 Go 测试覆盖两个入口。Linux 构建见[服务端说明](server/usage.md#构建环境)。用 `go test -count=1 -v ./...` 查看执行和跳过的用例。若本机 Git 报 `detected dubious ownership`，直接构建可能出现 `error obtaining VCS status: exit status 128`。上面的 `-buildvcs=false` 省略本地 Git 版本信息，不修改 Git 配置。

### 生成三条样例

继续使用终端 A。这些文件仅包含几行文本，沿用项目识别的文件扩展名。它们用于比对字节和路径，请勿放进真实游戏目录。

```powershell
$flat = Join-Path $library '慕容孤晴/慕容孤晴-3.7/植物MOD/(金银钻)杨桃'
$shared = Join-Path $library '高数羽衫/高数羽衫-通用/植物MOD/SmallGatlingFootball-迷你加特林校尉'
$nested = Join-Path $library '高数羽衫/高数羽衫-3.7/植物MOD/AstralGodCabbage-究极星神卷心菜/BepInEx/plugins'
New-Item -ItemType Directory -Path $flat, $shared, $nested | Out-Null
$source = Join-Path $flat 'MoneyStar.dll'
Set-Content -LiteralPath $source -Value 'flat fixture' -Encoding ascii
Set-Content -LiteralPath (Join-Path $shared 'SmallGatlingFootball.dll') -Value 'generic fixture' -Encoding ascii
Set-Content -LiteralPath (Join-Path $nested 'AstralGodCabbage.dll') -Value 'nested fixture' -Encoding ascii
$core = Join-Path (Split-Path -Parent $nested) 'core'
$skin = Join-Path $nested 'skin'
New-Item -ItemType Directory -Path $core, $skin | Out-Null
Set-Content -LiteralPath (Join-Path $core 'Il2CppInterop.Common.dll') -Value 'core fixture' -Encoding ascii
Set-Content -LiteralPath (Join-Path $skin 'skin_01') -Value 'skin fixture' -Encoding ascii
```

三个样例分别检查单层文件下载、通用版本筛选、嵌套文件下载。空的 `$game` 用于观察实际写入的路径。

## 预览作者格式化

此节可以独立跳过。在终端 A 中使用刚创建的 `$source`，将慕容梧萱的示例 ZIP 和教程放在 `$demo/raw`，整理到独立的 `$demo/formatted`。后续联调仍使用 `$library`。

```powershell
$raw = Join-Path $demo 'raw'
$formatted = Join-Path $demo 'formatted'
$plants = Join-Path $raw '慕容梧萱/3.7/BepInEx二创植物（3.7）'
New-Item -ItemType Directory -Path $plants | Out-Null
$zip = Join-Path $plants '(金银钻)杨桃.zip'
Compress-Archive -LiteralPath $source -DestinationPath $zip
Set-Content -LiteralPath (Join-Path $raw '慕容梧萱/3.7/使用教程.txt') -Value 'demo'
$before = (Get-FileHash -LiteralPath $zip).Hash
& $serverExe -dir $raw -out $formatted -format=慕容梧萱 -dry-run -json
$before -eq (Get-FileHash -LiteralPath $zip).Hash
Test-Path -LiteralPath $formatted
```

预览应有一个目标文件，跳过一份教程。末两行分别为 `True` 和 `False`。预览读取归档条目，正式整理时再逐文件校验内容。

### 可选的实际整理

```powershell
$target = Join-Path $formatted '慕容梧萱/慕容梧萱-3.7/植物MOD/(金银钻)杨桃/MoneyStar.dll'
& $serverExe -dir $raw -out $formatted -format=慕容梧萱
(Get-FileHash -LiteralPath $target).Hash -eq (Get-FileHash -LiteralPath $source).Hash
$before -eq (Get-FileHash -LiteralPath $zip).Hash
Test-Path -LiteralPath (Join-Path $formatted '慕容梧萱/配套资料')
& $serverExe -dir $raw -out $formatted -format=all
```

三次检查应依次返回 `True`、`True`、`False`。再次整理应显示新增 0 个文件、已存在且一致 1 个文件。原始 ZIP 保持不变。四位作者的排除项和包内依赖规则见[作者映射与验证](server/README.md)。

## 验证列表与下载

### 启动本地资源服务

另开终端 B，进入终端 A 打印的 `$demo` 目录。确认该目录下有构建产物和 `library`，再以前台方式启动服务。

```powershell
$serverExe = Join-Path (Get-Location).Path 'pveRH-mod-server.exe'
$library = Join-Path (Get-Location).Path 'library'
& $serverExe -dir $library -listen 127.0.0.1:19999
```

保持终端 B 打开。如果端口已占用，换一个空闲端口并同步更新终端 A 的 `$base`。

### 检查筛选项

回到终端 A。

```powershell
$base = 'http://127.0.0.1:19999'
Invoke-RestMethod "$base/api/authors"
Invoke-RestMethod "$base/api/versions"
```

只使用前文样例时，可见两位作者「慕容孤晴」「高数羽衫」，两个版本「3.7」「通用」。若作者列出了 `raw` 或 `game`，说明服务指向了上一级目录。

### 单层文件能否下载

用三个条件筛出一个条目，再用它返回的地址下载。这样可以同时验证筛选、地址生成和文件传输。

```powershell
$author = [uri]::EscapeDataString('慕容孤晴')
$type = [uri]::EscapeDataString('植物MOD')
$rows = Invoke-RestMethod "$base/api/mods?ver=3.7&author=$author&type=$type"
$rows | Format-List
$file = $rows[0]
$download = [uri]::new([uri]$base, $file.url)
$output = Join-Path $demo 'download.bin'
Invoke-WebRequest -Uri $download -OutFile $output
(Get-FileHash -LiteralPath $source).Hash -eq (Get-FileHash -LiteralPath $output).Hash
```

应返回 `(金银钻)杨桃` 和 `MoneyStar.dll`，末行哈希比较为 `True`。手动拼出正确的下载路径会漏掉列表地址生成的问题。

### 通用版本与嵌套路径

用相同的样例库查询两次，然后直接请求其中嵌套 DLL 的链接。

```powershell
$versioned = Invoke-RestMethod "$base/api/mods?ver=3.7"
$all = Invoke-RestMethod "$base/api/mods"
$versioned.Count
$all.Count
$entry = $versioned | Where-Object file_name -eq 'AstralGodCabbage.dll'
$entry.url
$actual = [uri]::new([uri]$base, $entry.url)
(Invoke-WebRequest -Uri $actual -SkipHttpErrorCheck).StatusCode
(Invoke-WebRequest -Uri "$base/api/mods?ver=9.99").Content
```

上述三个样例的预期如下。

| 检查 | 合并前实测结果 | 对应实现 |
| --- | --- | --- |
| 指定 `ver=3.7` | 在线 2 项，本地同版本 3 项 | 本地额外匹配 `通用` |
| 省略在线版本 | 3 项 | `scanMods` 跳过版本过滤 |
| 直接请求嵌套 DLL 的列表链接 | HTTP 200 | `collectPackage` 从实际文件父目录生成链接，保留 `BepInEx/plugins` |
| 查询不存在的 `ver=9.99` | JSON `null` | 空结果使用未初始化的 Go 切片 |

再核对卷心菜包内三个文件的内容，避免只验证主文件。每个下载地址的 `path` 相对库根，清单内的 `path` 相对当前 MOD 目录。

```powershell
$modRoot = Split-Path -Parent (Split-Path -Parent $nested)
if ($entry.files.Count -ne 3) { throw '样例清单应有 3 个文件' }
foreach ($part in $entry.files) {
    $url = [uri]::new([uri]$base, $part.url)
    $sourcePath = Join-Path $modRoot $part.path
    Invoke-WebRequest -Uri $url -OutFile $output
    if ((Get-Item -LiteralPath $output).Length -ne $part.size -or
        (Get-FileHash -LiteralPath $output).Hash -ne (Get-FileHash -LiteralPath $sourcePath).Hash) {
        throw "文件不一致 $($part.path)"
    }
}
```

## 验证管理器

### 先隔离配置

终端 A 生成的配置仅放在刚才构建的临时 EXE 旁。它把在线请求指向终端 B 的本地服务，并让游戏目录和资源库互相独立。

```powershell
$settings = @{
    game_path = @(@{ path = $game; version = '3.7' })
    mod_path = @($library)
    download_path = ''
    server_url = $base
}
$settings | ConvertTo-Json -Depth 4 |
    Set-Content -LiteralPath (Join-Path $demo 'config.json') -Encoding utf8NoBOM
```

启动时若缺少 `config.json`，管理器会在 EXE 旁生成默认配置。缺省或空的 `server_url` 会在加载时回填内置值。需要全程本机联调时，启动前先写好上面的配置。

### 从页面确认

在终端 A 启动刚才构建的 GUI 程序，管理器会打开独立的 WebView2 窗口。需要看终端日志时可去掉构建命令中的 `-ldflags="-H=windowsgui"` 再编译。

```powershell
& $managerExe
```

1. 在「设置」确认游戏目录是临时 `game`，MOD 目录是 `library`，服务器是本机 19999 端口。
2. 返回「本地 MOD」，选择本地版本 3.7，作者保持全部。空游戏目录会显示框架未安装。本例只观察文件操作。
3. 切换到「在线 MOD」，选择在线版本 3.7 和慕容孤晴，点击「(金银钻)杨桃」的「下载安装」。
4. 观察 `game/BepInEx/plugins/MoneyStar.dll` 是否生成。回到「本地 MOD」，核对已安装状态、作者和显示名。
5. 仅对临时安装的杨桃执行移除。在确认框核对 `MoneyStar.dll` 及游戏内路径，确认安装目标消失，资源库中的同名文件仍在。
6. 在「本地 MOD」的状态下拉框中选择「未安装」，安装同一个 MOD，比较目标文件与在线下载结果。
7. 关闭管理器窗口。确认本地服务释放 19527 端口，终端 B 的资源服务仍可访问。重新启动管理器，确认已安装列表能重新读出样例。
8. 从「在线 MOD」搜索 `skin_01`，预览卷心菜的三个文件。安装后核对 `BepInEx/core`、`BepInEx/plugins` 和 `BepInEx/plugins/skin`。
9. 在终端 B 按 Ctrl+C 停止资源服务。在「本地 MOD」移除卷心菜，检查三个样例文件都消失，其他包仍在。关闭管理器后可清理本次创建的 `$demo` 目录。

### 植物与僵尸混排回归

另起一轮临时环境，完成前面三条样例的查询后，在终端 A 追加两个僵尸包。保留「杨桃」和「究极星神卷心菜」这两个植物样例。若管理器已启动，在「本地 MOD」点刷新。

```powershell
$giant = Join-Path $library '慕容孤晴/慕容孤晴-3.7/僵尸MOD/铁桶巨人'
$mech = Join-Path $library '高数羽衫/高数羽衫-3.7/僵尸MOD/重装机甲/BepInEx/plugins'
New-Item -ItemType Directory -Path $giant, $mech | Out-Null
Set-Content -LiteralPath (Join-Path $giant 'zombieGiant.dll') -Value 'giant' -Encoding ascii
Set-Content -LiteralPath (Join-Path $mech 'HeavyMech.dll') -Value 'mech' -Encoding ascii
```

1. 选择「全部」，安装「杨桃」和「铁桶巨人」。核对游戏内分别新增 `MoneyStar.dll` 和 `zombieGiant.dll`。
2. 选择高数羽衫，搜索 `HeavyMech`，安装「重装机甲」。清除搜索，检查它仍归入僵尸，「究极星神卷心菜」仍为未安装。
3. 切换到「僵尸」，先取消再确认移除「重装机甲」。目标是游戏中的 `HeavyMech.dll`，其他插件和资源库中的三个来源包应保持原样。
4. 切换到慕容孤晴，移除「铁桶巨人」。清除分类和作者筛选，核对「杨桃」仍然已安装。

### 下载过程中关窗

窗口关闭后，管理器停止监听并给本地 HTTP 服务最多 3 秒收尾。连接关闭时，下载、复制或解压可能仍在写入文件。`app.go` 中的 `handleWrite` 跟踪这些请求，主进程等它们结束再退出。关窗与进程退出之间可能有短暂间隔。

复测时让本机样例服务先发送 64 KiB，间隔约 8 秒再发送另外 64 KiB。在第一段落盘后关闭窗口，检查进程是否等到第二段写完，并按 SHA-256 比对源文件和目标文件。保持总传输时间短于 `online.go` 中的 15 秒客户端超时。

### 一次在线安装经过哪些代码

```mermaid
sequenceDiagram
    participant UI as WebView2 页面
    participant M as 管理器
    participant S as 资源服务
    participant F as 游戏目录
    UI->>M: GET /api/online/mods
    M->>S: GET /api/mods
    S-->>M: ModInfo 列表
    M-->>UI: 在线条目
    UI->>M: POST /api/online/install
    loop 清单中的每个文件
        M->>S: GET 文件的 url
        S-->>M: 文件内容
        M->>M: 暂存并校验长度
    end
    M->>F: 备份并写入整包，保存安装记录
    M-->>UI: 返回操作结果
    UI->>M: GET /api/mods/installed
    M->>F: 重新扫描
    M-->>UI: 按类别分组的已安装条目
```

### 整包写入与移除

![整包移除时显示实际安装位置和文件清单](package-removal.png)

`online.go` 先在系统临时目录逐文件下载。单个请求超时为 15 秒。遇到 404、传输中断或长度不符，清理暂存并报告失败路径和序号，游戏目录保持原状。下载前先检查路径，不允许越界、保留目录和大小写折叠后的重复目标。`download_path` 不参与此过程。服务端应先将 MOD 解包到标准目录，单独列出的归档文件按原文件保存。

本地安装和在线安装都使用 `package_input.go` 中的路径规则。

| 资源中的路径 | 游戏目录下的目标 |
| --- | --- |
| `BepInEx/core/Lib.dll`、`BepInEx/config/a.cfg` | 保留原相对层级 |
| `BepInEx/plugins/sub/a.dll` 或 `plugins/sub/a.dll` | `BepInEx/plugins/sub/a.dll` |
| `a.dll` 和随附的 `skin/skin_01`、`License/NOTICE.txt` | 分别放入 `BepInEx/plugins/` 下的对应路径 |
| 没有插件和明确安装层级的普通资源目录 | `BepInEx/plugins/<MOD名>/` 下保留原目录结构 |

管理器把索引保存在 `BepInEx/.pverh-mod-manager/index.json`，原件备份放在同目录。多个包需要同一路径时，内容一致可复用，内容不同则提示冲突。再次安装同一包可补回缺失文件。移除时只清理最后一个包不再使用的文件，原有文件会保留或从备份还原。遇到用户改动、备份损坏或清单不一致时，先核对提示再操作。

普通写入失败时按逆序回滚。互斥覆盖同一个管理器进程，未实现多个进程同时修改和断电后的自动恢复。全量卸载接口先按包移除，再清理其余旧插件，保留刚还原的原件及其所在的直属目录。

框架和修改器 ZIP 另行解压到游戏根目录。先装 MOD 再装框架时，同一文件内容一致则标记为共同使用，移除 MOD 时继续保留。与现有记录或备份冲突时，在解压前提示关联包名。普通解压过程中发生磁盘错误时，已解压的文件可能保留。卸载 BepInEx 会删除整个框架目录，包括插件、索引和备份。

## 常见现象与定位

| 现象 | 首先检查 | 证据位置 |
| --- | --- | --- |
| 窗口启动时提示无法监听 | 检查是否已运行另一个管理器，或有其他程序占用 19527。新实例不会加载其他进程的页面 | 管理器 `app.go` 的 `StartServer` |
| 提示缺少 WebView2 或无法创建窗口 | 确认已安装 WebView2 Runtime，用户缓存目录可写。启动时的错误会在 Windows 消息框中显示 | 管理器 `desktop_windows.go` 的 `runDesktop` 和 `reportError` |
| 游戏目录切换后显示旧版本资源 | 检查游戏条目、版本选项和请求的 `version`。页面先确定版本，忽略过期扫描响应。通用资源跨版本匹配 | 管理器 `frontend/main.js` 的 `updateFolders`、`refreshLocal` |
| 点击项与实际文件不一致 | 确认运行的是重新构建的 EXE。对照行内文件名、请求体的 `source_path` 和游戏目录，见[混排回归](#植物与僵尸混排回归) | 管理器 `frontend/main.js` 的 `modRow` |
| 旧插件没有作者或中文名 | 检查当前版本资源库是否有且只有一个同名文件匹配 | 管理器 `frontend/catalog.js` 的 `buildCatalog` |
| 已安装项类别不符 | 整包读安装记录。旧插件按名称猜测，默认归植物，当前库唯一匹配可补全展示分类 | 管理器 `mod.go`、`frontend/catalog.js` |
| 在线列表为空 | 核对版本、分类、作者及搜索词。远端返回 `null` 时页面显示空结果，连接错误另有重试入口 | 服务端 `main.go`，管理器 `frontend/main.js` 的 `refreshOnline` |
| 修改器版本看似不匹配 | 先查版本目录，再查匹配函数对含 `PvZRHModfied` 文件名的兜底 | 管理器 `modifier.go` |
| 外部清单没有生效 | 检查 EXE 目录、工作目录、内嵌清单的读取顺序和 JSON 格式 | 管理器 `config.go` |

### 单仓合并后的验证

[单仓合并验收记录](superpowers/plans/2026-12-14-pvzrh-merge.md)列出了合并前后对比、Windows 和 Linux 运行验证、全库链接核对、旧安装记录和桌面操作的结果。下列历史记录供追溯早期问题时参考。

### 合并前已验证范围

- 2026-12-14 在 Windows、Go 1.27.4 和 PowerShell 7 上完成两个仓库的构建、测试入口检查及管理器脚本语法检查。
- 四位作者的真实原始库共 7,941 个文件。排除 9 个独立目录后重跑，11,623 个目标文件全部复用，源文件 SHA-256 均未变化。临时样例也覆盖旧名慕容孤晴。
- 本地服务的 11,622 个下载链接全部通过内容校验。4,295 个普通包的本地和在线标识、安装路径一致。抽取 7 包检查安装、内容、移除和还原，覆盖 14 文件的铲子、需要 MengxiLib 的无头骑士和 RAR 皮肤。
- 同一份卷心菜样例在旧服务中缺少父目录，返回 HTTP 404。新版返回 200。四个版本共 11 个真实样例包，42 个文件逐个下载，与资源库的 SHA-256 相同。
- 在独立游戏副本上验证了 3.6.1、3.7、3.9 和 4.0 的框架安装、并发重复安装、共享依赖、整包移除及文件恢复。断开资源服务并重新启动管理器后，仍可移除 3.7 的两个包。
- 在 Windows WebView2 窗口中，用独立临时配置验证了本地和在线列表、按钮安装、提示框、端口冲突、关窗释放端口与重新启动。安装样例的内容与来源文件一致。
- 实测在慢下载中关窗。只等待 HTTP 服务时留下 65,536 字节，增加写入等待后收到完整的 131,072 字节，SHA-256 一致。
- 列表回归覆盖旧插件、同名嵌套目标、分类错位和新旧清单差异。使用临时游戏、资源库和嵌入页面重放 4 组旧版错位操作，扩展后共 11 组安装和移除，逐项比对请求路径、文件变化和来源内容。WebView2 桌面窗口另验证了「重装机甲」安装、分类、移除提示和取消操作。
- 在 Edge 中加载新版内嵌页面，通过按钮操作含 13 个文件的五阶超级大哥系列，核对搜索、预览、切换游戏、取消、移除、两页状态和磁盘文件。
- ⚠️ 未在缺少 WebView2 Runtime 的机器上验证启动过程。未部署线上服务、启动游戏或加载 MOD。

## 交付前核对

- [ ] 同一个样例从作者目录到列表，再到安装目标，名称、版本和文件内容均可追溯。
- [ ] 改接口时已比较旧客户端使用的字段、查询参数、空结果与相对地址。
- [ ] 改列表时，植物和僵尸同屏、按作者筛选后，点击的条目与实际操作对象一致。
- [ ] 改文件操作时，核对成功、失败和重复执行后哪些文件仍在，哪些文件发生了变化。
- [ ] 如有实际行为变化，更新对应示例和已验证范围，注明未覆盖的场景。

[回到文档索引](README.md) · [源码索引](.project-map.md) · [开发提示词](项目提示词.md)
