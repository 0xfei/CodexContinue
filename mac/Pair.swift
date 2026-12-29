import AppKit
import CoreImage

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let mode = CommandLine.arguments.last
let value = String(decoding: FileHandle.standardInput.readDataToEndOfFile(), as: UTF8.self)
let alert = NSAlert()
// This helper runs outside the manager bundle, including from Codex's cache.
let icon = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
    .deletingLastPathComponent().appendingPathComponent("assets/icon.png")
if let image = NSImage(contentsOf: icon) {
  app.applicationIconImage = image
  alert.icon = image
}
alert.messageText = "CodeTinue"
if mode == "qr" {
  guard let f = CIFilter(name: "CIQRCodeGenerator") else { exit(1) }
  f.setValue(Data(value.utf8), forKey: "inputMessage")
  f.setValue("M", forKey: "inputCorrectionLevel")
  guard let image = f.outputImage else { exit(1) }
  let size = image.extent.insetBy(dx: -5, dy: -5)
  let padded = image.composited(over: CIImage(color: .white).cropped(to: size))
  let scale = floor(400 / size.width)
  let output = padded.transformed(by: .init(scaleX: scale, y: scale))
  guard let raster = CIContext().createCGImage(output, from: output.extent) else { exit(1) }
  let view = NSImageView(frame: NSRect(origin: .zero, size: output.extent.size))
  view.image = NSImage(cgImage: raster, size: output.extent.size)
  alert.accessoryView = view
  alert.informativeText = "在 iPhone 上打开 CodeTinue，选择「扫码连接」。二维码 2 分钟内有效，请勿转发。"
  alert.addButton(withTitle: "取消")
} else if mode == "approve" {
  alert.messageText = "CodeTinue · 核对确认码"
  alert.informativeText = """
  确认码    \(value)
  仅在你发起配对且两端完全一致时允许只读连接。

  这台 iPhone 可查看本机名称和所有受支持项目的进行中任务，包括短编号、名称、开始时间、最近一条进展（最多 160 字）和读取错误。手机不能执行命令或审批。

  名称和进展可能含敏感原文、路径或代码片段。第三方中继可能看到连接元数据。

  退出 Codex 后仍可读取。要停止授权，请在这台 Mac 打开 CodeTinue，选择「撤销手机授权」。
  """
  alert.addButton(withTitle: "拒绝")
  alert.addButton(withTitle: "允许连接")
} else {
  exit(1)
}
app.activate(ignoringOtherApps: true)
alert.window.level = .floating
let result = alert.runModal()
exit(mode == "approve" && result == .alertSecondButtonReturn ? 0 : 1)
