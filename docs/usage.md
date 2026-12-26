# 指令与配置

## 指令

| 示例 | 说明 |
| --- | --- |
| `/p`、`/p 3` | 随机一张或三张（`1..9999` 识别为张数） |
| `/p 初音 白裙 2` | 同时匹配两个关键词，取两张。末尾独立数字为数量，关键词合计最多 48 字符 |
| `/p 152606185`、`/p 152606185 p2` | 自动识别 `>= 10000` 的 PID 或 Pixiv 作品分享链接（自动忽略 `?query`/`#fragment`）；页码兼容 `2`、`p2`、`2p`、`第2页` |
| `/p 榜`、`/p 周榜 3`、`/p 榜 原创 2026-01-01 3` | 榜单入口，`/p 榜` 默认日榜 1 张；支持日/周/月/新人/原创/男性向/女性向和可选日期 |
| `/p https://www.pixiv.net/users/12345 3` | 直接贴画师主页链接取该画师作品 |
| `/pa 12345 3`、`/pa 望月けい` | 传画师 ID/链接或作品链接直接取图；传画师名返回匹配列表及可复制指令 |
| `/ps 152606185 3` | 按作品 ID 或链接查找 Pixiv 关联推荐 |
| `/pt 日榜 3` | 强制按关键词搜索，不做 PID/链接/榜单识别 |

未配置 `pixiv_refresh_token` 时：
- 随机与搜图走 Lolicon（最多 3 个并列关键词）；
- 指定作品和全年龄榜单自动降级走 Pixiv 公开 Web 接口；
- R18、Pixiv 搜图、推荐、画师和关联推荐需配置 Token。

收到候选后只在同源补取。搜索或推荐会打乱候选，Pixiv 关键词搜索有约三分之一的机会优先使用下一页。一次请求最多处理三批、尝试下载 20 个不同作品，单批内和补取时按 PID 去重。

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
| `auto_downgrade_original` | 开启 | 所选画质为原图且文件超过大小上限时，自动改用大图重试一次 |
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
| `image_price` | 20 | 每张图片的价格，0 免费。仅在安装了钱包插件时生效 |
| `rate_limit_seconds` | 3 | 同一平台用户的指令冷却秒数，0–60，0 关闭 |
| `global_safety_terms` | 空列表 | 每项一个屏蔽词，规范化后最多 64 字符 |
| `keyword_match_mode` | 宽松 | 完整匹配关键词、标签及译名。严格模式额外检查查询和标题子串 |
| `global_blacklisted_illust_ids` | 空列表 | 每项一个正整数 PID，覆盖全部页 |
| `show_artwork_info` | 开启 | 显示标题、PID 和适用的页码 |

### Agent 工具

- `get_pixiv_image`（写）：直接发图，支持 `auto` / `search` / `recommended` / `ranking` / `author`（含 `seed_artwork` 同作品其他页优先）/ `related` / `artwork`（含 `targets` 多目标），画幅与像素筛选，`send_mode`（`single` / `forward` / `auto`），发图成功后调用 `Terminate()` 结束本轮。
- `get_pixiv_artworks`（读）：只读查询公开作品候选、详情和本会话最近一次发图（`mode=recent`），支持 `include_stats` 匿名补查点赞/收藏/浏览和有界 `cursor` 翻页。
- `get_pixiv_users`（读）：按名称或 ID 查公开画师身份。
- `get_pixiv_context`（读）：查当前会话生效上限、画质、安全开关与可用图源/模式。

### 代理和图片传输

- 默认关闭代理完全直连，忽略已保存的地址和环境代理。打开「启用出站代理」后填写例如 `http://127.0.0.1:10808` 或 `socks5h://127.0.0.1:10808`。开启但留空会明确报错；代理失败不会自动直连。
- 图片反代仅替换 Lolicon 返回的指定图片主机。反代失败后尝试原图地址，出口仍按出站代理模式选择。Pixiv 登录和 API 不经过图片反代。
- 修改令牌或代理后重载插件。适配器明确声明不支持合并时改为逐张发送。提交后超时或部分成功时停止后续发送，不自动重发。
