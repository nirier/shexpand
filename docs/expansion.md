# 展开规则

Level 3 用 expand.AssignValue 处理赋值，用 FieldsSeq 处理参数（含引号移除、字段分割、花括号），使用自定义 WriteEnviron 记录读取并暂存写入。只提交确定值，保留有副作用的表达式原文。未定义变量本身为 UNKNOWN，默认值操作符可判定未设置。未知与空字符串不同。~user 只接受 USER 与 HOME 的已知组合。

结果中的 fields 保留参数边界。无法整体求值时按 AST 片段恢复已知部分。命令和进程替换只在隔离环境预览内部参数，不加载文件。--expand-glob 必须搭配 --root，默认关闭。
