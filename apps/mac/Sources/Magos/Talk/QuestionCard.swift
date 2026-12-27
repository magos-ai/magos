import MagosProtocol
import SwiftUI

/// An open question over the field, in the same frame. A click on an option
/// picks it or takes the pick away; the field and its button answer.
struct QuestionCard: View {
  @Binding var picks: Picks
  /// "1 of 3" when several questions are open.
  let position: (Int, Int)?
  /// A question that is higher scrolls.
  let maxHeight: CGFloat

  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 2) {
        HStack(alignment: .firstTextBaseline) {
          Text(picks.question.text).fontWeight(.semibold)
          Spacer()
          if let position {
            Text("\(position.0) of \(position.1)").foregroundStyle(.contentSecondary)
          }
        }
        .padding(.horizontal, 8)
        .padding(.bottom, 4)
        ForEach(picks.options.indices, id: \.self) { index in
          OptionRow(option: picks.options[index], picked: picks.picked.contains(index)) {
            picks.toggle(index)
          }
        }
      }
      .contentFont()
      .padding([.horizontal, .top], 8)
    }
    .scrollBounceBehavior(.basedOnSize)
    // Says that there are more options.
    .scrollIndicatorsFlash(onAppear: true)
    .frame(maxHeight: maxHeight)
    // As high as its content, up to the maximum.
    .fixedSize(horizontal: false, vertical: true)
  }
}

private struct OptionRow: View {
  let option: MagosProtocol.Option
  let picked: Bool
  let toggle: () -> Void

  var body: some View {
    Button(action: toggle) {
      VStack(alignment: .leading, spacing: 2) {
        HStack(alignment: .firstTextBaseline) {
          Text(option.label).fontWeight(.semibold)
          Spacer()
          if option.recommended {
            Text("Recommended").foregroundStyle(.contentSecondary)
          }
        }
        if !option.description.isEmpty {
          Text(option.description).foregroundStyle(.contentSecondary)
        }
      }
      .multilineTextAlignment(.leading)
      .padding(8)
      .background(
        picked ? AnyShapeStyle(.fill.secondary) : AnyShapeStyle(.clear), in: .rect(cornerRadius: 8)
      )
      .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .accessibilityAddTraits(picked ? .isSelected : [])
  }
}
