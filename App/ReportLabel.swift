// Localize display only. Codable raw values remain compatible with existing reports.
enum ReportLabel {
    private static let labels: [String:String] = [
        "stopped":"手动停止","setupInterrupted":"准备中断","connectionFailed":"连接失败","phoneDisconnected":"手机已断开",
        "channelClosed":"通道已关闭","serviceEnded":"服务已结束","serviceError":"服务出错","confirmation":"需要确认",
        "safetyBlocked":"已被安全检查阻止","hangup":"挂断","invalidEvent":"事件无效","replyFailed":"回复失败",
        "launch":"启动应用","shortcut":"快捷指令","home":"主屏幕","move":"移动","click":"轻点","drag":"拖动","hold":"按住",
        "scroll":"滚动","hotkey":"组合键","press":"按键","text":"输入文字","release":"松开","wait":"等待","sleep":"延时",
        "inspect":"检查","confirm":"确认","feedback":"反馈","unknown":"未知","accepted":"已接受","processed":"已处理",
        "ended":"已结束","paused":"已暂停","oldView":"画面已过期","frameTimeout":"等待画面超时","screenChanged":"画面已变化",
        "safetyCheck":"安全检查","controlChanged":"控制状态变化","unreadable":"无法读取","inputUnavailable":"输入不可用",
        "invalidAction":"操作无效","unsupported":"不支持","deliveryFailed":"发送失败","contextChanged":"上下文已变化",
        "fineUp":"小幅上滑","fineDown":"小幅下滑","normalUp":"上滑","normalDown":"下滑","largeUp":"大幅上滑",
        "largeDown":"大幅下滑","horizontal":"水平滚动","help":"求助","progress":"进度","done":"完成","reply":"回复","cleared":"已清除",
        "calculator":"计算器","swipe":"滑动","type":"输入","running":"运行中","completed":"已完成","waiting":"等待中",
        "ready":"已就绪","failed":"失败","pending":"待处理","cancelled":"已取消","idle":"空闲","notArmed":"未启动",
        "ordinaryBackground":"普通后台","continuedProcessing":"持续处理"
    ]
    static func name(_ raw: String) -> String { labels[raw] ?? raw }
}
