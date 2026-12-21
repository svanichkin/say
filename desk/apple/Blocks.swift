// A column's blocks as a Mac's and a phone's system look show them: cards
// one under another on the waves, each row its own padding and line.
import SwiftUI

/// A column's blocks one under another. Not a Form: its blocks are seen
/// through and take no colour, the waves behind them would show.
struct ColumnList<Rows: View>: View {
    @ViewBuilder let rows: () -> Rows
    var body: some View {
        ScrollView {
            VStack(spacing: 16) { rows() }.padding(20).frame(maxWidth: 720).frame(maxWidth: .infinity)
        }
        .onAppear { Platform.listShown() }
    }
}

/// Rows of a column together, a card behind them.
struct Block<Rows: View>: View {
    @ViewBuilder let rows: () -> Rows
    var body: some View {
        VStack(spacing: 0) { rows() }
            .background(Color.row)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }
}

/// A block under its name (a column's switches in their item's place),
/// what it is for under it, small and grey (a section's note).
struct HeadedBlock<Rows: View>: View {
    let title: String
    var foot: String? = nil
    @ViewBuilder let rows: () -> Rows
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if !title.isEmpty { Text(title).font(.headline).padding(.leading, 4) }
            Block { rows() } // as any block's: each row its own padding and line
            if let foot, !foot.isEmpty {
                Text(foot).font(.footnote).foregroundStyle(.secondary).padding(.horizontal, 4)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
}

/// A block with nothing behind it (a picture, round buttons).
struct Bare<Rows: View>: View {
    @ViewBuilder let rows: () -> Rows
    var body: some View { rows().frame(maxWidth: .infinity) }
}

extension View {
    /// A row in its block: red as it blinks, a line over it (the first one's
    /// just outside the block, cut off); clear: only what it shows.
    @ViewBuilder func rowBehind(blinks: Bool, clear: Bool) -> some View {
        if clear {
            self
        } else {
            padding(.horizontal, 12).padding(.vertical, 9)
                .frame(maxWidth: .infinity, minHeight: 40, alignment: .leading)
                .background(Color.red.opacity(blinks ? 0.3 : 0))
                .overlay(alignment: .top) { Divider().padding(.horizontal, 12).offset(y: -1) }
        }
    }
}
