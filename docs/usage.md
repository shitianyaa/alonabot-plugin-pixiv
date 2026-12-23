# 指令与配置

## 指令

| 示例 | 说明 |
| --- | --- |
| `/p`、`/p 3` | 随机一张或三张 |
| `/p 初音 白裙 2` | 同时匹配两个关键词，取两张。末尾独立数字为数量，关键词合计最多 48 字符 |
| `/pd 152606185` | 默认取第 1 页。多页作品可在 PID 后加空格和页码。缺页、受限或超大时不换图 |
| `/pd https://www.pixiv.net/artworks/152606185` | 标准作品链接，不带查询参数或片段。也可使用带语言前缀的路径 |
| `/pr 周 3` | 按榜单顺序选出最多三张可发作品。支持日、周、月和 day、week、month |

`/pd` 和 `/pr` 只用 Pixiv。`/p` 在首选源不可用、查询失败或结果为空且没有续页时尝试另一可用来源。Lolicon 最多支持三个并列条件，超过时保留全部条件并只查 Pixiv。

收到候选后只在同源补取。搜索或推荐会打乱候选，Pixiv 关键词搜索有约三分之一的机会优先使用下一页。一次请求最多处理三批、尝试下载 20 个不同作品，单批内和补取时按 PID 去重。

同一会话十分钟内不会重复发送同一作品页，`/p`、`/pr` 和 Agent 取图共用这份记录，不同会话互不影响。因此短时间内再次使用 `/pr` 会顺着榜单往后取。用 `/pd` 或作品 ID 指定作品时不受限制。记录只存在内存中，插件重启后重新开始。

## 配置

下列各项可在 [Profile](https://alonabot.github.io/docs/advanced/profiles) 中按会话或账号覆盖。修改前请确认配置分配范围，未单独指定的会话会沿用账号或默认配置。

| 字段 | 默认值 | 用途 |
| --- | --- | --- |
| `allow_r18` | 关闭 | 默认只允许全年龄，开启时混合普通和成人分级。未知分级和 R18G 均跳过 |
| `custom_terms` | 空列表 | 附加屏蔽词，不能移除全局规则 |
| `custom_blacklisted_illust_ids` | 空列表 | 附加屏蔽的作品 ID，不能移除全局规则 |
| `exclude_ai` | 开启 | 排除上游标记为 AI 生成的作品 |
| `filter_manga` | 开启 | 排除漫画。只有 Pixiv 提供此标记，对 Lolicon 无效 |
| `image_quality` | original | 可选 large、medium。所选档位不可用时不自动降级 |
| `max_count` | 5 | 单次上限 1–20，超过时缩减并提示 |
| `forward_threshold` | 1 | 可发张数严格大于阈值才合并。0 连单张也合并，20 始终直发 |

其余设置由所有会话共用。

| 字段 | 默认值 | 用途 |
| --- | --- | --- |
| `preferred_image_source` | Lolicon | 也可选 Pixiv |
| `pixiv_refresh_token` | 未设置 | Pixiv 刷新令牌。认证失败时先检查令牌和出站代理 |
| `network_proxy` | 不使用代理 | 选择「使用代理」后显示代理地址和代理范围 |
| `network_proxy_url` | 启用时必填 | HTTP、SOCKS5 或 SOCKS5H 代理，须含主机与端口 |
| `network_proxy_mode` | 全部走代理 | 可选「Lolicon API 不走代理」，仅元数据直连 |
| `lolicon_image_proxy_origins` | 空列表 | 最多五个 HTTP(S) 图片反代源地址，按顺序尝试 |
| `request_timeout` | 30 | 单次查询或单图下载的超时秒数，5–120。反代重试共享单图时限 |
| `max_image_mb` | 10 | 单图软上限，单位 MiB，范围 0–25。0 关闭软上限，仍受 128 MiB 下载保护和 Core 配额限制 |
| `image_price` | 20 | 每张图片的价格，0 免费。仅在安装了钱包插件时生效 |
| `rate_limit_seconds` | 3 | 同一平台用户的指令冷却秒数，0–60，0 关闭 |
| `global_safety_terms` | 空列表 | 每项一个屏蔽词，规范化后最多 64 字符 |
| `keyword_match_mode` | 宽松 | 完整匹配关键词、标签及译名。严格模式额外检查查询和标题子串 |
| `global_blacklisted_illust_ids` | 空列表 | 每项一个正整数 PID，覆盖全部页 |
| `show_artwork_info` | 开启 | 显示标题、PID 和适用的页码 |

过滤依赖上游分级与标签，不分析图片内容。管理员应根据群聊要求设置规则。

### 收费

安装并启用[钱包插件](https://github.com/shitianyaa/alonabot-plugin-wallet)后自动生效，指令和 Agent 工具的规则相同。

- 发图前按请求张数检查余额，不够时不发图。发送后只按平台确认送达的张数扣款，状态不明的不收费。
- 合并转发是一条消息，要么全部计费，要么全部不计费。
- 同一用户的多次取图依次处理，不会同时花掉同一笔余额。
- 发图后扣款失败时不补扣，原因写入日志。
- 钱包已启用但暂时无法访问时拒绝取图。Agent 主动发起、没有触发用户的取图不收费。

### Agent 工具

工具名为 `get_pixiv_image`，支持关键词、作品 ID 和榜单，图片直接发到当前会话。不想让 Agent 取图时，可在 AlonaBot 的工具设置中禁用它。

「显示作品信息」的预览图来自 Sharp 的 [《ホシノ》](https://www.pixiv.net/artworks/152606185)。关闭后只显示图片。

### 代理和图片传输

- 默认直连，忽略已保存的地址和环境代理。旧版用户升级后请重新选择「使用代理」并确认地址。可填写 `http://127.0.0.1:10808` 或 `socks5h://127.0.0.1:10808`。容器内应改用容器可达的地址。代理失败不会自动直连。
- 图片反代仅替换 Lolicon 返回的指定图片主机。填写可信的完整源地址，例如 `https://images.example.org`，不含账号、路径或查询参数。反代失败后尝试原图地址，出口仍按出站代理模式选择。Pixiv 登录和 API 不经过图片反代。
- 修改令牌或代理后重载插件。若下载成功但图片无法送达，请确认 OneBot 实现端能访问 Core 临时媒体地址，或配置双方可见的共享目录。参见[适配器媒体设置](https://github.com/AlonaBot/alonabot-adapter-onebot11/blob/v0.5.1/README.zh-CN.md)。
- 适配器明确声明不支持合并时改为逐张发送。提交后超时或部分成功时停止后续发送，不自动重发。

## Windows 启动报错

Windows 上如果 Core 在加载插件前报告 `open reply database: ... invalid uri authority`，请使用已修正 Windows 盘符路径处理的 Core 或在 Linux 主机运行。此错误发生在 Core 初始化 SQLite 回复库阶段。
