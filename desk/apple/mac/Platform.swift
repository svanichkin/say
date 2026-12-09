// What the screens of the system's look take of macOS (an iPhone's:
// mobile/ios/Say/Platform.swift): its clipboard, sharing, colours, rows in
// blocks, scroll.
import AppKit
import SwiftUI

enum Platform {
    static var scale: CGFloat { NSScreen.main?.backingScaleFactor ?? 2 }
    /// The views of a call side by side, the chat under them.
    static let wide = true
    /// Say's own look is shown, not this one: never asked here, the program opens links itself.
    static let classic = false

    static func copy(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }
    static func copy(file: URL) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.writeObjects([file as NSURL])
    }

    /// The title of a tab's first column: the tab's word, short beside the tabs.
    static func tabTitle(_ own: String, tab: String) -> String { tab }

    static func dialling(_ on: Bool) {}
    static func microphone(_ on: Bool) {}
    static func columnShown() {}
}

extension Color {
    static func pair(_ light: CGFloat, _ dark: CGFloat) -> Color {
        Color(nsColor: NSColor(name: nil) { a in
            NSColor(white: a.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? dark : light, alpha: 1)
        })
    }
    // The phone's greys, its page and cards.
    static let grey3 = pair(0.78, 0.28)
    static let grey4 = pair(0.82, 0.23)
    static let grey5 = pair(0.90, 0.17)
    static let page = pair(1, 0)
    static let card = pair(0.95, 0.11)
    static let behindLists = pair(0.95, 0.11)
    static let row = pair(1, 0.17)
}

extension ToolbarItemPlacement {
    static let columnActions = ToolbarItemPlacement.primaryAction
}

/// A column's blocks one under another. Not a Form: its blocks are seen
/// through and take no colour, the waves behind them would show.
struct ColumnList<Rows: View>: View {
    @ViewBuilder let rows: () -> Rows
    var body: some View {
        ScrollView {
            VStack(spacing: 16) { rows() }.padding(20).frame(maxWidth: 720).frame(maxWidth: .infinity)
        }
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

/// A block with nothing behind it (a picture, round buttons).
struct Bare<Rows: View>: View {
    @ViewBuilder let rows: () -> Rows
    var body: some View { rows().frame(maxWidth: .infinity) }
}

/// A field with its name, as the system's settings have it: the name at the
/// left, the value at the right.
struct NamedField: View {
    let name: String
    @Binding var text: String
    var body: some View {
        HStack(spacing: 12) {
            Text(name)
            TextField("", text: $text).multilineTextAlignment(.trailing).accessibilityLabel(name)
        }
    }
}

extension View {
    func plainTyping() -> some View { plainField().autocorrectionDisabled() }
    func addressTyping() -> some View { plainTyping() }
    /// No border of the system's: the field, the icon alone.
    func plainField() -> some View { textFieldStyle(.plain) }
    func iconButton() -> some View { buttonStyle(.borderless).tint(.accentColor) }
    func iconMenu(size: CGFloat) -> some View { // a button of the system's sizes its icon itself: a plain one leaves it
        menuStyle(.button).buttonStyle(.plain).menuIndicator(.hidden).font(.system(size: size)).foregroundStyle(Color.accentColor).fixedSize()
    }
    func smallTitle() -> some View { self }
    func rowButton() -> some View { buttonStyle(.plain) }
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
    /// Back a column, at the title's left.
    func backButton(_ on: Bool, _ back: @escaping () -> Void) -> some View {
        navigationBarBackButtonHidden(true).toolbar {
            if on {
                ToolbarItem(placement: .navigation) {
                    Button(action: back) { Image(systemName: "chevron.left") }.keyboardShortcut("[", modifiers: .command)
                }
            }
        }
    }
}

/// A tab: its key, its words, its icon.
struct TabMark: Identifiable { let id, title, icon: String }

/// The menu's tabs, in the middle of the window's title as a tablet's: the
/// one chosen alone is there, its title and buttons the window's.
struct Tabs<Shown: View>: View {
    let items: [TabMark]
    @Binding var chosen: String
    @ViewBuilder let shown: (String) -> Shown

    var body: some View {
        shown(chosen).id(chosen).toolbar {
            ToolbarItem(placement: .principal) {
                Picker("", selection: $chosen) {
                    ForEach(items) { t in Text(t.title).tag(t.id) }
                }
                .pickerStyle(.segmented)
                .labelsHidden()
            }
        }
    }
}

/// The system's sharing of a file, while there is one.
struct Sharing: ViewModifier {
    @Binding var file: URL?
    func body(content: Content) -> some View {
        content.background(SharePicker(file: $file))
    }
}

private struct SharePicker: NSViewRepresentable {
    @Binding var file: URL?
    func makeNSView(context: Context) -> NSView { NSView() }
    func updateNSView(_ v: NSView, context: Context) {
        guard let f = file else { return }
        DispatchQueue.main.async {
            file = nil
            guard let w = v.window, let c = w.contentView else { return }
            let at = c.convert(w.mouseLocationOutsideOfEventStream, from: nil)
            NSSharingServicePicker(items: [f]).show(relativeTo: NSRect(x: at.x, y: at.y, width: 1, height: 1), of: c, preferredEdge: .minY)
        }
    }
}

/// A call's cards: all of them seen in a window large enough, else scrolled.
struct SnapScroll<Content: View>: View {
    let size: CGSize
    let across: Bool
    let stops: [CGFloat]
    let toEnd: Bool
    @ViewBuilder let content: () -> Content

    var body: some View {
        ScrollView(across ? .horizontal : .vertical, showsIndicators: false) {
            content().frame(width: size.width, height: size.height)
        }
        .scrollDisabled(stops.count < 2)
    }
}
