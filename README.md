<div align="center">

# 画境拾珍

AlonaBot 取图插件，支持 Lolicon / Pixiv 搜图、指定作品取图和 Pixiv 榜单。

![AlonaBot](https://img.shields.io/badge/AlonaBot-plugin-5865f2?style=flat-square)
![Platform](https://img.shields.io/badge/OneBot-11-f97316?style=flat-square)

</div>

## 快速开始

在 AlonaBot 插件管理里安装对应系统的插件包，向 Bot 发一句 `/p 初音ミク 3` 试试。

默认使用 Lolicon，不用填 Token。群聊和私聊都能用。需要 AlonaBot 0.7.0 或更高版本。

## 常用指令

| 指令 | 说明 |
| --- | --- |
| `/p` | 随机来一张 |
| `/p 5` | 随机来 5 张 |
| `/p 初音ミク 白裙 3` | 同时搜“初音ミク”和“白裙”，取 3 张 |
| `/pd 152606185` | 默认取第 1 页，多页作品可在 ID 后加空格和页码。也可以把作品 ID 换成 Pixiv 链接 |
| `/pr 周 3` | 按 Pixiv 周榜顺序取 3 张，也支持日榜、月榜 |

## 让 Bot 帮忙找图

插件给 Agent 提供了取图工具，直接对 Bot 说“来两张初音未来的图”就行，规则和指令完全一致。

## 收费

装了[钱包插件](https://github.com/shitianyaa/alonabot-plugin-wallet)后，每张图默认收 20 金币，没装就免费。余额不够时不发图，只按确认送达的张数扣款。在配置里把 `image_price` 设为 0 可以关闭收费。

## 怎么用 Pixiv？

想用 Pixiv 搜图、查作品或看榜单，可以用 [pixiv-token-extension](https://github.com/shitianyaa/pixiv-token-extension) 获取 `refresh_token`，填到插件配置的 `pixiv_refresh_token` 里，保存并重载。别把 Token 发到群里。

搜得到图却下载失败？试试在插件设置里配置出站代理或 Lolicon 图片反代。

[指令与配置](docs/usage.md) · [扩展指南](docs/extending.md) · [全部文档](docs/README.md) · [参与开发](CONTRIBUTING.md)
