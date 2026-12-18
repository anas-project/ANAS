# ANAS · Stitch 设计交接

[画板索引](catalog.md) · [设计系统](DESIGN.md) · [场景说明](../stitch-web.md) · [前端改版计划](../../plans/web-ui-redesign.md) · [Stitch 原项目](https://stitch.google.com/projects/15732920612623332408)

2026-12-18 从「ANAS 私有云工作台」全选导出。55 张基础页面覆盖 37 个场景，另有 P1、M1、G2、C1 的 8 张手机浅色和深色对照稿。带字母后缀的编号是同一场景的分屏。手机稿与基础稿共用产品路由。

## 查看和校验

- 这台机器可直接打开 `local/index.html` 离线浏览，点击图片看全尺寸，点击 HTML 打开原型。原型内有演示脚本、模拟操作和未解析的跨页链接，不要输入真实账号或凭据。
- 索引按模块列出每份源码和原目录。ZIP 内 `stitch_anas/<目录>/code.html` 改名为对应编号的 HTML，`stitch_anas/anas_1.md` 改名为 DESIGN.md。文件内容逐字节保留。在本目录执行 `shasum -a 256 -c SHA256SUMS` 可校验全部 64 份文件。
- `local/stitch_anas.zip` 的 SHA-256 为 `bf8a19664b8971ac97aaa7f21782b203b2ff4a305d6191b720d4263a0e691850`。ZIP 只含源码和设计系统。PNG 是本地无头 Chrome 用临时缓存的 Tailwind 与 Material Symbols 渲染的整页快照，视口为 1440×960 或 390×844，正文和等宽字体使用系统回退。字体、换行与 Stitch 在线画布可能不同。
- `local/` 已忽略，原包、画廊和 PNG 只在本机保存。可随代码共享的是本目录的 HTML、规范、索引与校验清单。重新导出时先按标题核对编号，再更新清单，不能依赖 ZIP 排序。

## 使用边界

这些文件供设计对照，未进入站点、Go 嵌入资源或发布制品。直接打开原型会请求 Tailwind CDN、Google Fonts 和图标字体。业务实现复用各入口当前技术栈、本地资源与真实接口，保留现有安全策略。示例身份、按钮状态、统计数字和脚本返回值不作为产品依据。
