# pveRH-mod-server

植物大战僵尸融合版 Mod 服务器，提供 mod 文件浏览、下载和文件夹格式化功能。

[仓库首页](../../README.md) · [服务端约定](../../cmd/server/AGENTS.md) · [作者映射与验证指南](README.md) · [早期项目介绍](项目介绍.md)

## 快速启动

以下为 PowerShell 示例。在仓库根目录编译，`-dir` 指向包含各作者子目录的资源库。服务默认监听 `:8443`，示例只监听本机。本地构建用 `-buildvcs=false` 省略 Git 版本信息。

```powershell
go build -buildvcs=false -o .\build\pveRH-mod-server.exe ./cmd/server
# 将下方路径替换为包含作者目录的示例库，例如联调指南创建的 $library
.\build\pveRH-mod-server.exe -dir 'D:\PvZRH-Demo\library' -listen 127.0.0.1:8443
```

创建示例库参见[临时联调环境](../07_integration_guide.md#准备临时环境)。Linux 构建见[构建环境](#构建环境)。

默认返回以 `/api/path` 开头的相对下载链接。需要绝对地址时可传 `-url https://pve.example.com`。程序本身提供 HTTP，`-url` 只影响生成的链接。

**恢复资源服务时需要同时准备可执行程序和已整理的资源库。** 将库放在独立目录，显式传入 `-dir`，启动后先核对作者和版本，再下载一份含子目录的包。使用 HTTPS 时由站点的 TLS 入口转发到此 HTTP 服务，保留查询参数。对外只开放查询和下载所需的路径，整理接口具备写入输出库的能力。

## CLI 格式化

整理时 `-dir` 指向下载的作者目录上一级，`-out` 指向独立的标准库。支持高数羽衫、林秋鲑鱼、慕容梧萱和梧萱梦汐，也兼容旧目录名慕容孤晴。源目录只读。首次发布先暂存整库，成功后再把新目录放到目标位置。

以下命令在临时目录中演示整理。先运行[预览作者格式化](../07_integration_guide.md#预览作者格式化)准备 `$demo/raw`，或将 `$demo` 指向新的临时目录，在其 `raw/` 下放入作者样例。联调指南仅生成慕容梧萱的示例，补充其他作者前需先准备对应输入。保留 `E:\Game\MOD`、`E:\Game\MOD-Formatted` 和 `D:\Downloads\PVERH-MOD-BACKUP` 的只读状态。

```powershell
$exe = '.\build\pveRH-mod-server.exe'
$src = Join-Path $demo 'raw'
$dst = Join-Path $demo 'formatted'

# 只预览，不创建输出
& $exe -dir $src -out $dst -format=all -dry-run -json

# 全部作者，记录每个文件的来源、目标、内容哈希
& $exe -dir $src -out $dst -format=all -json > (Join-Path $demo 'format-result.json')

# 只补充一位作者的新增文件
& $exe -dir $src -out $dst -format=慕容梧萱
```

省略 `-out` 时使用源目录同级的 `<目录名>-Formatted`。路径不能相同或互相嵌套。重复执行会核验文件哈希，已有且内容一致的文件直接复用。遇到同名不同内容、旧包残留或归档损坏，先核对报错并选择干净的输出目录再整理。整理器不会自动删除已下架的旧包。详见[作者规则和预览范围](README.md#预览能说明什么)。

服务模式下只传 `-dir` 时，直接提供指定目录中的资源。需要一边提供标准库、一边从原始库整理时，使用 `-dir <原始库> -out <标准库>` 启动，查询和下载指向标准库。HTTP 整理接口沿用启动参数指定的输入和输出，省略 `-out` 时按同级目录输出。不要同时用独立 CLI 进程和服务修改同一个输出库。

## API

| 端点 | 说明 |
|---|---|
| `GET /api/authors` | 作者列表 |
| `GET /api/versions` | 版本列表 |
| `GET /api/mods` | mod 列表，支持 `?ver=&author=&type=` 过滤 |
| `GET /api/path?path=&name=` | 下载 mod 文件 |
| `GET /api/formatpath?author=` | 按作者名或 `all` 整理到独立输出库。加 `&dry_run=true` 仅预览统计 |
| `GET /files/` | 访问资源库中的静态文件 |

### 示例

```powershell
$base = 'http://127.0.0.1:8443'
Invoke-RestMethod "$base/api/authors"
Invoke-RestMethod "$base/api/versions"

# 联调样例库 $library 使用旧作者名。查询整理示例 $formatted 时改用慕容梧萱。
$author = [uri]::EscapeDataString('慕容孤晴')
$type = [uri]::EscapeDataString('植物MOD')
$rows = Invoke-RestMethod "$base/api/mods?author=$author&ver=3.7&type=$type"
$item = $rows | Where-Object file_name -eq 'MoneyStar.dll' | Select-Object -First 1
if ($item) {
    $url = [uri]::new([uri]$base, $item.url)
    $saved = New-TemporaryFile
    Invoke-WebRequest -Uri $url -OutFile $saved.FullName
    $saved.FullName
}
```

### 响应格式

`/api/mods` 有匹配项时返回数组，无匹配时返回 JSON `null`。一个分类下的 MOD 目录对应一个条目，分类直属文件也能作为单文件条目。下方示例省略了 `-url`。

```json
[
  {
    "game_ver": "3.7",
    "author": "示例",
    "mod_type": "植物MOD",
    "name_cn": "卷心菜",
    "name_en": "",
    "file_name": "Cabbage.dll",
    "url": "/api/path?name=Cabbage.dll&path=%E7%A4%BA%E4%BE%8B%2F%E7%A4%BA%E4%BE%8B-3.7%2F%E6%A4%8D%E7%89%A9MOD%2F%E5%8D%B7%E5%BF%83%E8%8F%9C%2FBepInEx%2Fplugins",
    "files": [
      {
        "path": "BepInEx/core/Lib.dll",
        "url": "/api/path?name=Lib.dll&path=%E7%A4%BA%E4%BE%8B%2F%E7%A4%BA%E4%BE%8B-3.7%2F%E6%A4%8D%E7%89%A9MOD%2F%E5%8D%B7%E5%BF%83%E8%8F%9C%2FBepInEx%2Fcore",
        "size": 1280
      },
      {
        "path": "BepInEx/plugins/Cabbage.dll",
        "url": "/api/path?name=Cabbage.dll&path=%E7%A4%BA%E4%BE%8B%2F%E7%A4%BA%E4%BE%8B-3.7%2F%E6%A4%8D%E7%89%A9MOD%2F%E5%8D%B7%E5%BF%83%E8%8F%9C%2FBepInEx%2Fplugins",
        "size": 32768
      }
    ]
  }
]
```

顶层 `file_name` 和 `url` 指向主文件，供旧客户端读取。新版管理器按 `files` 中的 `path`、`url` 和 `size`（字节数）逐项下载。`path` 相对当前 MOD 目录，链接中编码的 `path` 则指向相对库根的实际父目录，含 `BepInEx/plugins` 等所有层级。主文件可能不在清单首位。

只含框架库或说明文件的普通目录不会单独列出。已识别的 MOD 会包含目录中的全部普通文件，含依赖、配置、许可证和无扩展名资源。发布前检查目录内容，整包安装依赖整理好的目录结构。单独的压缩包按原文件提供。

## 格式化后的目录结构

```
{作者}/
  ├── BepInEx.zip               # 仅高数羽衫根目录，供管理器安装框架
  └── {作者}-{版本}/
        ├── 植物MOD/{MOD名称}/{MOD文件}
        ├── 僵尸MOD/{MOD名称}/{MOD文件}
        ├── 皮肤MOD/{MOD名称}/{MOD文件}
        ├── 关卡/{MOD名称}/{MOD文件}
        ├── 修改器/{修改器文件或目录}
        └── 其他/{MOD名称}/{MOD文件}
```

四位作者的配套资料、高数羽衫的手动安装包、林秋鲑鱼的合集只保留在原始库。林秋鲑鱼、慕容梧萱和梧萱梦汐的独立前置框架也会跳过。整理器保留包内的插件、前置 DLL、配置和资源，按需从梧萱梦汐的同版本置顶目录补齐依赖。[各作者规则与统计口径](README.md)适用于单个作者、全库整理和 HTTP 接口。

## 项目结构

```
cmd/server/
├── main.go           # 服务器入口 + API
├── mods_test.go      # 查询、筛选、嵌套路径和逐文件下载验证
├── format.go         # 整理计划、预览、统计
├── format_archive.go # ZIP、RAR 和条目路径
├── format_publish.go # 哈希核对、暂存和增量发布
└── format_*.go       # 各作者规则和回归测试
```

[作者映射与历史样例](README.md)位于 `docs/server/`。两端共用根目录的 `go.mod`、`go.sum`、`internal/modlib` 和 `internal/archiveutil`，具体职责见[源码索引](../.project-map.md)。

## 构建环境

使用 Go 1.27.4 或更高版本。服务端独立运行，无需 WebView2。首次构建需要获取 `go.mod` 中的 `golang.org/x/text` 和 `github.com/nwaples/rardecode/v2`。在 Linux 上从仓库根目录构建和运行，示例中的 `./library` 应为包含作者目录的示例库。

```sh
go build -buildvcs=false -o ./build/pveRH-mod-server ./cmd/server
./build/pveRH-mod-server -dir ./library -listen 127.0.0.1:8443
```

从 Windows 交叉构建 Linux amd64 版本时，可以在 PowerShell 7 子进程中临时设置目标平台，避免影响后续管理器构建。

```powershell
pwsh -NoProfile -Command '$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -buildvcs=false -o ./build/pveRH-mod-server-linux-amd64 ./cmd/server'
```

在仓库根运行 `go test ./...` 检查两个入口和共享包。服务端单独回归可运行 `go test -count=1 ./cmd/server`。
