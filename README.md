# Robin2API · Render 云端部署版

本项目基于 [VVVVVVVILK/Robin2API](https://github.com/VVVVVVVILK/Robin2API)，增加 Render Docker 部署配置。目标是让 SillyTavern 直接连接云端 Gemini 网关：**日常使用时不需要在自己的电脑上常驻 Robin2API、浏览器后台或本地 VPN。**

> 本项目与 Google、OpenAI、Anthropic 等上游平台没有官方关联。请自行阅读并遵守 Robin2API 原项目的许可证、免责声明及上游服务条款。仅将自己的账号用于个人用途，不要公开分享账号池或 API 密钥。

## 部署结构

- 你的电脑：运行 SillyTavern，只需访问 Render 提供的 HTTPS 地址。
- Render：运行 Robin2API，负责 Google OAuth 账号管理、账号池调度和 Gemini 请求。
- Google：由 Render 服务直接发起出站连接。默认不依赖你电脑的代理或 VPN。

**注意：** 云端直连是否成功取决于 Render 机房到 Google 服务的网络连通性和账号权限。部署在 Render 并不等于保证所有地区、所有账号都一定能访问。如果 Render 到 Google 的连接失败，需要检查服务日志、换一个 Render 区域，或在 Render 环境变量中配置一个云端可访问的出站代理；不需要把你电脑上的本地代理地址填进去。

## 一、Fork 项目并添加部署文件

1. 打开原项目：<https://github.com/VVVVVVVILK/Robin2API>。
2. 点击右上角 **Fork**，将项目 Fork 到自己的 GitHub 账号。
3. 下载本部署包并解压。
4. 将部署包中的以下文件放到 Fork 仓库的**根目录**：
   - `Dockerfile`
   - `docker-entrypoint.sh`
   - `render.yaml`
   - `.dockerignore`
   - `README.md`（用本文件替换原 README，或自行合并说明）
5. 提交并推送到 GitHub。不要把自己的账号令牌、`data/`、`config.json` 或其他密钥文件提交到仓库。

## 二、在 Render 创建服务

1. 登录 <https://dashboard.render.com/>。
2. 点击 **New → Blueprint**。
3. 连接 GitHub，并选择刚刚 Fork 的仓库。
4. Render 会读取仓库根目录的 `render.yaml`。在首次 Blueprint 创建流程中，Render 会要求你填写 `ROBIN_ADMIN_PASSWORD`。请在这里设置一个至少 6 位的强密码；该值只填写在 Render，不要写进 GitHub 文件。
5. 确认服务配置后点击部署，等待第一次构建和部署完成。第一次构建需要编译 Go 程序，耗时会比之后的重部署稍长。

当前 `render.yaml` 默认使用：

| 项目 | 配置 |
| --- | --- |
| 服务类型 | Docker Web Service |
| Render 区域 | Oregon, USA |
| 计算方案 | 0.5 CPU / 512 MB（付费实例） |
| 持久化磁盘 | 1 GB，挂载到 `/var/data` |
| 健康检查 | `/healthz` |
| 数据目录 | `/var/data` |

默认选择 0.5 CPU / 512 MB 付费实例 + 持久化磁盘，是为了让 OAuth 账号、API 密钥和管理设置在服务重启、休眠/唤醒及重新部署后继续保留。Render 当前公开价格中，0.5 CPU / 512 MB 计算实例为每月约 US$7，磁盘为每 GB 每月约 US$0.25；实际账单以 Render Dashboard 的价格和计费页面为准。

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

## 七、关于免费方案和数据保存

**不建议将免费实例用于长期账号池。** Render 免费 Web Service 会在一段时间没有入站请求后休眠，而且免费服务没有持久化磁盘；休眠、重启或重新部署时，写入本地文件的数据会丢失。Robin2API 的账号令牌、管理设置和 API Key 保存在数据目录，因此免费实例可能导致账号池被清空，需要重新授权。

如果只是想短暂试运行，可以在 `render.yaml` 中把 `plan: 0.5c-512mb` 改成 `plan: free`，并删除整个 `disk:` 配置块。但这只适合测试，不适合保存长期 OAuth 账号。

## 八、可选网络配置

默认情况下不需要配置代理，服务会从 Render 服务器直接访问上游。

只有当 Render 出站网络无法连接 Google 时，才考虑在 Render 服务的 **Environment** 页面添加：

| 环境变量 | 用途 |
| --- | --- |
| `ROBIN_PROXY` | Robin2API 专用出站代理，例如 `http://用户名:密码@代理主机:端口` 或 `socks5://代理主机:端口` |
| `ROBIN_OAUTH_CLIENT_ID` | 可选：自定义 Google OAuth Client ID |
| `ROBIN_OAUTH_CLIENT_SECRET` | 可选：与自定义 Client ID 配套的 OAuth Client Secret |
| `ROBIN_ADMIN_PASSWORD` | 管理后台登录密码；首次 Blueprint 部署时填写，至少 6 位 |

添加或修改环境变量后，按 Render 提示重新部署。代理地址必须是 Render 云端能够访问的地址；`127.0.0.1`、`localhost` 或你电脑的局域网地址都不是可用的云端代理地址。

## 九、常见问题

**管理后台打不开**

先检查 Render Deploys 页面是否显示 Live，再访问根地址或 `/healthz`。刚唤醒的免费服务可能需要等待启动；本部署默认使用付费计算方案，不会使用免费实例的自动休眠模式。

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
- `ROBIN_ADMIN_PASSWORD` 是管理后台密码；SillyTavern 使用的 `vk-...` API Key 需要登录后台后单独创建。
- 管理后台和 API 都会通过公网访问，请设置强管理员密码，并只把 API Key 配置在自己的客户端。
- 不要将管理后台或账号池公开给陌生人使用。
- 本部署包只增加 Docker / Render 部署层，不改变 Robin2API 上游接口协议与核心账号调度逻辑。有关功能边界和合规要求，请同时阅读原项目 README 与 LICENSE。
