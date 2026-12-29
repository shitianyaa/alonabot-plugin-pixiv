<div align="center">

# 画境拾珍

AlonaBot 取图插件，支持 Lolicon 和 Pixiv。用聊天指令搜图、取指定作品或查画师，也可以让 Agent 查榜单和关联推荐。

![AlonaBot](https://img.shields.io/badge/AlonaBot-plugin-5865f2?style=flat-square)
![Platform](https://img.shields.io/badge/OneBot-11-f97316?style=flat-square)

</div>

## 快速开始

在 AlonaBot 插件管理里安装对应系统的插件包，向 Bot 发一句 `/p 初音ミク 3` 试试。

默认可用 Lolicon 随机取图和搜图，用 `/pd` 查看全年龄 Pixiv 作品。需要 AlonaBot 0.7.0 或更高版本。

## 常用指令

| 指令 | 说明 |
| --- | --- |
| `/p`、`/p 5` | 随机来 1 张或 5 张 |
| `/p 初音ミク 白裙 3` | 同时搜“初音ミク”和“白裙”，取 3 张 |
| `/pd 152606185`、`/pd 152606185 p2` | 按作品 ID 或 Pixiv 作品链接取一张图，默认第 1 页。页码可写 `2`、`p2`、`2p` 或 `第2页` |
| `/pa 12345 3`、`/pa 望月けい` | 按画师 ID/链接/作品链接取图，或按名字搜索匹配画师 |

## 让 Bot 帮忙找图与查图

- `get_pixiv_image` 直接发图，支持多目标和画幅筛选。全部确认送达后默认请求结束本轮，可设置 `continue_reply=true` 继续回复。
- `get_pixiv_artworks` 只读查询候选、单件详情、热度和最近发送的作品。
- `get_pixiv_users` 按名称或 ID 查询画师。
- `get_pixiv_context` 查看当前会话的规则和可用功能。

其他插件可通过 `artwork.Get` 获取符合会话规则的全年龄竖图，详见[素材接口](docs/architecture.md#素材接口)。

## 怎么用 Pixiv？

不填 Token 时，指定作品和全年龄榜单会自动走 Pixiv 公开 Web 接口。`allow_r18` 默认关闭，同时控制两个图源。开启后 Lolicon 可以混合 R18 作品，Pixiv 还需 Token。想使用 Pixiv 搜图、推荐、画师、关联推荐和超过 3 个关键词的搜索，可以用 [pixiv-token-extension](https://github.com/shitianyaa/pixiv-token-extension) 获取 `refresh_token`，填到插件配置的 `pixiv_refresh_token` 里，保存并重载。别把 Token 发到群里。

搜得到图却下载失败？试试打开插件设置里的「启用出站代理」或配置 Lolicon 图片反代。

[指令与配置](docs/usage.md) · [扩展指南](docs/extending.md) · [全部文档](docs/README.md) · [参与开发](CONTRIBUTING.md)
