# 笔记导出先合成一份文档，再分别写三种文件

笔记信息菜单要导出 Markdown、PDF、DOCX。三个格式如果各自从 `NoteBlock` 读起，标题块的级别
夹取、列表层级、有序编号的重排、行内标记的拆分和图片比例就会各理解一次，同一条笔记会在三种
文件里慢慢长成三个样子。现在先由 `internal/notedoc.Build` 把当前笔记快照规范成一个
`Document`（标题、块、已拆好的样式 run、由 `domain.NoteListNumbers` 算出的编号），三种写入器只读
这份模型；页面只交出 `domain.Note`，外壳负责系统另存为与工作区图片读取。

**Considered Options**：让 PDF/DOCX 走 HTML 再转换，能少写版面代码，但会引入浏览器打印引擎，
而且 PDF 文字能否选中、DOCX 能否被 Word 继续编辑都不可控；HTML 只是中间层，不适合作为这里的
文档契约。三个格式各自写一套块解释也能跑，但有序编号、行内标记与图片比例一旦有一处改动就会
分叉，测试也会变成三份。把 Markdown 的图片嵌成 data URI 可以只写一个文件，但大多数编辑器
不接受、人工阅读也困难；分出一个 `<文件名>_files/` 目录是 Markdown 世界常见的便携形状。

**Consequences**：`notedoc` 是纯文档层，不依赖工作空间；图片字节由外壳加载，格式写入器决定
怎样放（Markdown 侧车目录、PDF 与 DOCX 内嵌）。PDF 增加 `github.com/go-pdf/fpdf`，只用在把这个
模型排版成 A4；它只读 TTF，所以字体从系统里挑单文件 TTF（Windows 优先等线 / 仿宋等常见中文
字体，找不到时明确失败），不碰 TTC。DOCX 的包用标准库的 zip/XML 直接写，标题与列表映射到
Word 自带样式，编号用每项显式起始的 `w:num`，保证编辑器里算出来的编号和导出文件一致。
