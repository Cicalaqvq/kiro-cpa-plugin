English | [简体中文](README.zh-CN.md)

# Kiro plugin for CLIProxyAPI

Standalone native cross-platform plugin that connects CLIProxyAPI to Kiro accounts through the CPA plugin ABI.

## Overview

The plugin:

- supports AWS Builder ID, IAM Identity Center, API-key credentials, refresh-token import, and CLIProxyAPI `external_idp` import;
- discovers the Kiro profile with the access token of each account;
- keeps Identity Center registrations isolated;
- loads only the models available to the authenticated account;
- derives reasoning effort levels and the upstream field path from each model's live Kiro schema;
- exposes upstream model IDs without a `kiro/` prefix;
- supports OpenAI Chat Completions, OpenAI Responses, and Anthropic Messages;
- supports streaming, tool calls, token refresh, multiple accounts, and failover;
- forwards client-executed function tools, bounds their descriptions to Kiro's upstream limit, and omits server-side tools that Kiro cannot execute;
- preserves system and developer instructions exactly once as user text, because the upstream `systemPrompt` field is feature-gated;
- provides a `Kiro Usage` page for subscription usage, with per-account reload and an `Add account` dialog.

`Kiro` is the name shown in the CLIProxyAPI interface. The provider ID stays `kiro`. The plugin ID, library filename, and `plugins.configs` key are `kiro-ha`.

## Requirements

- CLIProxyAPI `7.2.151` or later, built against plugin SDK v7.2.151 and RPC schema 5; `8.0.42` or later is recommended for full `Retry-After` cooldown support
- Prebuilt release targets: Windows amd64, Linux amd64, Linux arm64
- Local source build targets: macOS amd64 and macOS arm64, requiring Go 1.26 and a C compiler for CGO
- A Kiro account connected through one of the supported sign-in methods

## Installation Guide for Humans

CLIProxyAPI looks for plugins in `<plugins.dir>/<os>/<arch>`, then directly in `<plugins.dir>`, and derives the plugin ID from the binary filename.

### Pre-check

1. Confirm your CLIProxyAPI version is `7.2.151` or later.
2. Check `<plugins.dir>` for any existing plugin that registers provider `kiro`, such as `kiro.dll`, `kiro.so`, or `kiro.dylib`. Move that file out of `<plugins.dir>` before installing `kiro-ha`. Two libraries registering the same provider are both loaded and the later one silently wins.

### Step 1: Stop CLIProxyAPI and back up

Stop the running CLIProxyAPI process. CPA does not hot-reload a replaced binary while running, and Windows locks loaded `.dll` files. Back up `config.yaml` and any previous plugin binary before continuing.

### Step 2: Download and verify

Open [GitHub Releases](https://github.com/Cicalaqvq/kiro-cpa-plugin/releases) and download the archive and matching `.sha256` file for your platform:

| Platform | Release Archive | Binary Inside |
| --- | --- | --- |
| Windows amd64 | `kiro-ha-windows-amd64.zip` | `kiro-ha.dll` |
| Linux amd64 | `kiro-ha-linux-amd64.tar.gz` | `kiro-ha.so` |
| Linux arm64 | `kiro-ha-linux-arm64.tar.gz` | `kiro-ha.so` |
| macOS amd64 / arm64 | Build from source | `kiro-ha.dylib` |

Verify the checksum before extracting:

Linux:

```bash
sha256sum -c kiro-ha-linux-amd64.tar.gz.sha256
```

Windows PowerShell:

```powershell
Get-FileHash -Algorithm SHA256 .\kiro-ha-windows-amd64.zip
Get-Content .\kiro-ha-windows-amd64.zip.sha256
```

### Step 3: Place the binary

Extract the archive and copy the shared library into `<plugins.dir>/<os>/<arch>/` or directly into `<plugins.dir>/`:

- Windows amd64: `plugins/windows/amd64/kiro-ha.dll`
- Linux amd64: `plugins/linux/amd64/kiro-ha.so`
- Linux arm64: `plugins/linux/arm64/kiro-ha.so`
- macOS amd64 / arm64: `plugins/darwin/amd64/kiro-ha.dylib` or `plugins/darwin/arm64/kiro-ha.dylib`

Keep the filename as `kiro-ha.dll`, `kiro-ha.so`, or `kiro-ha.dylib`.

### Step 4: Enable in `config.yaml`

Add or update the `plugins` section in `config.yaml`:

```yaml
plugins:
  enabled: true
  dir: plugins
  configs:
    kiro-ha:
      enabled: true
      priority: 1
```

If CPA runs on a remote host or behind a reverse proxy, add `login_base_url` under `kiro-ha`:

```yaml
plugins:
  configs:
    kiro-ha:
      login_base_url: https://cpa.example.com
```

You can also set `login_base_url: relative` to keep sign-in links relative to the Management Center.

### Step 5: Start and verify

Start CLIProxyAPI and check the startup log for:

```text
plugin registered plugin_id=kiro-ha plugin_name=Kiro version=<version>
```

### Step 6: Connect your first account

Open the Management Center, choose `Kiro Usage` from the plugin menu, and click `Add account`. You can also open the OAuth page, click `Start Kiro Login`, and click `Open Link`.

If you use EasyCLIProxyAPI, enter the management key from EasyCLIProxyAPI settings when prompted on the sign-in page, and check Kiro quota on the `Kiro Usage` page.

### Upgrade and rollback

To upgrade, stop CLIProxyAPI, replace `kiro-ha.<ext>` with the new build, and start CLIProxyAPI again. To roll back, restore the backed-up binary under the same name and restart CLIProxyAPI.

## Installation Guide for AI Agents

This section gives coding and operations agents a deterministic installation procedure.

### Prompt for Humans to Give an Agent

Copy and send the following prompt to your AI agent:

```text
Read https://github.com/Cicalaqvq/kiro-cpa-plugin/blob/main/README.md and follow the "Installation Guide for AI Agents" section to install and enable the kiro-ha plugin in my CLIProxyAPI instance, then verify the startup log.
```

### Machine-Readable Installation Facts

| Field | Value |
| --- | --- |
| Repository | `https://github.com/Cicalaqvq/kiro-cpa-plugin` |
| Latest Release API | `https://api.github.com/repos/Cicalaqvq/kiro-cpa-plugin/releases/latest` |
| Plugin ID and Config Key | `kiro-ha` |
| Provider ID | `kiro` |
| Minimum CPA Version | `7.2.151`, recommended `8.0.42+` |
| Prebuilt Manual Archives | `kiro-ha-windows-amd64.zip`, `kiro-ha-linux-amd64.tar.gz`, `kiro-ha-linux-arm64.tar.gz` |
| Prebuilt Store Archives | `kiro-ha_<version>_<os>_<arch>.zip` with `checksums.txt` |
| Source-Build Targets | `darwin/amd64`, `darwin/arm64` using Go 1.26 and `CGO_ENABLED=1` |
| Target Binary Path | `<plugins.dir>/<os>/<arch>/kiro-ha.<ext>` |
| Log Verification Marker | `plugin registered plugin_id=kiro-ha plugin_name=Kiro version=` |
| Unauthenticated Probe | `GET /v0/resource/plugins/kiro-ha/usage` returns HTTP `200` |

### Deterministic Execution Steps

1. **Inspect the host environment**: Detect OS and architecture, locate the CLIProxyAPI binary or service, working directory, `config.yaml`, and configured `plugins.dir` which defaults to `plugins` relative to the CPA working directory. Confirm the CPA version is at least `7.2.151`.
2. **Check for provider conflicts**: Scan `<plugins.dir>` recursively for conflicting binaries such as `kiro.so`, `kiro.dll`, or `kiro.dylib`. Inform the user and move any conflicting binary to a backup directory outside `<plugins.dir>`.
3. **Back up before mutation**: Copy `config.yaml` to a timestamped backup file and back up any existing `kiro-ha.*` binary outside `<plugins.dir>`.
4. **Fetch and verify the binary**:
   - On `windows/amd64`, `linux/amd64`, and `linux/arm64`: query `https://api.github.com/repos/Cicalaqvq/kiro-cpa-plugin/releases/latest` or the requested `v*` tag, download the matching archive and `.sha256` file, verify the archive SHA-256 hash, extract `kiro-ha.<ext>`, and verify the inner `kiro-ha.<ext>.sha256` hash.
   - On `darwin/amd64` and `darwin/arm64`: clone `https://github.com/Cicalaqvq/kiro-cpa-plugin`, verify Go 1.26 and a C compiler are available, and run the build command in [Build from Source](#build-from-source) with `-o package/kiro-ha.dylib`.
5. **Stop CPA and deploy**: Stop the CLIProxyAPI process or service, copy `kiro-ha.<ext>` to `<plugins.dir>/<os>/<arch>/kiro-ha.<ext>`, and ensure standard read and execute permissions on Unix hosts.
6. **Patch `config.yaml` idempotently**: Merge `plugins.enabled: true`, `plugins.dir`, and `plugins.configs.kiro-ha` with `enabled: true` and `priority: 1` if unset. Preserve all unrelated keys and existing credentials. If CPA is exposed remotely or behind a reverse proxy, ask the user whether to set `login_base_url`.
7. **Start CPA and verify**: Start CLIProxyAPI, inspect logs for `plugin registered plugin_id=kiro-ha plugin_name=Kiro version=`, and verify `GET /v0/resource/plugins/kiro-ha/usage` returns HTTP `200`.
8. **Hand off sign-in to the human**: Provide the Management Center `Kiro Usage` entry point or `/v0/resource/plugins/kiro-ha/login` URL so the user can authenticate interactively.

### Hard Guardrails for Agents

- Do not rename the binary away from `kiro-ha.<ext>`. CPA derives `plugin_id` from the filename and serves plugin resources under `/v0/resource/plugins/kiro-ha/...`.
- Do not leave both `kiro.*` and `kiro-ha.*` inside `<plugins.dir>`.
- Do not overwrite `config.yaml` wholesale. Always back up first and merge only the `plugins` subtree.
- Do not replace the binary without stopping and restarting CLIProxyAPI.
- Never request or write passwords, management keys, API keys, access tokens, refresh tokens, or client secrets into `config.yaml` or any Git repository.

## Configuration Reference

All plugin-specific keys live under `plugins.configs.kiro-ha`:

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `enabled` | bool | `false` | Enables or disables the `kiro-ha` plugin. |
| `priority` | int | `0` | Scheduling priority for plugin registration. |
| `login_base_url` | string | empty | Scheme and host for sign-in links such as `https://cpa.example.com`, or `relative`. Empty uses the origin of CPA's callback URL. |
| `min_token_interval` | duration | `1s` | Minimum delay between requests on one credential. |
| `max_token_interval` | duration | `2s` | Maximum jittered delay between requests on one credential. |
| `suspend_cooldown` | duration | `1h` | Duration a credential stays out of rotation after Kiro reports it suspended. |

A credential file with `disable_cooling: true` opts that account out of plugin-side pacing and cooldowns.

## Sign in, Clients, Proxy, and Rate Limiting

### Sign in

Every sign-in method is stored as a standard CPA Authentication File. API keys are deliberately not stored in `config.yaml`.

There are two ways to sign in. The quickest is `Add account` on the [Kiro Usage](#kiro-usage) page, which completes sign-in without leaving the page. The other is the OAuth page of the Management Center: click `Start Kiro Login`, then `Open Link`. The link opens `/v0/resource/plugins/kiro-ha/login` in a new tab. Choose a method there and the Kiro card on the OAuth page completes on its own. Nothing needs to be pasted into the card's Callback URL field.

The sign-in page submits to the authenticated `POST /v0/management/plugins/kiro/connect` route, so API keys, refresh tokens, and imported JSON only travel through CPA's Management API. The page is a static shell that reads the management key saved by the Management Center when "Remember password" is enabled, or prompts for it and holds it in memory only. The sign-in state issued by `StartLogin` travels in the URL fragment, which the browser never sends to the server.

Builder ID and IAM Identity Center use Kiro CLI's remote device flow, so they also work in containers and on headless hosts. The sign-in page shows only the real AWS verification URL and device code. The plugin identifies itself as the pinned Kiro CLI version and reports the real operating system and architecture without fabricating a machine identifier or reading Windows `MachineGuid`.

### Clients

By default, the sign-in link uses the scheme and host from CPA's callback URL such as `http://127.0.0.1:8317`, so both the local Management Center and EasyCLIProxyAPI receive a valid absolute URL without extra configuration.

| Client | Setup |
| --- | --- |
| Local Management Center | None. |
| EasyCLIProxyAPI on the same host | None; enter the management key on the sign-in page if prompted. |
| Remote CPA | Set `login_base_url` to the external origin such as `https://cpa.example.com`, or set `login_base_url: relative`. |

Provide only the scheme and host, or `relative`. Any value with a path, query, fragment, or username is ignored with a warning in the CPA log and falls back to the callback URL origin. CPA applies changes to `login_base_url` when reloading configuration without a restart. To clear an explicit override, remove the key and restart CPA.

Because the sign-in page opens outside EasyCLIProxyAPI, it asks for the management key shown under management key settings in EasyCLIProxyAPI. EasyCLIProxyAPI's built-in quota view covers only its built-in providers; open the [Kiro Usage](#kiro-usage) page for Kiro quota.

### Proxy and Rate Limiting

Every request made by the plugin selects a proxy in CPA's own order: `proxy_url` in the credential file, then global `proxy-url` in `config.yaml`, then `HTTPS_PROXY` and `HTTP_PROXY` from the CPA process environment. This covers generation, quota reads, model discovery, profile discovery, token refresh, and sign-in. The global setting is applied when each request is built and is never written into a credential file, so updating or removing it takes effect once CPA reloads configuration and next refreshes or reloads a credential.

CPA owns credential selection, failover, and the `429` backoff ladder. The plugin returns status-aware errors including `429`, `402`, `403`, and `401`, even mid-stream, and forwards an upstream `Retry-After` header when Kiro sends one. CPA `8.0.42` and later cool a `429` for that exact duration.

The plugin keeps only the account protection CPA cannot provide: per-credential request pacing controlled by `min_token_interval` and `max_token_interval`, remembering a `402` monthly limit until the next UTC day, and parking a suspended credential for `suspend_cooldown`. While parked, the credential is rejected with `402` for monthly limit or `403` for suspension rather than `429`, because CPA cools `402` and `403` for 30 minutes across all versions and fails over immediately.

## Model Capabilities

For Anthropic Messages, top-level `system` text is prepended to the first user turn. Inline `system` messages stay in place as user text and merge with adjacent user turns. A request ending in a nonempty inline `system` message sends that text in Kiro's current user message, merged with the preceding turn if it is also a user message. Earlier history remains unchanged.

For OpenAI Chat Completions, leading `system` and `developer` messages are prepended to the first user turn. Later `system` and `developer` messages stay in place as user text and merge with adjacent user turns.

A history whose oldest turn is an assistant message is accepted in every format. Because Kiro rejects assistant-first histories, the plugin opens it with a user turn holding the instructions, or a single `.` when there are none.

Image content is validated in every OpenAI Chat message. An unsupported remote image URL or malformed image data URL in any turn returns HTTP `400`.

Reasoning controls are advertised when the authenticated account's live Kiro model schema declares an `effort` enum or `thinking.type` toggle. Claude models use `additionalModelRequestFields.output_config.effort` and `thinking.type: "disabled"` when disabling thinking. GPT models use `additionalModelRequestFields.reasoning.effort`. The plugin forwards the selected level for OpenAI Responses, Chat Completions, and Anthropic Messages, including mid-conversation effort directives, numeric thinking budgets, and model suffixes. Model context limits are published through `InputTokenLimit`, `OutputTokenLimit`, `ContextLength`, and `MaxCompletionTokens` so clients observe full 1M context windows, and trailing `[1m]` suffixes are stripped before calling Kiro.

The Management API route `GET /v0/management/plugins/kiro/capabilities` requires the management key and returns only the intersection of non-secret model capability metadata discovered across connected accounts. It contains no account identifiers, profile ARNs, tokens, or quota data.

## Kiro Usage

Open `Kiro Usage` from the plugin menu in the Management Center. The page displays one row group per connected Kiro account with plan, credit pools, balance, renewal date, overage details, and fleet totals. Accounts can be filtered by state, searched by file, note, email, or plan, and sorted by share used, remaining credit, or reset date. An account in CPA `429` cooldown is still displayed with CPA's cooldown reason.

`Add account`, and `Sign in again` on an account rejected by Kiro, open the sign-in dialog directly on the page. The dialog starts a session through `GET /v8/management/oauth/auth-url?provider=kiro`, submits the method to the plugin's `connect` route, polls `GET /v8/management/oauth/status` until CPA saves the credential, and reloads the list. Closing the dialog cancels the session.

CLIProxyAPI serves plugin resource routes without the management key, so the page is split into static and authenticated routes:

| Route | Auth | Purpose |
| --- | --- | --- |
| `GET /v0/resource/plugins/kiro-ha/usage` | none | Static shell containing layout and one script, with no account data. |
| `GET /v0/management/plugins/kiro/usage/view?lang=&refresh=` | management key | Account table HTML fragment. `refresh` accepts one credential filename or `all`. |
| `POST /v0/management/plugins/kiro/connect` | management key | Sign-in endpoint shared by the `Add account` dialog and the sign-in page. |

The Usage and sign-in pages support English, Vietnamese, and Simplified Chinese following the Management Center language, and match its light, white, and dark themes.

The shell reads the key stored by the Management Center when "Remember password" is ticked, or prompts for it and holds it in memory only. Its Content-Security-Policy allows only its own script by hash and same-origin network requests, preventing injected fragments from running scripts. Results stay in memory for 60 seconds, and manual reload is rate-limited to one upstream call per account every 10 seconds.

Apart from adding an account, the page is read-only and never modifies quota or credential settings. Use the Auth Files page in the Management Center to enable or disable a credential. If Kiro changes or rejects its usage endpoint, the affected account shows an error instead of an estimated value.

## Build from Source

Clone the repository and build the shared library with Go 1.26 and a C compiler:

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

Use `-o package/kiro-ha.dll` on Windows and `-o package/kiro-ha.dylib` on macOS. Keep the `-ldflags` symbol path as `github.com/nguyenha935/kiro-cpa-plugin/internal/auth/kiro.clientVersion=3.14.0` to match `go.mod`. `clientVersion` sets the Kiro CLI version the plugin identifies as, and `pluginVersion` sets the version reported to CPA, defaulting to `dev` when omitted.

The GitHub Actions workflow in `.github/workflows/kiro-plugin.yml` tests on Windows and Linux, and on every `v*` tag publishes manual archives, plugin-store `kiro-ha_<version>_<os>_<arch>.zip` packages, `.sha256` files, and a combined `checksums.txt` for Windows amd64, Linux amd64, and Linux arm64.

The library is named `kiro-ha` because CLIProxyAPI derives the plugin ID from the filename and the official plugin store already publishes a plugin with ID `kiro`. A distinct plugin ID prevents a store install of that plugin from overwriting this binary, while keeping the provider ID `kiro` so existing credential files, `oauth-model-alias`, and `oauth-excluded-models` entries remain unchanged.

## Architecture and License

This repository is a standalone Go module built against the public CLIProxyAPI v7 plugin SDK. It contains only the Kiro provider: IAM Identity Center authentication, model discovery, request and response translation, execution, and the usage and sign-in pages. It does not embed the CLIProxyAPI server or unrelated providers.

Distributed under the [MIT License](LICENSE).
