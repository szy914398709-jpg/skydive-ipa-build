import Foundation
import Observation

enum SessionShortcut: Sendable {
    case start, stop, toggle
    enum Decision: Equatable { case begin, end, ignore }

    func route(active: Bool, connecting: Bool, confirming: Bool) -> Decision {
        let busy = active || connecting || confirming
        switch self {
        case .stop: return .end
        case .start: return busy ? .ignore : .begin
        case .toggle: return busy ? .end : .begin
        }
    }
}

// Only hand off to the foreground app. Nothing persists across process exit.
@MainActor @Observable final class SkydiveLaunch {
    static let shared = SkydiveLaunch()
    private(set) var pending: UUID?
    private var action = SessionShortcut.stop
    private var sent = 0.0

    func request(_ newAction: SessionShortcut, now: Double = ProcessInfo.processInfo.systemUptime) {
        // A second toggle while a start is still pending cancels it.
        if pending != nil && (0...10).contains(now - sent) {
            if action == .stop || newAction == .start { return }
            action = .stop
        } else {
            action = newAction
        }
        sent = now
        pending = UUID()
    }
    func consume(now: Double = ProcessInfo.processInfo.systemUptime) -> SessionShortcut? {
        guard pending != nil else { return nil }
        pending = nil
        return (0...10).contains(now - sent) ? action : nil
    }
}
