import Foundation

@main
struct SessionShortcutTests {
    @MainActor static func main() {
        let launch = SkydiveLaunch()
        for active in [false,true] {
            for connecting in [false,true] {
                for confirming in [false,true] {
                    let busy = active || connecting || confirming
                    func test(_ a: SessionShortcut, _ want: SessionShortcut.Decision) {
                        precondition(a.route(active:active, connecting:connecting, confirming:confirming) == want)
                    }
                    test(.start, busy ? .ignore : .begin)
                    test(.stop, .end)
                    test(.toggle, busy ? .end : .begin)
                }
            }
        }
        launch.request(.start,now:0)
        precondition(launch.consume(now:11) == nil)
        launch.request(.start,now:15)
        precondition(launch.consume(now:16) == .start)
        precondition(launch.consume(now:16) == nil)
        launch.request(.toggle,now:20)
        launch.request(.toggle,now:21)
        precondition(launch.consume(now:21) == .stop)
        launch.request(.stop,now:30)
        launch.request(.start,now:31)
        precondition(launch.consume(now:32) == .stop)
        print("Checked 24 session transitions, single consumption, expiry and stop priority")
    }
}
