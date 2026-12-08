import MagosProtocol
import SwiftUI

/// A task of the inspector: its title, and under it its state words, so a
/// long title is not cut for them. "Waiting for you" is in the accent
/// colour, which marks the person's move.
struct SessionRow: View {
  let session: Session

  var body: some View {
    VStack(alignment: .leading, spacing: 1) {
      Text(displayTitle(session))
        .lineLimit(1)
      Text(stateTitle(session.status))
        .font(.system(size: 11))
        .foregroundStyle(
          session.status == .waiting ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
    }
  }
}
