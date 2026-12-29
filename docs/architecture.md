# 架构

Transactions 是一个 Viva + Go 的本地优先桌面应用。窗口、控件与绘制都由 Viva 提供；业务数据
只在用户选择的工作空间 SQLite 数据库里。

## 分层

```text
main → desktop → pages → components
                   ↓
             repository ← store
                   ↓
                 domain
config 不依赖 UI；domain 不依赖 UI、数据库或操作系统；repository 只依赖 domain。
```

- `main.go`：入口，只解析 `-dev` 并调用 `desktop.Run`。
- `internal/desktop`：窗口、自绘标题栏、Sidebar、主题、设置页、工作空间与备份 / 更新编排。
- `internal/pages`：各功能页；页面只 import `ui` 与本工程的 components / domain / icons /
  repository / pages/page（股票页另有 `stockquote` / `stocklimit` / `ladderdoc`）。
- `internal/pages/page`：外壳与页面之间的契约。`View` 必需，重载、离开保存、按键、滚轮、指针、
  页签、浮层是可选能力；外壳在构造时解析一次，绘制与输入都只经这一处分发。
- `internal/components`：共享 UI，包括 `layout` 页面壳与表头、`datepicker`、`pagination`、
  `selectbox`、`semantic`、`chartanim`、`tagpicker`。
- `internal/ladderdoc`：纯天梯文档，页面与导出的 HTML 共用摘要、状态、卡片与色调。
- `internal/notedoc`：笔记导出共用的文档模型与 Markdown、PDF、DOCX 写入器；页面只交当前笔记快照，
  外壳负责系统另存为、工作空间里的图片文件与写盘。
- `internal/domain`：纯领域规则与数据形状（金额、记录、账本、事件、日记、笔记、待办、股票）。
- `internal/repository`：页面共享的数据形状、查询参数与错误哨兵；它不依赖 SQLite。页面在自己
  包里声明它实际读写的仓储方法（见下）。
- `internal/store`：工作空间、schema、仓储与备份 / 恢复所需的数据库操作。
- `internal/config`：配置形状、默认值、读写与归一化。
- `internal/assets` / `internal/backup` / `internal/events` / `internal/diary` /
  `internal/proxy` / `internal/update` / `internal/stockquote` / `internal/stocklimit`：
  各自独立的文件、备份、图片、网络与市场数据能力。

## 页面

功能页统一使用共享壳：

```go
layout.Page(func() { /* toolbar */ }, func() { /* body */ })
```

表头由 `layout.TableHeader` 绘制内缩圆角表头带；数据表不画表头与首行、表项之间的分隔线。
页面状态在 `Model`，`View()` 只根据状态声明界面；点击处理在控件声明处完成，改变列表 / 打开
原生对话框放到 `ui.After`。

工作空间、股票账户、日记本、账本的选择器属于外壳 / 页面共享状态，不在页面里直接打开数据库。

Viva 的 Select 用被编辑值的**地址**做状态的键：绑的是页面、存储或弹窗状态里的字段，打开的下拉才
能跨绘制活着；绑一个临时值（记录标签的副本、算出来的每页条数），每次绘制都是新地址，下拉会在
它打开的那一帧就关掉。`internal/components/selectbox` 的包注释写着这条，所有调用点都按它来。

读失败的句子由 store 的读封装写完（表名 + 原因），页面原样显示、不再补主语；统计页是例外，
它一次读几张表，主语由页面给。页面与调用工作空间的服务包各自在自己包里声明它实际读写的仓储方法；`internal/repository` 只放
共享的数据形状、查询参数与错误哨兵。两个消费者用到同一组读时各自声明一次，这是有意的：缝声明
在使用处，测试才能只假造它需要的那几个方法，而不是内嵌一份功能并集。设置页把这条规则用在
自己的六个小节上：`Spec` 是六个小节各自的类型（通用 / 账本 / 股票 / 日记 / 备份 / 关于），
外壳只适配当前显示的那一节，一节读不到另一节的字段。

## 导航

`internal/desktop/sidebar.go` 是外壳导航的唯一实现。展开时一级列 204px，当前分区的二级项在列内
直接展开；收起时一级列 48px（8px 内边距 + 32px 图标键 + 8px 内边距，只留 16px 图标），当前
分区有二级项时在主卡右侧再排一张 50px 的图标卡（与主卡同样的 `RadiusSurface` / `Border` / 背景，
底部和右侧各留 7px），二级卡与主卡之间以 4px 的 `secondaryRailGap` 相隔；无二级项的分区不画空卡。
收起时主卡片紧贴一级列，不留额外左缝——48px 轨内的 32px 图标键左右各 8px；主卡与右侧二级卡
之间留 4px，窗口右边缘与卡片底部留 7px。
一级列与二级卡的图标键都沿用导航行的 Hover / Pressed / Focus / Accent，左侧图标键的 tooltip 向右、
右侧二级卡的向左，并带同名可访问名。一级栏与二级卡的底层空白表面是 `RoleGroup` + `SkipFocus`
的右键目标，菜单只提供当前状态对应的「收起侧栏」或「展开侧栏」；导航行和图标键在它上层，右键
不会误开侧栏菜单。菜单命令只改变布局，不离开页面。

二级页面的标签和图标成对由 `page.Tabs` 声明：`Tabs()` 与 `TabIcons()` 同序同长，外壳只按
当前分区读取两者，不在 `desktop` 里按索引另写一份映射。没有二级项的页面只返回空标签与空图标。
收起偏好是用户级配置 `sidebarCollapsed`，不进入工作空间数据库；写完失败时配置回滚，界面保持
原状态。

## 退出

真正退出应用只有一条路：`internal/desktop/exit.go` 的 `exitFlow`。关闭按钮按配置选择退出、
「每次询问」里的「退出应用」、托盘菜单与更新安装后的自动退出都只提交一个退出请求，收尾完成后
才由这个流程关闭窗口；关闭到托盘只是隐藏，没有打开工作空间时没有草稿或数据库可等，也不显示
退出层。原来分散在窗口销毁之后的 `CancelUpdate` 与 `closeWorkspace` 不再承担退出收尾，只作为
进程被系统强行结束时的兜底。

进入退出后，窗口线程先把退出层画出来并占住焦点，再依次执行：保存窗口位置、让每个页面提交
草稿（`page.Leaver.Leave() error`）、关闭工作空间、取消更新任务。页面只负责提交自己的数据并
报告失败；配置、数据库与更新任务归外壳。任何一步失败都停在这个阶段，保留窗口和现场，在退出层
上显示原因，用户可以重试或返回；数据库关闭后的失败不可返回，只可重试。全部成功后至少让退出层
停留到请求后的 350ms（`Model.exitMinVisible` 是测试接缝），再调用保存好的原生关闭动作。

离开页面的地方用同一份契约：切换小节（`openSection` / `openTab`）、替换工作空间与退出都会
检查 `Leave()` 的错误，失败时不离开，草稿留在页面里。托盘退出与更新安装不再直接调用
`Application.Quit`，因此它们不会绕过草稿和数据库的收尾。

## 笔记导出

笔记信息菜单的「导出」子菜单提供 Markdown、PDF、DOCX 三种格式；只导出当前打开的这篇笔记，
取当前屏幕上的标题与块（含未保存修改），通过系统「另存为」保存。页面只把 `domain.Note` 的
快照交给 `notes.Commands.ExportNote`；外壳把工作空间图片读成字节，再交给 `internal/notedoc`。
`notedoc.Build` 是三种格式共用的唯一读法：它规范化标题块级别、列表层级、有序编号、行内标记
与图片比例，后续格式只读这份 `Document`，不再各自解释笔记块。

Markdown 把主文件写成 `<文件名>.md`（先写同目录的临时文件再替换），把笔记图片放在同目录的
`<文件名>_files/` 下并用相对链接引用；同名且内容相同的图片直接复用，内容不同则取下一个空
后缀，不覆盖已有图片。取消或失败不会留下本次新建的图片和主文件。PDF 用 A4 纵向、可选中文字与
可点击链接，图片嵌入，字体从系统的单个 TTF 中文字体里选（`notedoc.findPDFFonts`；fpdf
不支持 TTC 集合）；DOCX 是一份 A4
OOXML 包，标题用 Word 的 Heading 1–5 / Title 样式，列表用 `w:numPr`，图片进 relationships 与
`word/media/`，超链接是外部 relationship。没有可用的中文字体时 PDF 导出明确失败，不生成缺字的
文件。Markdown 不写元数据；PDF/DOCX 的文档属性带标题、作者和笔记的创建/更新时间。

## 数据

- 一个工作空间一个目录：`transactions.db` + `data/assets`。
- schema 版本从 1 连续递增：`0001_init.sql` 是 0.1.0 的完整库，笔记的 `0002_notes.sql`、
  代码块语言的 `0003_note_code.sql`、列表层级的 `0004_note_lists.sql` 与文本链接的 `0005_note_links.sql` 追加在同一个迁移列表里；
  打开时做 `quick_check` 与版本检查。
- 金额整数分、股票价格整数厘、时间 Unix 秒、日期本地 `YYYY-MM-DD`。
- 配置是用户数据：生产 `~/.transactions.json`，开发 `~/.transactions.dev.json`；写回保留未知键。
- 手动备份是库 + assets 目录；自动备份是单库快照；恢复前先另存 `pre-restore-*`。

## 验证

```sh
gofmt -l .
go vet ./...
go tool viva vet
go test ./... -count=1
```

页面行为用 `app.NewDriver` 驱动真实绘制与输入；需要截图或布局检查时使用 headless 协议。
页面测试用 `internal/pages/pagetest` 的 driver 与点击动词，外壳测试共用同一套动词。
提交采用 `type(scope): 中文摘要`，一次一个逻辑改动。
