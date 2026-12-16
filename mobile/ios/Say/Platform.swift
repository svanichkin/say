// What the screens of the system's look (say/desk/apple, a Mac's too) take of
// iOS: its keyboard, clipboard, share sheet, scroll, colours, the sound of a
// call being dialled, CallKit's mute.
import SwiftUI
import UIKit
import AVFoundation
import Api // the Go core (Api.xcframework)

enum Platform {
    static var scale: CGFloat { UIScreen.main.scale }
    /// The views of a call side by side, the chat under them: a tablet's.
    static var wide: Bool { UIDevice.current.userInterfaceIdiom == .pad }
    /// Say's own look is shown, not this one.
    static var classic: Bool { Look.shared.classic }
    /// A tab of parts in two columns, as a Mac's (a phone's one over the other).
    static let sidebar = true
    /// Messages' thread's backdrop behind the lists at the right, as a Mac's.
    static let threadBehind = true
    /// The side of a picture or icon in the list of parts at the left: a
    /// finger's row.
    static let partSide: CGFloat = 40

    static func copy(_ text: String) { UIPasteboard.general.string = text }
    static func copy(file: URL) {
        guard let provider = NSItemProvider(contentsOf: file) else { return }
        provider.suggestedName = file.lastPathComponent
        UIPasteboard.general.itemProviders = [provider]
    }

    /// A call made is being dialled, or no more.
    static func dialling(_ on: Bool) {
        if on { // the sound as a call's (CallKit's sets it for a call taken)
            let s = AVAudioSession.sharedInstance()
            try? s.setCategory(.playAndRecord, mode: .voiceChat, options: [.allowBluetooth])
            try? s.setActive(true)
            Ear.shared.start() // the ring heard from the dialling on: the loudspeaker held in front, as the call's
        } else if !Core.shared.inCall {
            Ear.shared.stop() // dialled no more, no call
        }
    }

    /// The microphone's switch was turned in the call.
    static func microphone(_ on: Bool) { Calls.shared.syncMute(microphoneOn: on) }

    /// The title of a tab's first column: its own.
    static func tabTitle(_ own: String, tab: String) -> String { own }

    /// A column's list is on the screen (a tap elsewhere: KeyboardHider).
    static func listShown() {}
    /// A column of the menu is on the screen.
    static func columnShown() { KeyboardHider.install() }
}

extension Color {
    /// A grey of the light look and one of the dark, as a Mac's.
    private static func pair(_ light: CGFloat, _ dark: CGFloat) -> Color {
        Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(white: dark, alpha: 1) : UIColor(white: light, alpha: 1) })
    }
    // A Mac's greys (say/desk/apple/mac/Platform.swift): the same page, cards and rows.
    static let grey3 = pair(0.78, 0.28)
    static let grey4 = pair(0.82, 0.23)
    static let grey5 = pair(0.90, 0.17)
    static let page = pair(1, 0)
    static let card = pair(0.95, 0.11)
    static let behindLists = pair(0.95, 0.11)
    static let row = pair(1, 0.17)
}

extension ToolbarItemPlacement {
    static let columnActions = ToolbarItemPlacement.navigationBarTrailing
}




/// A switch: the system's switch at the right of its name.
struct SwitchLine: View {
    let title: String
    @Binding var on: Bool
    var body: some View { Toggle(title, isOn: $on).toggleStyle(.switch) }
}

extension View {
    /// A field: the list's own text field.
    func plainInput() -> some View { self }
}


extension View {
    func plainTyping() -> some View { textInputAutocapitalization(.never).autocorrectionDisabled() }
    func addressTyping() -> some View { plainTyping().keyboardType(.asciiCapable) }
    func plainField() -> some View { self }
    func iconButton() -> some View { self }
    func iconMenu(size: CGFloat) -> some View { self }
    func smallTitle() -> some View { navigationBarTitleDisplayMode(.inline) }
    func rowButton() -> some View { buttonStyle(.plain) } // the whole row, its own colours, as a Mac's
    /// The navigation bar's own back; own (a form's, which asks before what
    /// is typed is lost): ours in its place, the swipe back with it gone.
    @ViewBuilder func backButton(_ on: Bool, own: Bool = false, _ back: @escaping () -> Void) -> some View {
        if on && own {
            navigationBarBackButtonHidden(true).toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button(action: back) { Image(systemName: "chevron.backward") }
                }
            }
        } else {
            self
        }
    }
}

/// A tab: its key, its words, its icon.
struct TabMark: Identifiable { let id, title, icon: String }

/// The menu's tabs, at the bottom (a tablet's at the top).
struct Tabs<Shown: View>: View {
    let items: [TabMark]
    @Binding var chosen: String
    @ViewBuilder let shown: (String) -> Shown

    var body: some View {
        TabView(selection: $chosen) {
            ForEach(items) { t in shown(t.id).tabItem { Label(t.title, systemImage: t.icon) }.tag(t.id) }
        }
    }
}

/// The system's share sheet with a file, while there is one.
struct Sharing: ViewModifier {
    @Binding var file: Shared?
    func body(content: Content) -> some View { content.sheet(item: $file) { ShareSheet(item: $0.item) } }
}

/// A tap anywhere but in a text field hides the keyboard (the native
/// lists'; Say's window's keyboard is its own: ClassicWindow.swift).
final class KeyboardHider: NSObject, UIGestureRecognizerDelegate {
    private static let shared = KeyboardHider()
    private static weak var window: UIWindow?

    static func install() {
        guard let w = UIApplication.shared.connectedScenes.compactMap({ ($0 as? UIWindowScene)?.keyWindow }).first,
              w !== window else { return }
        window = w
        let tap = UITapGestureRecognizer(target: shared, action: #selector(tapped(_:)))
        tap.cancelsTouchesInView = false
        tap.delegate = shared
        w.addGestureRecognizer(tap)
    }

    @objc private func tapped(_ g: UITapGestureRecognizer) { g.view?.endEditing(true) }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        if Look.shared.classic { return false }
        var v = touch.view
        while let x = v { if x is UITextField || x is UITextView { return false }; v = x.superview }
        return true
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { true }
}

/// The system's share sheet for a file or a link as text (AirDrop, Messages, Mail).
struct ShareSheet: UIViewControllerRepresentable {
    let item: NSObject
    func makeUIViewController(context: Context) -> UIActivityViewController {
        UIActivityViewController(activityItems: [item], applicationActivities: nil)
    }
    func updateUIViewController(_ controller: UIActivityViewController, context: Context) {}
}

/// A scroll, down or sideways (across), that rests at the core's stops: a
/// drag let go goes where callview.Snap says (back, or on to the next
/// card); toEnd: to the last stop (the chat typed in).
struct SnapScroll<Content: View>: UIViewRepresentable {
    let size: CGSize // the content's
    let across: Bool
    let stops: [CGFloat]
    let toEnd: Bool
    @ViewBuilder let content: () -> Content

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeUIView(context: Context) -> UIScrollView {
        let s = UIScrollView()
        s.delegate = context.coordinator
        s.showsVerticalScrollIndicator = false
        s.showsHorizontalScrollIndicator = false
        s.decelerationRate = .fast
        s.contentInsetAdjustmentBehavior = .never
        s.keyboardDismissMode = .onDrag // a scroll hides the keyboard
        let host = UIHostingController(rootView: content())
        host.view.backgroundColor = .clear
        if #available(iOS 16.4, *) { host.safeAreaRegions = [] } // laid out by the core, the safe area outside the scroll
        s.addSubview(host.view)
        context.coordinator.host = host
        return s
    }

    func updateUIView(_ s: UIScrollView, context: Context) {
        let c = context.coordinator
        c.host?.rootView = content()
        c.across = across
        c.host?.view.frame = CGRect(origin: .zero, size: size)
        s.contentSize = size
        s.isScrollEnabled = stops.count > 1
        if toEnd != c.toEnd {
            c.toEnd = toEnd
            if toEnd, let last = stops.last { s.setContentOffset(c.point(last), animated: true) }
        }
        let at = c.at(s.contentOffset)
        if !s.isDragging && !s.isDecelerating, !stops.contains(at) || s.contentOffset != c.point(at) {
            // laid out anew (the keyboard, the phone turned): the nearest stop
            if let near = stops.min(by: { abs($0 - at) < abs($1 - at) }) { s.setContentOffset(c.point(near), animated: false) }
        }
    }

    final class Coordinator: NSObject, UIScrollViewDelegate {
        var host: UIHostingController<Content>?
        var from: CGFloat = 0
        var toEnd = false
        var across = false

        /// The offset along the way the panes stand, and the point it is.
        func at(_ p: CGPoint) -> CGFloat { across ? p.x : p.y }
        func point(_ at: CGFloat) -> CGPoint { across ? CGPoint(x: at, y: 0) : CGPoint(x: 0, y: at) }

        func scrollViewWillBeginDragging(_ s: UIScrollView) { from = at(s.contentOffset) }

        func scrollViewWillEndDragging(_ s: UIScrollView, withVelocity v: CGPoint, targetContentOffset t: UnsafeMutablePointer<CGPoint>) {
            t.pointee = point(CGFloat(CallviewSnap(Int(from), Int(at(s.contentOffset)))))
        }
    }
}

extension View {
    func keptSidebar() -> some View { self } // a Mac's (Platform.sidebar)
}
