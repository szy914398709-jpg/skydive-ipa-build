import SwiftUI
import Observation

// Separate from session history: failures before the first screen frame
// have no GlideReport. Save only fixed categories and millisecond counters.
@MainActor @Observable final class StartupTrace {
    static let shared = StartupTrace()
    private let key = "skydive.lastStartup.v1"
    private(set) var latest: StartupMetrics?
    private var origin: Double?
    private init() {
        if let data = UserDefaults.standard.data(forKey:key) {
            latest = try? JSONDecoder().decode(StartupMetrics.self,from:data)
        }
    }
    var current: StartupPhase? { origin == nil ? nil : latest?.steps.last?.phase }
    func begin(_ tap: Double) {
        origin = tap
        latest = StartupMetrics(carMode:UserDefaults.standard.bool(forKey:ProxyPath.preference))
        step(.tunnel)
    }
    func step(_ phase: StartupPhase) {
        guard !Task.isCancelled else { return }
        update(phase,.pending)
    }
    func end(_ outcome: StartupMetrics.Result) {
        update(nil,outcome)
        origin = nil
    }
    private func update(_ next: StartupPhase?, _ outcome: StartupMetrics.Result) {
        guard let origin, var data = latest else { return }
        data.advance(next,elapsedMs:Int((ProcessInfo.processInfo.systemUptime-origin)*1000),ending:outcome)
        latest = data
        if let encoded = try? JSONEncoder().encode(data) {
            UserDefaults.standard.set(encoded,forKey:key)
        }
    }
    func clear() {
        guard origin == nil else { return }
        latest = nil
        UserDefaults.standard.removeObject(forKey:key)
    }
}

struct StartupDetails: View {
    var body: some View {
        List {
            if let data = StartupTrace.shared.latest {
                Section("最近一次启动") {
                    LabeledContent("结果", value:data.result.rawValue)
                    LabeledContent("车载模式", value:data.carMode ? "开启" : "关闭")
                    LabeledContent("已记录耗时", value:String(format:"%.2f 秒",Double(data.total)/1000))
                }
                Section("分阶段耗时") {
                    ForEach(data.steps.indices,id:\.self) { i in
                        LabeledContent(data.steps[i].phase.rawValue,value:"\(data.steps[i].ms) 毫秒")
                    }
                }
                if data.result != .ready, let phase = data.steps.last?.phase {
                    Section("停在「\(phase.rawValue)」") { Text(phase.hint) }
                }
                Section {
                    Button("清除启动诊断",role:.destructive) { StartupTrace.shared.clear() }
                } footer: {
                    Text("仅在本机保留最近一次启动的阶段、耗时、结果和车载开关。异常退出时只统计到最后一次阶段切换。")
                }
            } else {
                Text("点「开始会话」后，这里会显示启动各阶段的耗时。")
            }
        }.navigationTitle("启动诊断")
    }
}
