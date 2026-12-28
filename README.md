# shexpand

用 Go 静态分析 Bash，追踪变量来源、展开结果和 source 依赖。只解析脚本，不启动脚本里的命令。遇到运行时取值，保留表达式并报告原因。

## 快速上手

需要 Go 1.26 或更新版本。从仓库根目录构建，保留 go.mod 中的本地安全补丁。

```sh
CGO_ENABLED=0 go build -trimpath -o bin/shexpand ./cmd/shexpand
bin/shexpand --no-host-env testdata/source/build.sh
bin/shexpand vars --history --dependencies testdata/source/build.sh
bin/shexpand sources testdata/source/build.sh
bin/shexpand expand --level 5 --env PLATFORM=linux --format diff testdata/controlflow/build.sh
bin/shexpand analyze --no-host-env --format json --root testdata/source - < testdata/source/build.sh
bin/shexpand tui testdata/source/build.sh
```

在随附的构建样例中，两个配置文件给出目录和 GCC 版本。分析器得到以下预览片段。

```bash
TARGET="gcc14"
OUTPUT="/data/simu/gcc14"
VERSION=$(git describe --tags)
ARTIFACT="/data/simu/gcc14/${VERSION}"
```

`VERSION` 需要执行命令才能获得，状态为 `UNRESOLVED`。`ARTIFACT` 的目录已知，状态为 `PARTIALLY_RESOLVED`。**预览仍然可能包含危险代码，禁止将输出传给 Shell 执行。** 对不可信输入建议使用 `--no-host-env` 和尽可能小的 `--root`，敏感信息可能通过引用进入报告。

## 递归查找脚本与配置片段

不知道从哪个文件开始时，可以扫描整个项目，或在 TUI 中挑选入口。

```sh
bin/shexpand scan testdata/source
bin/shexpand scan --format plain .
bin/shexpand scan --no-host-env --format json .
bin/shexpand tui testdata
```

扫描会列出脚本、可能可被 Bash 加载的片段，以及 `source` 和 `.` 的引用位置。`sourced` 表示静态分析找到了指向该文件的引用。无后缀、不可执行的文件也能被识别。默认以扫描目录为访问边界。

在目录列表中按 `/` 输入路径片段，用方向键选择，Enter 分析。按 `f` 返回列表换文件，按 `r` 重新扫描。详见[识别规则和限制](docs/cli.md#递归扫描目录)。

## 在本地查找 source 文件

默认只在入口脚本所在目录及其子目录内加载文件。对可信脚本，可以加 `--allow-source-outside-root`，允许 `source` 和 `.` 从任意目录读取普通文件。请注意，文件内容可能出现在报告中。

```sh
bin/shexpand tui --allow-source-outside-root scripts/build.sh
```

脚本引用了其他机器的路径时，可以把目录前缀映射到本地，也可以给缺失文件指定备用搜索目录。

```sh
bin/shexpand sources --root . --source-map /company/config=./config --source-dir ./fallback scripts/build.sh
```

在 TUI 按 `s` 选择依赖，再按 `m` 添加映射、`i` 添加搜索目录。按 Tab 补全，Enter 应用并重新分析。按 `w` 将当前配置保存为命名分组，下次按 `p` 选择并加载。也可从命令行复用同一分组。

```sh
bin/shexpand group save work --source-map /company/config=./config --source-dir ./fallback
bin/shexpand tui --root . --source-group work scripts/build.sh
```

分组保存在用户配置目录，按需加载。按 `?` 查看快捷键，详见[路径匹配顺序、分组和 Vim 导航](docs/cli.md)。

## 展开级别

| --level | 增加的分析能力 |
| --- | --- |
| 0 | Bash AST 与原文，忽略展开开关 |
| 1 | 宿主环境和用户输入 |
| 2 | 普通赋值、属性、引用与历史 |
| 3 | 参数操作、算术、数组、花括号、波浪号、字段分割 |
| 4（默认） | 递归 source，默认受根目录约束 |
| 5 | 选择或合并分支、有限循环、函数作用域 |

Glob 始终需要显式的 `--expand-glob --root DIR`。`--help` 列出全部粒度选项。默认终端输出把预览和诊断分别写入标准输出和标准错误。解析失败或超过硬限制时命令返回非零。可恢复的分析问题保留在报告中。

## 开发与验证

```sh
go test ./...
go vet ./...
go test -race ./...
go test ./internal/analyzer -run '^$' -fuzz=FuzzAnalysis -fuzztime=30s
go test ./internal/analyzer -run '^$' -bench=BenchmarkAnalyze -benchmem
```

样本全部作为数据读取。请勿直接运行 `testdata` 下的文件。

- [命令行与 TUI](docs/cli.md)
- [展开规则](docs/expansion.md) 与 [架构](docs/architecture.md)
- [JSON Schema 1.0](docs/report.schema.json)
- [安全模型](docs/security.md) 与 [兼容性限制](docs/limitations.md)
- [阶段记录](docs/phases.md)
