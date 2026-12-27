# shexpand 命令

| 用法 | 帮助摘要 |
| --- | --- |
| shexpand [expand\|analyze] FILE... | 静态展开，- 表示标准输入 |
| shexpand vars FILE... | 查看变量、历史与依赖 |
| shexpand sources FILE... | 查看 source 树 |
| shexpand tui FILE... | 浏览文件、代码与诊断 |

使用 --help 查看选项，--version 查看版本。--level 0 只检查语法并保留输入原文。

Level 1 读取环境，Level 2 跟踪脚本赋值。--env-prefix PATH 只导入 PATH 开头的宿主变量。--no-host-env 完全关闭宿主变量导入。--env-file 可重复，每行 NAME=value，可加 export 和成对外层引号，值不求值。--env 可重复，优先级最高。
