# pveRH-mod-manager

根目录的 Go 1.27.4 模块包含 Windows 桌面 MOD 管理器 `cmd/manager/` 和独立资源服务 `cmd/server/`。改服务端先读[服务端约定](cmd/server/AGENTS.md)。`assets.go` 仅供管理器使用。Go 通过 `embed` 内嵌 `frontend/`，WebView2 主窗口加载 `http://127.0.0.1:19527`。前端改动需要重新构建 EXE。

## 按任务读代码

- 下文未带目录的管理器 Go 文件均在 `cmd/manager/`。共用清单、目录扫描和版本分类见 `internal/modlib/`，ZIP 条目名与相对路径处理见 `internal/archiveutil/`。保持服务端可在 Windows 和 Linux 独立构建，不引入 WebView2 或桌面资源。
- 改页面或本地 API，从 `frontend/index.html`、`frontend/main.js` 对照 `app.go`。查找实际处理函数用[源码索引](docs/.project-map.md)。
- 改版本和安装行为，读 `config.go`、`mod.go`、`package_input.go`、`package_store.go`、`frontend/catalog.js`。涉及框架或修改器时再看 `gamefile.json`、`bepinex.go`、`modifier.go`。
- 改在线查询、下载或目录约定，读[联调指南](docs/07_integration_guide.md)，对照 `online.go` 和 `cmd/server/main.go`。
- [文档索引](docs/README.md)区分现行实现和早期设计。按任务更新相关文档，保留原始需求的语境。

## 文件操作和验收

- 本地和在线安装共用相对 `BepInEx/` 的路径规则。按 `package_id` 关联当前游戏的整包记录，移除时使用实际已安装项，保留共享依赖和备份。旧插件按 `plugins` 直属路径移除。卸载框架会连同插件和安装记录一起删除。
- 验证安装、卸载和配置保存时，使用独立临时目录和示例文件。EXE 会读写旁边的 `config.json`。保护已有 `config.json`、`build/config.json`、根目录旧 EXE、`pveRH-mod-manager.exe~` 和游戏文件。`E:\Game\MOD`、`E:\Game\MOD-Formatted` 和 `D:\Downloads\PVERH-MOD-BACKUP` 只读。
- 改列表时运行 `node --test tests/catalog.test.mjs`，再同时放入植物和僵尸，切换作者后比对点击项、请求体和实际文件。按钮使用当前行的原始 `item`，展示字段单独补全。改版本时分别检查指定版本和 `通用`。在线安装要从返回清单逐个核对内容、嵌套路径与刷新后的列表。覆盖下载中断、共享文件、旧插件和离线移除。
- 在仓库根执行 `go test ./...` 和 `go build -buildvcs=false -ldflags="-H=windowsgui" -o .\build\pveRH-mod-manager.exe ./cmd/manager`。服务端用 `go build -buildvcs=false -o .\build\pveRH-mod-server.exe ./cmd/server`，Linux 构建见[服务端说明](docs/server/usage.md#构建环境)。构建产物发布到 GitHub Releases，根目录的 `pveRH-mod-manager.exe` 已由 Git 忽略。前端脚本可用 `node --check frontend/main.js` 检查语法。
- 改启动逻辑时在 Windows 验证主窗口能显示本地数据、关窗释放端口、再次启动成功。端口被占用时应提示原因，避免加载其他进程的页面。
- 新增写文件的本地接口时用 `app.go` 中的 `handleWrite` 注册，按是否写盘判断，包括有写入行为的 GET。验证下载中关窗后文件内容仍然完整。
- 若输出 `[no test files]`，说明没有执行 Go 测试用例。按本次改动补充实际操作或接口验证，区分文件已写入与游戏已成功加载。
