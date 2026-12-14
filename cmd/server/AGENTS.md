# pveRH-mod-server

遵循[仓库根约定](../../AGENTS.md)。本页未带目录的 Go 文件位于 `cmd/server/`。这个 Go 程序负责整理《植物大战僵尸融合版》MOD 资源和提供 HTTP 查询下载。启动参数与 API 在 `main.go`，整理计划在 `format.go`，各作者规则在 `format_gaoshu.go`、`format_salmon.go`、`format_murong.go` 和 `format_wxm.go`。

## 先分清数据目录

- `D:\Downloads\PVERH-MOD-BACKUP` 是只读备份，禁止写入、移动或清理。项目约定的工作目录是 `D:\Downloads\PVERH-MOD`。两者都不作为日常测试目录。`E:\Game\MOD` 与 `E:\Game\MOD-Formatted` 只读，禁止写入或清理。
- 整理时 `-dir` 是只读原始库，`-out` 是独立输出库。禁止原地写入、挪走 ZIP 或清理作者原件。日常测试用临时目录，不对真实游戏和下载目录运行写入测试。
- 先用 `-format=<作者或 all> -dry-run -json` 核对文件去向。预览和写盘共用映射，按 `source`、`entry`、`target` 对照。正式整理核对 `sha256`、`unmatched` 和实际可扫描的包。对重复运行、同名冲突、损坏归档和无覆盖回滚做检查。

## 按任务验证

- 处理作者资源时，先查[作者映射与验证指南](../../docs/server/README.md)中的对应样例。新增规则只描述来源到目标的映射，统一走 `runFormat`。版本前置、同包多 DLL 和附属资源要一起验证，排除各作者不需要的独立目录，避免通过未识别文件的兜底逻辑重新生成。具体名单见[作者规则](../../docs/server/README.md#四位作者的输入与输出)。
- 改版本、分类、目录或下载链接时，对照 `scanMods`、`handlePathDownload` 和 `cmd/manager/online.go`。管理器本地扫描入口在 `cmd/manager/config.go`、`cmd/manager/mod.go`。两端共用 `internal/modlib/`，保留本地版本包含通用、在线指定版本精确匹配的差异。
- 验证查询与下载时，使用 `-listen 127.0.0.1:19999` 和样例库。用列表返回的顶层 `url` 和每个 `files[].url` 下载并核对内容、相对路径和字节数，覆盖中文、通用版本、嵌套插件和多文件依赖。联合示例见[联调指南](../../docs/07_integration_guide.md)。
- 在本仓库根执行 `go test ./...` 和 `go build -buildvcs=false -o "$env:TEMP\pveRH-mod-server-check.exe" ./cmd/server`。出现 `[no test files]` 时单独报告实际运行的样例与结果。
