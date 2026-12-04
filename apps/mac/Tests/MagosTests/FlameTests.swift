import CoreGraphics
import SwiftUI
import Testing

@testable import Magos

/// The colour of a point of a rendered view, in points from its top left.
@MainActor
private func pixel(_ view: some View, x: Double, y: Double) -> (r: UInt8, g: UInt8, b: UInt8) {
  let scale = 4.0
  let renderer = ImageRenderer(content: view)
  renderer.scale = scale
  let image = renderer.cgImage!
  var data = [UInt8](repeating: 0, count: image.width * image.height * 4)
  let context = CGContext(
    data: &data, width: image.width, height: image.height, bitsPerComponent: 8,
    bytesPerRow: image.width * 4, space: CGColorSpace(name: CGColorSpace.sRGB)!,
    bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
  context.draw(image, in: CGRect(x: 0, y: 0, width: image.width, height: image.height))
  let i = (Int(y * scale) * image.width + Int(x * scale)) * 4
  return (data[i], data[i + 1], data[i + 2])
}

/// The marks are drawn on the 144-point artboard, so their strokes shrink
/// with the flame: in the toolbar, at 36, the white ring of the waiting dot
/// leaves its amber inside.
@MainActor @Test func theWaitingDotStaysAmberAtToolbarSize() {
  // The dot is centred on (110, 40) of 144, with a radius of 8.5; this point
  // is 4.8 of 144 from its centre.
  let size = 36.0
  let colour = pixel(
    Flame(state: .waiting, size: size), x: (110 + 4.8) * size / 144, y: 40 * size / 144)
  #expect(colour.r > 200 && colour.b < 120, "got \(colour), want amber #F2A93B")
}
