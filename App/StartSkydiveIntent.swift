import AppIntents
import Foundation

struct StartSkydiveIntent: AppIntent {
    static let title: LocalizedStringResource = "开始会话"
    static let description = IntentDescription("打开 Skydive，按共享设置将屏幕和麦克风共享给 OpenAI。")
    static var supportedModes: IntentModes { .foreground(.immediate) }
    static var authenticationPolicy: IntentAuthenticationPolicy { .requiresLocalDeviceAuthentication }
    @MainActor func perform() async throws -> some IntentResult {
        SkydiveLaunch.shared.request(.start)
        return .result()
    }
}

struct StopSkydiveIntent: AppIntent {
    static let title: LocalizedStringResource = "停止会话"
    static let description = IntentDescription("结束 Skydive 会话并停止共享，或取消正在建立的连接。")
    static var supportedModes: IntentModes { .foreground(.immediate) }
    static var authenticationPolicy: IntentAuthenticationPolicy { .requiresLocalDeviceAuthentication }
    @MainActor func perform() async throws -> some IntentResult {
        SkydiveLaunch.shared.request(.stop)
        return .result()
    }
}

struct ToggleSkydiveIntent: AppIntent {
    static let title: LocalizedStringResource = "切换会话"
    static let description = IntentDescription("空闲时开始共享屏幕和麦克风。正在连接时取消，正在共享或暂停时结束。")
    static var supportedModes: IntentModes { .foreground(.immediate) }
    static var authenticationPolicy: IntentAuthenticationPolicy { .requiresLocalDeviceAuthentication }
    @MainActor func perform() async throws -> some IntentResult {
        SkydiveLaunch.shared.request(.toggle)
        return .result()
    }
}

struct SkydiveShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: StartSkydiveIntent(), phrases: [
            "Start \(.applicationName)",
            "Start a session in \(.applicationName)"
        ], shortTitle: "开始会话", systemImageName: "waveform")
        AppShortcut(intent: StopSkydiveIntent(), phrases: [
            "Stop \(.applicationName)",
            "End my session in \(.applicationName)"
        ], shortTitle: "停止会话", systemImageName: "stop.circle")
        AppShortcut(intent: ToggleSkydiveIntent(), phrases: [
            "Toggle my session in \(.applicationName)"
        ], shortTitle: "切换会话", systemImageName: "playpause.circle")
    }
}
