import AppKit
import SwiftUI

/// Where the pointer is in the window, for the look of the characters: in
/// the space of SwiftUI's `.global` frames, `nil` while it is outside.
/// `@Observable`, not the `ObservableObject` of the stores: at each move it
/// updates only the views that read `location`, not the window that holds it.
@MainActor @Observable
final class Pointer {
  var location: CGPoint?

  /// `lookX` and `lookY` of a character: the offset of the pointer from its
  /// centre over 240 points, y down, each clamped to −1…1; 0, 0 outside.
  nonisolated static func look(_ pointer: CGPoint?, from centre: CGPoint) -> CGPoint {
    guard let pointer else { return .zero }
    func axis(_ offset: CGFloat) -> CGFloat { min(1, max(-1, offset / 240)) }
    return CGPoint(x: axis(pointer.x - centre.x), y: axis(pointer.y - centre.y))
  }
}

/// Feeds a `Pointer` from one tracking area over the whole window, the
/// toolbar too, also while the window is not key.
struct PointerTracking: NSViewRepresentable {
  let pointer: Pointer

  func makeNSView(context: Context) -> TrackingView {
    let view = TrackingView()
    view.pointer = pointer
    return view
  }

  /// The window keeps one `Pointer` for its life: nothing to update.
  func updateNSView(_ view: TrackingView, context: Context) {}

  final class TrackingView: NSView {
    var pointer: Pointer?
    private var area: NSTrackingArea?

    /// `window` is still the old one here.
    override func viewWillMove(toWindow newWindow: NSWindow?) {
      if let area {
        window?.contentView?.superview?.removeTrackingArea(area)
      }
      area = nil
    }

    override func viewDidMoveToWindow() {
      // The frame view holds the toolbar and the content.
      guard let frame = window?.contentView?.superview else { return }
      let area = NSTrackingArea(
        rect: .zero,
        options: [
          .mouseMoved, .mouseEnteredAndExited, .activeAlways, .inVisibleRect,
          .enabledDuringMouseDrag,
        ],
        owner: self)
      frame.addTrackingArea(area)
      self.area = area
    }

    override func mouseMoved(with event: NSEvent) { follow(event) }
    override func mouseEntered(with event: NSEvent) { follow(event) }
    override func mouseExited(with event: NSEvent) { pointer?.location = nil }

    private func follow(_ event: NSEvent) {
      guard let content = window?.contentView else { return }
      pointer?.location = content.convert(event.locationInWindow, from: nil)
    }

    // The view takes no click: it only owns the tracking area.
    override func hitTest(_ point: NSPoint) -> NSView? { nil }
  }
}
