import AppKit

let app = NSApplication.shared
app.setActivationPolicy(.regular)
app.activate(ignoringOtherApps: true)
let bundle = Bundle.main
let productIcon = bundle.url(forResource: "CodeTinue", withExtension: "icns").flatMap { NSImage(contentsOf: $0) }
let version = bundle.object(forInfoDictionaryKey: "CodeTinueVersion") as? String ?? ""
let manager = bundle.bundleURL.appendingPathComponent("Contents/Helpers/continue")

func prompt(_ title: String, _ text: String, _ buttons: [String]) -> Int {
    let alert = NSAlert()
    if let productIcon { alert.icon = productIcon }
    alert.messageText = title
    alert.informativeText = text
    for label in buttons { alert.addButton(withTitle: label) }
    return alert.runModal().rawValue - NSApplication.ModalResponse.alertFirstButtonReturn.rawValue
}

func perform(_ action: String) {
    let task = Process()
    let pipe = Pipe()
    task.executableURL = manager
    task.arguments = [action]
    task.standardOutput = pipe
    task.standardError = pipe
    task.standardInput = FileHandle.nullDevice
    let progress = NSAlert()
    if let productIcon { progress.icon = productIcon }
    progress.messageText = "CodeTinue"
    progress.informativeText = ["install": "正在核对版本与启用状态。首次使用请在配对窗口扫码。",
        "pair": "请在本机配对窗口操作。", "revoke": "正在撤销本机授权…", "uninstall": "正在撤销并移除插件…"][action]!
    let spinner = NSProgressIndicator()
    spinner.style = .spinning
    spinner.startAnimation(nil)
    progress.accessoryView = spinner
    progress.addButton(withTitle: "请稍候").isEnabled = false
    task.terminationHandler = { _ in
        DispatchQueue.main.async { NSApplication.shared.stopModal() }
    }
    do { try task.run() } catch {
        _ = prompt("无法启动管理组件", "请使用完整的 CodeTinue 安装包。", ["好"])
        return
    }
    progress.runModal()
    progress.window.orderOut(nil)
    task.waitUntilExit()
    let output = String(decoding: pipe.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
        .trimmingCharacters(in: .whitespacesAndNewlines)
    let ok = task.terminationStatus == 0
    let message = action == "revoke" ? "本机已停止共享并删除授权。请在旧手机移除对应记录。" :
        "已撤销授权，移除插件和专用来源。可以将管理工具移到废纸篓。"
    _ = prompt(ok ? "CodeTinue" : "操作未完成",
               output.isEmpty ? (ok && ["revoke", "uninstall"].contains(action) ? message : "请检查本机组件和目录权限。") : output, ["好"])
}

let choice = prompt("CodeTinue · " + version,
    "本地测试版 · 仅在你的 iPhone 上只读查看进展。\n\n安装会添加专用插件源并启动本机后台服务。首次共享前需在 Mac 确认。升级保留已有授权，禁用时暂停更新。\n\n这里只管理 CodeTinue，不改变旧版插件的绑定。",
    ["安装或更新并连接", "配对或恢复", "撤销手机授权", "卸载插件", "退出"])
switch choice {
case 0: perform("install")
case 1: perform("pair")
case 2, 3:
    let uninstall = choice == 3
    let label = uninstall ? "撤销并卸载" : "撤销授权"
    let detail = uninstall
        ? "将停止共享、删除本机手机授权，并移除 CodeTinue 插件和专用来源。不会删除 Codex 会话或其他插件。"
        : "将立即停止共享并删除这台 Mac 上的手机授权。插件会保留。再次连接需要重新扫码。"
    if prompt(label + "？", detail, ["取消", label]) == 1 {
        perform(uninstall ? "uninstall" : "revoke")
    }
default: break
}
