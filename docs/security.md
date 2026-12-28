# 安全模型

## 命令隔离

输入始终经 syntax.LangBash 解析。语句分派只更新静态数据结构。expand.Config 的 CmdSubst、ProcSubst 保持 nil。对替换内的命令只在独立的变量表上分析参数，不调用它们、不打开重定向目标。eval 和 trap 参数不作为脚本再次解析。生产代码的导入边界由 TestNoExecutionImports 检查。

保留 go.mod 对 third_party/colorprofile 的替换。Lip Gloss 在包初始化时构造全局 writer。上游 colorprofile v0.4.3 可能在终端自动调用 tmux info。本地保留 MIT 许可、原始 profile.go 与 writer.go，用纯终端类型检查替代探测。Bubble Tea 固定在 v2.3.0，避免 v2.4.1 引入的 tmux 图像能力探测。Bubble Tea 的可选进程接口未使用。升级时需重新审计依赖初始化和运行路径。

Linux 下可对未剥离的 CGO_ENABLED=0 构建运行以下检查。第一条不应匹配启动进程的符号，第二条仅应观察到分析器自身的 execve。

```sh
go tool nm bin/shexpand | grep -E 'os/exec\.(Command|\(\*Cmd\).(Run|Start))|os.StartProcess'
TMUX=probe TERM=tmux-256color strace -f -e trace=execve,execveat bin/shexpand --level 5 --no-host-env --format json testdata/malicious/never.sh
```

## 文件和数据

- 入口与 --env-file 是调用者直接指定的输入。显式 --root 约束入口脚本、source 和 glob。--env-file 独立于脚本根目录。没有显式根时，每个入口以其目录为边界。标准输入用当前目录或显式根。
- `scan DIR` 和 `tui DIR` 默认以 DIR 为所有入口的共同边界。扫描通过 os.Root 递归检查普通文件，包括隐藏配置和无扩展名文件。遍历不跟随符号链接。每次扫描可能读取多个脚本及其依赖，引用路径也可能包含环境变量的值。对不可信项目使用 `--no-host-env`。显式指定 `--root` 时，DIR 必须在其范围内。
- 默认通过 os.Root 访问 source、glob 和 TUI 本地路径补全。--source-map 和 --source-dir 仅改变 source 候选路径，每个候选仍受入口根目录约束。拒绝向根目录外穿越和绝对符号链接，文件读入前后检查普通文件类型。os.Root 不隔离挂载点、硬链接或特殊文件系统。只选用可信的普通项目目录，避免把整个文件系统用作根。
- 仅对可信脚本启用 `--allow-source-outside-root`。启用后，source 和点命令可以通过绝对路径、相对路径或符号链接读取当前用户有权访问的任意目录中的普通文件。映射、搜索目录及 TUI 路径补全同步放开。报告可能包含项目外的敏感文件内容，即使使用 --no-host-env 也有此风险。入口和 glob 的边界、普通文件检查、循环检测及资源上限保持不变。
- 仅显式保存分组时写入用户配置目录。分组文件含路径信息，在 Unix 上以 0600 权限创建。加载分组不会改变脚本根目录，也不会执行分组中的字符串。
- 默认导入宿主环境，未引用的宿主变量不会列入变量表。脚本可通过引用、间接引用和前缀枚举请求敏感信息。对第三方脚本使用 --no-host-env，并仅传入必要的测试值。报告包含源码、原始表达式和变量值，不应公开发布。
- TUI 和终端输出会处理控制字符。重定向和管道中的原始代码可能含终端转义序列。
- 不对输出的运行安全性提供保证。Bash 格式只做语法检查。静态报告不得用作运行命令的授权依据。

## 资源上限

| 项目 | 上限 |
| --- | --- |
| 单文件、单个变量值 | 1 MiB |
| 显式入口 | 最多 128 个，共 8 MiB。目录扫描逐个独立分析候选，不受此批量入口限制 |
| AST | 每文件 100000 节点、深度 128，解析后检查 |
| source | 深度 24，全报告最多尝试加载 256 次，每入口累计 8 MiB |
| 字段和目录 | 单词最多 1024 字段，每目录 1024 项，累计读取 16384 项 |
| 控制流 | 20000 语句步，递归深度约 64，256 个分支路径 |
| 结果 | 100000 条，另有约 16 MiB 的累计记账预算 |
| CLI 分析时间 | 每次分析或整次目录扫描默认 5 秒，可用 --timeout 修改 |

context 取消是协作式的，单次上游解析、运算及底层文件系统调用可能延迟响应。记账预算不等于进程的内存上限。对敌意输入建议另加操作系统级资源隔离。
