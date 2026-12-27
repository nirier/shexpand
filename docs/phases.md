
## Phase 1 · Bash parser and lossless level 0

初始化 Go Module、Cobra、Bash AST 与输入限制。go test ./... 通过，已核对帮助与版本。

## Phase 2 · Environment and variable tracking

实现环境隔离、覆盖、追加、属性、引用和历史索引。go test ./... 通过，包括环境覆盖与未定义变量传播。

## Phase 3 · Safe expansion and arrays

参数操作符、算术、数组、花括号、主目录与字段测试通过。适配 NoUnset 对前缀枚举的限制。
