// Say's window in the system's look on a Mac: the phone's and the tablet's
// screens (Menu.swift, CallScreen.swift) in a window of the system's. The
// program that opened this library shows and hides it (sayWindow).
import AppKit
import SwiftUI

/// What the screens ask of the app: whether a call's sound runs.
final class Core: ObservableObject {
    static let shared = Core()
    @Published var inCall = false

    /// A call began, or is over (any thread).
    func call(_ on: Bool) {
        DispatchQueue.main.async {
            self.inCall = on
            if !on {
                Frames.shared.peer = nil
                Frames.shared.me = nil
            }
        }
    }
}

/// The call's screen (dialled, talking), or the menu.
struct Root: View {
    @ObservedObject var core = Core.shared
    @ObservedObject var menu = SayMenu.shared
    @ObservedObject var model = CallScreenModel.shared
    @ObservedObject var ringing = Ringing.shared
    @ObservedObject var joining = Joining.shared

    var body: some View {
        Group {
            if let r = ringing.now {
                RingView(ring: r)
            } else if core.inCall || menu.dialing {
                CallScreen()
            } else if let j = joining.now {
                JoinView(now: j) // Say's first screen: into the network
            } else {
                MenuScreen()
            }
        }
        .onAppear { SayWindow.shared.title(title) }
        .onChange(of: title) { SayWindow.shared.title($0) }
    }

    /// The window's title: who calls, who the call is with, the column shown, the tab.
    /// Not the columns' navigationTitle: the first one's does not reach a
    /// window made by hand.
    private var title: String {
        let _ = menu.version
        if let r = ringing.now { return r.who.displayName }
        if joining.now != nil, !core.inCall, !menu.dialing { return "Say" }
        if core.inCall || menu.dialing { return model.who?.displayName ?? "Say" }
        let tabs = menu.column([])
        let it = tabs.first { $0.key == menu.tab } ?? tabs.first { $0.start == true } ?? tabs.first
        let open = menu.paths[it?.key ?? ""]?.last?.title ?? ""
        return open.isEmpty ? it?.short ?? it?.text ?? "Say" : open
    }
}

@MainActor
final class SayWindow: NSObject, NSWindowDelegate {
    static let shared = SayWindow()
    private(set) var window: NSWindow?

    func show() {
        if window == nil {
            CallScreenModel.shared.start()
            Core.shared.call(Go.ask("call.on").bool)
            let host = NSHostingController(rootView: Root().frame(minWidth: 360, minHeight: 480))
            if #available(macOS 14.0, *) { host.sceneBridgingOptions = [.toolbars] }
            let w = NSWindow(contentViewController: host)
            w.styleMask = [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView]
            w.setContentSize(NSSize(width: 820, height: 640))
            w.isReleasedWhenClosed = false
            w.delegate = self
            w.center()
            window = w
            w.title = named
        }
        if let w = window, !w.isVisible { place(w) } // where Say's other window was, as large
        editMenu()
        Ringing.shared.ask()
        Ringing.shared.refresh() // a call ringing as it opens: its answers
        NSApp.unhide(nil)
        window?.makeKeyAndOrderFront(nil)
        if let w = window { placed(w) }
        NSApp.activate(ignoringOtherApps: true)
        Go.ask("window.shown", true)
    }

    private var named = "Say"

    /// The window's title (said as its screen is first laid out, before there is a window, too).
    func title(_ s: String) {
        named = s
        window?.title = s
    }

    func hide() {
        if let w = window {
            placed(w)
            w.makeFirstResponder(nil)
            w.orderOut(nil)
        }
        Go.ask("window.shown", false)
    }

    /// The window put where Say's window (the classic look's) is, as large:
    /// one place for both looks (Go: points from its screen's top left).
    private func place(_ w: NSWindow) {
        guard let p = Go.ask("window.place").value as? [NSNumber], p.count == 4,
              let screen = NSScreen.main ?? NSScreen.screens.first else { return }
        let x = CGFloat(p[0].doubleValue), y = CGFloat(p[1].doubleValue)
        let width = max(480, CGFloat(p[2].doubleValue)), height = max(480, CGFloat(p[3].doubleValue))
        let content = NSRect(x: screen.frame.minX + x, y: screen.frame.maxY - y - height, width: width, height: height)
        w.setFrame(content, display: false)
    }

    /// Its place told to Go: Say's other window, hidden, follows it.
    private func placed(_ w: NSWindow) {
        guard w.isVisible, !w.isMiniaturized, !w.styleMask.contains(.fullScreen),
              let screen = w.screen ?? NSScreen.main else { return }
        let c = w.frame
        Go.ask("window.placed", Int(c.minX - screen.frame.minX), Int(screen.frame.maxY - c.maxY), Int(c.width), Int(c.height))
    }

    // In the Dock our camera is let go, as with the window closed.
    func windowDidMiniaturize(_ n: Notification) { away(true) }
    func windowDidDeminiaturize(_ n: Notification) { away(false) }

    private func away(_ on: Bool) {
        if let surface = window?.contentView as? ClassicSurface {
            surface.send("hidden", on ? 1 : 0)
            return
        }
        Go.ask("window.away", on)
    }

    func windowDidMove(_ n: Notification) { if let w = n.object as? NSWindow { placed(w) } }
    func windowDidResize(_ n: Notification) {
        if let w = n.object as? NSWindow, !w.inLiveResize { placed(w) }
    }
    func windowDidEndLiveResize(_ n: Notification) { if let w = n.object as? NSWindow { placed(w) } }

    /// The window is on the screen, Say in front.
    var inFront: Bool { NSApp.isActive && window?.isVisible == true }

    /// Closing ends the call. Hiding to switch looks keeps it running.
    func windowShouldClose(_ w: NSWindow) -> Bool {
        if let view = w.contentView as? ClassicSurface {
            w.orderOut(nil)
            view.send("close")
            return false
        }
        if Core.shared.inCall || SayMenu.shared.dialing {
            ApiHangUp()
        }
        hide()
        return false
    }

    /// Cut, copy, paste and the rest in the text fields: their keys are the
    /// Edit menu's, which the program's own menu has not.
    private func editMenu() {
        guard let main = NSApp.mainMenu, !main.items.contains(where: { $0.submenu?.identifier?.rawValue == "say.edit" }) else { return }
        let m = NSMenu(title: "Edit")
        m.identifier = NSUserInterfaceItemIdentifier("say.edit")
        m.addItem(withTitle: "Undo", action: Selector(("undo:")), keyEquivalent: "z")
        m.addItem(withTitle: "Redo", action: Selector(("redo:")), keyEquivalent: "Z")
        m.addItem(.separator())
        m.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        m.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        m.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        m.addItem(withTitle: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        let item = NSMenuItem()
        item.submenu = m
        main.insertItem(item, at: min(1, main.items.count))
    }
}

/// The program's functions (Bridge.swift).
@_cdecl("sayStart")
public func sayStart(_ call: @escaping @convention(c) (UnsafePointer<CChar>, UnsafePointer<CChar>, UnsafeMutablePointer<UnsafeMutableRawPointer?>,
                                                       UnsafeMutablePointer<Int>) -> UnsafeMutablePointer<CChar>?) {
    Go.call = call
}

private let listening: Void = SayMenu.shared.listen()

/// The window shown (1) or hidden (0).
@_cdecl("sayWindow")
public func sayWindow(_ on: Int32) {
    _ = listening // before what Go tells next
    DispatchQueue.main.async {
        if on != 0 {
            SayWindow.shared.show()
        } else {
            SayMenu.shared.handOffEdits()
            SayWindow.shared.hide()
        }
    }
}
