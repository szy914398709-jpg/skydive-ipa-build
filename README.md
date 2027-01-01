# Skydive iOS · optional in-app proxy

## Build 81

Choose 设置 → 应用内代理 → 车载模式 → 跟随 CarPlay with a configured proxy. While parked, create two personal automations in Shortcuts with Run Immediately. Use the CarPlay Connects trigger for Skydive → CarPlay 已连接 and the Disconnects trigger for Skydive → CarPlay 已断开. Do not add Start Session. Connect once after setup to seed the state.

Only a Boolean event flag is stored, with no vehicle or Wi-Fi identifier. The two background actions have no launch, sharing or VPN control. Follow mode requests cellular for the next proxied connection after a connect event and restores system routing after a disconnect event. Existing sessions keep their route. If an automation was missed, run the matching action or choose 系统选路. An explicit cellular setting from 80 migrates to 始终使用蜂窝 until changed.

## Build 80

- Settings → 应用内代理 → 车载模式 is opt-in, requires an enabled node, and can use mobile data. A cellular-only NWPathMonitor supplies the interface for the Xray outbound socket. If cellular is unavailable, disable this mode or allow cellular data. The system resolver, subscription imports, browser sign-in and unrelated apps remain on system routes. No VPN profile is edited.
- The next request after a path change replaces idle proxy state. An active media session is not migrated. Stop and restart if it loses connectivity. The local relay and direct WebRTC modes stay separate.
- Startup uses an early WireGuard echo read, per-engine TLS session caching, and a bundled TURN transport when the in-app proxy is enabled. It can send the offer as soon as a relay candidate is ready. Direct mode retains full gathering. No automatic retry of session creation.
- Settings → 启动诊断 shows the last attempt including preparation failures. This extra local record stores only stage timings, outcome and mode. Use 清除启动诊断 to remove it. Test with the vehicle parked. HTTPS checks alone cannot verify WebRTC or audio.


This public overlay applies to [PR 19](https://github.com/JuanQuenga/skydive-ios/pull/19) at `828538cc26dc9d38d69504de7e7542cc32010d8f`. It keeps the external WireGuard path for local phone control. The added client is optional and off by default. This unofficial build is for testing on your own iPhone.

## Build and check

Run the manual workflow on main. Inputs are pinned public dependencies. No subscription, credentials, device ID or signing files belong in CI or issues. Keep the branch and workflow revisions in SOURCE.txt with the artifact. Sign locally.

The workflow checks out the PR, applies apply.py once, builds the arm64 Go archive, and builds the app with the original target IDs. The Swift and WireGuard tests run before upload. From Proxy, run `go test -mod=readonly ./...` with Go 1.27.5 to test the parser, engine startup, and an isolated TLS + UDP fixture. No external account is needed. See go.mod and go.sum for dependency versions and hashes. The build includes third-party license notices. Unmodified [Xray-core source, MPL-2.0](https://github.com/XTLS/Xray-core/tree/b1ed35bdafa1625a8764fe8df95009fc66df0841).

## Setup

1. Sign in with the system browser on a working network before enabling the app proxy.
2. In 设置 → 应用内代理 paste a trusted HTTPS subscription URL or one VLESS link. Standard and legacy VLESS feeds, base64 and compatible Clash YAML are supported. The importer accepts up to 2 MiB and 256 nodes. It accepts TCP with TLS or REALITY, including Vision. TLS verification stays enabled even if a legacy link asks to skip it. It rejects unsupported transports and redirects outside the same HTTPS origin. It follows at most three same-origin redirects. The manual format picker requests a Shadowrocket-compatible, Clash Meta, V2Ray or generic feed. Errors contain no input URLs or server response bodies. Reimport to update. A successful import replaces saved nodes and disables proxying until enabled.
3. Select a node with UDP support and enable the in-app proxy. Switch the system VPN to the existing Skydive WireGuard tunnel. Test the node and phone control separately. Keep WireGuard running.
4. Test a short live session with non-sensitive content. Stop the session afterward. System browser traffic and subscription downloads use the current system network. The proxy only covers Skydive's OpenAI requests and experimental WebRTC relay. Other apps do not inherit the proxy.

## Privacy and limitations

Saved nodes are stored in a device-only Keychain item. Delete them from the proxy screen before uninstalling. The subscription URL is not retained. The app does not read other apps' storage or execute subscription rules. The provider can observe connection metadata. The local TURN listener uses fresh credentials per call, binds to loopback and directs media via Xray. ICE is relay-only in proxy mode. The synthetic relay candidate assumes an ICE peer that replies to connectivity checks. Live compatibility depends on the device, network, provider, UDP support and service response. Local tests cannot establish service or account compatibility.

## Build 79 · Simplified Chinese and Shortcuts

The pinned app UI, live activity, permission descriptions and diagnostic labels use Simplified Chinese. External pages, operating system messages, identifiers and free-form replies remain unchanged. App Shortcuts have English and Simplified Chinese invocations. Choose 切换会话 for an Action Button toggle, or 停止会话 for a stop-only button. Start and toggle open the app, require device authentication and use the same sharing confirmation as a manual start. Stop cancels a connection or ends an active or paused session. Neither changes VPN settings. No always-on microphone, signing credentials, pairing records or updater are embedded.

The build runs the session routing tests and verifies the packaged localized shortcuts. The signing tool and personal Shortcuts automations are separate, device-local setup.
