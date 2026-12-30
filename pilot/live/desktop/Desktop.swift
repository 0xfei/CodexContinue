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

private enum Brand {
  private static let bin = Bundle.main.executableURL!.deletingLastPathComponent()
  static func image(_ name: String) -> NSImage? {
    let directory: URL
    switch bin.lastPathComponent {
    case "MacOS": directory = bin.deletingLastPathComponent().appendingPathComponent("Resources")
    case "bin": directory = bin.deletingLastPathComponent().appendingPathComponent("assets")
    default: directory = bin.appendingPathComponent("assets")
    }
    return NSImage(contentsOf: directory.appendingPathComponent(name))
  }
  static let light = image("bee.png")
  static let dark = image("bee-white.png")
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
  let deadline=Date().addingTimeInterval(3)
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
      row("list.bullet", (temporaryPair ? ui("本次连接最长 30 分钟。", "For up to 30 minutes, ") : ui("长期授权，登录后自动恢复，直至撤销或卸载。", "Access resumes at login until revoked or uninstalled. ")) + ui("iPhone 可查看 Mac 名称、近一天的任务进展、成果、媒体预览及用量，下载成果中的文档、图片和音视频原件及 HTTPS 链接文件，可向支持的会话发送文字和图片、追加需求。", "This iPhone can see your Mac’s name, usage, progress, results and media previews from the last 24 hours. It can download documents, original photos, audio, video and files linked via HTTPS in results, and send text, images and follow-ups to supported threads."), primary: true)
      // Only the integrated status-only build with offline caching and a
      // standalone revoke action may present the full v0.2.0 disclosure.
      #if STATUS_CACHE_V2
      row("iphone", "iPhone 会保存上次同步的内容，供离线查看。")
      #endif
      Button { expanded.toggle() } label: {
        HStack(spacing: 9) {
          Image(systemName: expanded ? "chevron.down" : "chevron.right")
            .font(.system(size: 11, weight: .semibold)).frame(width: 23)
          Text(ui("了解更多", "Learn more"))
        }.frame(height: 24).contentShape(Rectangle())
      }.buttonStyle(.plain).foregroundStyle(Color(red: 0.024, green: 0.4, blue: 0.88))
        .accessibilityValue(expanded ? ui("已展开", "Expanded") : ui("已收起", "Collapsed"))
      if expanded {
        row("folder", ui("使用你的 Codex 登录和额度。手机解锁后即可操作。仅支持处理特定的单次权限请求。", "Uses your Codex account and quota. Anyone with your unlocked phone can act. Only certain one-time approvals are supported."))
        row("globe", ui("公共目录和中继可能看到 IP 地址、连接时间和流量大小。", "Public directories and relays may see IP addresses, connection times and traffic volume."))
        #if STATUS_CACHE_V2
        row("lock", "退出 Codex 后仍可共享。\n在 Mac 上点「撤销手机授权」即可停止。")
        #elseif RESIDENT_LAB
        row("lock", "仅共享本机模拟任务。关闭配对窗口后仍可读取，直到停止测试或撤销授权。")
        #else
        row("lock", ui("点击菜单栏蜜蜂图标，选择「卸载」可撤销全部授权。", "Click the bee in the menu bar and choose Uninstall to revoke all access."))
        #endif
      }
    }.font(.system(size: 13.5)).padding(.top, 18)
  }

  var body: some View {
    VStack(spacing: 0) {
      if let icon = Brand.image("CodeTinue.icns") ?? Brand.image("icon.png") {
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
          .tracking(0.68).fixedSize().padding(.top, 16).accessibilityLabel(ui("确认码 ", "Verification code ") + value)
      }
      Text(step.copy.1).font(.system(size: 14)).foregroundStyle(muted)
        .multilineTextAlignment(.center).padding(.top, step == .approve ? 14 : 9)
      if step == .connecting {
        PairSpinner().frame(width:22,height:22).padding(.top, 22)
      } else if let qr {
        // Every module occupies an integer number of points at either display scale.
        Image(decorative: qr, scale: 1).interpolation(.none)
          .frame(width: 264, height: 264).background(.white)
          .overlay(RoundedRectangle(cornerRadius: 13).stroke(rule.opacity(0.55)))
          .padding(.top, 17).accessibilityLabel(ui("配对二维码", "Pairing QR code"))
        Text(ui("2 分钟内有效。请勿截图或转发。", "Valid for 2 minutes. Don’t screenshot or share.")).font(.system(size: 14))
          .foregroundStyle(muted).padding(.top, 14)
      } else if step == .approve {
        Rectangle().fill(rule).frame(height: 1).padding(.top, 19)
        disclosure
      }
      if step == .active { CloseCountdown(deadline:deadline) }
      if step != .active { HStack(spacing: 10) {
        Button(step.copy.2) { action(false) }
          .buttonStyle(PairButtonStyle()).keyboardShortcut(.cancelAction)
        if let primary = step.copy.3 {
          Button(primary) { action(true) }.buttonStyle(PairButtonStyle(grant: true))
        }
      }.padding(.top, 23) }
    }
    .padding(.horizontal, 26).padding(.top, 24).padding(.bottom, 21)
    .frame(width:434).frame(minHeight:532).fixedSize(horizontal: true, vertical: true)
    .foregroundStyle(Color(red: 0.086, green: 0.09, blue: 0.106))
    .background(Color(red: 0.996, green: 0.996, blue: 1))
    .environment(\.colorScheme, .light)
    .background(GeometryReader { proxy in
      Color.clear.onChange(of: proxy.size) { _, size in resize(size) }
    })
  }
}

private final class FirstPairWindow: NSWindow {
  override var canBecomeKey: Bool { true }
  override func cancelOperation(_ sender: Any?) { _ = delegate?.windowShouldClose?(self) }
  func resizeCard(_ size: CGSize) {
    guard size.width > 0, size.height > 0, size != frame.size else { return }
    var next = NSRect(x: frame.minX, y: frame.maxY - size.height, width: size.width, height: size.height)
    if let visible = screen?.visibleFrame { next.origin.y = max(visible.minY, next.minY) }
    setFrame(next, display: true)
    invalidateShadow()
  }
}


private enum Step:String {
  case qr, approve, connecting, active
  var copy:(String,String,String,String?) {
    switch self {
    case .connecting: return (ui("正在连接…", "Connecting…"),ui("请在 iPhone 上保持 CodeTinue 打开。", "Keep CodeTinue open on your iPhone."),ui("取消", "Cancel"),nil)
    case .qr: return (ui("连接 iPhone", "Connect your iPhone"),ui("在 iPhone 上打开 CodeTinue，点「扫码连接」。", "Open CodeTinue on your iPhone and tap Scan to Connect."),ui("取消", "Cancel"),nil)
    case .approve: return (ui("允许这台 iPhone 连接吗？", "Allow this iPhone to connect?"),ui("请确认配对由你发起，且两端确认码一致。", "Only allow this if you started pairing and the codes on both devices match."),ui("拒绝", "Deny"),ui("允许连接", "Allow connection"))
    case .active: return (ui("iPhone 已连接", "iPhone connected"),ui("可以在 iPhone 上继续工作了。", "You can continue working on your iPhone."),ui("完成", "Done"),nil)
    }
  }
}

import AppKit
import Security

let app = NSApplication.shared
let bundle = Bundle.main
let productIcon = bundle.url(forResource: "CodeTinue", withExtension: "icns").flatMap { NSImage(contentsOf: $0) }
let version = bundle.object(forInfoDictionaryKey: "CodeTinueVersion") as? String ?? ""
let files = FileManager.default
let applications = files.homeDirectoryForCurrentUser.appendingPathComponent("Applications", isDirectory: true)
let destination = applications.appendingPathComponent("CodeTinue.app", isDirectory: true)

struct InstallCopy {
    let folder: URL
    let staged: URL
    let requirement: SecRequirement

    enum Failure: Error { case unsafe }
    static func validate(_ url: URL, _ requirement: SecRequirement) throws {
        var code: SecStaticCode?
        guard try url.resourceValues(forKeys: [.isSymbolicLinkKey]).isSymbolicLink == false,
              SecStaticCodeCreateWithPath(url as CFURL, [], &code) == errSecSuccess, let code,
              SecStaticCodeCheckValidity(code, SecCSFlags(rawValue: kSecCSCheckNestedCode | kSecCSStrictValidate), requirement) == errSecSuccess,
              let info = NSDictionary(contentsOf: url.appendingPathComponent("Contents/Info.plist")),
              info["CFBundleIdentifier"] as? String == bundle.bundleIdentifier,
              let old = info["CodeTinueVersion"] as? String,
              old.compare(version, options: .numeric) != .orderedDescending else { throw Failure.unsafe }
    }

    static func prepare() throws -> InstallCopy? {
        let source = bundle.bundleURL.standardizedFileURL
        if source == destination.standardizedFileURL || source.path == "/Applications/CodeTinue.app" { return nil }
        try files.createDirectory(at: applications, withIntermediateDirectories: true)
        guard try applications.resourceValues(forKeys: [.isSymbolicLinkKey]).isSymbolicLink == false else { throw Failure.unsafe }
        var current: SecCode?
        var code: SecStaticCode?
        var req: SecRequirement?
        guard SecCodeCopySelf([], &current) == errSecSuccess, let current,
              SecCodeCopyStaticCode(current, [], &code) == errSecSuccess, let code,
              SecCodeCopyDesignatedRequirement(code, [], &req) == errSecSuccess, let req else { throw Failure.unsafe }
        if files.fileExists(atPath: destination.path) { try validate(destination, req) }
        let folder = applications.appendingPathComponent(".codetinue-" + UUID().uuidString)
        try files.createDirectory(at: folder, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
        let staged = folder.appendingPathComponent("CodeTinue.app")
        do {
            try files.copyItem(at: source, to: staged)
            try validate(staged, req)
            return InstallCopy(folder: folder, staged: staged, requirement: req)
        } catch {
            try? files.removeItem(at: folder)
            throw error
        }
    }

    func commit() throws {
        try Self.validate(staged, requirement)
        if files.fileExists(atPath: destination.path) {
            try Self.validate(destination, requirement)
            _ = try files.replaceItemAt(destination, withItemAt: staged, options: .usingNewMetadataOnly)
        } else {
            try files.moveItem(at: staged, to: destination)
        }
    }
}

import ServiceManagement
private var temporaryPair=false

// Login registration must point at the installed copy, never a download.
private enum Login {
    static let job=SMAppService.agent(plistName:"local.codetinue.live.login.plist")
    static func configure(_ enable:Bool)->Bool {
        do {
            // On first launch macOS may report notFound until the first registration.
            if enable && (job.status == .notRegistered || job.status == .notFound) {try job.register()}
            if !enable && (job.status == .enabled || job.status == .requiresApproval) {try job.unregister()}
            return enable ? job.status == .enabled : job.status != .enabled
        } catch {return false}
    }
    static func installed(_ enable:Bool)->Bool {
        let local=bundle.bundleURL.standardizedFileURL
        if local == destination.standardizedFileURL || local.path=="/Applications/CodeTinue.app" {return configure(enable)}
        var code:SecCode?
        var requirement:SecRequirement?
        var current:SecStaticCode?
        guard SecCodeCopySelf([], &code)==errSecSuccess, let code,
              SecCodeCopyStaticCode(code,[],&current)==errSecSuccess, let current,
              SecCodeCopyDesignatedRequirement(current,[],&requirement)==errSecSuccess, let requirement,
              (try? InstallCopy.validate(destination,requirement)) != nil else {return false}
        let p=Process()
        p.executableURL=destination.appendingPathComponent("Contents/MacOS/CodeTinue")
        p.arguments=[enable ? "--register-login":"--remove-login"]
        do {try p.run();p.waitUntilExit();return p.terminationStatus==0} catch {return false}
    }
}

// macOS resolves the app language from the user's preferred languages.
private let useChinese = Bundle.main.preferredLocalizations.first?.hasPrefix("zh") == true
private func ui(_ zh: String, _ en: String) -> String { useChinese ? zh : en }

// Compiled with the same SwiftUI cards as the live phone pilot.
private final class Channel {
    static let executable=bundle.bundleURL.appendingPathComponent("Contents/Helpers/Service")
    let task=Process()
    let input=Pipe()
    let output=Pipe()
    var stopped=false
    // Per grant, unrelated to the verification code, keys or phone identity.
    var label: String
    var remembered=false
    var access:Int?
    var savingAccess=false
    var accessError=false
    var mode="temporary"
    static func storage(_ action:String)->String? {
        let p=Process(), out=Pipe()
        p.executableURL=bundle.bundleURL.appendingPathComponent("Contents/Helpers/device-host")
        p.arguments=[action]
        p.standardOutput=out
        p.standardError=FileHandle.nullDevice
        do {
            try p.run()
            p.waitUntilExit()
            guard p.terminationStatus==0 else {return nil}
            return String(decoding:out.fileHandleForReading.readDataToEndOfFile(),as:UTF8.self).trimmingCharacters(in:.whitespacesAndNewlines)
        } catch {return nil}
    }
    var expires = Date.distantPast
    var lastSeen = Date.distantPast
    init(label: String = String(UUID().uuidString.prefix(4))) { self.label=label }
    func isAuthorized(at time:Date) -> Bool { remembered || (!stopped && time < expires) }
    func start(_ receive: @escaping (String,String)->Void) throws {
        task.executableURL=Self.executable
        var env=ProcessInfo.processInfo.environment
        env["PATH"]="/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS:/Applications/Codex.app/Contents/Resources:/usr/bin:/bin"
        env["CT_LIVE_MODE"]=mode
        task.environment=env
        task.standardInput=input
        task.standardOutput=output
        task.standardError=FileHandle.nullDevice
        try task.run()
        DispatchQueue.global(qos:.userInitiated).async { [self] in
            var data=Data()
            while true {
                let chunk=output.fileHandleForReading.availableData
                if chunk.isEmpty {break}
                data.append(chunk)
                while let newline=data.firstIndex(of:10) {
                    let line=data.prefix(upTo:newline)
                    if let message=try? JSONDecoder().decode([String:String].self,from:line),let stage=message["stage"] {
                        DispatchQueue.main.async {receive(stage,message["value"] ?? "")}
                    }
                    data.removeSubrange(...newline)
                }
                if data.count>16384 {break}
            }
            DispatchQueue.main.async {receive("closed","")}
        }
    }
    func send(_ value:String) {
        guard !stopped else {return}
        try? input.fileHandleForWriting.write(contentsOf:Data((value+"\n").utf8))
    }
    func stop() {
        if stopped {return}
        stopped=true
        try? input.fileHandleForWriting.close()
    }
}

private enum HomeState: String,CaseIterable {
    case login, revoked, storageFailed, idle, preparing, linked, removed, expired, failed, copyFailed, unavailable, stopping
    var text:String {
        switch self {
        case .login:return ui("已授权。请在系统设置的「登录项与扩展」中允许 CodeTinue。","Authorized. Allow CodeTinue in Login Items & Extensions.")
        case .revoked:return ui("已撤销这台 iPhone 的授权。","Access revoked for this iPhone.")
        case .storageFailed:return ui("无法访问授权记录。请解锁钥匙串后重试。","Can’t access authorization. Unlock your keychain and try again.")
        case .idle:return ui("安装后，使用 CodeTinue 扫码连接。", "After installing, scan the QR code with CodeTinue.")
        case .preparing:return ui("正在生成二维码…", "Preparing the QR code…")
        case .linked:return ui("已授权 1 台设备。换机前请先撤销授权。", "One device authorized. Revoke access before pairing another device.")
        case .removed:return ui("已卸载。本应用的所有授权均已撤销。", "Uninstalled. All authorizations for this app were revoked.")
        case .expired:return ui("二维码已过期。点「安装」重新扫码。", "QR code expired. Click Install to scan again.")
        case .failed:return ui("连接未完成。请检查网络和 Codex 后重试。", "Couldn’t connect. Check your network and Codex, then try again.")
        case .copyFailed:return ui("无法保存到「应用程序」。请检查同名应用和写入权限。", "Can’t save to Applications. Check for an existing copy and make sure you can write to the folder.")
        case .unavailable:return ui("无法启动连接服务。请重新下载完整的 CodeTinue。", "Can’t start the connection service. Download CodeTinue again.")
        case .stopping:return ui("正在断开连接…", "Disconnecting…")
        }
    }
}

private struct AccessPanel: View {
    let device:Channel
    let mask:Int
    @State private var confirm=0
    private func save(_ next:Int) {
        guard !device.stopped,device.access==mask,!device.savingAccess else {return}
        device.savingAccess=true
        device.accessError=false
        device.send("access \(next)")
    }
    private func option(_ bit:Int,_ label:String)->some View {
        Toggle(label,isOn:Binding(get:{ mask & bit != 0 },set:{ enabled in
            if enabled && bit>=4 {confirm=bit;return}
            save(enabled ? mask | bit : (bit==1 ? 0 : mask & ~(bit==4 ? 12 : bit)))
        }))
        .disabled(device.savingAccess || device.stopped || (bit>1 && mask & 1==0) || (bit==8 && mask & 4==0))
    }
    var body:some View {
        VStack(alignment:.leading,spacing:7) {
            option(1,ui("查看会话和成果","View sessions and results"))
            option(2,ui("继续已完成的会话","Continue completed sessions"))
            option(4,ui("向进行中的开发会话插入需求","Send follow-ups to active development sessions"))
            option(8,ui("允许沿用原会话的自动审批设置","Allow the session’s existing automatic reviews"))
            if device.accessError {
                Text(ui("未保存，原权限仍然有效。","Couldn’t save. Previous access still applies.")).foregroundStyle(.red)
            }
        }.font(.system(size:12)).toggleStyle(.checkbox)
        .alert(confirm==8 ? ui("允许沿用自动审批？","Allow automatic review?") : ui("允许插入开发需求？","Allow development follow-ups?"),
               isPresented:Binding(get:{confirm != 0},set:{if !$0 {confirm=0}}),presenting:confirm==0 ? nil : confirm) { bit in
            Button(ui("取消","Cancel"),role:.cancel){}
            Button(ui("允许","Allow")){save(mask | bit)}
        } message: { bit in
            Text(bit==8
                ? ui("这台 iPhone 发来的需求可能由 Codex 自动审核并执行，不再逐次询问你。不会更改原会话的审批设置。","Codex may review and run this iPhone’s requests without asking you each time. The session’s approval settings won’t change.")
                : ui("这台 iPhone 可向支持的进行中会话追加需求。Codex 将沿用原权限，可能修改项目文件和临时文件。","This iPhone can add instructions to supported active sessions. Codex may edit project and temporary files using the session’s existing permissions."))
        }
    }
}

private struct DevicePanel: View {
    let channel: Channel?
    let now: Date
    let revoke:()->Void
    var body: some View {
        let device = channel.flatMap { $0.isAuthorized(at: now) ? $0 : nil }
        VStack(alignment:.leading, spacing:10) {
            HStack {
                Text(ui("移动设备", "Mobile devices")).font(.system(size:13,weight:.semibold))
                Spacer()
                if device?.remembered==true {
                    Button(ui("撤销授权","Revoke access"),role:.destructive,action:revoke).buttonStyle(.link)
                }
                Text(device == nil ? ui("0 台", "0") : ui("1 台", "1")).foregroundStyle(.secondary)
            }
            HStack(spacing:12) {
                Image(systemName:"iphone").font(.system(size:24)).frame(width:24).foregroundStyle(.secondary)
                if let device {
                    let age = max(0, Int(now.timeIntervalSince(device.lastSeen)))
                    let quiet = age >= 60
                    VStack(alignment:.leading, spacing:5) {
                        HStack(spacing:5) {
                            Text("iPhone · " + device.label).font(.system(size:14, weight:.semibold))
                                .help(ui("编号仅用于区分本次授权。", "This ID identifies only this authorization."))
                            Spacer()
                            Circle().fill(quiet ? Color.gray : Color.green).frame(width:7,height:7)
                            Text(quiet ? ui("暂未响应", "No recent activity") : ui("近期活跃", "Recently active")).font(.system(size:12)).foregroundStyle(.secondary)
                        }
                        let elapsed = quiet ? ui("\(age/60) 分钟前", "\(age/60)m ago") : (age == 0 ? ui("刚刚", "Just now") : ui("\(age) 秒前", "\(age)s ago"))
                        let end = device.expires.formatted(date:.omitted, time:.shortened)
                        let contact=device.lastSeen == .distantPast ? ui("等待重新连接", "Waiting for reconnection") : elapsed
                        Text(device.remembered ? ui("长期授权 · \(contact)", "Remembered · \(contact)") : ui("上次通信 \(elapsed)  ·  授权至 \(end)", "Last contact \(elapsed)  ·  Expires \(end)"))
                            .font(.system(size:12)).monospacedDigit().foregroundStyle(.secondary)
                    }
                } else {
                    Text(ui("暂无已授权的移动设备", "No authorized mobile devices")).foregroundStyle(.secondary)
                    Spacer()
                }
            }.padding(.horizontal,14).frame(height:68)
                .background(Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:14))
                .overlay(RoundedRectangle(cornerRadius:14).strokeBorder(Color.primary.opacity(0.07)))
        }
    }
}

private enum HomeTab: Int, CaseIterable {
    case install, permissions, devices
    var label:String {
        switch self {
        case .install:return ui("安装管理","Installation")
        case .permissions:return ui("授权选项","Permissions")
        case .devices:return ui("已授权设备","Authorized devices")
        }
    }
}

private struct Home:View {
    let channel:Channel?
    let tab:HomeTab
    let select:(HomeTab)->Void
    let state:HomeState
    let install:()->Void
    let uninstall:()->Void
    let revoke:()->Void
    let canUpdate:Bool

    private var installation:some View {
        VStack(spacing:16) {
            Text(state.text).font(.system(size:13)).foregroundStyle(.secondary)
                .multilineTextAlignment(.center).fixedSize(horizontal:false,vertical:true)
            HStack(spacing:12) {
                Button(action:uninstall) {Text(ui("卸载", "Uninstall")).frame(maxWidth:.infinity)}
                    .disabled((channel == nil && state != .storageFailed) || state == .stopping)
                    .help(ui("断开所有连接并撤销本应用的全部授权，保留 Codex 会话。", "Disconnect and revoke all access for this app. Your Codex sessions will be kept."))
                Button(action:install) {Text(ui("安装", "Install")).frame(maxWidth:.infinity)}
                    .buttonStyle(.borderedProminent)
                    .disabled(state == .preparing || state == .stopping || (channel != nil && !canUpdate) || state == .storageFailed)
                    .help(ui("按住 Option 点击可仅授权 30 分钟。","Option-click to authorize for 30 minutes only."))
            }.controlSize(.large)
        }
    }

    @ViewBuilder private var permissions:some View {
        if let device=channel,device.remembered {
            if let mask=device.access {
                VStack(alignment:.leading,spacing:10) {
                    Text("iPhone · " + device.label).font(.system(size:13,weight:.semibold))
                    AccessPanel(device:device,mask:mask)
                        .padding(14).frame(maxWidth:.infinity,alignment:.leading)
                        .background(Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:12))
                        .overlay(RoundedRectangle(cornerRadius:12).strokeBorder(Color.primary.opacity(0.07)))
                }
            } else {
                Text(ui("连接服务后可管理授权。","Permissions are available when the service connects.")).foregroundStyle(.secondary)
            }
        } else {
            Text(channel==nil ? ui("连接 iPhone 后，可在这里管理授权。","Connect your iPhone to manage permissions here.") :
                 ui("临时连接使用扫码时确认的权限。","Temporary connections use the permissions confirmed during pairing."))
                .foregroundStyle(.secondary).multilineTextAlignment(.center)
        }
    }

    var body:some View {
        VStack(alignment:.leading,spacing:0) {
            HStack(spacing:14) {
                if let bee=Brand.image("CodeTinue.icns") {
                    Image(nsImage:bee).resizable().interpolation(.high).frame(width:56,height:56)
                }
                VStack(alignment:.leading,spacing:4) {
                    Text("CodeTinue").font(.system(size:21,weight:.bold))
                    Text(ui("用 iPhone 查看 Codex 进展和成果，向原会话发送消息。", "Track Codex progress and results on iPhone. Reply in the original thread."))
                        .font(.system(size:13)).foregroundStyle(.secondary).fixedSize(horizontal:false,vertical:true)
                }
            }.frame(height:72)
            Picker("",selection:Binding(get:{tab},set:select)) {
                ForEach(HomeTab.allCases,id:\.rawValue) { item in Text(item.label).tag(item) }
            }.labelsHidden().pickerStyle(.segmented).controlSize(.large).frame(maxWidth:.infinity).padding(.top,14)
            Group {
                switch tab {
                case .install:installation
                case .permissions:permissions
                case .devices:
                    TimelineView(.periodic(from:.now,by:1)) { tick in
                        DevicePanel(channel:channel,now:tick.date,revoke:revoke)
                    }
                }
            }.frame(maxWidth:.infinity,minHeight:176)
        }.padding(.horizontal,26).padding(.top,34).padding(.bottom,12)
            .frame(width:456).background(Color(nsColor:.windowBackgroundColor))
    }
}

// AppKit animates only the indicator. No repeating SwiftUI layout transaction.
private struct PairSpinner:NSViewRepresentable {
    func makeNSView(context:Context)->NSProgressIndicator {
        let spinner=NSProgressIndicator()
        spinner.style = .spinning
        spinner.controlSize = .regular
        spinner.isIndeterminate=true
        spinner.startAnimation(nil)
        return spinner
    }
    func updateNSView(_ view:NSProgressIndicator,context:Context) {}
}

private struct CloseCountdown:View {
    let deadline:Date
    var body:some View {
        TimelineView(.periodic(from:deadline.addingTimeInterval(-3),by:1)) { tick in
            let n=max(1,min(3,Int(ceil(deadline.timeIntervalSince(tick.date)))))
            Text(ui("\(n) 秒后自动关闭", "Closing in \(n) s"))
                .font(.system(size:13)).monospacedDigit().foregroundStyle(.secondary)
        }.frame(height:20).padding(.top,18)
    }
}

private func pairWindow()->FirstPairWindow {
    let w=FirstPairWindow(contentRect:NSRect(x:0,y:0,width:410,height:524),
        styleMask:[.titled,.closable,.miniaturizable,.resizable,.fullSizeContentView],backing:.buffered,defer:false)
    w.title="CodeTinue"
    w.titleVisibility = .hidden
    w.titlebarAppearsTransparent=true
    w.backgroundColor=NSColor(srgbRed:0.996,green:0.996,blue:1,alpha:1)
    w.appearance=NSAppearance(named:.aqua)
    w.isReleasedWhenClosed=false
    w.sharingType = .none
    w.animationBehavior = .none
    w.level = .modalPanel
    w.collectionBehavior=[.canJoinAllSpaces,.fullScreenAuxiliary,.transient]
    w.hidesOnDeactivate=false
    w.isMovableByWindowBackground=true
    return w
}

private func mainWindow()->NSWindow {
    let w=NSWindow(contentRect:NSRect(x:0,y:0,width:456,height:340),
      styleMask:[.titled,.closable,.miniaturizable,.resizable,.fullSizeContentView],backing:.buffered,defer:false)
    w.title="CodeTinue"
    w.titleVisibility = .hidden
    w.titlebarAppearsTransparent=true
    w.isReleasedWhenClosed=false
    w.isMovableByWindowBackground=true
    return w
}

private final class LiveMac:NSObject,NSApplicationDelegate,NSWindowDelegate {
    var status:NSStatusItem!
    let home=mainWindow()
    var current:Channel?
    var pending:Channel?
    var panel:FirstPairWindow?
    var state:HomeState = .idle
    var tab=HomeTab.install
    var installed=false
    var comparing=false
    var tearingDown=false
    var inviteTime:Date?

    var retry:DispatchWorkItem?
    var backoff=2
    func restoreSaved() {
        guard !tearingDown, pending==nil, current==nil else {return}
        guard let value=Channel.storage("--status") else {render(.storageFailed);scheduleRestore();return}
        guard value != "empty" else {if state == .linked || state == .storageFailed {render(.idle)};return}
        let channel=Channel(label:value.uppercased())
        channel.remembered=true
        channel.mode="resume"
        current=channel
        render(.linked)
        do {
            try channel.start { [weak self,weak channel] stage,value in
                guard let self,let channel else {return}
                self.handle(channel,stage,value)
            }
        } catch {render(.unavailable);scheduleRestore()}
    }
    func scheduleRestore(){
        retry?.cancel()
        let work=DispatchWorkItem { [weak self] in
            guard let self,!self.tearingDown,self.pending==nil,self.current?.task.isRunning != true else {return}
            self.current=nil
            self.restoreSaved()
        }
        retry=work
        DispatchQueue.main.asyncAfter(deadline:.now()+Double(backoff),execute:work)
        backoff=min(60,backoff*2)
    }

    func applicationDidFinishLaunching(_ note:Notification) {
        signal(SIGPIPE,SIG_IGN)
        // Opening the saved copy must not create a second set of grants.
        if let id=bundle.bundleIdentifier,
           let owner=NSRunningApplication.runningApplications(withBundleIdentifier:id)
            .first(where:{$0.processIdentifier != ProcessInfo.processInfo.processIdentifier && !$0.isTerminated}) {
            if !CommandLine.arguments.contains("--background") {owner.activate(options:[.activateAllWindows])}
            app.terminate(nil)
            return
        }
        status=NSStatusBar.system.statusItem(withLength:NSStatusItem.squareLength)
        let bee=Brand.light
        bee?.size=NSSize(width:19,height:19)
        bee?.isTemplate=true
        status.button?.image=bee
        status.button?.toolTip="CodeTinue"
        status.button?.target=self
        status.button?.action=#selector(reopen)
        home.delegate=self
        render(.idle)
        home.center()
        restoreSaved()
        if !CommandLine.arguments.contains("--background") {reopen()}
    }

    func selectTab(_ next:HomeTab) {
        tab=next
        render(state, resize:true)
    }
    func render(_ next:HomeState, resize:Bool=false) {
        state=next
        let previousFrame=home.frame
        let content=Home(channel:current,tab:tab,select:{[weak self] in self?.selectTab($0)},state:next,
                         install:{[weak self] in self?.install()},uninstall:{[weak self] in self?.uninstall()},
                         revoke:{[weak self] in self?.uninstall(revokeOnly:true)},canUpdate:canUpdate)
        let host=NSHostingController(rootView:content)
        host.sizingOptions=[]
        home.contentViewController=host
        let size=host.sizeThatFits(in:NSSize(width:456,height:720))
        home.minSize=size
        if resize || !home.isVisible || home.frame.height < size.height || home.frame.width < size.width {
            var frame=previousFrame
            frame.size.width=max(size.width,previousFrame.width)
            frame.origin.y=frame.maxY-size.height
            frame.size.height=size.height
            home.setFrame(frame,display:home.isVisible)
        }
    }

    var canUpdate:Bool {
        current?.remembered == true && !installed && bundle.bundleURL.standardizedFileURL != destination.standardizedFileURL && bundle.bundleURL.path != "/Applications/CodeTinue.app"
    }
    func install() {
        guard !tearingDown,pending==nil,current==nil || canUpdate else {return}
        let updating=canUpdate
        retry?.cancel()
        temporaryPair=NSEvent.modifierFlags.contains(.option)
        comparing=false
        guard files.isExecutableFile(atPath:Channel.executable.path),
              bundle.url(forResource:"runtime",withExtension:"zip") != nil
        else {render(.unavailable);return}
        if !installed {
            do {
                if let copy=try InstallCopy.prepare() {
                    defer {try? files.removeItem(at:copy.folder)}
                    try copy.commit()
                }
                installed=true
            } catch {render(.copyFailed);return}
        }
        if updating {render(.linked);return}
        render(.preparing)
        let channel=Channel()
        channel.mode=temporaryPair ? "temporary":"remember"
        pending=channel
        do {
            try channel.start { [weak self,weak channel] stage,value in
                guard let self,let channel else {return}
                self.handle(channel,stage,value)
            }
        } catch {endPair(.unavailable)}
    }
    func handle(_ channel:Channel,_ stage:String,_ value:String) {
        guard !tearingDown else {return}
        if current===channel {
            if stage=="access" && channel.remembered {
                channel.savingAccess=false
                channel.accessError=true
                if let mask=Int(value), (0...15).contains(mask) {
                    channel.access=mask
                    channel.accessError=false
                }
                if tab == .permissions {render(state,resize:true)}
                return
            }
            if stage=="restored" {backoff=2;render(.linked);return}
            if stage=="failed" && channel.remembered {render(.failed);return}
            if stage=="remembered" {channel.lastSeen=Date();return}
            if stage=="activity" { channel.lastSeen=Date(); return }
            if ["closed","ended","failed"].contains(stage) {
                if channel.remembered {
                    if stage=="closed" {
                        if Channel.storage("--status")=="empty" {
                            current=nil
                            hidePanel()
                            render(.idle)
                            _=Login.installed(false)
                        } else {scheduleRestore()}
                    }
                    return
                }
                current=nil
                if pending==nil {hidePanel();render(.idle)}
            }
            return
        }
        guard pending===channel else {return}
        switch stage {
        case "qr":
            guard value.hasPrefix("cc-live-4:"),let image=qrImage(value) else {endPair(.failed);return}
            inviteTime=Date()
            show(.qr,"",image)
        case "compare":
            guard value.range(of:#"^[0-9A-F]{6} [0-9A-F]{4}\z"#,options:.regularExpression) != nil else {endPair(.failed);return}
            comparing=true
            show(.approve,value,nil)
        case "remembered","active":
            if stage=="remembered" {
                guard channel.mode=="remember",value.count==4 else {endPair(.failed);return}
                channel.remembered=true
                channel.label=value.uppercased()
            } else {
                guard let millis=Int64(value), millis>0 else {endPair(.failed);return}
                channel.expires=Date(timeIntervalSince1970:Double(millis)/1000)
            }
            channel.lastSeen=Date()
            guard channel.isAuthorized(at:channel.lastSeen) else {endPair(.expired);return}
            current?.stop()
            current=channel
            pending=nil
            inviteTime=nil
            render(channel.remembered && !Login.installed(true) ? .login:.linked)
            show(.active,"",nil)
            DispatchQueue.main.asyncAfter(deadline:.now()+3) { [weak self,weak channel,weak completed=panel] in
                guard let self,let completed,self.panel===completed,let channel,self.current===channel,self.pending==nil else {return}
                self.hidePanel()
            }
        case "failed","closed","ended":
            endPair((inviteTime?.timeIntervalSinceNow ?? 0) < -115 ? .expired:.failed)
        default:break
        }
    }
    func hidePanel() {
        panel?.orderOut(nil)
        panel?.delegate=nil
        panel=nil
    }
    func endPair(_ reason:HomeState?=nil,returnHome:Bool=true) {
        let check=pending?.mode=="remember"
        pending?.stop()
        pending=nil
        if check {scheduleRestore()}
        comparing=false
        inviteTime=nil
        hidePanel()
        render(reason ?? (current==nil ? .idle:.linked))
        if returnHome {reopen()}
    }
    func uninstall(revokeOnly:Bool=false) {
        guard !tearingDown else {return}
        retry?.cancel()
        tab = .install
        tearingDown=true
        let durable=current?.remembered==true || pending?.mode=="remember" || state == .storageFailed
        let sessions=[current,pending].compactMap{$0}
        pending=nil
        current=nil
        hidePanel()
        render(.stopping)
        for channel in sessions {channel.stop()}
        DispatchQueue.global().async {
            for channel in sessions where channel.task.isRunning {channel.task.waitUntilExit()}
            let cleared = !durable || Channel.storage("--forget") != nil
            DispatchQueue.main.async {
                self.tearingDown=false
                if cleared {
                    if durable {_=Login.installed(false)}
                    self.render(revokeOnly ? .revoked:.removed)
                } else {
                    self.current=sessions.first
                    self.render(.storageFailed)
                }
            }
        }
    }
    @objc func reopen() {
        let w=panel ?? home
        if w.isMiniaturized {w.deminiaturize(nil)}
        app.activate(ignoringOtherApps:true)
        w.makeKeyAndOrderFront(nil)
        w.orderFrontRegardless()
    }
    func show(_ step:Step,_ value:String,_ image:CGImage?) {
        let first=panel == nil
        let w=panel ?? pairWindow()
        w.delegate=self
        var card=FirstPairCard(step:step,value:value,qr:image,action:{ [weak self] allow in
            guard let self else {return}
            if step == .active {self.hidePanel()}
            else if step == .approve && allow && self.comparing {
                self.comparing=false
                self.show(.connecting,"",nil)
                self.pending?.send("allow")
            } else {self.endPair()}
        })
        card.resize={ [weak w] size in
            guard step == .approve,let w,let host=w.contentViewController as? NSHostingController<FirstPairCard>,host.rootView.step == .approve,
                  size.height>w.frame.height else {return}
            w.resizeCard(size)
        }
        let host:NSHostingController<FirstPairCard>
        if let existing=w.contentViewController as? NSHostingController<FirstPairCard> {
            host=existing
            host.rootView=card
        } else {
            host=NSHostingController(rootView:card)
            host.safeAreaRegions=[]
            host.sizingOptions=[]
            w.contentViewController=host
        }
        let size=host.sizeThatFits(in:NSSize(width:500,height:1000))
        if first {
            w.minSize=size
            w.setContentSize(size)
        } else if step == .approve && size.height>w.frame.height {
            w.resizeCard(size)
        }
        if first {
            let screen=home.screen ?? NSScreen.screens.first(where:{$0.frame.contains(NSEvent.mouseLocation)})
            if let area=screen?.visibleFrame {
                w.setFrameOrigin(NSPoint(x:area.midX-size.width/2,y:area.midY-size.height/2))
            } else {w.center()}
            panel=w
            home.orderOut(nil)
            reopen()
        }
    }
    func windowShouldClose(_ sender:NSWindow)->Bool {
        if pending != nil {endPair(returnHome:false)}
        else if sender===panel {hidePanel()}
        if sender===home {home.orderOut(nil);selectTab(.install)}
        return false
    }
    func applicationShouldHandleReopen(_ sender:NSApplication,hasVisibleWindows flag:Bool)->Bool {reopen();return true}
    func applicationWillTerminate(_ notification:Notification) {pending?.stop();current?.stop()}
}

@main private enum Desktop {
    @MainActor static func main() {
        if let op=CommandLine.arguments.dropFirst().first,["--register-login","--remove-login"].contains(op) {
            guard bundle.bundleURL.standardizedFileURL == destination.standardizedFileURL else {exit(1)}
            exit(Login.configure(op=="--register-login") ? 0:1)
        }
        app.setActivationPolicy(.accessory)
        let delegate=LiveMac()
        app.delegate=delegate
        withExtendedLifetime(delegate){app.run()}
    }
}
