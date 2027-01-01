"""Apply only to the pinned public PR 19 tree. No account or device input."""
from pathlib import Path
import os, shutil, sys
here = Path(__file__).resolve().parent
os.chdir(sys.argv[1])
app = Path("Examples/CellUseDemo")
def edit(path, before, after, count=1):
    text = path.read_text(encoding="utf8")
    if text.count(before) != count:
        raise ValueError(f"Unexpected upstream content in {path}: {before[:40]}")
    path.write_text(text.replace(before,after), encoding="utf8")

shutil.copyfile(here / "App/SkydiveProxy.swift",app / "SkydiveProxy.swift")
edit(app / "SkydiveBridge.h", "#include <stdint.h>", """#include <stdint.h>
char *skydive_proxy(const void *bytes, int32_t count);""")
edit(app / "GlideHome.swift",'                    Button { destination = .phone } label: {','''                    NavigationLink {
                        ProxySettings()
                    } label: {
                        Label("应用内代理 · Proxy",systemImage:"network")
                    }
                    Button { destination = .phone } label: {''')
account = app / "GlideAccount.swift"
edit(account,"    private let http = URLSession(configuration: .ephemeral)\n","")
edit(account,"http.data(for:request)","SkydiveProxy.data(for:request)",4)
edit(app / "GlideAgent.swift","URLSession.shared.data(for: request)","SkydiveProxy.data(for: request)")
live = app / "GlideLive.swift"
edit(live,"    private var peer: RTCPeerConnection?","    private var mediaProxy: SkydiveProxy.Media?\n    private var peer: RTCPeerConnection?")
edit(live,"peer?.close(); peer = nil; device = nil","peer?.close(); peer = nil; device = nil\n        mediaProxy?.stop(); mediaProxy = nil")
edit(live,"        config.sdpSemantics = .unifiedPlan",r'''        config.sdpSemantics = .unifiedPlan
        mediaProxy = try SkydiveProxy.startMedia()
        if let local = mediaProxy {
            config.iceTransportPolicy = .relay
            config.iceServers = [RTCIceServer(urlStrings:["turn:127.0.0.1:\(local.port)?transport=udp"],
                                              username:local.user,credential:local.password)]
        }''')
edit(live,"        let answer = try await account.answer(",'''        if mediaProxy != nil && pc.localDescription?.sdp.contains(" typ relay") != true {
            throw GlideError("本机 WebRTC 中继未就绪，已停止。请确认本地网络权限。")
        }
        let answer = try await account.answer(''')
edit(Path("project-wireguard.yml"),'        CODE_SIGN_ENTITLEMENTS: ""','''        CODE_SIGN_ENTITLEMENTS: ""
        OTHER_LDFLAGS: "$(inherited) $(SRCROOT)/.build/libSkydiveProxy.a -framework CoreFoundation -framework Security -framework SystemConfiguration -lresolv -lz"''')
edit(Path("Config/Info.plist"),"<key>CFBundleVersion</key><string>76</string>","<key>CFBundleVersion</key><string>78</string>")
for p in Path("Config").glob("*.plist"):
    if p.name != "Info.plist" and "<key>CFBundleVersion</key><string>76</string>" in p.read_text():
        edit(p,"<key>CFBundleVersion</key><string>76</string>","<key>CFBundleVersion</key><string>78</string>")

from localize import install
install(here,app,edit)
import startup
startup.install(here,app,edit)
