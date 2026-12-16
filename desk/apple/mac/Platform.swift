// What the screens of the system's look take of macOS (an iPhone's:
// mobile/ios/Say/Platform.swift): its clipboard, sharing, colours, rows in
// blocks, scroll.
import AppKit
import SwiftUI

enum Platform {
    /// A column's list is on the screen: a click elsewhere leaves its field.
    static func listShown() { FieldFocus.follow() }
    static var scale: CGFloat { NSScreen.main?.backingScaleFactor ?? 2 }
    /// The views of a call side by side, the chat under them.
    static let wide = true
    /// Say's own look is shown, not this one: never asked here, the program opens links itself.
    static let classic = false
    /// A tab of parts (the settings) shown as a list at the left, the part
    /// chosen at the right (SidebarTab).
    static let sidebar = true
    /// Messages' thread's backdrop behind the columns (ThreadBackdrop), the
    /// waves behind a list of parts only.
    static let threadBehind = true
    /// The side of a picture or icon in the list of parts at the left.
    static let partSide: CGFloat = 32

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


/// A field typed in is left as anything else is clicked, or the list
/// scrolled: as a phone's keyboard goes (what was typed is kept as it is
/// left: MenuField).
enum FieldFocus {
    private static var monitor: Any?

    static func follow() {
        guard monitor == nil else { return }
        monitor = NSEvent.addLocalMonitorForEvents(matching: [.leftMouseDown, .scrollWheel]) { e in
            guard let w = e.window, w.firstResponder is NSTextView else { return e } // typing: the field's editor
            if e.type == .scrollWheel {
                w.makeFirstResponder(nil)
            } else if let v = w.contentView?.hitTest(e.locationInWindow), !(v is NSTextView || v is NSTextField) {
                w.makeFirstResponder(nil)
            }
            return e
        }
    }
}



/// A switch: its name at the left, the system's check box at the right.
struct SwitchLine: View {
    let title: String
    @Binding var on: Bool
    var body: some View {
        HStack {
            Text(title)
            Spacer(minLength: 8)
            Toggle("", isOn: $on).labelsHidden().toggleStyle(.checkbox)
        }
        .contentShape(Rectangle())
        .onTapGesture { on.toggle() } // the whole line turns it, as a choice's
    }
}

extension View {
    /// A field: the system's text field.
    func plainInput() -> some View { textFieldStyle(.roundedBorder) }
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
    /// Back a column, at the title's left (always our own here: own, a form's, too).
    func backButton(_ on: Bool, own: Bool = false, _ back: @escaping () -> Void) -> some View {
        navigationBarBackButtonHidden(true).toolbar {
            if on {
                ToolbarItem(placement: .navigation) {
                    Button(action: back) { Image(systemName: "chevron.left") }.keyboardShortcut("[", modifiers: .command)
                }
            }
        }
    }
}

extension View {
    /// The list of parts at the left: made wider or narrower by its edge,
    /// the width kept for every tab and the next start; never hidden.
    func keptSidebar() -> some View {
        background(KeptSidebar())
            .modifier(NoSidebarToggle())
            .navigationSplitViewColumnWidth(min: 180, ideal: KeptSidebar.width, max: 360)
    }
}

private struct NoSidebarToggle: ViewModifier {
    func body(content: Content) -> some View {
        if #available(macOS 14.0, *) { content.toolbar(removing: .sidebarToggle) } else { content }
    }
}

/// Finds the split view it is in: its first part is not let collapse (SwiftUI
/// lets its edge be dragged until it is gone), its width is kept.
private struct KeptSidebar: NSViewRepresentable {
    private static let key = "sidebarWidth"
    static var width: CGFloat {
        let w = UserDefaults.standard.double(forKey: key)
        return w > 0 ? min(max(180, w), 360) : 220
    }

    final class Probe: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            DispatchQueue.main.async { [weak self] in self?.hold() } // the split view made by then
        }

        override func layout() {
            super.layout()
            hold()
            if window?.inLiveResize == false, NSEvent.pressedMouseButtons & 1 == 1, bounds.width >= 180 { // dragged by its edge
                UserDefaults.standard.set(Double(bounds.width), forKey: KeptSidebar.key)
            }
        }

        private func hold() {
            var v = superview
            while let at = v {
                if let split = at as? NSSplitView, let c = split.delegate as? NSSplitViewController, let first = c.splitViewItems.first {
                    if first.canCollapse { first.canCollapse = false }
                    if first.isCollapsed { first.isCollapsed = false }
                    return
                }
                v = at.superview
            }
        }
    }

    func makeNSView(context: Context) -> Probe { Probe() }
    func updateNSView(_ v: Probe, context: Context) {}
}

/// A tab: its key, its words, its icon.
struct TabMark: Identifiable { let id, title, icon: String }

/// The menu's tabs, in the middle of the window's title as a tablet's: the
/// one chosen alone is there, its title and buttons the window's.
struct Tabs<Shown: View>: View {
    let items: [TabMark]
    @Binding var chosen: String
    @ViewBuilder let shown: (String) -> Shown
    @ObservedObject private var menu = SayMenu.shared
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        shown(chosen).id(chosen)
            .overlay(alignment: .bottom) { // no room for them at the top: floating at the bottom (a phone's)
                if menu.tabsBelow {
                    BottomTabs(items: items, chosen: $chosen)
                        // dark over the parts (dark whatever the system's), else the system's
                        .environment(\.colorScheme, menu.opened[chosen] == true ? scheme : .dark)
                }
            }
            .toolbar {
                if !menu.tabsBelow {
                    ToolbarItem(placement: .principal) { TabSegments(items: items, chosen: $chosen) }
                }
            }
    }
}

/// The system's segments, each its icon beside its words (SwiftUI's segmented
/// Picker shows but one of them).
/// A narrow window's tabs at its bottom, as a phone's: on a capsule of glass,
/// each its icon over its name, the one chosen in the accent's colour on a
/// lighter capsule.
private struct BottomTabs: View {
    let items: [TabMark]
    @Binding var chosen: String

    var body: some View {
        HStack(spacing: 2) {
            ForEach(items) { t in
                let on = t.id == chosen
                Button { chosen = t.id } label: {
                    VStack(spacing: 2) {
                        Image(systemName: t.icon).font(.system(size: 17, weight: .medium)).frame(height: 20)
                        Text(t.title).font(.system(size: 10, weight: .medium)).lineLimit(1)
                    }
                    .foregroundStyle(on ? Color.accentColor : Color.primary)
                    .frame(maxWidth: .infinity).padding(.vertical, 6)
                    .background { if on { Capsule().fill(Color.primary.opacity(0.1)) } }
                    .contentShape(Capsule())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(4)
        .frame(maxWidth: 320)
        .background { GlassCapsule() }
        .padding(.horizontal, 16).padding(.bottom, 12)
    }
}

private struct TabSegments: NSViewRepresentable {
    let items: [TabMark]
    @Binding var chosen: String

    final class Chooser: NSObject {
        var of: TabSegments
        init(_ of: TabSegments) { self.of = of }
        @objc func chose(_ c: NSSegmentedControl) {
            if of.items.indices.contains(c.selectedSegment) { of.chosen = of.items[c.selectedSegment].id }
        }
    }

    func makeCoordinator() -> Chooser { Chooser(self) }

    func makeNSView(context: Context) -> NSSegmentedControl {
        let c = NSSegmentedControl()
        c.trackingMode = .selectOne
        c.target = context.coordinator
        c.action = #selector(Chooser.chose(_:))
        return c
    }

    func updateNSView(_ c: NSSegmentedControl, context: Context) {
        context.coordinator.of = self
        c.segmentCount = items.count
        for (i, t) in items.enumerated() {
            if c.label(forSegment: i) != t.title { c.setLabel(t.title, forSegment: i) }
            if c.image(forSegment: i) == nil {
                c.setImage(NSImage(systemSymbolName: t.icon, accessibilityDescription: nil), forSegment: i)
            }
        }
        c.selectedSegment = items.firstIndex { $0.id == chosen } ?? -1
    }
}

/// The system's sharing of a file, while there is one.
struct Sharing: ViewModifier {
    @Binding var file: Shared?
    func body(content: Content) -> some View {
        content.background(SharePicker(file: $file))
    }
}

private struct SharePicker: NSViewRepresentable {
    @Binding var file: Shared?
    func makeNSView(context: Context) -> NSView { NSView() }
    func updateNSView(_ v: NSView, context: Context) {
        guard let f = file else { return }
        DispatchQueue.main.async {
            file = nil
            guard let w = v.window, let c = w.contentView else { return }
            let at = c.convert(w.mouseLocationOutsideOfEventStream, from: nil)
            NSSharingServicePicker(items: [f.item]).show(relativeTo: NSRect(x: at.x, y: at.y, width: 1, height: 1), of: c, preferredEdge: .minY)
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
