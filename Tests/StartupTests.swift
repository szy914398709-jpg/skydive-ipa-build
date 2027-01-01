import Foundation

@main struct StartupTests {
    static func main() throws {
        let host = "a=group:BUNDLE 0 1\r\na=candidate:1 1 udp 1 127.0.0.1 123 typ host\r\n"
        let relay = "a=candidate:2 1 udp 1 192.0.2.1 54321 typ relay raddr 0.0.0.0\r\n"
        precondition(!StartupMetrics.relayReady(host))
        precondition(!StartupMetrics.relayReady(relay))
        precondition(StartupMetrics.relayReady(host+relay))
        var m = StartupMetrics(carMode:true)
        m.advance(.tunnel,elapsedMs:0)
        m.advance(.screen,elapsedMs:23)
        m.advance(.service,elapsedMs:1323)
        m.advance(nil,elapsedMs:4645,ending:.failed)
        m.advance(.microphone,elapsedMs:5000)
        let bytes = try JSONEncoder().encode(m)
        let report = try JSONDecoder().decode(StartupMetrics.self,from:bytes)
        precondition(report.steps.map(\.ms)==[23,1300,3322])
        precondition(report.total==4645 && report.result == .failed && report.carMode)
        for outcome in [StartupMetrics.Result.cancelled,.ready] {
            var run = StartupMetrics(carMode:false)
            run.advance(.tunnel,elapsedMs:0)
            run.advance(nil,elapsedMs:300,ending:outcome)
            run.advance(nil,elapsedMs:700,ending:.failed)
            precondition(run.total==300 && run.result==outcome)
        }
        print("Startup timing and relay tests passed")
    }
}
