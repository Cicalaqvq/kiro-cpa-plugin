[English](README.md) | 简体中文

# CLIProxyAPI Kiro 插件

基于 CLIProxyAPI 插件 ABI 构建的独立原生跨平台插件，用于将 CLIProxyAPI 连接到 Kiro 账号。

## 功能概览

本插件支持以下特性：

- 支持 AWS Builder ID、IAM Identity Center、API Key、Refresh Token 导入以及 CLIProxyAPI `external_idp` 导入；
- 使用每个账号的访问令牌自动发现对应的 Kiro Profile；
- 保持各个 Identity Center 注册信息相互隔离；
- 仅加载当前已认证账号实际可用的模型列表；
- 从每个模型的实时 Kiro Schema 动态推导推理强度级别与上游字段路径；
- 直接暴露不带 `kiro/` 前缀的上游模型 ID；
- 支持 OpenAI Chat Completions、OpenAI Responses 与 Anthropic Messages 三种协议；
- 支持流式输出、工具调用、令牌自动刷新、多账号轮询与故障转移；
- 转发客户端执行的函数工具，按 Kiro 上游限制裁剪描述长度，并忽略 Kiro 无法执行的服务端工具；
- 将 `system` 与 `developer` 指令精确保留一次为用户文本，以适配上游受特性开关限制的 `systemPrompt` 字段；
- 提供 `Kiro Usage` 订阅用量页面，支持单账号刷新与弹窗添加账号。

插件在 CLIProxyAPI 界面中显示为 `Kiro`，Provider ID 保持为 `kiro`，插件 ID、动态库文件名与 `plugins.configs` 配置键均为 `kiro-ha`。

## 运行要求

- CLIProxyAPI `7.2.151` 及以上版本，基于插件 SDK v7.2.151 与 RPC Schema 5 构建；推荐使用 `8.0.42` 及以上版本以获得完整的 `Retry-After` 冷却支持
- 预编译发布平台：Windows amd64、Linux amd64、Linux arm64
- 源码编译平台：macOS amd64 与 macOS arm64，需本机安装 Go 1.26 及可供 CGO 使用的 C 编译器
- 已通过任一支持方式准备好的 Kiro 账号

## 面向人类的安装指南

CLIProxyAPI 会先从 `<plugins.dir>/<os>/<arch>` 加载插件，再检查 `<plugins.dir>` 根目录，并以动态库文件名作为插件 ID。

### 安装前检查

1. 确认 CLIProxyAPI 版本不低于 `7.2.151`。
2. 检查 `<plugins.dir>` 目录下是否存在其他注册了 `kiro` Provider 的插件，例如 `kiro.dll`、`kiro.so` 或 `kiro.dylib`。如有，请先将其移出 `<plugins.dir>` 目录。两个注册相同 Provider 的动态库同时加载时，后加载的一方会静默覆盖前者。

### 第一步：停止 CLIProxyAPI 并备份

先停止正在运行的 CLIProxyAPI 进程。CPA 不会热重载运行期间被替换的动态库，且 Windows 会锁定正在加载的 `.dll` 文件。操作前请先备份 `config.yaml` 以及旧版插件文件。

### 第二步：下载并校验文件

前往 [GitHub Releases](https://github.com/Cicalaqvq/kiro-cpa-plugin/releases) 下载对应系统的压缩包与 `.sha256` 校验文件：

| 平台 | 发布压缩包 | 解压后的动态库 |
| --- | --- | --- |
| Windows amd64 | `kiro-ha-windows-amd64.zip` | `kiro-ha.dll` |
| Linux amd64 | `kiro-ha-linux-amd64.tar.gz` | `kiro-ha.so` |
| Linux arm64 | `kiro-ha-linux-arm64.tar.gz` | `kiro-ha.so` |
| macOS amd64 / arm64 | 从源码编译 | `kiro-ha.dylib` |

解压前建议校验文件哈希：

Linux：

```bash
sha256sum -c kiro-ha-linux-amd64.tar.gz.sha256
```

Windows PowerShell：

```powershell
Get-FileHash -Algorithm SHA256 .\kiro-ha-windows-amd64.zip
Get-Content .\kiro-ha-windows-amd64.zip.sha256
```

### 第三步：放入插件目录

解压压缩包，将动态库放入 `<plugins.dir>/<os>/<arch>/` 目录，也可以直接放在 `<plugins.dir>/` 目录下：

- Windows amd64：`plugins/windows/amd64/kiro-ha.dll`
- Linux amd64：`plugins/linux/amd64/kiro-ha.so`
- Linux arm64：`plugins/linux/arm64/kiro-ha.so`
- macOS amd64 / arm64：`plugins/darwin/amd64/kiro-ha.dylib` 或 `plugins/darwin/arm64/kiro-ha.dylib`

请保持文件名为 `kiro-ha.dll`、`kiro-ha.so` 或 `kiro-ha.dylib`，不要重命名。

### 第四步：在 `config.yaml` 中启用插件

在 `config.yaml` 中添加或更新 `plugins` 配置段：

```yaml
plugins:
  enabled: true
  dir: plugins
  configs:
    kiro-ha:
      enabled: true
      priority: 1
```

如果 CPA 部署在远程服务器或反向代理后，请在 `kiro-ha` 下补充 `login_base_url`：

```yaml
plugins:
  configs:
    kiro-ha:
      login_base_url: https://cpa.example.com
```

也可以填写 `login_base_url: relative`，让登录链接相对于 Management Center 当前地址生效。

### 第五步：启动并验证

启动 CLIProxyAPI，在启动日志中看到如下记录即表示加载成功：

```text
plugin registered plugin_id=kiro-ha plugin_name=Kiro version=<version>
```

### 第六步：添加第一个账号

打开 Management Center，在左侧插件菜单进入 `Kiro Usage`，点击 `Add account` 完成登录；也可以在 OAuth 页面点击 `Start Kiro Login`，再点击 `Open Link` 打开登录页。

使用 EasyCLIProxyAPI 时，登录页弹出后按提示输入 EasyCLIProxyAPI 设置里的「管理密钥」即可；Kiro 额度请在 `Kiro Usage` 页面查看。

### 升级与回滚

升级时，停止 CLIProxyAPI，替换为新版本动态库，再重新启动。回滚时，将之前备份的动态库按原文件名放回插件目录并重启 CLIProxyAPI。

## 面向智能体的安装指南

本节为编程智能体与运维智能体提供确定性的自动化安装规范。

### 人类发给智能体的快捷提示词

将以下内容直接复制发给你的 AI 智能体：

```text
请阅读 https://github.com/Cicalaqvq/kiro-cpa-plugin/blob/main/README.zh-CN.md，严格按照其中的「面向智能体的安装指南」把 kiro-ha 插件安装并启用到本机的 CLIProxyAPI 中，然后验证启动日志。
```

### 机器可读安装事实表

| 字段 | 值 |
| --- | --- |
| 代码仓库 | `https://github.com/Cicalaqvq/kiro-cpa-plugin` |
| 最新发布 API | `https://api.github.com/repos/Cicalaqvq/kiro-cpa-plugin/releases/latest` |
| 插件 ID 与配置键 | `kiro-ha` |
| Provider ID | `kiro` |
| 最低 CPA 版本 | `7.2.151`，推荐 `8.0.42+` |
| 预编译手动安装包 | `kiro-ha-windows-amd64.zip`、`kiro-ha-linux-amd64.tar.gz`、`kiro-ha-linux-arm64.tar.gz` |
| 预编译插件商店包 | `kiro-ha_<version>_<os>_<arch>.zip` 与 `checksums.txt` |
| 源码编译目标 | `darwin/amd64`、`darwin/arm64`，需 Go 1.26 与 `CGO_ENABLED=1` |
| 目标安装路径 | `<plugins.dir>/<os>/<arch>/kiro-ha.<ext>` |
| 日志成功标记 | `plugin registered plugin_id=kiro-ha plugin_name=Kiro version=` |
| 无鉴权探活路由 | `GET /v0/resource/plugins/kiro-ha/usage` 返回 HTTP `200` |

### 智能体确定性执行步骤

1. **探测目标环境**：识别主机操作系统与 CPU 架构，定位 CLIProxyAPI 可执行文件或系统服务、工作目录、`config.yaml` 路径与 `plugins.dir` 配置值，默认值为相对 CPA 工作目录的 `plugins`。确认 CPA 版本不低于 `7.2.151`。
2. **排查 Provider 冲突**：递归扫描 `<plugins.dir>`，查找 `kiro.so`、`kiro.dll`、`kiro.dylib` 等注册同名 Provider 的旧插件。告知用户后将其移至 `<plugins.dir>` 之外的备份目录。
3. **变更前备份**：将 `config.yaml` 复制为带时间戳的备份文件，并将已有的 `kiro-ha.*` 备份到 `<plugins.dir>` 之外。
4. **获取并校验二进制**：
   - 在 `windows/amd64`、`linux/amd64`、`linux/arm64` 平台：请求 `https://api.github.com/repos/Cicalaqvq/kiro-cpa-plugin/releases/latest` 或用户指定的 `v*` 标签，下载对应平台的压缩包和 `.sha256` 文件，校验压缩包 SHA-256，解压出 `kiro-ha.<ext>` 后再校验包内的 `kiro-ha.<ext>.sha256`。
   - 在 `darwin/amd64`、`darwin/arm64` 平台：克隆 `https://github.com/Cicalaqvq/kiro-cpa-plugin`，确认已安装 Go 1.26 和 C 编译器，执行[从源码编译](#从源码编译)中的构建命令并输出为 `package/kiro-ha.dylib`。
5. **停止 CPA 并部署**：停止 CLIProxyAPI 进程或服务，将 `kiro-ha.<ext>` 复制到 `<plugins.dir>/<os>/<arch>/kiro-ha.<ext>`，在 Unix 系统上确保文件具备可读与可执行权限。
6. **幂等更新 `config.yaml`**：仅合并 `plugins.enabled: true`、`plugins.dir` 以及 `plugins.configs.kiro-ha` 下的 `enabled: true` 与未设置时的 `priority: 1`，保留所有无关配置与现有凭证设置。如果 CPA 通过远程地址或反向代理访问，向用户确认是否需要设置 `login_base_url`。
7. **启动 CPA 并验证**：启动 CLIProxyAPI，检查日志中是否出现 `plugin registered plugin_id=kiro-ha plugin_name=Kiro version=`，并验证 `GET /v0/resource/plugins/kiro-ha/usage` 返回 HTTP `200`。
8. **移交人工登录**：将 Management Center 的 `Kiro Usage` 入口或 `/v0/resource/plugins/kiro-ha/login` 地址交给用户，由用户自行交互完成账号授权。

### 智能体硬性约束

- 禁止更改动态库主文件名 `kiro-ha.<ext>`。CPA 根据文件名决定 `plugin_id`，且资源路由固定位于 `/v0/resource/plugins/kiro-ha/...`。
- 禁止在 `<plugins.dir>` 中同时保留 `kiro.*` 与 `kiro-ha.*`。
- 禁止整文件覆盖 `config.yaml`。必须先备份，再增量合并 `plugins` 子树。
- 禁止在不停止并重启 CLIProxyAPI 的情况下直接替换插件文件。
- 严禁向用户索取或在 `config.yaml`、Git 仓库中写入密码、管理密钥、API Key、Access Token、Refresh Token 或 Client Secret。

## 配置项参考

所有插件专属配置均位于 `plugins.configs.kiro-ha` 下：

| 配置项 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `enabled` | bool | `false` | 启用或禁用 `kiro-ha` 插件。 |
| `priority` | int | `0` | 插件注册调度优先级。 |
| `login_base_url` | string | 空 | 登录链接使用的协议与主机名，例如 `https://cpa.example.com`，或填写 `relative`。留空时沿用 CPA 回调地址的源。 |
| `min_token_interval` | duration | `1s` | 单个凭证连续请求之间的最小间隔。 |
| `max_token_interval` | duration | `2s` | 单个凭证连续请求之间的最大抖动间隔。 |
| `suspend_cooldown` | duration | `1h` | 凭证被 Kiro 报告暂停后移出轮询的冷却时长。 |

在单个凭证文件中设置 `disable_cooling: true` 可为该账号关闭插件侧的请求节流与冷却保护。

## 登录、客户端、代理与限流说明

### 账号登录

所有登录方式都会保存为标准 CPA Authentication File，API Key 不会写入 `config.yaml`。

支持两种登录入口。最快捷的方式是在 [Kiro Usage](#kiro-usage) 页面点击 `Add account`，无需离开当前页面即可完成登录。另一种方式是在 Management Center 的 OAuth 页面点击 `Start Kiro Login`，再点击 `Open Link` 在新标签页打开 `/v0/resource/plugins/kiro-ha/login`，选择登录方式后 OAuth 页面的 Kiro 卡片会自动完成状态同步，无需手动粘贴 Callback URL。

登录页通过受鉴权的 `POST /v0/management/plugins/kiro/connect` 接口提交凭证，API Key、Refresh Token 与导入 JSON 仅经由 CPA Management API 传输。登录页本身为静态壳页面，在 Management Center 勾选「记住密码」时自动读取密钥，否则仅弹窗询问并保存在内存中。`StartLogin` 生成的登录态仅通过 URL Fragment 传递，浏览器不会将其发送到服务端。

Builder ID 与 IAM Identity Center 使用 Kiro CLI 远程设备流，可在容器与无图形界面主机上直接使用。页面只展示真实的 AWS 验证地址与设备码。插件按固定版本的 Kiro CLI 标识上报真实操作系统与架构，不伪造机器标识，也不依赖 Windows `MachineGuid`。

### 客户端适配

默认情况下，登录链接复用 CPA 回调地址的协议与主机，例如 `http://127.0.0.1:8317`，本地 Management Center 与 EasyCLIProxyAPI 均无需额外配置即可使用。

| 客户端 | 配置方式 |
| --- | --- |
| 本地 Management Center | 无需额外配置。 |
| 同机 EasyCLIProxyAPI | 无需额外配置；登录页提示时输入管理密钥即可。 |
| 远程 CPA | 将 `login_base_url` 设为外部访问源，例如 `https://cpa.example.com`，或设为 `relative`。 |

`login_base_url` 仅接受协议加主机名或 `relative`。包含路径、查询参数、Fragment 或用户名的配置会被忽略并在 CPA 日志中输出警告，同时回退到回调地址的源。修改 `login_base_url` 在 CPA 热重载配置后立即生效；若要清除已设置的覆盖值，请删除该键并重启 CPA。

EasyCLIProxyAPI 会在外部浏览器打开登录页，因此会要求输入管理密钥，可在 EasyCLIProxyAPI 设置的「管理密钥」中查看。EasyCLIProxyAPI 内置的额度页面仅统计内置 Provider，Kiro 额度请前往 [Kiro Usage](#kiro-usage) 页面查看。

### 代理与限流保护

插件发出的所有请求按 CPA 既有优先级选择代理：先读取凭证文件中的 `proxy_url`，再读取 `config.yaml` 中的全局 `proxy-url`，最后读取 CPA 进程环境变量 `HTTPS_PROXY` 与 `HTTP_PROXY`。该规则覆盖对话生成、额度查询、模型列表、Profile 发现、令牌刷新与登录全流程。全局代理仅在构造请求时实时生效，不会写回凭证文件，修改或删除后在 CPA 重载配置并刷新凭证时即对所有 Kiro 账号生效。

凭证选择、故障转移与 `429` 退避阶梯由 CPA 负责。插件在常规响应与流式中断时均会返回携带状态码的错误，涵盖 `429`、`402`、`403`、`401`，并在 Kiro 返回 `Retry-After` 时将其透传给 CPA。CPA `8.0.42` 及以上版本会按 `Retry-After` 精确冷却 `429`。

插件仅保留 CPA 无法提供的账号保护逻辑：按 `min_token_interval` 与 `max_token_interval` 控制单凭证请求节流；遇到 `402` 月度限额时记录至下一个 UTC 自然日；遇到 Kiro 暂停状态时按 `suspend_cooldown` 移出轮询。冷却期间会返回 `402` 或 `403` 而非 `429`，确保各版本 CPA 都能将其冷却 30 分钟并立即故障转移。

## 模型能力

在 Anthropic Messages 协议下，顶层 `system` 文本会前置到首条用户消息中；中间穿插的内联 `system` 消息保持原位转为文本并与相邻用户轮次合并；若请求以非空内联 `system` 消息结尾，该文本会作为 Kiro 当前用户消息发送，并在前一条也是用户消息时与其合并，更早的历史轮次保持不变。

在 OpenAI Chat Completions 协议下，开头的 `system` 与 `developer` 消息前置到首条用户消息，后续出现的 `system` 与 `developer` 消息保持原位转为文本并与相邻用户轮次合并。

各协议均支持以助手消息开头的裁剪历史。由于 Kiro 上游拒绝以助手轮次开头的对话，插件会自动补齐一条包含系统指令的用户轮次，或在无指令时补齐单个 `.`。

OpenAI Chat 每条消息中的图片内容均会执行校验，任意轮次出现不受支持的远程图片 URL 或格式错误的 Data URL 都会返回 HTTP `400`。

当已认证账号的实时 Kiro 模型 Schema 声明了 `effort` 枚举或 `thinking.type` 开关时，插件会自动对外暴露推理强度控制。Claude 模型使用 `additionalModelRequestFields.output_config.effort`，关闭思考时发送 `thinking.type: "disabled"`；GPT 模型使用 `additionalModelRequestFields.reasoning.effort`。OpenAI Responses、Chat Completions 与 Anthropic Messages 均支持透传推理级别，涵盖会话内指令、数值型思考预算与模型后缀。上下文窗口同时通过 `InputTokenLimit`、`OutputTokenLimit`、`ContextLength` 与 `MaxCompletionTokens` 发布，确保客户端识别完整 1M 上下文，调用 Kiro 前会自动剥离末尾的 `[1m]` 后缀。

Management API 路由 `GET /v0/management/plugins/kiro/capabilities` 需要管理密钥，仅返回所有已连接账号模型能力元数据的交集，不包含账号标识、Profile ARN、令牌或额度信息。

## Kiro Usage

在 Management Center 插件菜单中打开 `Kiro Usage`。页面按账号分组展示套餐、积分池、剩余余额、续费日期、超额信息与整体汇总，支持按状态筛选，按文件名、备注、邮箱或套餐搜索，以及按已用比例、剩余额度或重置时间排序。处于 CPA `429` 冷却中的账号仍会正常展示并标注冷却原因。

页面上的 `Add account` 以及被 Kiro 拒绝账号上的 `Sign in again` 都会在当前页面直接打开登录弹窗。弹窗通过 `GET /v8/management/oauth/auth-url?provider=kiro` 创建会话，将表单提交至插件的 `connect` 路由，并轮询 `GET /v8/management/oauth/status` 直至 CPA 保存凭证后自动刷新列表；关闭弹窗即取消会话。

由于 CLIProxyAPI 无需管理密钥即可访问插件资源路由，页面按鉴权边界拆分为以下路由：

| 路由 | 鉴权 | 用途 |
| --- | --- | --- |
| `GET /v0/resource/plugins/kiro-ha/usage` | 无 | 静态壳页面，包含布局与单个脚本，不含任何账号数据。 |
| `GET /v0/management/plugins/kiro/usage/view?lang=&refresh=` | 管理密钥 | 返回账号表格 HTML 片段。`refresh` 支持指定单个凭证文件名或 `all`。 |
| `POST /v0/management/plugins/kiro/connect` | 管理密钥 | `Add account` 弹窗与独立登录页共用的登录提交接口。 |

Usage 页面与登录页随 Management Center 语言自动切换英语、越南语与简体中文，并同步适配浅色、纯白与深色主题。

静态壳在 Management Center 勾选「记住密码」时自动读取本地保存的管理密钥，否则仅弹窗询问并保存在内存中。页面 CSP 策略按哈希仅放行自身脚本且只允许同源网络请求，防止注入片段执行代码。查询结果在内存中缓存 60 秒，手动刷新按单账号每 10 秒最多触发一次上游请求。

除添加账号外，该页面严格只读，不会修改额度数据或凭证配置。如需启用或停用凭证，请前往 Management Center 的 Auth Files 页面操作。如果 Kiro 变更或拒绝其私有额度接口，受影响账号会直接显示错误信息而非估算值。

## 从源码编译

克隆仓库后，使用 Go 1.26 与 C 编译器构建动态库：

```bash
git clone https://github.com/Cicalaqvq/kiro-cpa-plugin.git
cd kiro-cpa-plugin
go test ./...
go vet ./...
CGO_ENABLED=1 go build -trimpath -buildmode=c-shared \
  -ldflags "-X github.com/nguyenha935/kiro-cpa-plugin/internal/auth/kiro.clientVersion=3.14.0 -X main.pluginVersion=<version>" \
  -o package/kiro-ha.so ./cmd/kiro-plugin
sha256sum package/kiro-ha.so > package/kiro-ha.so.sha256
```

Windows 平台请将输出路径改为 `-o package/kiro-ha.dll`，macOS 平台改为 `-o package/kiro-ha.dylib`。`-ldflags` 中的符号路径须保持为 `github.com/nguyenha935/kiro-cpa-plugin/internal/auth/kiro.clientVersion=3.14.0` 以匹配 `go.mod`。`clientVersion` 指定插件声明的 Kiro CLI 版本，`pluginVersion` 指定上报给 CPA 的插件版本，省略时默认为 `dev`。

`.github/workflows/kiro-plugin.yml` 会在 Windows 与 Linux 上运行测试，并在每次推送 `v*` 标签时为 Windows amd64、Linux amd64 与 Linux arm64 发布手动安装压缩包、符合插件商店规范的 `kiro-ha_<version>_<os>_<arch>.zip`、`.sha256` 校验文件以及汇总的 `checksums.txt`。

动态库命名为 `kiro-ha` 是因为 CLIProxyAPI 从文件名推导插件 ID，而官方插件商店已存在 ID 为 `kiro` 的插件。使用独立插件 ID 可防止商店安装同名插件时覆盖本二进制文件，同时 Provider 名称继续保持为 `kiro`，原有凭证文件、`oauth-model-alias` 与 `oauth-excluded-models` 配置无需修改。

## 架构与许可证

本仓库是基于公开 CLIProxyAPI v7 插件 SDK 构建的独立 Go 模块，仅包含 Kiro Provider 所需的认证、模型发现、请求响应转换、执行器以及用量与登录页面，不内嵌 CLIProxyAPI 服务端或其他 Provider。

本项目基于 [MIT License](LICENSE) 开源分发。
