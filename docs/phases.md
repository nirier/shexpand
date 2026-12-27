# 开发阶段记录

## Phase 1 · Bash parser and lossless level 0

初始化 Go Module、Cobra、Bash AST 与输入限制。go test ./... 通过，已核对帮助与版本。

## Phase 2 · Environment and variable tracking

实现环境隔离、覆盖、追加、属性、引用和历史索引。go test ./... 通过，包括环境覆盖与未定义变量传播。

## Phase 3 · Safe expansion and arrays

参数操作符、算术、数组、花括号、主目录与字段测试通过。适配 NoUnset 对前缀枚举的限制。

## Phase 4 · Confined recursive source analysis

默认 Level 4，按文件目录加载，缓存 AST。go test ./... 已覆盖不同环境重复加载、环、缺失、动态路径、越界与符号链接。

## Phase 5 · Static control flow and scope joins

go test ./... 已验证已知与未知分支、条件 source、循环、管道隔离、函数局部作用域和短路。

## Phase 6 · Versioned reports and CLI views

实现 Bash 二次语法检查、逐行差异、变量视图与 JSON Schema。go test ./... 已通过 CLI 模拟输入、引号与 heredoc 检查。

## Phase 7 · Interactive Bubble Tea report browser

完成四面板、行级分析、搜索、定义和历史、依赖、差异、刷新。模型按键和布局测试通过。

## Phase 8 · 安全、兼容性与交付验证

- 发现并移除终端自动探测可能启动 tmux 的路径。保留本地 colorprofile 补丁及许可。增加恶意样本、导入边界、目录预算、取消、未知传播和上游操作符兼容性测试。
- 在 Linux amd64 和 mise Go 1.27.3 上通过 go test ./...、go vet ./...、go test -race ./... 和 go mod verify。用 -coverpkg=./... 统计语句覆盖率 79.4%。Go fuzz 分三轮运行 20、40、20 秒，最后一轮覆盖最终分析实现，未发现崩溃。
- 恶意样本通过各级别分析，未创建哨兵文件。Linux strace 对 CLI 和伪终端 TUI 的抽样仅观察到程序自身启动。两个 JSON 报告通过 Draft 2020-12 Schema 校验。
- 本机 100 组赋值与展开的预解析 AST 基准约 2.53 ms/op。30 次独立启动并分析递归 source 样例，JSON 输出重定向到空设备，中位数约 2.54 ms。数据受机器和缓存状态影响。
- CGO_ENABLED=0 构建 Linux amd64/arm64、Windows amd64、macOS amd64/arm64。仅 Linux amd64 做了运行验证。二进制与 SHA256SUMS 在本地 bin 目录，不纳入版本控制。
