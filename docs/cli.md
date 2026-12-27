# shexpand 命令

| 用法 | 帮助摘要 |
| --- | --- |
| shexpand [expand\|analyze] FILE... | 静态展开，- 表示标准输入 |
| shexpand vars FILE... | 查看变量、历史与依赖 |
| shexpand sources FILE... | 查看 source 树 |
| shexpand tui FILE... | 浏览文件、代码与诊断 |

使用 --help 查看选项，--version 查看版本。--level 0 只检查语法并保留输入原文。

Level 1 读取环境，Level 2 跟踪脚本赋值。--env-prefix PATH 只导入 PATH 开头的宿主变量。--no-host-env 完全关闭宿主变量导入。--env-file 可重复，每行 NAME=value，可加 export 和成对外层引号，值不求值。--env 可重复，优先级最高。

默认 Level 4。--expand-env、--expand-variables、--expand-parameters、--expand-arithmetic、--expand-braces、--expand-tilde、--expand-arrays、--expand-glob、--resolve-source 和 --analyze-control-flow 可覆盖对应的级别默认值，关闭时用 --选项=false。

- --format terminal 和 plain 将代码写到 stdout，未解析原因写到 stderr。
- --format json 输出 1.0 版完整报告。assignment_history 为 assignments 的零基索引。file、line、column 定位源文件，行列从 1 起算，列按字节计。
- --format diff 按行展示差异，含加载文件，仅供阅读。
- --format bash 保留入口文件中的 source，在末尾附加诊断注释，输出前重新检查语法。输出仍可能含危险命令，切勿执行。
- vars --history --dependencies 查看来源、引用位置、历史和直接依赖。
- sources 按加载次序显示依赖树与可能的分支。

## 交互界面

shexpand tui build.sh 需要交互终端。j/k 移动，h/l 或 Tab 切换面板，Enter 查看当前行的表达式或变量定义、引用与历史。+/- 改变分析级别，r 重新读文件，d 看差异，v 看变量，s 看依赖，u 看未解析项，/ 同时搜索变量和表达式，Esc 返回变量，q 退出。建议终端至少 100×28。
