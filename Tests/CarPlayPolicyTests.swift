import Foundation

@main struct CarPlayPolicyTests {
    static func main() {
        let suite = "io.skydive.test." + UUID().uuidString
        let store = UserDefaults(suiteName:suite)!
        defer { store.removePersistentDomain(forName:suite) }
        precondition(CarPlayPolicy.mode(in:store) == .follow)
        precondition(!CarPlayPolicy.cellularRequested(in:store))
        store.set(true,forKey:CarPlayPolicy.legacyKey)
        precondition(CarPlayPolicy.mode(in:store) == .cellular)
        precondition(CarPlayPolicy.cellularRequested(in:store))
        for mode in [CarPlayPolicy.follow,.system,.cellular] {
            store.set(mode.rawValue,forKey:CarPlayPolicy.modeKey)
            for event in [false,true,true,false,false,true,false] {
                CarPlayPolicy.record(connected:event,in:store)
                let expected = mode == .follow ? event : mode == .cellular
                precondition(CarPlayPolicy.cellularRequested(in:store) == expected)
                precondition(CarPlayPolicy.mode(in:store) == mode)
                precondition(store.bool(forKey:CarPlayPolicy.legacyKey))
            }
        }
        store.set("bad",forKey:CarPlayPolicy.modeKey)
        CarPlayPolicy.record(connected:true,in:store)
        precondition(!CarPlayPolicy.cellularRequested(in:store))
        print("CarPlay policy, migration and repeated event tests passed")
    }
}
