import AppKit

// CodeTinue · approved profile B. One even-odd silhouette, including the eye.
// The 448-unit glyph viewBox leaves optical clearance for a compact UI mark.
let bee = """
  M 700 201
  C 709 158 757 135 796 154
  C 837 172 853 215 835 267
  C 901 249 968 299 968 368
  C 968 427 922 473 861 471
  C 829 524 779 565.5 719 565.5
  C 659 565.5 583 523 578 480
  C 573 435 603 384 652 355
  C 605 349 576 317 576 275
  C 576 219 634 178 700 201 Z
  M 725 214
  C 727 187 754 167 781 176
  C 826 190 826 256 792 296
  C 776 264 754 234 725 214 Z
  M 769 308
  C 738 249 699 222 661 222
  C 628 222 603.5 245 603.5 275
  C 603.5 306 631 330.5 674 330.5
  C 704 330.5 732 321 769 308 Z
  M 681 366
  C 632 390 604 428 610 467
  C 616 512 699 559 760 532
  C 704 497 670 423 681 366 Z
  M 727 345.5 L 773 329.5
  C 766 381 791 442 836.5 469
  C 826 485 811 501 798 510
  C 739 481 701 399 727 345.5 Z
  M 818 300
  C 862 269 943 299 943 368
  C 943 411 909 449 863 446
  C 819 423 779 330 818 300 Z
  M 914 343
  C 914 351.284 907.284 358 899 358
  C 890.716 358 884 351.284 884 343
  C 884 334.716 890.716 328 899 328
  C 907.284 328 914 334.716 914 343 Z
  """

func shape() -> CGPath {
  var tokens = bee.split(whereSeparator: { $0.isWhitespace }).makeIterator()
  func point() -> CGPoint {
    CGPoint(x: Double(tokens.next()!)!, y: Double(tokens.next()!)!)
  }
  let path = CGMutablePath()
  while let token = tokens.next() {
    switch token {
    case "M": path.move(to: point())
    case "L": path.addLine(to: point())
    case "C":
      let a = point()
      let b = point()
      path.addCurve(to: point(), control1: a, control2: b)
    case "Z": path.closeSubpath()
    default: fatalError("Invalid artwork")
    }
  }
  return path
}
let mark = shape()
enum Style { case mac, light, dark, ink, reverse }
func bitmap(_ n: Int, _ style: Style) -> NSBitmapImageRep {
  let opaque = style == .light || style == .dark
  let invert = style == .dark || style == .reverse
  let ctx = CGContext(
    data: nil, width: n, height: n, bitsPerComponent: 8, bytesPerRow: 0,
    space: CGColorSpace(name: CGColorSpace.sRGB)!,
    bitmapInfo: (opaque ? CGImageAlphaInfo.noneSkipLast : .premultipliedLast).rawValue)!
  let box = CGRect(x: 0, y: 0, width: n, height: n)
  if style == .mac || opaque {
    ctx.setFillColor(gray: invert ? 0 : 1, alpha: 1)
    if style == .mac {
      let rect = box.insetBy(dx: box.width * 0.065, dy: box.height * 0.065)
      let r = rect.width * 0.225
      ctx.addPath(CGPath(roundedRect: rect, cornerWidth: r, cornerHeight: r, transform: nil))
      ctx.fillPath()
    } else {
      ctx.fill(box)
    }
  }
  let side: CGFloat
  switch style {
  case .mac: side = n <= 32 ? 600 : 660
  case .light, .dark: side = 576
  case .ink, .reverse: side = 448
  }
  ctx.translateBy(x: box.midX, y: box.midY)
  ctx.scaleBy(x: box.width / side, y: -box.width / side)
  ctx.translateBy(x: -772, y: -356)
  ctx.setFillColor(gray: invert ? 1 : 0, alpha: 1)
  ctx.addPath(mark)
  ctx.drawPath(using: .eoFill)
  return NSBitmapImageRep(cgImage: ctx.makeImage()!)
}
func png(_ n: Int, _ style: Style, _ file: URL) throws {
  try bitmap(n, style).representation(using: .png, properties: [:])!.write(to: file)
}
let directory = URL(fileURLWithPath: CommandLine.arguments[1])
for size in [16, 32, 128, 256, 512] {
  for scale in [1, 2] {
    let name = "icon_\(size)x\(size)" + (scale == 2 ? "@2x" : "") + ".png"
    try png(size * scale, .mac, directory.appendingPathComponent(name))
  }
}
// Optional third argument generates the shared iOS and web resources.
if CommandLine.arguments.count == 4 {
  let dest = URL(fileURLWithPath: CommandLine.arguments[3])
  for (name, style) in [("bee", Style.ink), ("bee-white", Style.reverse)] {
    let color = style == .ink ? "#000" : "#fff"
    let svg = """
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="548 132 448 448" role="img" aria-label="CodeTinue">
        <path fill="\(color)" fill-rule="evenodd" d="\(bee)"/>
      </svg>
      """
    try svg.write(to: dest.appendingPathComponent(name + ".svg"), atomically: true, encoding: .utf8)
    try png(512, style, dest.appendingPathComponent(name + ".png"))
  }
  try png(1024, .light, dest.appendingPathComponent("AppIcon.png"))
  try png(1024, .dark, dest.appendingPathComponent("AppIcon-dark.png"))
  try png(256, .light, dest.appendingPathComponent("preview.png"))
}
// Write the PNG-backed ICNS representations directly for headless builders.
func chunk(_ tag: String, _ contents: Data) -> Data {
  var count = UInt32(contents.count + 8).bigEndian
  return Data(tag.utf8) + withUnsafeBytes(of: &count) { Data($0) } + contents
}
var body = Data()
for (size, normal, retina) in [
  (16, "icp4", "ic11"), (32, "icp5", "ic12"), (128, "ic07", "ic13"),
  (256, "ic08", "ic14"), (512, "ic09", "ic10"),
] {
  let name = "icon_\(size)x\(size)"
  for (tag, suffix) in [(normal, ".png"), (retina, "@2x.png")] {
    body += chunk(tag, try Data(contentsOf: directory.appendingPathComponent(name + suffix)))
  }
}
let icns = chunk("icns", body)
guard NSImage(data: icns) != nil else { fatalError("Invalid icon") }
try icns.write(to: URL(fileURLWithPath: CommandLine.arguments[2]))
