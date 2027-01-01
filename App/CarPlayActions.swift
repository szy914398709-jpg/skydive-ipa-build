import AppIntents
import Foundation

// No launch request, network call, account access, or media activation.
// These actions can run as personal automations while the phone is locked.
struct CarPlayConnectedIntent: AppIntent {
    static let title: LocalizedStringResource = "CarPlay 已连接"
    static let description = IntentDescription("通知 Skydive 车机已连接。跟随模式下，下一次代理连接使用蜂窝数据。不会开始会话。")
    static var supportedModes: IntentModes { .background }
    static var authenticationPolicy: IntentAuthenticationPolicy { .alwaysAllowed }
    static var isDiscoverable: Bool { true }

    @MainActor func perform() async throws -> some IntentResult {
        CarPlayPolicy.record(connected:true)
        return .result()
    }
}

struct CarPlayDisconnectedIntent: AppIntent {
    static let title: LocalizedStringResource = "CarPlay 已断开"
    static let description = IntentDescription("通知 Skydive 车机已断开。跟随模式下，下一次代理连接恢复系统选路。不会停止会话。")
    static var supportedModes: IntentModes { .background }
    static var authenticationPolicy: IntentAuthenticationPolicy { .alwaysAllowed }
    static var isDiscoverable: Bool { true }

    @MainActor func perform() async throws -> some IntentResult {
        CarPlayPolicy.record(connected:false)
        return .result()
    }
}
