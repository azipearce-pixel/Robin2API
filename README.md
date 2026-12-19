# Robin2API · Render 定制版

这是基于上游 Robin2API v1.2.4 的 Render 部署定制版。项目保留 Go 原生网关、Google Gemini 多账号池、OpenAI / Responses / Anthropic / MCP 兼容接口、模型目录同步、账号调度与配额探测，并保留本仓库的 Docker、Render Blueprint 和持久化磁盘配置。

> **重要安全说明**：本定制版按要求取消了管理员密码，网页控制台及其管理接口无需登录即可访问。任何能访问你的 Render 服务网址的人，都可能管理 Google 账号池、修改配置、查看日志、签发或撤销 API Key。不要把服务网址公开或分享给不可信的人。客户端 API Key 只保护 `/v1` 与 `/mcp` 等客户端接口，不保护网页控制台。

> **Render 免费实例限制**：Render Free Web Service 在连续 15 分钟没有入站请求后会休眠，并非固定每 15 分钟主动重启。免费实例没有可挂载的持久化磁盘，休眠或实例替换后，容器文件系统中的账号令牌、配置、用量统计和模型缓存可能丢失。环境变量及 Secret Files 配置由 Render 保存，但它们不能替代账号数据库的持久化。当前 `render.yaml` 继续沿用原项目的付费实例与 `/var/data` 持久化磁盘设置，以免覆盖你已有的数据盘配置。

## 版本与上游更新

- 当前代码基于上游 **v1.2.4**。
- 远程模型目录：启动后自动同步、每 6 小时自动同步，也可在控制台点击「同步模型」。
- 模型目录回退：远程 `models.json` → 本地 `models_cache.json` → 内置默认目录。远程请求失败或目录校验不通过时，继续使用当前可用目录，不中断服务。
- 可通过 `ROBIN_MODELS_URL` 覆盖远程模型目录 URL。
- 模型名称跟随上游：`gemini-helium`（旧名 `gemini-hydrogen` 仍作为别名）、`gemini-neon`（Pro）、`gemini-carbon`（Ultra），以及 `gemini-auto`、`gemini-flash-lite`。
- 更新检查在 GitHub API 受限或不可达时使用网页跳转兜底；检查失败会在控制台显示原因。
- 保留本 Render 分支原有的部署入口、容器用户与数据目录配置。
- 保留此前定制的模型推理强度设置：控制台可设置模型默认强度，SillyTavern 仍只显示基础模型名，不会因强度设置额外铺开一堆后缀模型。
- 同时保留旧 Render 分支已有的 Token 用量统计、多协议请求记录、流式收尾与结构化 JSON 容错、模型状态自愈、服务条款自动确认、上游错误分类等功能。
- 控制台中的排队等待时间和正文静默收尾时间继续以“秒”显示，保存时会自动换算为程序使用的毫秒值。

## Render 部署

1. 将 ZIP 解压后，把项目文件上传到你自己的 GitHub 仓库（建议在原项目仓库上更新，而不是新建空仓库）。
2. 在 Render 中连接该仓库并使用仓库根目录的 `render.yaml` 部署。
3. 如果你已经有旧版 Render 服务和持久化磁盘，更新代码时不要删除或重建原来的 `/var/data` 磁盘；确认 `ROBIN_DATA_DIR=/var/data` 与磁盘挂载路径保持一致。
4. 首次部署完成后，直接打开服务网址即可进入控制台，不再需要设置或输入管理员密码。
5. 在 Render 的 Environment 或 Secret Files 中设置下面的客户端 API Key。设置后重新部署/重启服务使配置加载。

Render Blueprint 当前保留原分支的实例规格和持久化磁盘定义。若你主动改成 Free 规格，请先了解上面的文件系统限制；不要把 Free 实例误认为能永久保存账号池数据。

## 客户端 API Key：无需进入控制台签发

客户端 API Key 与管理员密码是两回事。本版本已经彻底取消管理员密码；`ROBIN_API_KEY` 是 SillyTavern、OpenAI 兼容客户端使用的 Bearer Key。

任选一种方式配置：

### 方式 A：Render Environment 环境变量

在 Render 服务的 Environment 页面新增：

| Key | Value |
| --- | --- |
| `ROBIN_API_KEY` | 你自己生成的随机密钥，至少 16 个字符，建议 32 字符以上 |

示例（请自行替换成独有随机值，不要照抄）：

```text
ROBIN_API_KEY=替换成你自己的高强度随机字符串
```

### 方式 B：Render Secret File

1. 在 Render 服务的 Secret Files 中新增文件，例如文件名 `robin_api_key`，内容只写你的随机 API Key。
2. 在 Environment 中新增：

```text
ROBIN_API_KEY_FILE=/etc/secrets/robin_api_key
```

程序优先读取 `ROBIN_API_KEY`；该变量为空时，才读取 `ROBIN_API_KEY_FILE` 指向的文件。文件内容会自动去除首尾空白。

配置的 Key 不会以明文回传到控制台；控制台的「API 密钥」页只显示前缀和“由 Render 环境变量 / Secret File 管理”。该密钥不可在控制台内修改或删除，需要回到 Render 修改配置。

也可以保留控制台中签发的其他 `vk-...` 密钥；但如果只使用环境变量配置的 Key，就不需要在控制台点击“签发新密钥”。

## OAuth 回调 URL：通过环境变量或 Secret File 自动导入

本功能用于把 Google 授权完成后浏览器地址栏里的**完整回调 URL**交给服务启动时自动导入。它不是 Google 账号的长期登录凭据，而是带有一次性 `code` 和 `state` 的短时回调数据。

### 方式 A：环境变量

授权流程：

1. 先配置并保持 `ROBIN_API_KEY` 稳定（或者设置独立的 `ROBIN_OAUTH_STATE_SECRET`，见下文）。
2. 打开 Robin2API 控制台 → 账号管理 → 添加账号 → 生成 Google 授权链接。
3. 打开授权链接并完成 Google 登录、授权。
4. Google 页面跳转到 `http://127.0.0.1:18765/...` 后，浏览器可能显示“无法访问此网站”，这是手动回调模式的正常现象。复制浏览器地址栏里的**完整 URL**，必须保留 `code` 和 `state` 参数。
5. 在 Render Environment 中新增：

```text
ROBIN_OAUTH_CALLBACK_URL=粘贴完整的Google回调URL
```

6. 保存配置并触发部署/重启。服务启动后会尝试自动完成令牌交换并将账号写入账号池。成功后查看控制台的账号管理页确认账号已经导入。
7. **确认导入成功后，立即删除 `ROBIN_OAUTH_CALLBACK_URL` 并再次保存/部署。** 回调中的授权码只能使用一次且会过期，不能长期保留给下一次启动重复使用。

### 方式 B：Render Secret File

1. 在 Secret Files 新增文件，例如 `google_oauth_callback.txt`，文件内容只写完整回调 URL。
2. 在 Environment 新增：

```text
ROBIN_OAUTH_CALLBACK_FILE=/etc/secrets/google_oauth_callback.txt
```

3. 保存并部署。成功导入后，删除 Secret File（或清空文件内容并重新部署），避免重复尝试已经消费的授权码。

如果同时设置了 `ROBIN_OAUTH_CALLBACK_URL` 和 `ROBIN_OAUTH_CALLBACK_FILE`，程序优先使用环境变量中的 URL。

### OAuth state 加密密钥

为了让服务重启后仍能从回调 URL 恢复 PKCE 校验信息，生成授权链接时会把必要的短时信息加密放入 OAuth `state`。加密密钥按以下优先级读取：

1. `ROBIN_OAUTH_STATE_SECRET`；
2. `ROBIN_OAUTH_STATE_SECRET_FILE` 指向的 Secret File；
3. 如果前两者没有配置，则使用 `ROBIN_API_KEY` / `ROBIN_API_KEY_FILE` 中的 API Key。

独立配置示例：

```text
ROBIN_OAUTH_STATE_SECRET=另一条独立的高强度随机字符串
```

或者建立 Secret File 并配置：

```text
ROBIN_OAUTH_STATE_SECRET_FILE=/etc/secrets/robin_oauth_state_secret
```

**生成授权链接之前就要配置好并保持该密钥不变，直到回调导入成功。** 如果在授权链接生成后更换了 API Key 或 OAuth state secret，旧回调就无法解密恢复。密钥至少 16 个字符，建议使用 32 字符以上的随机值。授权回调本身有时间限制；不要把它当成可长期存放的 Google Refresh Token。

> 如果你在原来的运行实例中刚生成授权链接、尚未重启，也可以直接把回调 URL 粘贴到网页授权弹窗的输入框中完成授权；环境变量 / Secret File 方案主要用于需要在重启后自动导入的情况。

## SillyTavern / OpenAI 兼容客户端配置

- **API 类型**：OpenAI 兼容
- **源站 / 自定义端点**：`https://你的Render服务域名.onrender.com/v1`
- **API Key**：填写 `ROBIN_API_KEY` 配置的同一串密钥
- **模型**：先调用 `/v1/models`，选择账号池与订阅等级实际可用的模型

示例：

```bash
curl https://你的Render服务域名.onrender.com/v1/models \
  -H "Authorization: Bearer 你的ROBIN_API_KEY"

curl https://你的Render服务域名.onrender.com/v1/chat/completions \
  -H "Authorization: Bearer 你的ROBIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"gemini-neon","messages":[{"role":"user","content":"你好"}]}'
```

客户端 Key 不应写进网页分享链接、公开仓库或截图。若怀疑泄露，请立即在 Render 修改 `ROBIN_API_KEY`，并同步更新 SillyTavern 的 API Key。

## 主要环境变量

| 变量名 | 用途 | 优先级 / 说明 |
| --- | --- | --- |
| `ROBIN_API_KEY` | 客户端 Bearer API Key | 优先于 `ROBIN_API_KEY_FILE` |
| `ROBIN_API_KEY_FILE` | API Key Secret File 路径 | 环境变量未设置时读取 |
| `ROBIN_OAUTH_CALLBACK_URL` | Google OAuth 完整回调 URL | 优先于回调文件；一次性、短时 |
| `ROBIN_OAUTH_CALLBACK_FILE` | 回调 URL Secret File 路径 | 环境变量 URL 未设置时读取 |
| `ROBIN_OAUTH_STATE_SECRET` | OAuth state 加密密钥 | 优先于 state secret 文件 |
| `ROBIN_OAUTH_STATE_SECRET_FILE` | OAuth state Secret File 路径 | 未配置独立密钥时默认回退到 API Key |
| `ROBIN_MODELS_URL` | 远程模型目录 URL | 默认上游仓库 `models.json` |
| `ROBIN_DATA_DIR` | 数据目录 | Render Blueprint 默认为 `/var/data` |
| `ROBIN_HOST` | 监听地址 | Render 容器默认为 `0.0.0.0` |
| `ROBIN_PORT` / `PORT` | 监听端口 | Render 注入 `PORT`，优先使用它 |
| `ROBIN_OAUTH_CLIENT_ID` | 自定义 OAuth Client ID | 可选 |
| `ROBIN_OAUTH_CLIENT_SECRET` | 自定义 OAuth Client Secret | 可选 |
| `HTTPS_PROXY` / `HTTP_PROXY` / `ALL_PROXY` | 出站代理 | 可选 |

## 安全与持久化说明

- 管理员密码、首次设置密码、登录密码和修改密码功能已从此 Render 定制版移除。
- 控制台公开访问意味着控制台不是安全边界。不要把服务域名分享给其他人；如需多人或公网访问，应在 Render 前面增加 Cloudflare Access 等独立访问控制层。
- API Key 只鉴权客户端 API，不会锁住管理控制台。
- 环境变量与 Secret Files 会随 Render 服务配置保留；它们只能保存你显式写入的配置值，不会自动保存 OAuth 账号的 access token / refresh token。
- 想跨休眠、重启和部署保留账号池、设置、模型缓存及用量数据，需要可用的持久化磁盘或外部持久化存储。Render Free 不提供持久化磁盘，因此不能仅靠本补丁保证 Free 服务的 Google 账号池长期保存。

## 免责声明

本项目仅供个人学习与技术研究。请遵守 Google 及相关服务的条款、当地法律法规与个人账号使用限制。本项目与 Google LLC、OpenAI、Anthropic 或其他上游服务商无任何隶属、合作、授权或背书关系。使用非官方客户端或网关可能带来账号限制、配额变化或其他风险；使用者应自行评估并承担使用后果。
