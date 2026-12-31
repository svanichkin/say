// Say's own look: Say's window, as on a computer (say/ui drawing, say/gui
// showing it in the app's view as the computer's system window does): the menu, the call being dialled
// («Вызов»), the call (the views' frames and their video, the captions, the
// route and the ping, a view's menu, the chat). A tap is the window's
// click; the keyboard comes up for a line typed in (the chat's, a menu's
// field), types into the window, and goes with a tap elsewhere or a drag. The native lists (Menu.swift) and the
// call's native screen (CallScreen.swift) are the system look; the
// settings' Interface chooses.
import SwiftUI
import UIKit
import Api // the Go core (Api.xcframework)

/// The look chosen (any thread tells it).
final class Look: NSObject, ObservableObject, MenuviewEventsProtocol {
    static let shared = Look()
    // The look kept, read at once (not when the core is up): the app does
    // not show one look and then the other.
    @Published var classic = MenuviewChosen(
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].path)

    /// Readies the choice (after the core's menu started): the choice kept
    /// in dir; Say's own look: the native lists hear the menu no more.
    func start(dir: String) {
        MenuviewStart(dir, self)
        skin(MenuviewClassic())
    }

    /// The look chosen (any thread): Say's window or the native lists shown,
    /// the lists hearing the menu or not. Where the menu goes on, Say decides
    /// (Menuview: model.Switch, as on a Mac): at and navigate.
    func skin(_ classic: Bool) {
        if classic {
            SayMenu.shared.unlisten() // Say's window hears the menu (WindowShow)
        } else {
            SayMenu.shared.listen() // the native lists hear the menu again
        }
        DispatchQueue.main.async { self.classic = classic }
    }

    /// The column the native lists show (its path), for Say's window to go on from.
    func at() -> String { SayMenu.shared.at() }

    /// The native lists at the page path, where Say's window left the menu.
    func navigate(_ path: String?) { SayMenu.shared.navigate(path) }
}

struct ClassicWindow: View {
    @StateObject private var asks = WindowAsks()
    @State private var pickPhoto = false
    @State private var pickFile = false

    var body: some View {
        GeometryReader { g in
            window
                .onAppear { safe(g.safeAreaInsets.top) }
                .onChange(of: g.safeAreaInsets.top) { safe($0) }
        }
    }

    /// The clock's and the camera's room at the top: a call's views begin under it.
    private func safe(_ top: CGFloat) { WindowSafe(Int(top * UIScreen.main.scale)) }

    private var window: some View {
        ZStack {
            Color.black
            WindowCanvas().onAppear {
                WindowShow(asks, UIDevice.current.userInterfaceIdiom != .pad) // a phone's call: the views one under the other
            }
            KeyCatcher(typing: $asks.typing).frame(width: 1, height: 1).opacity(0.01)
        }
        .ignoresSafeArea()
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { n in
            guard let end = n.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect else { return }
            WindowLift(Int(max(0, UIScreen.main.bounds.height - end.minY) * UIScreen.main.scale))
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in WindowLift(0) }
        .confirmationDialog("", isPresented: $asks.attaching) { // a file to send: as the system's look's paperclip
            Button(CallviewAttachPhoto()) { pickPhoto = true }
            Button(CallviewAttachFile()) { pickFile = true }
        }
        .modifier(AttachPickers(photo: $pickPhoto, file: $pickFile, send: { WindowChosen($0) }))
        .fullScreenCover(isPresented: $asks.scanning) {
            PairingScanner { result in
                asks.scanning = false
                WindowChosen(result ?? "")
            }
        }
        .modifier(ChooseImage(asked: $asks.picture) { WindowChosen($0 ?? "") }) // a person's picture
    }
}

/// What Say's window asks of the app: its keyboard, its choosers of a file.
final class WindowAsks: NSObject, ObservableObject, WindowEventsProtocol {
    @Published var typing = false
    @Published var attaching = false // any file, to send in the chat
    @Published var scanning = false
    @Published var picture = false   // a picture (a person's)

    func keyboard(_ up: Bool) { DispatchQueue.main.async { self.typing = up } }
    func choose(_ kind: String?) {
        DispatchQueue.main.async {
            if kind == "pairing" { self.scanning = true }
            else if kind == "image" { self.picture = true } else { self.attaching = true }
        }
    }
}

/// The view Say's window is drawn on: its picture (an IOSurface the window
/// draws with OpenGL ES) on a layer of its own, laid where the window has
/// it (scrolled, the keyboard up); its size and the fingers on it told.
/// Out of sight the window is closed (WindowClose): nothing runs, what it
/// kept is freed.
struct WindowCanvas: UIViewRepresentable {
    private static var shown = 0 // a new one may come before the old one goes

    func makeUIView(context: Context) -> Canvas {
        Self.shown += 1
        return Canvas()
    }

    func updateUIView(_ v: Canvas, context: Context) {}

    static func dismantleUIView(_ v: Canvas, coordinator: ()) {
        v.stop()
        shown -= 1
        if shown == 0 { WindowClose() }
    }

    final class Canvas: UIView {
        private let picture = CALayer()
        private var finger: UITouch?
        private var hold: CADisplayLink?

        override init(frame: CGRect) {
            super.init(frame: frame)
            backgroundColor = .black
            isMultipleTouchEnabled = false
            picture.anchorPoint = .zero
            picture.contentsGravity = .resize
            picture.magnificationFilter = .nearest
            layer.addSublayer(picture)
            WindowView(Int64(Int(bitPattern: Unmanaged.passUnretained(picture).toOpaque())))
        }

        required init?(coder: NSCoder) { fatalError() }

        override func layoutSubviews() {
            super.layoutSubviews()
            let s = window?.screen.scale ?? UIScreen.main.scale
            picture.contentsScale = s
            WindowLayout(Int(bounds.width * s), Int(bounds.height * s), Double(s))
        }

        /// A finger's place in the view, in pixels.
        private func tell(_ kind: String, _ t: UITouch) {
            let p = t.location(in: self), s = picture.contentsScale
            WindowTouch(kind, Int(p.x * s), Int(p.y * s))
        }

        override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
            guard finger == nil, let t = touches.first else { return }
            finger = t
            tell("down", t)
            let link = CADisplayLink(target: self, selector: #selector(held))
            link.add(to: .main, forMode: .common)
            hold = link
        }

        override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
            if let t = finger, touches.contains(t) { tell("move", t) }
        }

        override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
            if let t = finger, touches.contains(t) { lifted(t) }
        }

        override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
            if let t = finger, touches.contains(t) { lifted(t) }
        }

        private func lifted(_ t: UITouch) {
            tell("up", t)
            finger = nil
            hold?.invalidate()
            hold = nil
        }

        /// The finger kept down: a swipe held repeats as the display goes.
        @objc private func held() { WindowHold() }

        func stop() {
            hold?.invalidate()
            hold = nil
        }
    }
}

/// The keyboard as a terminal's keys for Say's window: each character
/// typed, Backspace, Return (Enter: sent, set).
struct KeyCatcher: UIViewRepresentable {
    @Binding var typing: Bool

    final class Keys: UIView, UIKeyInput {
        var gone: () -> Void = {}
        /// Say's keys (say/keys) by the system's names.
        private static let keys: [String: Int32] = [
            UIKeyCommand.inputUpArrow: 0xF700, UIKeyCommand.inputDownArrow: 0xF701,
            UIKeyCommand.inputLeftArrow: 0xF702, UIKeyCommand.inputRightArrow: 0xF703,
            UIKeyCommand.inputEscape: 0x1b,
        ]
        override var canBecomeFirstResponder: Bool { true }
        var hasText: Bool { true }
        var autocorrectionType: UITextAutocorrectionType = .no
        func insertText(_ text: String) {
            // A key that is no character (an arrow, Esc, a page's) comes as its
            // name (UIKeyCommand.inputDownArrow: "UIKeyInputDownArrow"): no text.
            if text.hasPrefix("UIKeyInput") {
                if let key = Self.keys[text] { WindowKey(key) }
                return
            }
            for ch in text.unicodeScalars { WindowKey(Int32(ch == "\n" ? 13 : ch.value)) }
        }
        func deleteBackward() { WindowKey(0x7f) }
        override func resignFirstResponder() -> Bool {
            let r = super.resignFirstResponder()
            gone()
            return r
        }
    }

    func makeUIView(context: Context) -> Keys {
        let v = Keys()
        v.gone = { DispatchQueue.main.async { typing = false } }
        return v
    }

    func updateUIView(_ v: Keys, context: Context) {
        if typing && !v.isFirstResponder { v.becomeFirstResponder() }
        if !typing && v.isFirstResponder { v.resignFirstResponder() }
    }
}
