import AppKit
import Foundation

var failed = false
for path in CommandLine.arguments.dropFirst() {
    let bitmap = NSBitmapImageRep(data: try Data(contentsOf: URL(fileURLWithPath: path)))!
    var colors = Set<Int>()
    for x in stride(from: bitmap.pixelsWide / 2 + 1, to: bitmap.pixelsWide, by: 8) {
        for y in stride(from: 0, to: bitmap.pixelsHigh, by: 8) {
            let color = bitmap.colorAt(x: x, y: y)!.usingColorSpace(.deviceRGB)!
            let rgb = (Int((color.redComponent * 255).rounded()) << 16)
                | (Int((color.greenComponent * 255).rounded()) << 8)
                | Int((color.blueComponent * 255).rounded())
            colors.insert(rgb)
        }
    }
    let ok = colors.count > 10
    print("\(ok ? "PASS" : "FAIL") \(URL(fileURLWithPath: path).lastPathComponent): right-half colors=\(colors.count)")
    failed = failed || !ok
}
exit(failed ? 1 : 0)
