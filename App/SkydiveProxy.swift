import Foundation
import Security
import SwiftUI

fileprivate struct ProxyNode: Codable, Sendable {
    let Name, Host, ID, SNI, Security, Flow, FP, Key, SID, ALPN: String
    let Port: Int
}
private struct Selection: Codable, Sendable {
    var nodes: [ProxyNode] = []
    var index = 0
    var enabled = false

    private static var key: [String:Any] {
        [kSecClass as String:kSecClassGenericPassword,
         kSecAttrService as String:(Bundle.main.bundleIdentifier ?? "Skydive") + ".proxy.v1",
         kSecAttrAccount as String:"selection"]
    }
    static func read() throws -> Selection {
        var item: CFTypeRef?
        var query = key
        query[kSecReturnData as String] = true
        let status = SecItemCopyMatching(query as CFDictionary,&item)
        if status == errSecItemNotFound { return Selection() }
        guard status == errSecSuccess, let data = item as? Data,
              let value = try? JSONDecoder().decode(Selection.self,from:data),
              value.nodes.indices.contains(value.index) else {
            throw GlideError("无法读取代理配置，请解锁手机后重试。")
        }
        return value
    }
    func save() throws {
        var status: OSStatus
        if nodes.isEmpty {
            status = SecItemDelete(Self.key as CFDictionary)
            if status == errSecItemNotFound { return }
        } else {
            let fields: [String:Any] = [kSecValueData as String:try JSONEncoder().encode(self),
                kSecAttrAccessible as String:kSecAttrAccessibleWhenUnlockedThisDeviceOnly]
            status = SecItemUpdate(Self.key as CFDictionary,fields as CFDictionary)
            if status == errSecItemNotFound {
                status = SecItemAdd(Self.key.merging(fields){ _,v in v } as CFDictionary,nil)
            }
        }
        guard status == errSecSuccess else { throw GlideError("钥匙串写入失败（\(status)）。请先解锁手机或仅导入单个节点。") }
    }
    var active: ProxyNode? { enabled ? nodes[index] : nil }
}

enum SkydiveProxy {
    private struct Command: Encodable, Sendable {
        let op: String
        var node: ProxyNode? = nil
        var text: String? = nil
        var format: String? = nil
        var url: String? = nil
        var method: String? = nil
        var headers: [String:String]? = nil
        var body: Data? = nil
        var timeout: Int? = nil
        var token: String? = nil
        var route: ProxyRoute? = nil
    }
    private struct Reply: Decodable { let status: Int; let body: Data }
    private struct Batch: Decodable { let Nodes: [ProxyNode]?; let Skipped: Int?; let Issue: String? }
    struct Media: Decodable, Sendable {
        let port: Int
        let user, password: String
        @MainActor func stop() {
            _ = try? SkydiveProxy.call(Command(op:"close",token:user))
            ProxyPath.shared.release(token:user)
        }
    }
    private static func call(_ command: Command) throws -> Data {
        let bytes = try JSONEncoder().encode(command)
        return try bytes.withUnsafeBytes { (raw: UnsafeRawBufferPointer) -> Data in
            guard let result = skydive_proxy(raw.baseAddress,Int32(raw.count)) else {
                throw GlideError("代理请求失败。请检查节点协议、连接和 UDP 支持。")
            }
            defer { free(result) }
            return Data(bytes:result,count:strlen(result))
        }
    }
    fileprivate static func reset() { _ = try? call(Command(op:"reset")) }
    fileprivate static func load(_ text: String, format: String) async throws -> ([ProxyNode],Int) {
        guard text.utf8.count <= 2_097_152 else { throw GlideError("订阅超过 2 MB。") }
        guard let raw = try? await Task.detached(operation: { try call(Command(op:"import",text:text,format:format)) }).value,
              let batch = try? JSONDecoder().decode(Batch.self,from:raw) else {
            throw GlideError("导入组件无法解码结果，请尝试单个节点。")
        }
        if let issue = batch.Issue { throw GlideError(issue) }
        guard let nodes = batch.Nodes, !nodes.isEmpty else { throw GlideError("没有可导入的节点。") }
        return (nodes,batch.Skipped ?? 0)
    }
    @MainActor static func startMedia() async throws -> Media? {
        guard let node = try Selection.read().active else { return nil }
        let route = try await ProxyPath.shared.route()
        try Task.checkCancellation()
        let bytes = try call(Command(op:"turn",node:node,route:route))
        let media = try JSONDecoder().decode(Media.self,from:bytes)
        ProxyPath.shared.pin(route,token:media.user)
        return media
    }
    private static let direct = URLSession(configuration:.ephemeral)
    static func data(for request: URLRequest) async throws -> (Data,URLResponse) {
        guard let node = try Selection.read().active else {
            return try await direct.data(for:request)
        }
        return try await send(request,node)
    }
    fileprivate static func check(_ node: ProxyNode) async throws -> Int {
        let url = URL(string:"https://chatgpt.com/")!
        let (_,response) = try await send(URLRequest(url:url,timeoutInterval:14),node)
        return (response as? HTTPURLResponse)?.statusCode ?? 0
    }
    private static func send(_ request:URLRequest,_ node:ProxyNode) async throws -> (Data,URLResponse) {
        try Task.checkCancellation()
        guard let url = request.url else { throw GlideError("Missing URL.") }
        let route = try await ProxyPath.shared.route()
        try Task.checkCancellation()
        let command = Command(op:"http",node:node,url:url.absoluteString,method:request.httpMethod ?? "GET",
                              headers:request.allHTTPHeaderFields,body:request.httpBody,timeout:Int(request.timeoutInterval),route:route)
        let raw = try await Task.detached { try call(command) }.value
        try Task.checkCancellation()
        let reply = try JSONDecoder().decode(Reply.self,from:raw)
        guard let response = HTTPURLResponse(url:url,statusCode:reply.status,httpVersion:nil,headerFields:nil) else {
            throw GlideError("Invalid HTTP response.")
        }
        return (reply.body,response)
    }
}

struct ProxySettings: View {
    @State private var selection = Selection()
    @AppStorage(CarPlayPolicy.modeKey) private var policy: CarPlayPolicy = CarPlayPolicy.mode()
    @AppStorage(CarPlayPolicy.eventKey) private var carConnected = false
    private var carMode: Bool { policy.usesCellular(connected:carConnected) }
    @State private var text = ""
    @State private var format = "rocket"
    @State private var message = ""
    @State private var working = false
    @State private var deleting = false
    @State private var loaded = false
    @Environment(\.scenePhase) private var phase
    private func persist(_ next: Selection) {
        do {
            try next.save()
            selection = next
            if !next.enabled && policy == .cellular { policy = .follow }
            SkydiveProxy.reset()
            message = next.nodes.isEmpty ? "已删除本机代理配置。" : (next.enabled ? "已启用所选节点。" : "已保存，代理未开启。")
        } catch { message = error.localizedDescription }
    }
    private func loadNodes() {
        let input = text
        text = ""
        working = true
        message = "正在导入…"
        Task {
            defer { working = false }
            do {
                let (nodes,skipped) = try await SkydiveProxy.load(input,format:format)
                let next = Selection(nodes:nodes)
                try next.save()
                selection = next
                if policy == .cellular { policy = .follow }
                SkydiveProxy.reset()
                message = "已保存 \(nodes.count) 个节点，跳过 \(skipped) 项。请选节点、测试并开启。"
            } catch let error as GlideError { message = error.message + " 原配置已保留。" }
              catch { message = "本机保存失败，原配置已保留。" }
        }
    }
    var body: some View {
        Form {
            Section {
                Picker("订阅格式",selection:$format) {
                    Text("小火箭兼容").tag("rocket")
                    Text("Clash Meta").tag("clash")
                    Text("V2Ray").tag("v2ray")
                    Text("通用").tag("standard")
                }
                SecureField("HTTPS 订阅、一键链接或 vless://",text:$text)
                    .textInputAutocapitalization(.never).autocorrectionDisabled().privacySensitive()
                Button(selection.nodes.isEmpty ? "导入节点" : "重新导入并替换节点") { loadNodes() }
                    .disabled(text.isEmpty || !loaded)
            } header: { Text("导入小火箭订阅") }
              footer: { Text("导入时先打开小火箭。格式只影响订阅下载，失败可换格式后重新粘贴。支持 VLESS TCP + TLS / REALITY，含 Vision。仅使用可信地址。始终校验 TLS 证书，不沿用跳过验证选项。成功后替换本机节点并关闭应用内代理，不保存订阅网址。") }
            if !selection.nodes.isEmpty {
                Section {
                    Picker("节点",selection:Binding(get:{selection.index},set:{ value in
                        var next = selection
                        next.index = value
                        persist(next)
                    })) {
                        ForEach(selection.nodes.indices,id:\.self) { i in
                            Text(verbatim:selection.nodes[i].Name).tag(i)
                        }
                    }.pickerStyle(.navigationLink).privacySensitive()
                    Toggle("应用内代理",isOn:Binding(get:{selection.enabled},set:{ value in
                        var next = selection
                        next.enabled = value
                        persist(next)
                    }))
                } footer: { Text("实时语音需要节点支持 UDP。系统浏览器不走应用内代理。") }
                Section {
                    Picker("车载模式",selection:$policy) {
                        Text("跟随 CarPlay").tag(CarPlayPolicy.follow)
                        Text("系统选路").tag(CarPlayPolicy.system)
                        Text("始终使用蜂窝").tag(CarPlayPolicy.cellular)
                    }.disabled(!selection.enabled)
                    .onChange(of:policy) { _,_ in
                        ProxyPath.shared.observeCellular(carMode)
                        message = ""
                    }
                    if policy == .follow {
                        LabeledContent("最近的 CarPlay 信号",value:carConnected ? "已连接" : "已断开或未设置")
                        NavigationLink {
                            CarPlayGuide()
                        } label: {
                            Label("设置自动切换",systemImage:"car.fill")
                        }
                    }
                    LabeledContent("下次代理连接",value:carMode ? "蜂窝网络" : "系统选路")
                    Button("测试 ChatGPT 连接") {
                        working = true
                        message = "正在通过所选节点测试 HTTPS…"
                        Task {
                            defer { working = false }
                            do {
                                let path = carMode ? "蜂窝代理" : "系统选路"
                                let start = ProcessInfo.processInfo.systemUptime
                                let status = try await SkydiveProxy.check(selection.nodes[selection.index])
                                let ms = Int((ProcessInfo.processInfo.systemUptime-start)*1000)
                                message = "\(path) · HTTP \(status) · \(ms) 毫秒。仅测 HTTPS，不验证登录或实时语音。"
                            } catch let error as GlideError { message = error.message }
                              catch { message = "测试未完成，请检查网络和节点。" }
                        }
                    }
                } footer: { Text("请先开启应用内代理。跟随模式需在快捷指令中设置两条自动化。使用蜂窝数据会消耗流量，不切换系统 VPN。请在停车后操作。") }
            }
            if working || !message.isEmpty {
                Section { if working { ProgressView() }; Text(message).font(.callout) }
            }
            Section {
                Text("先用小火箭完成浏览器登录，再切回 WireGuard 的 Skydive 隧道。启动会话前关闭小火箭，保持 WireGuard 开启。")
                if !selection.nodes.isEmpty {
                    Button("删除本机代理配置",role:.destructive) { deleting = true }
                }
            } footer: { Text("凭据仅存本机钥匙串。不会读取小火箭的数据，也不会自动更新订阅。") }
        }
        .navigationTitle("应用内代理")
        .interactiveDismissDisabled(working)
        .navigationBarBackButtonHidden(working)
        .disabled(working)
        .onAppear {
            do { selection = try Selection.read(); loaded = true }
            catch { message = error.localizedDescription }
        }
        .onChange(of:phase) { _,new in if new == .background { text = "" } }
        .alert("删除已导入的节点？",isPresented:$deleting) {
            Button("删除",role:.destructive) { persist(Selection()) }
            Button("取消",role:.cancel) {}
        }
    }
}

private struct CarPlayGuide: View {
    var body: some View {
        List {
            Section("首次设置 · 请停车后操作") {
                Text("在快捷指令 → 自动化 → ＋ → CarPlay 车载中分别创建下面两条自动化。两条都选「立即运行」，新建空白自动化，搜索 Skydive。")
            }
            Section("1 · 连接时") {
                Text("添加 Skydive 的「CarPlay 已连接」。下一次代理连接将使用蜂窝数据。")
            }
            Section("2 · 断开时") {
                Text("添加 Skydive 的「CarPlay 已断开」。下一次代理连接恢复系统选路。")
            }
            Section("验证") {
                Text("连接或断开车机后，返回应用内代理查看信号和下次代理连接。若错过断开事件，可手动运行断开动作或选择系统选路。")
                Text("仅记录最后一次事件，不读取车名和无线网络名称。两条动作不会开启共享、控制手机或切换 VPN，已建立的会话不会迁移。")
            }
        }.navigationTitle("设置自动切换")
    }
}
