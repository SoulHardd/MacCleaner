import AppKit

let iconset = URL(fileURLWithPath: CommandLine.arguments[1])
try FileManager.default.createDirectory(at: iconset, withIntermediateDirectories: true)
for base in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let size = base * scale
        let image = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: image)
        let context = NSGraphicsContext.current!.cgContext
        context.scaleBy(x: CGFloat(size)/1024, y: CGFloat(size)/1024)
        let tile = NSBezierPath(roundedRect: NSRect(x: 80, y: 80, width: 864, height: 864), xRadius: 202, yRadius: 202)
        context.saveGState()
        context.setShadow(offset: CGSize(width: 0, height: -12), blur: 26, color: NSColor.black.withAlphaComponent(0.23).cgColor)
        NSColor.systemBlue.setFill()
        tile.fill()
        context.restoreGState()
        NSGradient(colors: [NSColor(srgbRed: 0.16, green: 0.82, blue: 0.93, alpha: 1), NSColor(srgbRed: 0.11, green: 0.38, blue: 0.98, alpha: 1), NSColor(srgbRed: 0.22, green: 0.15, blue: 0.76, alpha: 1)])!.draw(in: tile, angle: -65)
        let arc = NSBezierPath()
        arc.appendArc(withCenter: NSPoint(x: 483, y: 484), radius: 243, startAngle: 82, endAngle: 358)
        arc.lineCapStyle = .round
        arc.lineWidth = 94
        NSColor.white.setStroke()
        arc.stroke()
        func sparkle(_ x: CGFloat, _ y: CGFloat, _ r: CGFloat) {
            context.saveGState()
            context.translateBy(x: x, y: y)
            let path = NSBezierPath()
            path.move(to: NSPoint(x: 0, y: r))
            for i in 0..<4 {
                let t = CGFloat(i) * .pi / 2
                func point(_ a: CGFloat, _ b: CGFloat) -> NSPoint {
                    NSPoint(x: r*(a*cos(t)+b*sin(t)), y: r*(b*cos(t)-a*sin(t)))
                }
                path.curve(to: point(1,0), controlPoint1: point(0.16,0.2), controlPoint2: point(0.2,0.16))
            }
            NSColor.white.setFill()
            path.fill()
            context.restoreGState()
        }
        sparkle(707,720,166)
        sparkle(478,485,109)
        NSGraphicsContext.restoreGraphicsState()
        let suffix = scale == 2 ? "@2x" : ""
        try image.representation(using: .png, properties: [:])!.write(to: iconset.appendingPathComponent("icon_\(base)x\(base)\(suffix).png"))
    }
}

func lengthBytes(_ length: Int) -> Data {
    var value = UInt32(length).bigEndian
    return withUnsafeBytes(of: &value) { Data($0) }
}

var chunks = Data()
for (type, size) in [("icp4",16),("icp5",32),("ic07",128),("ic08",256),("ic09",512),("ic10",1024)] {
    let name = size == 1024 ? "icon_512x512@2x.png" : "icon_\(size)x\(size).png"
    let bytes = try Data(contentsOf: iconset.appendingPathComponent(name))
    chunks += Data(type.utf8) + lengthBytes(bytes.count + 8) + bytes
}
let icon = Data("icns".utf8) + lengthBytes(chunks.count + 8) + chunks
try icon.write(to: URL(fileURLWithPath: CommandLine.arguments[2]))
