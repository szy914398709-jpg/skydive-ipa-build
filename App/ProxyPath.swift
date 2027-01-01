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
    // Keep all requests in a media session on the same engine, even if
    // Shortcuts receives an event while the offer is being negotiated.
    private var session: (token:String, route:ProxyRoute)?
    func pin(_ route:ProxyRoute, token:String) { session = (token,route) }
    func release(token:String) {
        if session?.token == token { session = nil }
    }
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
        observeCellular(CarPlayPolicy.cellularRequested())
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
        if let session { return session.route }
        let car = CarPlayPolicy.cellularRequested()
        observeCellular(car)
        guard let monitor = cellular else {
            return ProxyRoute(interface: "", generation: generation)
        }
        // Some iPhones need time to activate the secondary path.
        for attempt in 0...20 {
            try Task.checkCancellation()
            if let session { return session.route }
            guard monitor === cellular else { throw CancellationError() }
            if !CarPlayPolicy.cellularRequested() {
                observeCellular(false)
                return ProxyRoute(interface:"",generation:generation)
            }
            let path = monitor.currentPath
            if path.status == .satisfied, path.usesInterfaceType(.cellular),
               let iface = path.availableInterfaces.first(where: { $0.type == .cellular }),
               !iface.name.isEmpty {
                return ProxyRoute(interface: iface.name, generation: generation)
            }
            if attempt < 20 { try await Task.sleep(for: .milliseconds(100)) }
        }
        throw GlideError("车载模式未找到蜂窝网络。请允许 Skydive 使用蜂窝数据，或选择系统选路。")
    }
}
