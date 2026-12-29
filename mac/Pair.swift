import AppKit
import CoreImage
import SwiftUI

// Only this local window sees the invitation and the comparison code.
private func qrImage(_ value: String) -> CGImage? {
  guard let filter = CIFilter(name: "CIQRCodeGenerator") else { return nil }
  filter.setValue(Data(value.utf8), forKey: "inputMessage")
  filter.setValue("M", forKey: "inputCorrectionLevel")
  guard let image = filter.outputImage else { return nil }
  let bounds = image.extent.insetBy(dx: -5, dy: -5)
  let padded = image.composited(over: CIImage(color: .white).cropped(to: bounds))
  let scale = floor(262 / bounds.width)
  guard scale >= 1 else { return nil }
  let output = padded.transformed(by: .init(scaleX: scale, y: scale))
  return CIContext(options: [.useSoftwareRenderer: true]).createCGImage(output, from: output.extent)
}

private enum Step: String {
  case qr, approve
  var copy: (String, String, String, String?) {
    switch self {
    case .qr: return ("连接 iPhone", "在 iPhone 上打开 CodeTinue，点「扫码连接」。", "取消", nil)
    case .approve: return ("允许这台 iPhone 查看任务进展吗？", "请确认配对由你发起，且两端确认码一致。", "拒绝", "允许连接")
    }
  }
}

private enum Brand {
  static let icon: NSImage? = {
    guard let bin = Bundle.main.executableURL?.deletingLastPathComponent() else { return nil }
    let parent = bin.deletingLastPathComponent()
    let path = bin.lastPathComponent == "Helpers"
      ? parent.appendingPathComponent("Resources/CodeTinue.icns")
      : parent.appendingPathComponent("assets/icon.png")
    return NSImage(contentsOf: path)
  }()
}

private struct PairButtonStyle: ButtonStyle {
  var grant = false
  func makeBody(configuration: Configuration) -> some View {
    configuration.label.font(.system(size: 14, weight: .semibold))
      .foregroundStyle(grant ? Color(red: 0.024, green: 0.4, blue: 0.88) : .primary)
      .frame(maxWidth: .infinity).frame(height: 34)
      .background(grant ? Color(red: 0.882, green: 0.929, blue: 1) : Color(red: 0.937, green: 0.945, blue: 0.961), in: Capsule())
      .overlay(Capsule().stroke(.black.opacity(0.09), lineWidth: 0.5))
      .opacity(configuration.isPressed ? 0.7 : 1)
      .contentShape(Capsule())
  }
}

// One view per invitation. A disclosure never changes the code, deadline or decision.
private struct FirstPairCard: View {
  let step: Step
  let value: String
  let qr: CGImage?
  let action: (Bool) -> Void
  var resize: (CGSize) -> Void = { _ in }
  @State var expanded = false
  private let muted = Color(red: 0.337, green: 0.365, blue: 0.408)
  private let rule = Color(red: 0.855, green: 0.875, blue: 0.902)

  private func row(_ symbol: String, _ text: String, primary: Bool = false) -> some View {
    HStack(alignment: .top, spacing: 9) {
      Image(systemName: symbol).font(.system(size: 16)).foregroundStyle(muted)
        .frame(width: 23, height: 20).accessibilityHidden(true)
      Text(text).foregroundStyle(primary ? Color.primary : muted).lineSpacing(4)
        .fixedSize(horizontal: false, vertical: true).frame(minHeight: 20)
    }.frame(maxWidth: .infinity, alignment: .leading)
  }

  private var disclosure: some View {
    VStack(alignment: .leading, spacing: 12) {
      row("list.bullet", "只读共享电脑名、进行中任务的编号和名称、\n开始时间、最新进展和读取错误。", primary: true)
      row("lock.shield", "名称和进展可能含敏感原文、路径或代码片段。")
      Button { expanded.toggle() } label: {
        HStack(spacing: 9) {
          Image(systemName: expanded ? "chevron.down" : "chevron.right")
            .font(.system(size: 11, weight: .semibold)).frame(width: 23)
          Text("了解更多")
        }.frame(height: 24).contentShape(Rectangle())
      }.buttonStyle(.plain).foregroundStyle(Color(red: 0.024, green: 0.4, blue: 0.88))
        .accessibilityValue(expanded ? "已展开" : "已收起")
      if expanded {
        row("folder", "包括所有受支持项目，最新进展最多 160 字。\n手机不能执行命令或审批。")
        row("globe", "公共目录和中继可能看到 IP 地址、连接时间和流量大小。")
        row("lock", "退出 Codex 后仍可共享。\n在 Mac 上点「撤销手机授权」即可停止。")
      }
    }.font(.system(size: 13.5)).padding(.top, 18)
  }

  var body: some View {
    VStack(spacing: 0) {
      if let icon = Brand.icon {
        Image(nsImage: icon).resizable().interpolation(.high).scaledToFit()
          .frame(width: 48, height: 48).background(.white)
          .clipShape(RoundedRectangle(cornerRadius: 11))
          .shadow(color: .black.opacity(0.11), radius: 1.5, y: 1)
          .accessibilityHidden(true)
      }
      Text(step.copy.0).font(.system(size: 19, weight: .bold))
        .multilineTextAlignment(.center).padding(.top, 13)
      if step == .approve {
        Text(verbatim: value).font(.system(size: 27, weight: .semibold, design: .monospaced))
          .tracking(0.68).fixedSize().padding(.top, 16).accessibilityLabel("确认码 " + value)
      }
      Text(step.copy.1).font(.system(size: 14)).foregroundStyle(muted)
        .multilineTextAlignment(.center).padding(.top, step == .approve ? 14 : 9)
      if let qr {
        // Every module occupies an integer number of points at either display scale.
        Image(decorative: qr, scale: 1).interpolation(.none)
          .frame(width: 264, height: 264).background(.white)
          .overlay(RoundedRectangle(cornerRadius: 13).stroke(rule.opacity(0.55)))
          .padding(.top, 17).accessibilityLabel("配对二维码")
        Text("2 分钟内有效。请勿截图或转发。").font(.system(size: 14))
          .foregroundStyle(muted).padding(.top, 14)
      } else {
        Rectangle().fill(rule).frame(height: 1).padding(.top, 19)
        disclosure
      }
      HStack(spacing: 10) {
        Button(step.copy.2) { action(false) }
          .buttonStyle(PairButtonStyle()).keyboardShortcut(.cancelAction)
        if let primary = step.copy.3 {
          Button(primary) { action(true) }.buttonStyle(PairButtonStyle(grant: true))
        }
      }.padding(.top, 23)
    }
    .padding(.horizontal, 26).padding(.top, 24).padding(.bottom, 21)
    .frame(width: step == .qr ? 410 : 434).fixedSize(horizontal: true, vertical: true)
    .foregroundStyle(Color(red: 0.086, green: 0.09, blue: 0.106))
    .background(Color(red: 0.996, green: 0.996, blue: 1))
    .clipShape(RoundedRectangle(cornerRadius: 26))
    .overlay(RoundedRectangle(cornerRadius: 26).strokeBorder(rule, lineWidth: 0.6))
    .environment(\.colorScheme, .light)
    .background(GeometryReader { proxy in
      Color.clear.onChange(of: proxy.size) { _, size in resize(size) }
    })
  }
}

private final class FirstPairWindow: NSWindow {
  override var canBecomeKey: Bool { true }
  override func cancelOperation(_ sender: Any?) { close() }
  func resizeCard(_ size: CGSize) {
    guard size.width > 0, size.height > 0, size != frame.size else { return }
    var next = NSRect(x: frame.minX, y: frame.maxY - size.height, width: size.width, height: size.height)
    if let visible = screen?.visibleFrame { next.origin.y = max(visible.minY, next.minY) }
    setFrame(next, display: true)
    invalidateShadow()
  }
}

@MainActor
private final class CloseHandler: NSObject, NSWindowDelegate {
  func windowWillClose(_ notification: Notification) { exit(1) }
}

@main private enum Pair {
  @MainActor static func main() {
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    if let icon = Brand.icon { app.applicationIconImage = icon }
    guard CommandLine.arguments.count == 2, let step = Step(rawValue: CommandLine.arguments[1])
    else { exit(1) }
    let value = String(decoding: FileHandle.standardInput.readDataToEndOfFile(), as: UTF8.self)
    let qr = step == .qr ? qrImage(value) : nil
    if step == .qr && (value.isEmpty || qr == nil) { exit(1) }
    if step == .approve && value.range(of: #"^[0-9A-F]{6} [0-9A-F]{4}\z"#, options: .regularExpression) == nil { exit(1) }

    let handler = CloseHandler()
    let panel = FirstPairWindow(contentRect: .zero, styleMask: .borderless,
                                 backing: .buffered, defer: true)
    let card = FirstPairCard(step: step, value: value, qr: qr, action: { allowed in
      exit(step == .approve && allowed ? 0 : 1)
    }, resize: { [weak panel] size in panel?.resizeCard(size) })
    let host = NSHostingController(rootView: card)
    host.sizingOptions = []
    panel.isOpaque = false
    panel.backgroundColor = .clear
    panel.hasShadow = true
    panel.contentViewController = host
    panel.setContentSize(host.sizeThatFits(in: NSSize(width: 500, height: 1000)))
    panel.title = "CodeTinue"
    panel.delegate = handler
    panel.sharingType = .none
    panel.level = .floating
    panel.center()
    panel.makeKeyAndOrderFront(nil)
    app.activate(ignoringOtherApps: true)
    withExtendedLifetime((handler, panel)) { app.run() }
  }
}
