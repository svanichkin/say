import AppKit
import IOSurface

/// A detachable Classic surface in SayWindow. The application retains the
/// session. AppKit retains this input responder only while it is mounted.
@MainActor final class ClassicSurface: NSView {
    private let token: Int
    private let system: NSViewController
    private var systemToolbar: NSToolbar?
    /// The window's picture: the layer's contents, two IOSurfaces in turn,
    /// the compositor shows them and matches their colours on the GPU. Display
    /// P3, as Ebitengine's Metal layer tagged Classic's pixels. The one shown
    /// is not touched; the next gets the parts changed since (a glint is a
    /// few thousand pixels of the window's millions).
    private let picture = CALayer()
    private var pictureSize = NSSize.zero
    private var surfaces: [IOSurface] = []
    private var shown = 0
    private var shownDirty: [CGRect]? // what the one shown changed from the other; nil: all
    /// The glints' beat: the display's (macOS 14), else a main-thread timer,
    /// 30 a second while a glint moves; each asks Go for their picture.
    private var beat: AnyObject?
    private static let p3 = CGColorSpace(name: CGColorSpace.displayP3).flatMap { $0.copyPropertyList() }
    private var tracking: NSTrackingArea?
    private var lastSize = NSSize.zero
    private var lastScale = 0
    private var lastHover = NSPoint.zero
    override var acceptsFirstResponder: Bool { true }
    /// A click in Say's window behind another app's is a click in Classic
    /// too, as it was in Ebitengine's (GLFW's) view.
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    init(_ controller: NSViewController, _ id: Int) {
        system = controller
        token = id
        super.init(frame: controller.view.bounds)
        wantsLayer = true
        layer?.backgroundColor = NSColor.black.cgColor
        picture.name = "say.picture"
        picture.contentsGravity = .center
        picture.magnificationFilter = .nearest
        picture.actions = ["contents": NSNull(), "bounds": NSNull(), "position": NSNull(), "contentsScale": NSNull()]
        layer?.addSublayer(picture)
        registerForDraggedTypes([.fileURL])
        identifier = NSUserInterfaceItemIdentifier("say.classic")
        autoresizingMask = [.width, .height]
    }
    required init?(coder: NSCoder) { nil }

    func send(_ kind: String, _ x: Int = 0, _ y: Int = 0, _ text: String = "") {
        Go.ask("surface.input", token, kind, x, y, lastScale, text)
    }

    static func mount(_ id: Int) {
        let owner = SayWindow.shared
        if owner.window == nil { owner.show() }
        guard let w = owner.window, let system = w.contentViewController else { return }
        let outer = w.frame
        SayMenu.shared.handOffEdits()
        w.makeFirstResponder(nil)
        let view = ClassicSurface(system, id)
        // SwiftUI bridges the System navigation items to the window itself.
        view.systemToolbar = w.toolbar
        w.contentViewController = nil
        w.toolbar = nil
        w.contentView = view
        if w.frame != outer { w.setFrame(outer, display: false) }
        Go.ask("window.shown", false)
        view.show()
        view.layoutSubtreeIfNeeded()
        view.measure()
    }

    func show() {
        guard let w = window else { return }
        NSApp.unhide(nil)
        w.makeKeyAndOrderFront(nil)
        w.makeFirstResponder(self)
        NSApp.activate(ignoringOtherApps: true)
    }

    func releaseView() {
        stopBeat()
        guard let w = window else { return }
        let outer = w.frame
        w.makeFirstResponder(nil)
        system.view.frame = frame
        w.toolbar = systemToolbar
        w.contentViewController = system
        if w.frame != outer { w.setFrame(outer, display: false) }
    }

    static func current(_ id: Int) -> ClassicSurface? {
        guard let v = SayWindow.shared.window?.contentView as? ClassicSurface, v.token == id else { return nil }
        return v
    }

    override func layout() {
        super.layout()
        measure()
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        measure()
    }

    private func measure() {
        guard let w = window else { return }
        let area = w.contentLayoutRect.intersection(bounds)
        guard area.width > 0, area.height > 0 else { return }
        let scale = max(1, Int(w.backingScaleFactor.rounded()))
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        picture.frame = area
        CATransaction.commit()
        if lastSize == area.size && scale == lastScale { return }
        lastSize = area.size
        lastScale = scale
        send("resize", Int(area.width), Int(area.height))
    }

    /// paint shows Go's picture (opaque BGRA): all of it (dirty empty), or
    /// only the parts dirty, each one's rows in turn.
    func paint(_ bytes: Data?, width: Int, height: Int, dirty: [CGRect]) {
        defer { send("painted") }
        show(bytes, width: width, height: height, dirty: dirty)
        startBeat() // the glints go on over the picture painted
    }

    func showGPU(_ buffer: IOSurface) {
        defer { send("painted") }
        guard lastScale > 0 else { return }
        if let p3 = Self.p3 { IOSurfaceSetValue(buffer, "IOSurfaceColorSpace" as CFString, p3) }
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        picture.contentsScale = CGFloat(lastScale)
        picture.contents = buffer
        picture.name = "say.picture.gpu"
        CATransaction.commit()
        pictureSize = NSSize(width: buffer.width / lastScale, height: buffer.height / lastScale)
    }

    func fallback() {
        picture.name = "say.picture"
        lastSize = .zero
        measure()
        send("painted")
    }

    private func startBeat() {
        guard beat == nil, window != nil else { return }
        if #available(macOS 14.0, *) {
            let link = displayLink(target: self, selector: #selector(onBeat))
            link.preferredFrameRateRange = CAFrameRateRange(minimum: 30, maximum: 30, preferred: 30)
            link.add(to: .main, forMode: .common)
            beat = link
        } else {
            let t = Timer(timeInterval: 1.0 / 30, target: self, selector: #selector(onBeat), userInfo: nil, repeats: true)
            RunLoop.main.add(t, forMode: .common)
            beat = t
        }
    }

    private func stopBeat() {
        if #available(macOS 14.0, *), let link = beat as? CADisplayLink { link.invalidate() }
        (beat as? Timer)?.invalidate()
        beat = nil
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        if window == nil { stopBeat() }
    }

    /// onBeat lays the glints' parts Go gives on the picture: [width,
    /// height, the rects' count, ms to the next ask, the rects...].
    @objc private func onBeat() {
        let a = Go.ask("surface.tick", token)
        guard let v = (a.value as? [NSNumber])?.map(\.intValue), v.count >= 4 else { stopBeat(); return }
        let n = v[2]
        if v[0] > 0, v.count >= 4 + 4 * n {
            let rects = (0..<n).map { CGRect(x: v[4 + 4 * $0], y: v[5 + 4 * $0], width: v[6 + 4 * $0], height: v[7 + 4 * $0]) }
            show(a.data, width: v[0], height: v[1], dirty: rects)
        }
        let ms = v[3]
        if ms == 0 || ms > 50 { // none moving: asked again when one begins, or a picture painted
            stopBeat()
            if ms > 0 {
                DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(ms)) { [weak self] in self?.startBeat() }
            }
        }
    }

    private func show(_ bytes: Data?, width: Int, height: Int, dirty: [CGRect]) {
        guard let bytes, width > 0, height > 0, lastScale > 0 else { return }
        let whole = CGRect(x: 0, y: 0, width: width, height: height)
        let parts = dirty.isEmpty ? [whole] : dirty
        guard bytes.count == parts.reduce(0, { $0 + Int($1.width * $1.height) * 4 }),
              parts.allSatisfy({ whole.contains($0) }) else { return }
        if surfaces.first.map({ $0.width != width || $0.height != height }) ?? true {
            guard dirty.isEmpty else { return } // a new size comes whole
            surfaces = (0..<2).compactMap { _ in Self.surface(width, height) }
            guard surfaces.count == 2 else { surfaces = []; return }
            shownDirty = nil
        }
        let next = surfaces[1 - shown], last = surfaces[shown]
        next.lock(options: [], seed: nil)
        if !dirty.isEmpty { // next is a picture behind: first what the shown one changed
            last.lock(options: .readOnly, seed: nil)
            for r in shownDirty ?? [whole] {
                Self.copy(r, from: last.baseAddress, last.bytesPerRow, to: next.baseAddress, next.bytesPerRow)
            }
            last.unlock(options: .readOnly, seed: nil)
        }
        bytes.withUnsafeBytes { (src: UnsafeRawBufferPointer) in
            var from = src.baseAddress!
            for r in parts {
                Self.copy(CGRect(origin: .zero, size: r.size), from: from, Int(r.width) * 4, to: next.baseAddress + Int(r.minY) * next.bytesPerRow + Int(r.minX) * 4, next.bytesPerRow)
                from += Int(r.width * r.height) * 4
            }
        }
        next.unlock(options: [], seed: nil)
        shown = 1 - shown
        shownDirty = dirty.isEmpty ? nil : dirty
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        picture.contentsScale = CGFloat(lastScale)
        picture.contents = next
        CATransaction.commit()
        pictureSize = NSSize(width: width / lastScale, height: height / lastScale)
    }

    private static func surface(_ width: Int, _ height: Int) -> IOSurface? {
        let s = IOSurface(properties: [.width: width, .height: height, .bytesPerElement: 4,
                                       .pixelFormat: UInt32(0x4247_5241)]) // 'BGRA'
        if let s, let p3 { IOSurfaceSetValue(s, "IOSurfaceColorSpace" as CFString, p3) }
        return s
    }

    /// copy copies r's rows (in pixels) between two BGRA pictures.
    private static func copy(_ r: CGRect, from: UnsafeRawPointer, _ fromRow: Int, to: UnsafeMutableRawPointer, _ toRow: Int) {
        let x = Int(r.minX) * 4, n = Int(r.width) * 4
        for y in Int(r.minY)..<Int(r.maxY) {
            (to + y * toRow + x).copyMemory(from: from + y * fromRow + x, byteCount: n)
        }
    }

    override func keyDown(with event: NSEvent) {
        let text = event.characters ?? ""
        if event.modifierFlags.contains(.control) && text == "\u{3}" { send("quit"); return }
        if !event.modifierFlags.intersection([.command, .control]).isEmpty {
            super.keyDown(with: event)
            return
        }
        // Keypad Enter is ETX in AppKit. Only the four arrows in the
        // function-key range have a meaning in Say's menu and chat.
        if event.keyCode == 76 { send("key", 13); return }
        for scalar in text.unicodeScalars {
            switch scalar.value {
            case 0xF704...0xF747: continue
            default: send("key", Int(scalar.value))
            }
        }
    }

    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        guard event.modifierFlags.contains(.command) else { return super.performKeyEquivalent(with: event) }
        switch event.charactersIgnoringModifiers {
        case "v": paste(nil)
        case "+", "=": send("detail", 1)
        case "-": send("detail", -1)
        default: return super.performKeyEquivalent(with: event)
        }
        return true
    }

    @objc func paste(_ sender: Any?) {
        if let text = NSPasteboard.general.string(forType: .string) { send("paste", 0, 0, text) }
    }

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation { .copy }
    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        let files = sender.draggingPasteboard.readObjects(forClasses: [NSURL.self]) as? [URL] ?? []
        var sent = false
        for file in files where file.isFileURL && !file.hasDirectoryPath {
            send("paste", 0, 0, file.path)
            sent = true
        }
        return sent
    }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracking { removeTrackingArea(tracking) }
        let area = NSTrackingArea(rect: .zero, options: [.mouseMoved, .mouseEnteredAndExited, .inVisibleRect, .activeInKeyWindow], owner: self)
        addTrackingArea(area)
        tracking = area
    }

    private func cell(_ event: NSEvent) -> NSPoint {
        let size = pictureSize
        guard size.width > 0, size.height > 0 else { return .zero }
        let p = convert(event.locationInWindow, from: nil)
        let x = p.x - picture.frame.midX + size.width / 2
        let y = picture.frame.midY + size.height / 2 - p.y
        guard x >= 0, y >= 0, x < size.width, y < size.height else { return .zero }
        return NSPoint(x: Int(x / 8) + 1, y: Int(y / 16) + 1)
    }

    override func hitTest(_ point: NSPoint) -> NSView? {
        super.hitTest(point) == nil ? nil : self
    }

    override func mouseDown(with event: NSEvent) {
        let p = cell(event)
        if p != .zero { send("click", Int(p.x), Int(p.y)) }
    }

    override func mouseMoved(with event: NSEvent) {
        let p = cell(event)
        if p != lastHover { lastHover = p; send("hover", Int(p.x), Int(p.y)) }
    }
    override func mouseExited(with event: NSEvent) { lastHover = .zero; send("hover") }
}


// Retain before returning to the worker. The layer may outlive its renderer.
@_cdecl("sayGPU")
public func sayGPU(_ id: Int32, _ ptr: UnsafeMutableRawPointer) {
    let buffer = Unmanaged<IOSurface>.fromOpaque(ptr).takeUnretainedValue()
    DispatchQueue.main.async { ClassicSurface.current(Int(id))?.showGPU(buffer) }
}
