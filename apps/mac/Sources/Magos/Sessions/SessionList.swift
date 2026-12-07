import MagosProtocol
import SwiftUI

/// A list of sessions, in the order given, with the selection of the window.
/// Its rows start `leading` in, as the rail of the window floats over it.
struct SessionList: View {
  let sessions: [Session]
  @Binding var selection: UUID?
  let leading: CGFloat

  var body: some View {
    List(sessions, id: \.id, selection: $selection) { session in
      SessionRow(session: session)
        .listRowInsets(.leading, leading)
    }
    .font(.callout)
  }
}
