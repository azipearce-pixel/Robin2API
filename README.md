# Robin2API · Render Free 云端部署版（上游 v1.2.4 + 授权恢复）

本项目基于 [VVVVVVVILK/Robin2API](https://github.com/VVVVVVVILK/Robin2API)，增加 Render Docker 部署配置、Free 免费实例授权恢复和部署环境 API Key。目标是让 SillyTavern 直接连接云端 Gemini 网关：**日常使用时不需要在自己的电脑上常驻 Robin2API、浏览器后台或本地 VPN。**

> 本项目与 Google、OpenAI、Anthropic 等上游平台没有官方关联。请自行阅读并遵守 Robin2API 原项目的许可证、免责声明及上游服务条款。仅将自己的账号用于个人用途，不要公开分享账号池或 API 密钥。

## 已同步的上游 v1.2.1–v1.2.4 功能

本部署版同步上游 v1.2.1 至 v1.2.4 的更新，同时保留本 Render Fork 的 Docker 部署、Token 用量统计和 SillyTavern 模型档位使用方式。主要功能包括：

- **思考档位全链路控制**：支持 `none / low / medium / high`；可在控制台按模型设置默认档位，SillyTavern 的 `/v1/models` 只显示基础模型，选择基础模型时自动使用控制台设置，不会额外生成后缀模型选项。仍支持手动使用模型名 `@档位`（兼容 `-low/-medium/-high/-off/-none`）或请求体显式参数临时覆盖，并按优先级解析。`gemini-auto` 等不支持思考档位的模型会自动忽略该设置。
- **Token 用量统计**：统计 OpenAI、Responses、Anthropic 和 MCP 协议的请求及输入、输出、缓存 Token，按日与模型聚合，保留近 30 天数据和最近调用流水；后台提供查看与清空功能。
- **模型状态自愈（v1.2.1）**：模型路由严格以上游已确认套餐等级为依据；调用错误只记录最近诊断错误，不会把模型永久标记为 `rejected` 或隐藏。启动时自动清理旧数据中残留的 `rejected` 标记，恢复成功后清空历史诊断错误。
- **服务条款自动确认（v1.2.1）**：账号尚未确认主服务条款并触发 gRPC 9 / HTTP 412 前置条件拒绝时，自动确认一次并立即重试。
- **上游错误中文诊断（v1.2.1）**：区分地区不支持、登录凭据失效、额度耗尽、网络/代理不可达及上游暂时不可用等情况，并给出更明确的处理方向。
- **后台更新检查（v1.2.1）**：启动后静默检查一次，之后每 6 小时复查；控制台更新缓存为空或过期时自动触发检查，并对同一版本每个会话自动弹出一次更新详情。
- **模型请求与会话清理（v1.2.2）**：普通对话按请求执行所选模型和思考档位，不再被临时会话强制降级；非续聊会话回合结束后异步清理，续聊前缀缓存会话正常保留。
- **流式收尾增强（v1.2.3）**：忽略重复/心跳帧对空闲计时的干扰；根据自然收尾、半句及未闭合代码块、think、JSON 等结构采用分级静默宽限。未闭合的酒馆结构标签不会被提前截断；被截断会话不会污染续聊游标和前缀缓存，宽限时间可在控制台调整。
- **结构化 JSON 容错（v1.2.3）**：可处理 JSON 外围说明文字、多个代码块、思考草稿混入、字符串内原始换行及尾随逗号；修复后仍严格校验 Schema。
- **协议与错误报告补齐（v1.2.3）**：账号池繁忙、排队、空回复等错误提供明确中文原因；流式错误带 `code/type`；Anthropic `/v1/messages` 支持结构化输出。
- **keepalive 竞态修复（v1.2.3）**：修复流式连接心跳启动与停止过程中的并发竞态。
- **远程模型目录热同步（v1.2.4）**：启动时、每 6 小时以及控制台手动触发时拉取远程 `models.json`；远程目录失败时依次使用本地缓存和内置目录，校验失败不影响当前服务。可用 `ROBIN_MODELS_URL` 覆写地址。
- **上游模型名称更新（v1.2.4）**：使用 `gemini-helium`、`gemini-neon`、`gemini-carbon`、`gemini-auto` 和 `gemini-flash-lite`，并保留 `gemini-hydrogen` 旧名称兼容。
- **更新检查兜底（v1.2.4）**：GitHub API 不可用或限流时使用网页跳转通道，并在控制台显示检查失败原因。
- **免费实例 OAuth 授权恢复**：账号管理页可导出 `robin_accounts.json`。该文件只保存 Google Refresh Token、账号信息及必要的 OAuth 客户端配置，不保存短期 Access Token。Render Free 重启后会从 Secret File 自动恢复账号，再由原有刷新机制获取新的 Access Token。
- **部署环境自定义 API Key**：可用 `ROBIN_API_KEY` 或 `ROBIN_API_KEY_FILE` 预先设置 SillyTavern 使用的 API Key，无需在每次重启后进入控制台重新签发。
- **旧版数据兼容**：沿用 `state.json` 持久化数据，并兼容旧版状态文件。

Render Free 没有持久化磁盘，`/var/data/state.json` 会在休眠、重启和重新部署时丢失。请按下文步骤把 `robin_accounts.json` 保存到 Render Secret Files；账号授权可在重启后恢复，但其他本地控制台设置仍可能恢复为默认值。首次启动时的账号套餐探测会在后台进行。

## 部署结构

- 你的电脑：运行 SillyTavern，只需访问 Render 提供的 HTTPS 地址。
- Render：运行 Robin2API，负责 Google OAuth 账号管理、账号池调度和 Gemini 请求。
- Google：由 Render 服务直接发起出站连接。默认不依赖你电脑的代理或 VPN。

**注意：** 云端直连是否成功取决于 Render 机房到 Google 服务的网络连通性和账号权限。部署在 Render 并不等于保证所有地区、所有账号都一定能访问。如果 Render 到 Google 的连接失败，需要检查服务日志、换一个 Render 区域，或在 Render 环境变量中配置一个云端可访问的出站代理；不需要把你电脑上的本地代理地址填进去。

## 一、更新 GitHub Fork 仓库

如果你已经部署了自己的 Robin2API Render Fork：

1. 打开你自己的 GitHub Fork 仓库。
2. 下载本更新包并解压，进入其中的 `Robin2API-main/` 目录。
3. 将该目录内的**全部文件和文件夹**覆盖/更新到 GitHub 仓库根目录（不要把 `Robin2API-main` 这一层目录再套进去）。其中包括上游 v1.2.4 的 Go 源码、Web 管理后台、Android 客户端，以及 `Dockerfile`、`docker-entrypoint.sh`、`render.yaml`、`.dockerignore` 等 Render 部署文件。

**特别注意：** 本版包含 `internal/gateway/render_config.go` 的替换文件。你的旧 GitHub 仓库可能保留了早期未完成的回调 URL 自动导入代码；必须用本包中的同路径文件覆盖旧文件，否则 Go 编译仍会出现 `StateSecret`、`OAuthStateSecret`、`callbackMu` 等未定义错误。
4. 提交并推送到 GitHub，Render 检测到提交后会按 `render.yaml` 自动重新构建和部署。

如果你还没有 Fork，可先 Fork 原项目 <https://github.com/VVVVVVVILK/Robin2API>，再按以上步骤将更新包中的全部内容放到仓库根目录。

**如果你正在从旧版迁移，先保留原服务的现有套餐和持久化磁盘，直到你登录新版并成功导出 `robin_accounts.json`。** 本更新包不包含你的运行数据；请勿在导出授权恢复文件之前删除磁盘、切换 Free 或清空 `/var/data`。不要把账号令牌、`data/`、`config.json` 或其他密钥文件提交到 GitHub。

## 二、在 Render 创建服务

1. 登录 <https://dashboard.render.com/>。
2. 点击 **New → Blueprint**。
3. 连接 GitHub，并选择刚刚 Fork 的仓库。
4. Render 会读取仓库根目录的 `render.yaml`。首次 Blueprint 创建时，请设置 `ROBIN_ADMIN_PASSWORD`（至少 6 位）和 `ROBIN_API_KEY`（至少 16 个字符）。两者只填写在 Render，不要写进 GitHub。
5. 确认服务配置后点击部署，等待第一次构建和部署完成。第一次构建需要编译 Go 程序，耗时会比之后的重部署稍长。

当前 `render.yaml` 默认使用：

| 项目 | 配置 |
| --- | --- |
| 服务类型 | Docker Web Service |
| Render 区域 | Oregon, USA |
| 计算方案 | Free 免费实例 |
| 持久化磁盘 | 不使用（Free 不支持） |
| 健康检查 | `/healthz` |
| 数据目录 | `/var/data`（临时文件系统） |
| 授权恢复文件 | `/etc/secrets/robin_accounts.json` |

Render Free Web Service 在连续 15 分钟没有入站请求后会休眠，下一次访问时唤醒；本地文件在休眠、重启或重新部署时会丢失。因此本版本不依赖本地 `state.json` 保存长期账号授权，而是从 Secret File 恢复 Refresh Token。
如果希望选择其他地区，请在首次部署前编辑 `render.yaml` 的 `region`。Render 服务创建后不能直接切换地区，通常需要新建服务并迁移数据。

## 三、打开管理后台

管理员密码已在创建 Render Blueprint 时通过 `ROBIN_ADMIN_PASSWORD` 设置，不需要等部署完成后再初始化。

在 Render 服务页面找到 **URL**，例如：

`https://你的服务名.onrender.com`

打开根地址，使用部署时填写的 `ROBIN_ADMIN_PASSWORD` 登录管理后台。建议使用独立、长度较长的密码，不要与 GitHub、Google 或其他网站共用。

**重要：** Robin2API 启动时会读取 `ROBIN_ADMIN_PASSWORD` 并写入管理密码。如果以后要更换管理员密码，请在 Render 的 Environment 页面修改这个变量并重新部署；否则下次重启时，环境变量中的旧值会再次覆盖后台修改的密码。

健康检查地址为：

`https://你的服务名.onrender.com/healthz`

正常时应返回状态为 `ok` 的 JSON 信息。

## 四、在云端添加 Google 账号

1. 登录 Robin2API 管理后台，打开「账号管理」。
2. 点击添加账号 / Google OAuth 授权，生成授权链接。
3. 在浏览器中打开授权链接，并登录你准备使用的 Google 账号。
4. Google 授权完成后，会跳转到类似 `http://127.0.0.1:18765/?code=...&state=...` 的本地回环地址。由于这个地址是 OAuth 手动回调流程的一部分，浏览器可能显示网页无法打开；**这时不要重新授权，直接复制浏览器地址栏中的完整 URL**。
5. 返回 Render 上的 Robin2API 管理后台，把完整回调 URL 粘贴到授权窗口并提交。
6. 等待账号添加成功。需要多个账号时，逐个重复以上流程。

授权窗口有有效期。若显示授权已过期，重新生成授权链接再操作。复制回调时必须包含完整的 `code` 和 `state` 参数，不要只复制其中一段。

## 五、创建 SillyTavern 使用的 API 密钥

1. 在管理后台打开「API 密钥」。
2. 创建一枚新的 API Key。
3. 立即复制并妥善保存完整密钥（通常以 `vk-` 开头）。不要公开发布，也不要放进公开 GitHub 仓库。

该 API Key 是 SillyTavern 连接此网关的凭据，与 Google OAuth 登录账号密码不同。

## 六、连接 SillyTavern

在 SillyTavern 中选择 OpenAI 兼容的 Chat Completion / 自定义端点，并填写：

| 配置项 | 填写内容 |
| --- | --- |
| API 类型 | OpenAI 兼容 / Chat Completion |
| 自定义端点 | `https://你的服务名.onrender.com/v1` |
| API Key | 上一步创建的 `vk-...` 密钥 |
| 模型 | 刷新模型列表后选择账号池实际提供的模型 |

如果 SillyTavern 的界面将 Base URL 与 `/chat/completions` 分开配置，Base URL 仍填写到 `/v1`，不要重复追加 `/chat/completions`。

## 七、Render Free：设置 OAuth 授权自动恢复

**回调 URL 不能重复授权。** Google 返回的 `code` 是一次性授权码，不是长期凭据。真正需要保存的是账号的 `Refresh Token`。本版本通过控制台导出恢复文件，再由 Render Secret Files 在每次容器启动时提供给程序。

### 首次授权和导出

1. 首次部署后，打开管理后台，完成 Google OAuth 授权并添加账号。
2. 进入「账号管理」，点击 **导出授权恢复文件**。
3. 浏览器会下载 `robin_accounts.json`。该文件含有 Google Refresh Token 和可能的 OAuth Client Secret，必须像密码一样保管；不要上传到 GitHub、网盘公开链接或发给他人。

### 上传到 Render Secret Files

1. 打开 Render Dashboard → 你的 Web Service → **Environment**。
2. 找到 **Secret Files**，点击 **Add Secret File**。
3. 文件名填写 `robin_accounts.json`，文件内容粘贴刚下载的 JSON 全文。
4. 保存。Blueprint 已将 `ROBIN_ACCOUNTS_FILE` 默认设置为 `/etc/secrets/robin_accounts.json`，通常不需要再改路径。
5. 重新部署服务。启动日志应显示从 `/etc/secrets/robin_accounts.json` 恢复的账号数量。

以后添加或重新授权 Google 账号后，请重新导出 `robin_accounts.json`，并用新文件替换 Render Secret File，再部署一次。若在控制台删除了账号，也要重新导出并替换 Secret File；否则旧备份会在下次重启时把该账号重新导入。若 Refresh Token 被 Google 撤销或失效，仍需重新授权并更新备份文件。

### 用环境变量代替 Secret File（可选）

也支持以下两种环境变量：

- `ROBIN_ACCOUNTS_JSON`：直接填写完整的恢复 JSON。
- `ROBIN_ACCOUNTS_B64`：填写恢复 JSON 的 Base64 编码内容，适合单行环境变量。Windows PowerShell 可用 `[Convert]::ToBase64String([IO.File]::ReadAllBytes("robin_accounts.json"))` 生成；Linux/macOS 可用 `base64 < robin_accounts.json | tr -d '\n'` 生成。

优先推荐 Secret File。若同时配置 Secret File 与环境变量，程序优先读取存在的 `ROBIN_ACCOUNTS_FILE` 文件；如果配置了路径但 Secret File 尚未上传，则会继续尝试 JSON / Base64 环境变量。

### 升级已有的付费 / 带磁盘服务

如果你当前已经有 Google 账号正在使用，**不要先删除持久化磁盘或立即切换 Free**。先把本更新包部署到现有服务，保持原套餐和磁盘不变；登录新版本控制台并导出 `robin_accounts.json`；把文件上传到 Secret Files。确认备份文件已保存后，再在 Render Dashboard 将服务切换为 Free，并移除付费磁盘。切换后本地 `state.json` 会消失，但启动时会从 Secret File 恢复 Google 账号。

注意：恢复文件只负责 Google 账号池及 OAuth 客户端凭据，不会恢复控制台的所有其他设置、日志、用量历史或本地创建的 API Key。免费部署建议同时配置 `ROBIN_ADMIN_PASSWORD` 和 `ROBIN_API_KEY`，这样控制台登录密码与 SillyTavern API Key 也能在重启后由环境变量重新初始化。
## 八、可选网络配置

默认情况下不需要配置代理，服务会从 Render 服务器直接访问上游。

只有当 Render 出站网络无法连接 Google 时，才考虑在 Render 服务的 **Environment** 页面添加：

| 环境变量 | 用途 |
| --- | --- |
| `ROBIN_PROXY` | Robin2API 专用出站代理，例如 `http://用户名:密码@代理主机:端口` 或 `socks5://代理主机:端口` |
| `ROBIN_OAUTH_CLIENT_ID` | 可选：自定义 Google OAuth Client ID |
| `ROBIN_OAUTH_CLIENT_SECRET` | 可选：与自定义 Client ID 配套的 OAuth Client Secret |
| `ROBIN_ADMIN_PASSWORD` | 管理后台登录密码；首次 Blueprint 部署时填写，至少 6 位 |
| `ROBIN_API_KEY` | 可选：自定义 SillyTavern 专属 API Key（至少 16 个字符）；设置后无需在控制台生成 |
| `ROBIN_API_KEY_FILE` | 可选：API Key Secret File 的文件路径；仅当 `ROBIN_API_KEY` 为空时读取，例如 `/etc/secrets/robin_api_key` |
| `ROBIN_ACCOUNTS_FILE` | Google 账号恢复 JSON 的 Secret File 路径；Blueprint 默认 `/etc/secrets/robin_accounts.json` |
| `ROBIN_ACCOUNTS_JSON` | 可选：直接从环境变量读取恢复 JSON |
| `ROBIN_ACCOUNTS_B64` | 可选：从 Base64 环境变量读取恢复 JSON |
| `ROBIN_MODELS_URL` | 可选：覆盖远程 `models.json` 地址 |

添加或修改环境变量后，按 Render 提示重新部署。代理地址必须是 Render 云端能够访问的地址；`127.0.0.1`、`localhost` 或你电脑的局域网地址都不是可用的云端代理地址。

## 九、常见问题

**管理后台打不开**

先检查 Render Deploys 页面是否显示 Live，再访问根地址或 `/healthz`。Free 实例休眠后首次请求可能需要等待约一分钟唤醒，这是 Render 的平台行为。若日志显示未找到恢复文件，请检查 Secret File 名称和 `ROBIN_ACCOUNTS_FILE` 路径。

**SillyTavern 返回 401 / 403**

确认 API Key 是在 Robin2API「API 密钥」页面创建的 `vk-...` 密钥，并确认没有被撤销。管理后台登录密码不能代替 API Key。

**模型列表为空**

确认已经成功添加并启用了 Google 账号；再到账号管理或模型页面刷新账号状态和模型目录。模型是否可用还取决于账号订阅、上游配额、地区及 Google 当时提供的服务。

**OAuth 授权失败**

重新生成授权链接，在同一个授权窗口内完成 Google 登录，并将浏览器最终地址栏中的完整回调 URL 粘贴回管理后台。不要使用过期授权链接，也不要只复制 `code`。

**Render 无法连接 Google**

查看 Render Logs 中的上游网络错误。可以先尝试在新建服务时选择其他可用区域；若仍不可达，再配置云端出站代理。更换区域需要新建服务，且应先备份数据。

## 重要安全提醒

- 不要把 Google OAuth 回调 URL、账号令牌、API Key、管理员密码提交到 GitHub 或发给他人。
- `ROBIN_ADMIN_PASSWORD` 是管理后台密码；它与 SillyTavern 使用的 API Key 完全不同。若设置 `ROBIN_API_KEY` 或 `ROBIN_API_KEY_FILE`，客户端直接使用其中的自定义密钥；否则仍可在控制台创建 `vk-...` 密钥。
- 管理后台和 API 都会通过公网访问，请设置强管理员密码，并只把 API Key 配置在自己的客户端。
- 如果使用 Free，控制台内创建的普通 API Key 会随临时文件系统一起丢失；请配置 `ROBIN_API_KEY` 或 `ROBIN_API_KEY_FILE`。账号恢复文件不会恢复管理员密码、API Key 或其他设置。
- 不要将管理后台或账号池公开给陌生人使用。
- 本部署包只增加 Docker / Render 部署层，不改变 Robin2API 上游接口协议与核心账号调度逻辑。有关功能边界和合规要求，请同时阅读原项目 README 与 LICENSE。
