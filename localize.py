"""Localize only the pinned Swift sources, before Xcode compilation."""
from pathlib import Path
import json, re, shutil

def install(here, app, edit):
    for f in ("StartSkydiveIntent.swift", "SessionShortcut.swift", "ReportLabel.swift"):
        shutil.copyfile(here/"App"/f,app/f)
    home = app/"GlideHome.swift"
    edit(home, "guard phase == .active, SkydiveLaunch.shared.consume() else { return }", """guard phase == .active, let command = SkydiveLaunch.shared.consume() else { return }
        switch command.route(active: live.active, connecting: reconnect != nil, confirming: share) {
        case .end:
            reconnect?.cancel()
            if live.active { live.stop() }
            share = false
            showReply = false
            return
        case .ignore: return
        case .begin: break
        }""")
    edit(home,'Section("Set up the Action Button") {','''Section("用 Siri 控制会话") {
                                Text("对 Siri 说「开始 Skydive 会话」或「停止 Skydive 会话」。")
                                Text("想用自己的短语？在「快捷指令」中新建指令，添加 Skydive 的「开始会话」或「停止会话」，用你想说的短语命名。")
                                Text("请先开启 WireGuard 的 Skydive 隧道。首次使用请在应用内完成授权。")
                            }
                            Section("Set up the Action Button") {''')
    edit(home,'run.end?.rawValue','run.end.map { ReportLabel.name($0.rawValue) }')
    edit(home,'action.notice?.rawValue.capitalized ?? action.kind.rawValue.capitalized','ReportLabel.name(action.notice?.rawValue ?? action.kind.rawValue)')
    edit(home,'Text(scroll.rawValue)','Text(ReportLabel.name(scroll.rawValue))')
    edit(home,'window.remaining + " left"','"剩余 " + window.remaining')
    edit(home,'"%.2f%% used"','"已用 %.2f%%"')
    edit(app/"BrowserLogin.swift",r"text/plain\r\nConnection: close\r\n\r\nReturn to Skydive to finish.",r"text/plain; charset=utf-8\r\nConnection: close\r\n\r\n请返回 Skydive 完成登录。")
    agent=app/"GlideAgent.swift"
    edit(agent,'case "scroll down", "scroll up":','case "scroll down", "scroll up", "向下滚动", "向上滚动":')
    edit(agent,'words == "scroll down" ?', '(words == "scroll down" || words == "向下滚动") ?')
    edit(agent,'guard raw.lowercased().hasPrefix("type ")','guard raw.lowercased().hasPrefix("type ") || raw.hasPrefix("输入 ")')
    edit(agent,'raw.dropFirst(5)','raw.dropFirst(raw.hasPrefix("输入 ") ? 3 : 5)')
    edit(agent,'guard raw.lowercased().hasPrefix("tap ")','guard raw.lowercased().hasPrefix("tap ") || raw.hasPrefix("轻点 ")')
    edit(agent,'raw.dropFirst(4)','raw.dropFirst(raw.hasPrefix("轻点 ") ? 3 : 4)')
    edit(app/"ProbeModel.swift",r'Sequence stopped: \(sequenceGate.stopReason ?? "unknown"). Reconnect to try again.',r'序列已停止（\(sequenceGate.stopReason ?? "未知")）。请重新连接后重试。')
    edit(app/"ProbeModel.swift",r'Verification failed: \(event.code ?? "unknown") at \(event.stage ?? "unknown").',r'验证失败（\(event.code ?? "未知")），阶段为 \(event.stage ?? "未知")。')
    edit(app/"ContinuedWork.swift",r'images; input plan \(progress.selectedInputFinished ? "captured" : "pending")',r'帧画面，输入计划\(progress.selectedInputFinished ? "已捕捉" : "待执行")')
    edit(app/"SequencePanel.swift",r'Tap \(action.step): \(action.commandAccepted ? "accepted" : action.commandAttempted ? "attempted" : "not attempted")',r'第 \(action.step) 次轻点 · \(action.commandAccepted ? "已接受" : action.commandAttempted ? "已尝试" : "未尝试")')
    edit(app/"AgentRunnerPanel.swift",r'Execution: \(run.report.executionMode) · first decision after \(run.report.minimumBackgroundSeconds, specifier: "%.0f") seconds',r'执行方式 · \(ReportLabel.name(run.report.executionMode))，\(run.report.minimumBackgroundSeconds, specifier: "%.0f") 秒后首次决策')
    for p in ("Config/Info.plist","Config/Activity.plist"):
        edit(Path(p),"<key>CFBundleVersion</key><string>78</string>","<key>CFBundleVersion</key><string>79</string>")
    edit(Path("Config/Info.plist"),"Share your voice with OpenAI during a live session.","实时会话需要使用麦克风将你的声音共享给 OpenAI。")
    edit(Path("Config/Info.plist"),"Skydive uses the local network to find and pair with this iPhone so you can control it by voice.","Skydive 通过本地网络查找并配对这台 iPhone，以便用语音操作手机。")
    phrases = {
        "Start $":"开始 $ 会话", "Start a session in $":"用 $ 开始会话",
        "Stop $":"停止 $ 会话", "End my session in $":"结束 $ 会话",
        "Toggle my session in $":"切换 $ 会话"
    }
    for lang in ("en","zh-Hans"):
        folder = app / (lang+".lproj")
        folder.mkdir(exist_ok=True)
        strings = "".join(f'"{k}" = "{v if lang != "en" else k}";\n' for k,v in phrases.items())
        (folder/"AppShortcuts.strings").write_text(strings.replace("$","$"+"{applicationName}"),encoding="utf8")

    table=json.loads((here/"App/Chinese.json").read_text(encoding="utf8"))
    table.update({"Scroll down":"向下滚动","Tap General":"轻点 通用","Type Hello":"输入 Hello"})
    seen=set()
    def replace(m):
        key=m.group(1)
        if key not in table: return m.group()
        seen.add(key)
        return '"'+table[key]+'"'
    for directory in [app, app.parent/"SharedBrand",app.parent/"SkydiveActivity"]:
        for p in sorted(directory.glob("*.swift")):
            src=p.read_text(encoding="utf8")
            text=re.sub(r'"((?:\\.|[^"\\\n])*)"',replace,src)
            if p.stem in ("AccountUsage","GlideHome","SequencePanel"):
                for unit,zh in [("hour","小时"),("min","分钟"),("ms","毫秒"),("s","秒")]:
                    text=text.replace(') '+unit+'"',') '+zh+'"')
            if p == home:
                text=text.replace(r'\(action.result.rawValue)', r'\(ReportLabel.name(action.result.rawValue))')
            if p.stem=="GlidePanel":
                text=text.replace("输入 Scroll up 或 Scroll down 滚动，Tap 加唯一的可见标签轻点，Type 加文字输入","输入「向上滚动」或「向下滚动」，用「轻点 标签」选择唯一的可见标签，用「输入 文字」输入内容")
            if p.stem in ("AgentRunnerPanel","SequencePanel","GlidePanel"):
                for field in ("model.sequence.status","run.demo","run.report.runner.status.rawValue.capitalized","run.report.runner.status.rawValue"):
                    text=text.replace("\\("+field+")","\\(ReportLabel.name("+field.removesuffix(".capitalized")+"))")
            if src!=text: p.write_text(text,encoding="utf8")
    assert not set(table)-seen, sorted(set(table)-seen)
    print("Applied",len(seen),"localized strings")
    edit(Path("Scripts/test-live.sh"),'alerts ? "Message" : "Example"','alerts ? "消息" : "Example"')
