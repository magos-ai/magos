import SwiftUI

/// The still flame of an agent, drawn from the approved mockup
/// (`docs/superpowers/specs/2026-11-28-agent-characters-mockup.html`) on its
/// 144 × 144 artboard, shape "one", blue. The body sits in the central
/// 120 × 120 box, 12 px in.
struct Flame: View {
  let state: AgentState
  let size: CGFloat

  /// Until the Rive view, every other state draws as `idle`.
  private var pose: FlamePose {
    switch state {
    case .working: .working
    case .waiting: .waiting
    case .off: .off
    default: .idle
    }
  }

  /// The colour of the agent, slot 1 of the theme.
  static let blue = Color(red: 0x3D / 255, green: 0x7B / 255, blue: 0xF0 / 255)
  private static let off = Color(red: 0xA3 / 255, green: 0xA8 / 255, blue: 0xB4 / 255)
  private static let amber = Color(red: 0xF2 / 255, green: 0xA9 / 255, blue: 0x3B / 255)

  private var tint: Color { pose == .off ? Self.off : Self.blue }
  /// One point of the artboard: the widths of the strokes scale with it.
  private var unit: CGFloat { size / 144 }

  var body: some View {
    ZStack {
      if pose == .waiting {
        Part { $0.addEllipse(in: CGRect(x: 72 - 52, y: 78 - 52, width: 104, height: 104)) }
          .stroke(tint, lineWidth: 3 * unit)
      }
      Part { p in
        p.move(to: CGPoint(x: 72, y: 20))
        p.addCurve(
          to: CGPoint(x: 108, y: 82), control1: CGPoint(x: 80, y: 42),
          control2: CGPoint(x: 108, y: 56))
        p.addCurve(
          to: CGPoint(x: 72, y: 116), control1: CGPoint(x: 108, y: 104),
          control2: CGPoint(x: 92, y: 116))
        p.addCurve(
          to: CGPoint(x: 36, y: 82), control1: CGPoint(x: 52, y: 116),
          control2: CGPoint(x: 36, y: 104))
        p.addCurve(
          to: CGPoint(x: 72, y: 20), control1: CGPoint(x: 36, y: 56),
          control2: CGPoint(x: 64, y: 42))
        p.closeSubpath()
      }
      .fill(tint)
      Part { p in
        p.move(to: CGPoint(x: 72, y: 66))
        p.addCurve(
          to: CGPoint(x: 92, y: 98), control1: CGPoint(x: 82, y: 78),
          control2: CGPoint(x: 92, y: 86))
        p.addCurve(
          to: CGPoint(x: 72, y: 113), control1: CGPoint(x: 92, y: 108),
          control2: CGPoint(x: 83, y: 113))
        p.addCurve(
          to: CGPoint(x: 52, y: 98), control1: CGPoint(x: 61, y: 113),
          control2: CGPoint(x: 52, y: 108))
        p.addCurve(
          to: CGPoint(x: 72, y: 66), control1: CGPoint(x: 52, y: 86),
          control2: CGPoint(x: 62, y: 78))
        p.closeSubpath()
      }
      .fill(Color.white.opacity(0.2))
      eyes
      marks
    }
    .frame(width: size, height: size)
    .accessibilityHidden(true)
  }

  @ViewBuilder private var eyes: some View {
    switch pose {
    case .idle: bars(height: 17)
    case .working: bars(height: 17 * 0.72)
    case .waiting: bars(height: 21)
    case .off:
      Part { p in
        for x in [62.0, 82.0] {
          p.move(to: CGPoint(x: x - 6, y: 85))
          p.addQuadCurve(to: CGPoint(x: x + 6, y: 85), control: CGPoint(x: x, y: 91))
        }
      }
      .stroke(.white, style: StrokeStyle(lineWidth: 3.2 * unit, lineCap: .round))
    }
  }

  /// The two upright eyes, centred on y = 74 of the body box.
  private func bars(height: CGFloat) -> some View {
    Part { p in
      for x in [62.0, 82.0] {
        p.addRoundedRect(
          in: CGRect(x: x - 4.4, y: 86 - height / 2, width: 8.8, height: height),
          cornerSize: CGSize(width: 4.4, height: 4.4))
      }
    }
    .fill(.white)
  }

  @ViewBuilder private var marks: some View {
    switch pose {
    case .waiting:
      Part { $0.addEllipse(in: CGRect(x: 110 - 8.5, y: 40 - 8.5, width: 17, height: 17)) }
        .fill(Self.amber)
      Part { $0.addEllipse(in: CGRect(x: 110 - 8.5, y: 40 - 8.5, width: 17, height: 17)) }
        .stroke(.white, lineWidth: 3 * unit)
    case .off:
      Part { p in
        p.move(to: CGPoint(x: 100, y: 26))
        p.addLine(to: CGPoint(x: 108, y: 26))
        p.addLine(to: CGPoint(x: 100, y: 35))
        p.addLine(to: CGPoint(x: 108, y: 35))
      }
      .stroke(
        Self.off, style: StrokeStyle(lineWidth: 2.6 * unit, lineCap: .round, lineJoin: .round))
    case .idle, .working: EmptyView()
    }
  }
}

enum FlamePose { case idle, working, waiting, off }

/// A path drawn in 144-point coordinates, scaled to the size it gets.
private struct Part: Shape {
  let draw: @Sendable (inout Path) -> Void

  init(_ draw: @escaping @Sendable (inout Path) -> Void) { self.draw = draw }

  func path(in rect: CGRect) -> Path {
    var path = Path()
    draw(&path)
    return path.applying(CGAffineTransform(scaleX: rect.width / 144, y: rect.height / 144))
  }
}
