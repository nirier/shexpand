# shexpand 命令

| 用法 | 帮助摘要 |
| --- | --- |
| shexpand [expand\|analyze] FILE... | 静态展开，- 表示标准输入 |
| shexpand vars FILE... | 查看变量、历史与依赖 |
| shexpand sources FILE... | 查看 source 树 |
| shexpand scan DIR | 递归查找脚本、配置片段和 source 引用 |
| shexpand tui DIR | 递归扫描并选择一个文件分析 |
| shexpand tui FILE... | 浏览文件、代码与诊断 |
| shexpand group | 管理持久化的 source 映射与搜索目录 |

使用 --help 查看选项，--version 查看版本。--level 0 只检查语法并保留输入原文。

Level 1 读取环境，Level 2 跟踪脚本赋值。--env-prefix PATH 只导入 PATH 开头的宿主变量。--no-host-env 完全关闭宿主变量导入。--env-file 可重复，每行 NAME=value，可加 export 和成对外层引号，值不求值。--env 可重复，优先级最高。

默认 Level 4。--expand-env、--expand-variables、--expand-parameters、--expand-arithmetic、--expand-braces、--expand-tilde、--expand-arrays、--expand-glob、--resolve-source 和 --analyze-control-flow 可覆盖对应的级别默认值，关闭时用 --选项=false。

- --format terminal 和 plain 将代码写到 stdout，未解析原因写到 stderr。
- --format json 输出 1.0 版完整报告。assignment_history 为 assignments 的零基索引。file、line、column 定位源文件，行列从 1 起算，列按字节计。
- --format diff 按行展示差异，含加载文件，仅供阅读。
- --format bash 保留入口文件中的 source，在末尾附加诊断注释，输出前重新检查语法。输出仍可能含危险命令，切勿执行。
- vars --history --dependencies 查看来源、引用位置、历史和直接依赖。
- sources 按加载次序显示依赖树与可能的分支。

## 递归扫描目录

```sh
shexpand scan testdata/source
shexpand scan --format plain .
shexpand scan --no-host-env --source-group sdk --format json .
shexpand tui --root . scripts
```

`scan` 默认按路径列出文件，再列出引用位置、目标、解析状态和原因。上面第一条命令的部分输出如下。

```text
testdata/source/build.sh  [script]
testdata/source/config/common.sh  [script, sourced]
testdata/source/config/gcc.sh  [script, sourced]
testdata/source/build.sh:2:1 -> testdata/source/config/common.sh  [RESOLVED]
```

- `script` 包括 `.sh`、`.bash` 和带 Bash、sh 或 dash 解释器声明的脚本，不要求执行权限。
- `fragment` 包括 `.bashrc`、`.profile`、`.env` 等常见配置，也包括通过 Bash 语法检查且含有变量赋值、函数定义、导出、加载命令等特征的文本。普通文本和配置文件有时也符合这些规则。只有通用命令的无后缀脚本可能被漏掉。
- `sourced` 表示静态分析通过 `source` 或 `.` 成功读取了目标。即使文件名或内容没有明显的 Shell 特征，也会列出目录内的这类目标。条件分支或未调用函数里的引用可能不会在运行时发生，参见 `UNKNOWN` 及原因。动态路径无法确定时保留表达式。
- `--format plain` 每行仅输出一个路径。含换行的文件名请用 `--format json`。扫描 JSON 包含 `files`（路径、类别、是否被引用）、`source_dependencies` 和可选的 `warnings`，不含完整分析报告或变量表。终端和纯文本模式的警告写入 stderr。

每个候选文件从独立的初始环境开始分析。默认 Level 4 追踪递归引用，沿用环境、路径映射、搜索目录和分组设置。传入 `--resolve-source=false` 或使用默认不解析引用的级别时，仅凭文件特征识别。扫描目录默认也是 source 的根，可用 `--root` 指定共同父目录。允许读取目录外的依赖时，目录外路径只出现在引用关系中。对第三方目录建议加 `--no-host-env`。

遍历包含隐藏目录，跳过 `.git` 目录、符号链接、特殊文件和含 NUL 的文件。脚本内的显式引用仍遵守下文的路径规则。单文件解析上限为 1 MiB。已识别但超限或语法错误的脚本保留在列表中并给出警告。整个扫描默认限时 5 秒，大目录可加 `--timeout 30s`。

### 在 TUI 中选择文件

将单个目录传给 `tui` 后，列表显示相对路径和类别。用 j/k、方向键、gg/G 或翻页键移动。按 `/` 按路径过滤，支持粘贴，忽略大小写。输入时用上下键选择，Enter 打开选中文件，Esc 清空过滤。文件打开失败时仍可选择其他文件。

在分析界面按 `f` 回到列表，保留筛选和光标。选择另一个入口会沿用当前级别、环境和 source 规则，重新计算脚本变量。列表中按 `r` 使用当前规则重新扫描，分析界面按 `r` 仅重新分析当前入口。列表未过滤时按 Esc 可回到上一份报告，按 q 退出。

## source 路径

例如，项目根目录下有 `scripts/build.sh`、`config/common.sh` 和 `fallback/env.sh`。脚本中写了 `source /company/server/config/common.sh` 和 `. env.sh`，在项目根目录执行以下命令即可查看本地解析结果。

```sh
shexpand sources --root . \
  --source-map /company/server/config=./config \
  --source-dir ./fallback scripts/build.sh
```

两个选项都可以重复使用，适用于各子命令。映射目标和搜索目录的相对路径以启动 shexpand 时的工作目录为基准。带空格的参数在命令行中需要加引号。

1. 开启 source 解析后（默认 Level 4 起），先展开路径变量。动态路径仍标记为 UNKNOWN。相对路径从包含该命令的脚本目录解析，标准输入从显式根或当前目录解析。
2. `--source-map FROM=TO` 按完整路径分量匹配文件或目录前缀。绝对 FROM 匹配绝对路径，相对 FROM 匹配脚本中展开后的相对路径。最长前缀优先，同长度时后添加的规则优先。只替换一次，命中后直接使用新路径。也可以精确映射单个文件，例如 `--source-map /remote/env.sh=./config/dev.sh`。
3. 文件缺失或路径位于根目录外时，按 `--source-dir` 的指定顺序查找。每个目录先尝试保留原相对子路径，再尝试文件名。绝对路径或以 `..` 向外访问的路径只尝试文件名。文件语法错误、权限错误和循环引用会直接报告。
4. 成功时，依赖树显示实际加载的文件。嵌套引用从该文件所在目录继续解析。查找失败时保留 ERROR 并继续分析后续语句。

默认每个入口脚本的目录是各自的访问边界。若配置和脚本在同级目录，请用 `--root` 指定可信的共同父目录。映射和搜索不会扩大访问范围，也不会改写脚本。只在需要按文件名回退时使用搜索目录，注意检查同名文件的匹配结果。

对可信脚本，可以用 `--allow-source-outside-root` 允许 `source` 和 `.` 从任意目录加载普通文件，包括绝对路径、`../`、符号链接、映射和搜索目录。TUI 的路径补全和目标校验也会允许这些目录。即使指定了 `--root`，该选项也会放开 source 的目录限制。入口脚本和 glob 仍受 `--root` 约束。

```sh
shexpand sources --allow-source-outside-root scripts/build.sh
shexpand tui --root scripts --allow-source-outside-root scripts/build.sh
```

## 保存和复用分组

每个分组保存一套映射和搜索目录。可以按项目、工具链或环境命名，例如 `linux-sdk`、`构建环境`。名称以字母、数字或下划线开头，后面还允许点、连字符和内部空格。

```sh
shexpand group save sdk --source-map /company/server/config=./config --source-dir ./fallback
shexpand group list
shexpand group show sdk
shexpand sources --root . --source-group sdk scripts/build.sh
```

保存同名组需要加 `--force`。要基于现有组追加或覆盖规则，可先用 `--source-group` 加载，再保存。下面从 `sdk` 派生 `dev`，更新 `dev` 后再删除它。`sdk` 保持不变。

```sh
shexpand group save dev --source-group sdk --source-dir ./local
shexpand group save dev --source-group dev --source-map /company/server/config=./dev-config --force
shexpand group delete dev
```

- 可重复使用 `--source-group`。映射仍按最长前缀匹配，同一前缀以后加载的组为准。命令行或 TUI 临时映射优先于同前缀的组内映射。
- 搜索目录先查临时指定的目录，再按分组加载顺序和组内顺序查找，重复目录只保留首次出现的位置。
- 保存时将本地目标和搜索目录转换为绝对路径。分组保存合并后的规则副本，不依赖原分组。切换工作目录后仍使用保存时的目标，调用时的根目录限制继续生效。
- 只保存映射和目录，不保存环境变量、脚本、`--root`、`--allow-source-outside-root` 或分析级别。每次启动都需显式选择分组。
- 文件位于系统用户配置目录下的 `shexpand/source-groups/<名称>.json`。Linux 优先使用 `$XDG_CONFIG_HOME`，默认使用 `~/.config`。每个文件最多 1 MiB。

## 交互界面

`shexpand tui --root . scripts/build.sh` 需要交互终端，建议至少 100×28。按 `?` 可查看快捷键和已添加的路径规则。

### 添加路径规则

- 按 `s` 查看依赖，选中缺失项后按 `m` 输入 `FROM=TO`。在等号前按 Tab 可从依赖的目录和文件名中补全，当前选中项优先。输入 `=` 后可补全本地目录或文件。
- 按 `i` 输入搜索目录，Tab 只补全本地目录。直接输入或粘贴带空格的路径，无需加引号。补全只查看允许访问的目录，每个目录最多读取 1024 项。
- 连按 Tab 循环选择候选，右方向键确认当前候选后可继续补全下一层。Backspace 删除，Ctrl+u 清空，Esc 取消。
- Enter 校验本地目标并重新分析，成功后显示依赖树。临时规则与启动参数一起在当前会话生效，刷新和调整级别都会保留。退出前按 `w` 可以持久化。

### TUI 分组管理

| 按键 | 功能 |
| --- | --- |
| `w` | 输入分组名，Tab 补全已有名称，Enter 保存并启用当前整套规则。同名时再次按 Enter 确认覆盖，Esc 取消 |
| `p` | 打开分组列表，使用 j/k 或其他导航键选择。方括号中的数字表示当前加载顺序 |
| 空格 | 查看选中分组的映射和搜索目录，按 `p` 返回列表 |
| Enter | 切换到选中分组并重新分析 |
| `a` | 在已启用分组之后叠加选中分组 |
| `x` | 卸载全部分组，保留磁盘文件和未保存的临时规则 |

切换分组时临时规则继续生效。保存成功后，刚才的临时规则已归入新组。要从空白配置开始另一组，可在保存后按 `p`、`x`。用 `r` 刷新时会重新读取已启用分组。

### 面板与 Vim 导航

| 按键 | 功能 |
| --- | --- |
| Tab、h / l | 切换面板 |
| j / k、上下方向键 | 下移、上移，支持 `10j`、`5k` |
| gg / G、Home / End | 首行、末行，`42G` 或 `42gg` 跳到第 42 行 |
| Ctrl+d / Ctrl+u | 向下、向上滚动半屏 |
| Ctrl+f / Ctrl+b、PgDn / PgUp | 向下、向上滚动一屏 |
| H / M / L | 跳到可见区域的顶部、中部、底部 |
| zt / zz / zb | 将当前行移到窗口顶部、中部、底部，受文件边界限制 |
| Enter | 查看当前行的表达式，或变量定义、引用与历史 |
| v、s、u、d、/ | 变量、依赖、未解析项、差异、搜索变量和表达式 |
| + / -、r | 调整分析级别、重新读文件 |
| Esc、q | 返回变量、退出 |

各面板都支持上述移动键，原文与展开面板同步移动。搜索和路径输入期间字符按文本处理。
