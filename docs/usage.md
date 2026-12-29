# 指令与配置

## 指令

| 示例 | 说明 |
| --- | --- |
| `/p`、`/p 3` | 随机一张或三张（`1..9999` 识别为张数） |
| `/p 初音 白裙 2` | 同时匹配两个关键词，取两张。末尾独立数字为数量，关键词合计最多 48 字符 |
| `/p https://www.pixiv.net/users/12345 3` | 直接贴画师主页链接取该画师作品 |
| `/pd 152606185`、`/pd 152606185 p2` | 按作品 ID 或 Pixiv 作品链接取一张图，默认第 1 页。页码可写 `2`、`p2`、`2p` 或 `第2页` |
| `/pa 12345 3`、`/pa 望月けい` | 传画师 ID/链接或作品链接直接取图；传画师名返回匹配列表及可复制指令 |

`/pd` 也接受 `/pd https://www.pixiv.net/artworks/152606185 2` 这样的分享链接，自动忽略查询参数和片段。`/p` 把榜单名当作普通关键词。要查榜单或关联推荐，可使用 Agent 的 `ranking` 或 `related` 模式。

未配置 `pixiv_refresh_token` 时，随机与搜图走 Lolicon，最多 3 个并列关键词。指定作品和 Agent 的全年龄榜单走 Pixiv 公开 Web 接口。匿名榜单只提供处理过的图片，选择原图时发送大图。

Pixiv 搜图、推荐、画师、关联推荐和 Pixiv R18 作品需要 Token。`allow_r18` 同时控制两个图源，开启后 Lolicon 可混合 R18 作品。

收到候选后只在同源补取。分页搜索会打乱候选，Pixiv 关键词搜索有约三分之一的机会优先使用下一页。一次请求最多处理三批、尝试下载 20 次。单批内和补取时按 PID 去重，同作品其他页按页区分。

同一会话十分钟内不会重复发送同一作品页，随机/搜图/榜单/画师/关联和 Agent 取图共用这份记录，不同会话互不影响。指定作品 ID/链接时不受限制。记录只存在内存中，插件重启或空闲休眠后重新开始。

## 配置

下列各项可在 [Profile](https://alonabot.github.io/docs/advanced/profiles) 中按会话或账号覆盖。

| 字段 | 默认值 | 用途 |
| --- | --- | --- |
| `allow_r18` | 关闭 | 默认只允许全年龄，开启时混合普通和成人分级。未知分级和 R18G 均跳过 |
| `custom_terms` | 空列表 | 附加屏蔽词，不能移除全局规则 |
| `custom_blacklisted_illust_ids` | 空列表 | 附加屏蔽的作品 ID，不能移除全局规则 |
| `exclude_ai` | 开启 | 排除上游标记为 AI 生成的作品 |
| `filter_manga` | 开启 | 排除漫画。只有 Pixiv 提供此标记，对 Lolicon 无效 |
| `image_quality` | original | 可选 large、medium |
| `auto_downgrade_original` | 开启 | 所选画质为原图且文件超过大小上限或下载失败，且有大图地址时，自动改用大图重试一次 |
| `max_count` | 5 | 单次上限 1–20，超过时缩减并提示 |
| `forward_threshold` | 1 | 可发张数严格大于阈值才合并。0 连单张也合并，20 始终直发 |

其余设置由所有会话共用。

| 字段 | 默认值 | 用途 |
| --- | --- | --- |
| `preferred_image_source` | Lolicon | 也可选 Pixiv |
| `pixiv_refresh_token` | 未设置 | Pixiv 刷新令牌。留空时仍可用 Lolicon 及 Pixiv 公开作品/榜单 |
| `network_proxy` | 关闭（`false`） | 布尔开关。关闭时完全直连，忽略已保存的代理地址和系统环境变量 |
| `network_proxy_url` | 开启时必填 | HTTP、SOCKS5 或 SOCKS5H 代理，须含主机与端口；开启但留空时启动报错 |
| `network_proxy_mode` | 全部走代理 | 可选「Lolicon API 不走代理」，仅元数据直连 |
| `lolicon_image_proxy_origins` | 空列表 | 最多五个 HTTP(S) 图片反代源地址，按顺序尝试 |
| `request_timeout` | 30 | 单次查询或单图下载的超时秒数，5–120。反代重试共享单图时限 |
| `max_image_mb` | 10 | 单图软上限，单位 MiB，范围 0–25。0 关闭软上限，仍受 128 MiB 下载保护和 Core 配额限制 |
| `rate_limit_seconds` | 3 | 同一平台用户的指令冷却秒数，0–60，0 关闭 |
| `global_safety_terms` | 空列表 | 每项一个屏蔽词，规范化后最多 64 字符 |
| `keyword_match_mode` | 宽松 | 完整匹配关键词、标签及译名。严格模式额外检查查询和标题子串 |
| `global_blacklisted_illust_ids` | 空列表 | 每项一个正整数 PID，覆盖全部页 |
| `show_artwork_info` | 开启 | 显示标题、PID 和适用的页码 |

### Agent 工具

榜单支持日榜、周榜、月榜、新人榜、原创榜、男性向榜和女性向榜，可用 `date` 指定日期（`YYYY-MM-DD`）。

- `get_pixiv_image`（写）：直接发图，支持 `auto` / `search` / `recommended` / `ranking` / `author`（含 `seed_artwork` 同作品其他页优先）/ `related` / `artwork`（含 `targets` 多目标），画幅与像素筛选，`send_mode`（`single` / `forward` / `auto`），默认逐张直发。只有请求张数全部确认且没有部分失败才调用 `Terminate()` 请求结束本轮。需要继续文字回复时设置 `continue_reply=true`。同批还有未请求结束的工具或待补输入时，Agent 仍会继续。`sent` 仅列已确认的图片，`uncertain` 表示状态未知，不自动重发。
- `get_pixiv_artworks`（读）：只读查询公开作品候选、单件详情（`artwork_id`，不接受 `targets`）和本会话最近一次发图（`mode=recent`），支持 `include_stats` 匿名补查点赞/收藏/浏览和有界 `cursor` 翻页。
- `get_pixiv_users`（读）：按名称或 ID 查公开画师身份。作品和画师搜索续页时只传 `cursor`，沿用原查询和数量。游标绑定会话、用户和工具，十分钟内可用一次，最多保留 128 个。
- `get_pixiv_context`（读）：查当前会话生效上限、画质、安全开关与可用图源/模式。

### 代理和图片传输

- 默认关闭代理完全直连，忽略已保存的地址和环境代理。打开「启用出站代理」后填写例如 `http://127.0.0.1:10808` 或 `socks5h://127.0.0.1:10808`。开启但留空会明确报错；代理失败不会自动直连。
- 图片反代仅替换 Lolicon 返回的指定图片主机。反代失败后尝试原图地址，出口仍按出站代理模式选择。Pixiv 登录和 API 不经过图片反代。
- 修改令牌或代理后重载插件。OneBot 11 支持合并转发。官方 QQ 等不支持合并的会话改为逐张发送。提交后超时或部分成功时停止后续发送，不自动重发。
