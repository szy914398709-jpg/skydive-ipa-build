import Foundation
import Network

struct ProxyRoute: Encodable, Sendable {
    let interface: String
    let generation: UInt64
}

// Observe interface changes without collecting network names or addresses.
// Apply changes at a new request boundary, never tear down an active call.
@MainActor final class ProxyPath {
    static let shared = ProxyPath()
    static let preference = "skydive.cellularProxy.v1"
    private let system = NWPathMonitor()
    private var cellular: NWPathMonitor?
    private var generation: UInt64 = 0
    private var previous: NWPath?

    private init() {
        system.pathUpdateHandler = { [weak self] path in
            Task { @MainActor in
                guard let self else { return }
                if let previous = self.previous, previous != path { self.generation &+= 1 }
                self.previous = path
            }
        }
        system.start(queue: .main)
        observeCellular(UserDefaults.standard.bool(forKey: Self.preference))
    }

    func observeCellular(_ enabled: Bool) {
        if enabled && cellular == nil {
            let monitor = NWPathMonitor(requiredInterfaceType: .cellular)
            monitor.pathUpdateHandler = { _ in }
            monitor.start(queue: .main)
            cellular = monitor
        } else if !enabled {
            cellular?.cancel()
            cellular = nil
        }
    }

    func route() async throws -> ProxyRoute {
        let car = UserDefaults.standard.bool(forKey: Self.preference)
        observeCellular(car)
        guard let monitor = cellular else {
            return ProxyRoute(interface: "", generation: generation)
        }
        // Some iPhones need time to activate the secondary path.
        for attempt in 0...20 {
            try Task.checkCancellation()
            guard monitor === cellular else { throw CancellationError() }
            let path = monitor.currentPath
            if path.status == .satisfied, path.usesInterfaceType(.cellular),
               let iface = path.availableInterfaces.first(where: { $0.type == .cellular }),
               !iface.name.isEmpty {
                return ProxyRoute(interface: iface.name, generation: generation)
            }
            if attempt < 20 { try await Task.sleep(for: .milliseconds(100)) }
        }
        throw GlideError("车载模式未找到蜂窝网络。请允许 Skydive 使用蜂窝数据，或关闭车载模式。")
    }
}
