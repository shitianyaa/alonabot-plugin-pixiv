<div align="center">

# 画境拾珍（AlonaBot Pixiv 插件）

AlonaBot 取图插件，支持 Lolicon 和 Pixiv，提供聊天指令、Agent 工具与跨插件素材接口。

![AlonaBot](https://img.shields.io/badge/AlonaBot-0.7.0+-5865f2?style=flat-square)
![Platform](https://img.shields.io/badge/OneBot-11-f97316?style=flat-square)

</div>

## 目录

- [功能一览](#功能一览)
- [快速开始](#快速开始)
- [聊天指令](#聊天指令)
- [Agent 工具](#agent-工具)
- [配置 Pixiv 与代理](#配置-pixiv-与代理)
- [素材接口](#素材接口)
- **延伸文档**：[指令与配置](docs/usage.md) · [架构说明](docs/architecture.md) · [参与开发](CONTRIBUTING.md)

## 功能一览

- **双图源支持**：开箱可用 Lolicon 随机与搜图；配置 Pixiv 刷新令牌后解锁 Pixiv 搜图、指定作品、画师、榜单、推荐与关联作品。
- **内容规则与防重**：支持按会话 Profile 独立覆盖分级、AI/漫画过滤、屏蔽词与作品黑名单；同一会话 10 分钟内自动避重。
- **智能发送与降级**：支持按张数阈值自动合并转发、不支持合并转发的平台自动回退直发、原图超限或下载失败时自动降档重试。
- **多入口统一规则**：聊天指令、Agent 工具和插件素材接口共用同一套内容安全规则与图源链路。

## 快速开始

1. 在 AlonaBot（`0.7.0+`）插件管理中安装对应系统架构的插件包并启用。
2. 直接在会话发送 `/p` 或 `/p 初音ミク 3`，即可通过 Lolicon 图源随机取图或搜图。
3. 如需使用 `/pd`、`/pa`、榜单或 Pixiv 搜图，请按下方[配置 Pixiv 与代理](#配置-pixiv-与代理)填写 `pixiv_refresh_token` 并重载插件。

## 聊天指令

| 指令 | 示例 | 说明 |
| --- | --- | --- |
| `/p` | `/p`、`/p 3`、`/p 初音ミク 白裙 2` | 随机取图、多关键词搜图，或直接贴 Pixiv 画师主页链接取图 |
| `/pd` | `/pd 152606185`、`/pd 152606185 p2` | 按 Pixiv 作品 ID 或链接获取指定页（页码支持 `2` / `p2` / `2p` / `第2页`） |
| `/pa` | `/pa 12345 3`、`/pa 望月けい` | 按画师 ID/主页链接/作品链接取图，或按画师名搜索匹配列表 |

详细参数、过滤规则与配置项见[指令与配置](docs/usage.md)。

## Agent 工具

| 工具 | 性质 | 用途 |
| --- | --- | --- |
| `get_pixiv_image` | 写 | 直接发图，支持搜索、推荐、榜单、画师、关联、多目标指定作品及画幅/像素筛选 |
| `get_pixiv_artworks` | 读 | 只读查询作品候选、单件详情、互动热度及本会话最近一次发图（`mode=recent`） |
| `get_pixiv_users` | 读 | 按名称或 ID 查询公开画师身份 |
| `get_pixiv_context` | 读 | 查看当前会话生效的张数上限、画质、安全开关及可用图源与模式 |

## 配置 Pixiv 与代理

- **启用 Pixiv 图源**：使用 [pixiv-token-extension](https://github.com/shitianyaa/pixiv-token-extension) 获取 `refresh_token`，填入插件配置 `pixiv_refresh_token` 后保存并重载。请勿将 Token 发到群聊。
- **未配置 Token 时**：仅 Lolicon 可用（随机取图及最多 3 个关键词搜索）；所有 Pixiv 功能均需配置 Token。
- **成人分级**：`allow_r18` 默认关闭，同时控制两个图源；分级未知或 R18G 作品始终跳过。
- **下载失败排查**：如果搜得到图却下载失败，请在插件配置中开启「启用出站代理」，或配置 Lolicon 图片反代地址。

## 素材接口

其他插件可通过公开包 `artwork` 的 `artwork.Get` RPC 获取符合当前会话规则的全年龄竖图，调用示例与约束见[架构：素材接口](docs/architecture.md#素材接口)。
