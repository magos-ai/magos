import SwiftUI

/// The bar over the content after the first welcome: while macOS waits for
/// the approval of the helper, and while the app has no link to the core.
struct ContentBar: View {
  let helper: Helper.State
  let connection: String?

  var body: some View {
    if helper.needsApproval || connection != nil {
      VStack(alignment: .leading, spacing: 4) {
        if helper.needsApproval {
          HelperNotice(state: helper)
        }
        if let connection {
          Text(connection)
        }
      }
      .font(.callout)
      .padding(.horizontal, 12)
      .padding(.vertical, 8)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(.bar)
    }
  }
}
