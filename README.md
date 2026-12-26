<div align="center">

# 画境拾珍

AlonaBot 取图插件，支持 Lolicon / Pixiv 搜图、指定作品、榜单、画师与关联推荐。

![AlonaBot](https://img.shields.io/badge/AlonaBot-plugin-5865f2?style=flat-square)
![Platform](https://img.shields.io/badge/OneBot-11-f97316?style=flat-square)

</div>

## 快速开始

在 AlonaBot 插件管理里安装对应系统的插件包，向 Bot 发一句 `/p 初音ミク 3` 试试。

默认免配置即可用 Lolicon 随机/搜图，并通过 Pixiv 公开 Web 接口查看全年龄指定作品与榜单。需要 AlonaBot 0.7.0 或更高版本。

## 常用指令

| 指令 | 说明 |
| --- | --- |
| `/p`、`/p 5` | 随机来 1 张或 5 张 |
| `/p 初音ミク 白裙 3` | 同时搜“初音ミク”和“白裙”，取 3 张 |
| `/p 152606185 p2` | 直接识别 PID 或 Pixiv 分享链接（自动忽略链接参数），兼容 `2`/`p2`/`2p`/`第2页` |
| `/p 日榜 3`、`/p 榜 原创 2026-01-01 3` | 支持日/周/月/新人/原创/男性向/女性向榜及可选日期 |
| `/pa 12345 3`、`/pa 望月けい` | 按画师 ID/链接/作品链接取图，或按名字搜索匹配画师 |
| `/ps 152606185 3` | 按作品 ID 或链接获取 Pixiv 关联推荐 |
| `/pt 日榜 3` | 强制按关键词搜索，跳过 PID/链接/榜单识别 |

## 让 Bot 帮忙找图与查图

插件向 Agent 提供了 4 个工具：`get_pixiv_image`（发图，支持多种模式与画幅筛选，发图后自动结束本轮）、`get_pixiv_artworks`（只读查候选、热度与最近发送）、`get_pixiv_users`（只读查画师）和 `get_pixiv_context`（只读查当前会话规则与可用能力）。

## 收费

装了[钱包插件](https://github.com/shitianyaa/alonabot-plugin-wallet)后，每张图默认收 20 金币，没装就免费。余额不够时不发图，只按确认送达的张数扣款。在配置里把 `image_price` 设为 0 可以关闭收费。

## 怎么用 Pixiv？

不填 Token 时，指定作品和全年龄榜单会自动走 Pixiv 公开 Web 接口。想解锁 Pixiv 搜图、推荐、画师、关联推荐、R18 和超过 3 个关键词的搜索，可以用 [pixiv-token-extension](https://github.com/shitianyaa/pixiv-token-extension) 获取 `refresh_token`，填到插件配置的 `pixiv_refresh_token` 里，保存并重载。别把 Token 发到群里。

搜得到图却下载失败？试试打开插件设置里的「启用出站代理」或配置 Lolicon 图片反代。

[指令与配置](docs/usage.md) · [扩展指南](docs/extending.md) · [全部文档](docs/README.md) · [参与开发](CONTRIBUTING.md)
