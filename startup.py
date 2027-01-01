"""Build 81: apply after localization. All edit anchors must be unique."""
from pathlib import Path
import shutil

def install(here, app, edit):
    for name in ["ProxyPath", "StartupTrace", "StartupMetrics", "CarPlayPolicy", "CarPlayActions"]:
        shutil.copyfile(here/"App"/(name+".swift"),app/(name+".swift"))
    for name in ("Info", "Activity"):
        edit(Path("Config")/(name+".plist"),"<key>CFBundleVersion</key><string>79</string>",
             "<key>CFBundleVersion</key><string>81</string>")
    home = app/"GlideHome.swift"
    edit(home,'if reconnect != nil { return "正在准备…" }',
         '''if let stage = StartupTrace.shared.current, (reconnect != nil || live.active),
           !live.quietInput, !live.paused, live.issue == nil { return stage.rawValue + "…" }
        if reconnect != nil { return "正在准备…" }''')
    edit(home,"        reconnect = Task { @MainActor in\n            defer { reconnect = nil }",
         """        StartupTrace.shared.begin(tap)
        reconnect = Task { @MainActor in
            defer {
                if !live.active { StartupTrace.shared.end(Task.isCancelled ? .cancelled : .failed) }
                reconnect = nil
            }""")
    edit(home,'do { try await model.restorePhone() }','do { try await model.restorePhone(trackStartup:true) }')
    edit(home,'        .onChange(of:SkydiveLaunch.shared.pending,initial:true)',
         '''        .onAppear { _ = ProxyPath.shared }
        .onChange(of:SkydiveLaunch.shared.pending,initial:true)''')
    edit(home,'                    Button { destination = .phone } label: {',
         '''                    NavigationLink {
                        StartupDetails()
                    } label: {
                        Label("启动诊断", systemImage:"timer")
                    }
                    Button { destination = .phone } label: {''')
    edit(home,"try diagnostics.delete(); dismiss()", "try diagnostics.delete(); StartupTrace.shared.clear(); dismiss()")
    model = app/"GlideReconnect.swift"
    edit(model,"func restorePhone() async throws","func restorePhone(trackStartup: Bool = false) async throws")
    edit(model,"        await prepare()","        if trackStartup { StartupTrace.shared.step(.discovery) }\n        await prepare()")
    edit(model,"            try await waitForPhone(selected)","            if trackStartup { StartupTrace.shared.step(.screen) }\n            try await waitForPhone(selected)")
    # More responsive local echo, same number of sends and same 15s retry budget.
    edit(app/"ExternalTunnel.swift",'''            try await Task.sleep(for: .milliseconds(200))
            if echo.received() { return }''','''            try await Task.sleep(for: .milliseconds(20))
            if echo.received() { return }
            try await Task.sleep(for: .milliseconds(180))
            if echo.received() { return }''')
    live = app/"GlideLive.swift"
    edit(live,'        diagnostics.finish(end)','''        StartupTrace.shared.end(end == .stopped || end == .setupInterrupted ? .cancelled : .failed)
        diagnostics.finish(end)''')
    edit(live,'                        diagnostics.firstSound()', '''                        StartupTrace.shared.end(.ready)
                        diagnostics.firstSound()''')
    edit(live,'                guard await AVAudioApplication.requestRecordPermission()', '''                StartupTrace.shared.step(.permission)
                guard await AVAudioApplication.requestRecordPermission()''')
    edit(live,'            } catch { if generation == id { stop(error.localizedDescription, failure) } }',
         '''            } catch {
                if generation == id {
                    let stage = StartupTrace.shared.current?.rawValue ?? "连接"
                    stop("「" + stage + "」" + error.localizedDescription, failure)
                }
            }''')
    edit(live,'''        try Self.activateAudio()
        let config = RTCConfiguration()
        config.sdpSemantics = .unifiedPlan
        mediaProxy = try SkydiveProxy.startMedia()
        if let local = mediaProxy {''','''        StartupTrace.shared.step(.proxy)
        let localProxy = try await SkydiveProxy.startMedia()
        if Task.isCancelled { localProxy?.stop(); throw CancellationError() }
        mediaProxy = localProxy
        StartupTrace.shared.step(.media)
        try Self.activateAudio()
        let config = RTCConfiguration()
        config.sdpSemantics = .unifiedPlan
        if let local = mediaProxy {
            config.bundlePolicy = .maxBundle''')
    edit(live,'        for _ in 0..<150 where pc.iceGatheringState != .complete { try await Task.sleep(for:.milliseconds(20)) }',
         '''        for _ in 0..<150 {
            if pc.iceGatheringState == .complete { break }
            if mediaProxy != nil, let local = pc.localDescription,
               StartupMetrics.relayReady(local.sdp) { break }
            try await Task.sleep(for:.milliseconds(20))
        }''')
    edit(live,'        let answer = try await account.answer(','''        StartupTrace.shared.step(.service)
        let answer = try await account.answer(''')
    edit(live,'        try await pc.setRemoteDescription(','''        StartupTrace.shared.step(.channel)
        try await pc.setRemoteDescription(''')
    edit(live,'        for _ in 0..<750 where data.readyState != .open { try await Task.sleep(for:.milliseconds(20)) }',
         '''        for _ in 0..<750 {
            if data.readyState == .open || data.readyState == .closed || data.readyState == .closing ||
               pc.iceConnectionState == .failed || pc.iceConnectionState == .closed { break }
            try await Task.sleep(for:.milliseconds(20))
        }''')
    edit(live,'无法打开 Skydive 指令通道。','实时指令通道未连接。请确认所选代理节点支持 UDP，并检查网络。')
    edit(live,'        diagnostics.connected()','''        StartupTrace.shared.step(.microphone)
        diagnostics.connected()''')
