import Foundation

enum StartupPhase: String, Codable, Sendable {
    case tunnel = "WireGuard 隧道"
    case discovery = "查找已配对设备"
    case screen = "连接手机与首帧"
    case permission = "麦克风授权"
    case proxy = "网络与代理"
    case media = "建立本机媒体通道"
    case service = "请求实时会话"
    case channel = "连接指令通道"
    case microphone = "等待麦克风就绪"

    var hint: String {
        switch self {
        case .tunnel: return "只开启 WireGuard 的 Skydive 隧道。"
        case .discovery, .screen: return "保持手机解锁、竖屏并开启 Wi-Fi，先测试手机控制。"
        case .permission, .microphone: return "请检查麦克风权限，并在停车后测试麦克风。"
        case .proxy: return "查看蜂窝数据权限，再到应用内代理测试连接。"
        case .media: return "检查本地网络权限和音频设备。"
        case .service: return "测试 ChatGPT 连接，并核对登录与用量。"
        case .channel: return "HTTPS 成功也可能没有实时通道。请检查节点的 UDP 支持。"
        }
    }
}

struct StartupMetrics: Codable, Sendable {
    enum Result: String, Codable, Sendable {
        case pending = "未完成", ready = "已就绪", failed = "失败", cancelled = "已取消"
    }
    struct Timing: Codable, Sendable {
        let phase: StartupPhase
        var ms = 0
    }
    let carMode: Bool
    var steps: [Timing] = []
    var result: Result = .pending
    var total: Int { steps.reduce(0) { $0 + $1.ms } }

    mutating func advance(_ next: StartupPhase?, elapsedMs: Int, ending: Result = .pending) {
        guard result == .pending else { return }
        if !steps.isEmpty {
            let i = steps.count - 1
            let delta = max(0,elapsedMs-total)
            steps[i].ms += delta
        }
        if let next, steps.last?.phase != next { steps.append(Timing(phase:next)) }
        result = ending
    }

    // Only the proxy configuration uses a single bundled transport and
    // localhost TURN. Never shorten gathering for direct WebRTC.
    static func relayReady(_ sdp: String) -> Bool {
        let lines = sdp.split(whereSeparator: { $0.isNewline })
        return lines.contains { $0.hasPrefix("a=group:BUNDLE ") } &&
            lines.contains { $0.hasPrefix("a=candidate:") && $0.contains(" typ relay") }
    }
}
