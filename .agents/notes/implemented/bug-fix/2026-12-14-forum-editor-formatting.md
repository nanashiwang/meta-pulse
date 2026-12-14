# Agent Note: 论坛正文标题与行内格式叠加

Status: implemented

## Problem

整行选中 `## 标题` 后点加粗，原生编辑器生成 `**## 标题**`。预览和发布都把井号当成普通文字。多行操作只改第一行或把多行一起包在星号中，继续套用格式还会选中已有标记。

## Existing capabilities and impact

[论坛构建](../../../../services/forum/Dockerfile)固定 Answer 1.7.1。发帖、编辑和回答共用 CodeMirror 工具栏，预览和发布由 Answer 解析正文。[图片导入](../feature/2026-11-01-external-image-import.md)已使用编辑器的 Markdown 解析器，但不负责排版。继续使用原有草稿、登录校验和提交路径，保留帖子标题输入框的纯文本语义。

## Decision

[原生工具栏补丁](../../../../services/forum/answer-editor-formatting.patch)让标题菜单和粗斜体命令共用[选区处理](../../../../services/forum/editor-formatting.mjs)。通过编辑器已有的 Markdown 解析器识别引用、列表、标题标记和成对的行内标记。标题级别只改变行首标题标记，加粗和斜体只包裹选中的正文。整行和局部选区都能继续叠加格式。多行编辑只生成一次 CodeMirror 事务，选区在下一行行首结束时不影响该行。

## Alternatives considered

- 仅在加粗时跳过开头的井号，改动最少，但覆盖不了引用、列表中的标题和多行选区。
- 在预览和发布时推断符号顺序，可以兼容部分旧输入，但会改变手写 Markdown 的含义，草稿和发布结果也可能不一致。

## Consequences

用户可分别取消加粗或斜体，保留其他格式。旧帖子和手写 Markdown 不会被批量重排。代码块和链接地址内不插入强调标记。每次点击排版命令解析一次正文，普通输入不增加解析调用。升级 Answer 时需要一起核对工具栏签名和 Markdown 节点名称。

## Verification

[回归用例](../../../../services/forum-plugin/user-center-pulse/tests/editor-formatting.test.mjs)使用真实 CodeMirror 选区，覆盖标题两种操作顺序、粗斜体切换、引用和列表、反向选区、多行、占位文字和代码边界。按镜像顺序在 Answer 1.7.1 应用全部补丁后，本地验证原生 React 工具栏点击、键盘快捷键、TypeScript 和 ESLint。Answer 的 Markdown2HTML 对标题、链接和嵌套列表输出预期的 HTML 标签。
