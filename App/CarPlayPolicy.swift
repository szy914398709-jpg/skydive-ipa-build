import Foundation

// Only the last event is persisted. Neither an SSID nor a vehicle identifier
// is needed. Repeated or missed events can be corrected with the same action.
enum CarPlayPolicy: String, Sendable {
    case follow, system, cellular

    static let modeKey = "skydive.carPolicy.v1"
    static let eventKey = "skydive.carConnected.v1"
    static let legacyKey = "skydive.cellularProxy.v1"

    static func mode(in store: UserDefaults = .standard) -> Self {
        if let raw = store.string(forKey:modeKey) {
            return Self(rawValue:raw) ?? .system
        }
        return store.bool(forKey:legacyKey) ? .cellular : .follow
    }

    func usesCellular(connected: Bool) -> Bool {
        self == .cellular || (self == .follow && connected)
    }

    static func cellularRequested(in store: UserDefaults = .standard) -> Bool {
        mode(in:store).usesCellular(connected:store.bool(forKey:eventKey))
    }

    static func record(connected: Bool, in store: UserDefaults = .standard) {
        store.set(connected,forKey:eventKey)
    }
}
