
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
