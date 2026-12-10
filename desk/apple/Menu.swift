// Say's menu in the system's look, an iPhone's, an iPad's and a Mac's: the core's (MenusMenu: the same tree as Say's on a
// computer, its items found by their paths of keys) as native lists. A
// column is a list; an item that opens a column pushes it; a switch on (✓)
// and the one chosen of its kind have a checkmark, a tap turns it; a person
// online a green dot, one not there a red one; an item that deletes is red
// and asks first; a field is a text field. The core's own moves (a form's
// new part, back where a way down began) come as Navigate.
import SwiftUI
import ImageIO
import PhotosUI
import UniformTypeIdentifiers
#if canImport(Api)
import Api // the Go core: a phone's, bound by gomobile (a Mac's: mac/Bridge.swift)
#endif

/// A column's place: its keys from the first column, and its title.
struct MenuPath: Hashable {
    var keys: [String]
    var title: String

    // The same column whatever its title says (the core's Navigate gives
    // one titled as its item, a + opened here none): told apart by keys.
    static func == (a: MenuPath, b: MenuPath) -> Bool { a.keys == b.keys }
    func hash(into h: inout Hasher) { h.combine(keys) }
}

/// An item as the core gives it (api.Item).
struct MenuItem: Decodable, Identifiable {
    struct Field: Decodable {
        var value: String
        var placeholder: String?
        var suffix: String?
        var submit: Bool?
        var live: Bool?   // set as typed (an emptied one as it is left)
        var choose: String? // the value a file's path of a kind ("image"), chosen, not typed
        var max: Int?  // a slider: a number from 0 to it,
        var step: Int? // a step at a time; the placeholder its name
    }
    struct Avatar: Decodable {
        var uid: String
        var tag: String?
        var initials: String?
    }
    var key: String
    var text: String?
    var avatar: Avatar?  // a person's picture, at the row's right
    var picture: Bool?   // the row is that picture alone, a circle as wide as the list
    var bottom: Bool?
    var tick: Bool?
    var online: Bool?
    var offline: Bool?
    var asking: Bool? // not known yet: grey
    var here: Bool?     // this device itself: a grey dot
    var icon: String?   // "phone", "ghost": drawn as a round button
    var short: String?  // its name where there is little room (a tab's)
    var hovers: Bool?   // heard as it is chosen (a voice, a sample): a tap plays it
    var state: String?  // a switch: "on" or "off"
    var act: String?      // what one without words does: "add", "delete", "share", "copy"; or "save"
    var opens: Bool?
    var leaf: Bool?
    var does: Bool?
    var flash: String?
    var sound: String? // heard as it is done (MenuviewSound)
    var share: Bool?   // a file for the system's sharing (MenusMenuShare): our card
    var danger: Bool?
    var confirm: String?
    var off: Bool?
    var back: Bool?
    var close: Bool?
    var start: Bool? // chosen when its column opens: the first tab
    var apart: Bool? // a block of its own begins with it (a section)
    var camera: Bool? // its column shows our video (ghost mode's Appearance, Face shape)
    var whole: Bool?  // with camera: a picture is taken from it, its middle square kept
    var field: Field?
    var id: String { key }

}

/// The menu: the core's events, the columns pushed, what is flashed.
final class SayMenu: NSObject, ObservableObject, MenusMenuEventsProtocol, MenusClipboardProtocol {
    static let shared = SayMenu()
    /// The first column's items are tabs: the one shown, and each one's
    /// columns opened from it.
    @Published var tab = ""
    @Published var dialed = "" // an address a say: link gave, put in the Call tab's field
    @Published var paths: [String: [MenuPath]] = [:]
    @Published var version = 0              // the core's menu changed: columns asked again
    @Published var flashes: [String: String] = [:]
    @Published var blinking: String?
    @Published var dialing = false          // a call being dialled from the menu
    @Published var steps = 0 // the call being dialled is at another step
    private var listener: MenusMenuListener? // how the native lists hear Say's menu (nil: Say's own look is shown)

    /// The native lists hear Say's menu (again: Say's own look left).
    func listen() {
        listener?.stop()
        listener = MenusListenMenu(self)
    }

    /// The native lists hear Say's menu no more (Say's own look shown).
    func unlisten() {
        listener?.stop()
        listener = nil
    }

    /// The column at keys as shown: asked again only while it is on top
    /// of its tab (one under another stays as it was left, drawn without
    /// what changed in it until it is back on top: no row seen coming as
    /// a column opened from it slides in).
    func shown(_ keys: [String]) -> [MenuItem] {
        let top = keys.count == 1 ? (paths[keys[0]]?.isEmpty ?? true) : paths[keys[0]]?.last?.keys == keys
        if top || seen[keys] == nil {
            let c = column(keys)
            seen[keys] = c
            return c
        }
        return seen[keys]!
    }

    private var seen: [[String]: [MenuItem]] = [:]

    /// The column at keys ([]: the first).
    func column(_ keys: [String]) -> [MenuItem] {
        var err: NSError?
        let js = MenusMenu(Self.json(keys), &err)
        guard err == nil, let data = js.data(using: .utf8),
              let items = try? JSONDecoder().decode([MenuItem].self, from: data) else { return [] }
        return items
    }

    func enter(_ keys: [String]) { var e: NSError?; _ = MenusMenuEnter(Self.json(keys), &e) }

    func perform(_ keys: [String], _ item: MenuItem) {
        var e: NSError?
        MenuviewSound(item.sound ?? "set")
        if MenusMenuDo(Self.json(keys), &e), let f = item.flash, !f.isEmpty {
            flash(item.key, f)
        }
    }

    /// A field set: the columns asked again (a value set can change other
    /// items: a device's label is its title in its form).
    func set(_ keys: [String], _ value: String) {
        MenuviewSound("set")
        give(keys, value)
    }

    /// What is typed given to the core, unheard (a column left gives it).
    private func give(_ keys: [String], _ value: String) {
        var e: NSError?
        typed[keys] = nil
        _ = MenusMenuSet(Self.json(keys), value, &e)
        version += 1
    }

    /// What is typed in fields and not yet given to the core (by their
    /// paths): given before their column is left, so that the core has it
    /// when the column's Leave runs (the view's own goes too late).
    private var typed: [[String]: String] = [:]

    func typing(_ keys: [String], _ text: String) { typed[keys] = text }

    /// Gives the core what was typed in the column at keys and below.
    private func flush(_ keys: [String]) {
        for (k, v) in typed where k.starts(with: keys) {
            give(k, v)
        }
    }

    private var moving = false // the core moves the columns (Navigate): no Enter

    /// Tab key's columns, as its navigation shows them.
    func path(_ key: String) -> Binding<[MenuPath]> {
        Binding(get: { self.paths[key] ?? [] }, set: { new in
            let old = self.paths[key] ?? []
            self.paths[key] = new
            self.pushed(key, from: old, to: new)
        })
    }

    /// The columns opened by the user are entered (their Enter), those
    /// closed (popped) left; the one on top is shown.
    private func pushed(_ key: String, from old: [MenuPath], to new: [MenuPath]) {
        var e: NSError?
        for p in old.reversed() where !new.contains(p) {
            flush(p.keys) // what was typed there first: then Leave
            _ = MenusMenuLeave(Self.json(p.keys), &e)
        }
        if !moving {
            if new.count > old.count {
                MenuviewSound("open")
            } else if new.count < old.count {
                MenuviewSound("back")
            }
            for p in new where !old.contains(p) {
                enter(p.keys)
            }
        }
        try? listener?.shown(Self.json(new.last?.keys ?? [key]))
    }

    /// A tab chosen: its item entered (the system's contacts asked for),
    /// its top column shown; the others' columns stay open, as left.
    func chose(_ key: String) {
        guard !key.isEmpty else { return }
        enter([key])
        try? listener?.shown(Self.json(paths[key]?.last?.keys ?? [key]))
    }

    /// The native lists left for Say's window: the path of the column shown,
    /// for it to go on from. The other tabs' columns are closed: the window
    /// has one column on top.
    func leave() -> String {
        moving = true
        for key in Array(paths.keys) where key != tab { path(key).wrappedValue = [] }
        moving = false
        return tab.isEmpty ? "[]" : Self.json(paths[tab]?.last?.keys ?? [tab])
    }

    /// The native lists shown in place of Say's window: at its column (path;
    /// "": it was not shown). What was open here is the window's since.
    func take(_ path: String) {
        paths = [:]
        seen = [:]
        navigate(path)
    }

    static func json(_ keys: [String]) -> String {
        (try? String(data: JSONEncoder().encode(keys), encoding: .utf8) ?? "[]") ?? "[]"
    }

    private func flash(_ key: String, _ text: String) {
        flashes[key] = text
        DispatchQueue.main.asyncAfter(deadline: .now() + 3) { self.flashes[key] = nil }
    }

    // MARK: the core's events (any thread)

    /// f on the main thread: at once when the core tells it there (inside
    /// what the user did: the same frame), else after.
    private func onMain(_ f: @escaping () -> Void) {
        if Thread.isMainThread { f() } else { DispatchQueue.main.async(execute: f) }
    }

    func changed() { onMain { self.version += 1 } }

    /// A say: link or a card's file the system opened in Say: the link's
    /// person's card (the core goes there), else its address in the Call
    /// tab (Say's look: the address typed, its ways to call); the card
    /// among the new ones, to confirm.
    func open(_ url: URL) {
        var e: NSError?
        if url.isFileURL {
            let scoped = url.startAccessingSecurityScopedResource() // a file opened in place (Files)
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            _ = MenusOpenCard(url.path, &e)
            return
        }
        let addr = MenusOpenURL(url.absoluteString, &e)
        guard e == nil, !addr.isEmpty else { return }
        if Platform.classic {
            _ = MenusMenuSet(Self.json(["dial"]), addr, &e)
        } else {
            dialed = addr
            tab = "dial"
        }
    }

    func navigate(_ path: String?) {
        guard let data = path?.data(using: .utf8),
              let keys = try? JSONDecoder().decode([String].self, from: data) else { return }
        onMain {
            guard let tab = keys.first else { return } // the first column: the tab as it is
            var paths: [MenuPath] = []
            for i in keys.indices.dropFirst() {
                let parent = Array(keys[..<i])
                let title = self.column(parent).first { $0.key == keys[i] }?.text ?? keys[i]
                paths.append(MenuPath(keys: Array(keys[...i]), title: title))
            }
            self.moving = true
            self.tab = tab
            self.path(tab).wrappedValue = paths
            self.moving = false
        }
    }

    func flash(_ key: String?, text: String?) {
        guard let key, let text else { return }
        DispatchQueue.main.async { self.flash(key, text) }
    }

    func blink(_ key: String?) {
        DispatchQueue.main.async {
            self.blinking = key
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { self.blinking = nil }
        }
    }

    func show(_ on: Bool) {
        DispatchQueue.main.async {
            self.dialing = !on
            Platform.dialling(!on)
        }
    }

    func dialled() { DispatchQueue.main.async { self.steps += 1 } }

    // MARK: the clipboard

    func copy(_ text: String?) {
        DispatchQueue.main.async { Platform.copy(text ?? "") }
    }

    /// A file on the pasteboard as that file (our card: pasted in Messages
    /// or Mail, it is the .vcf).
    func copyFile(_ path: String?) {
        guard let path else { return }
        DispatchQueue.main.async { Platform.copy(file: URL(fileURLWithPath: path)) }
    }
}

/// A column of the menu as a list: its items, then those under the line
/// (−). "+", "<" and "x" are the navigation bar's: x back to its tab's
/// first column.
struct MenuColumn: View {
    let keys: [String]
    @ObservedObject var menu = SayMenu.shared
    @State private var deleting = false
    @State private var shared: URL? // the file being shared (the share sheet open)

    var body: some View {
        let _ = menu.version // asked again when the core's menu changed
        let all = menu.shown(keys)
        let plus = all.first { $0.act == "add" }
        let closes = keys.count > 1 && all.contains { $0.close == true }
        let trash = all.first { $0.act == "delete" }
        let share = all.first { $0.share == true }
        let copy = all.first { $0.act == "copy" }
        let items = all.filter { $0.back != true && $0.close != true && $0.key != plus?.key && $0.key != trash?.key && $0.key != copy?.key && $0.share != true }
        ColumnList {
            if wants({ $0.camera == true }) { // our video over the column, as the window's and the tray's
                Bare { OwnVideo(whole: wants { $0.whole == true }) }
            }
            // A section each block (a device's label and address apart
            // from the names).
            ForEach(ordered(blocks(items.filter { $0.bottom != true })), id: \.first!.key) { block in
                let calls = block.filter { ["phone", "video"].contains($0.icon ?? "") }
                if !calls.isEmpty { // a call's ways: round buttons in a row, as a contact's card's; the rest of the block (ghost mode's switch) as rows under them
                    // The block's switch (ghost mode's) a round button beside them, lit while on.
                    let switches = block.filter { $0.icon == nil && $0.state != nil }
                    Bare {
                        HStack(spacing: 12) {
                            ForEach(calls) { CallButton(keys: keys + [$0.key], item: $0) }
                            ForEach(switches) { item in
                                RoundGhost(on: item.state == "on", off: item.off == true, label: item.text ?? "") { menu.perform(keys + [item.key], item) }
                            }
                        }
                        .listRowBackground(Color.clear)
                        .listRowInsets(EdgeInsets())
                    }
                    let rest = block.filter { !["phone", "video"].contains($0.icon ?? "") && !($0.icon == nil && $0.state != nil) }
                    if !rest.isEmpty {
                        Block {
                            ForEach(rest) { MenuRow(keys: keys + [$0.key], item: $0) }
                        }
                    }
                } else if block.count == 1, block[0].picture == true { // the person's picture: on its own, over the card, no row behind it
                    Bare {
                        MenuRow(keys: keys + [block[0].key], item: block[0])
                    }
                } else {
                    Block {
                        ForEach(block) { MenuRow(keys: keys + [$0.key], item: $0) }
                    }
                }
            }
            let bottom = items.filter { $0.bottom == true }
            if !bottom.isEmpty {
                Block {
                    ForEach(bottom) { MenuRow(keys: keys + [$0.key], item: $0) }
                }
            }
        }
        .scrollContentBackground(.hidden)
        .modifier(ScrollingBackdrop())
        .scrollDismissesKeyboard(.immediately) // a scroll hides the keyboard
        .onAppear { Platform.columnShown() }
        .modifier(Sharing(file: $shared))
        .backButton(keys.count > 1) { _ = menu.path(keys[0]).wrappedValue.popLast() }
        .toolbar {
            // + and x in the navigation bar (< is its own back button).
            ToolbarItemGroup(placement: .columnActions) {
                if let plus {
                    Button { add(plus) } label: { Image(systemName: "plus") }
                }
                if let share { // our card given away: the system's share sheet with the core's file
                    Button {
                        var e: NSError?
                        let path = MenusMenuShare(SayMenu.json(keys + [share.key]), &e)
                        if e == nil, !path.isEmpty { shared = URL(fileURLWithPath: path) }
                    } label: { Image(systemName: "square.and.arrow.up") }
                }
                if let copy { // the device's address copied: a tick for a moment
                    Button { menu.perform(keys + [copy.key], copy) } label: {
                        Image(systemName: menu.flashes[copy.key] == nil ? "doc.on.doc" : "checkmark")
                    }
                }
                if let trash { // −: a trash can, asked once more
                    Button(role: .destructive) { deleting = true } label: { Image(systemName: "trash") }
                        .confirmationDialog(trash.confirm ?? "", isPresented: $deleting, titleVisibility: .hidden) {
                            Button(trash.confirm ?? "", role: .destructive) { menu.perform(keys + [trash.key], trash) }
                        }
                }
                if closes {
                    Button { menu.path(keys[0]).wrappedValue = [] } label: { Image(systemName: "xmark") }
                }
            }
        }
    }

    /// The items cut into blocks where one begins apart.
    private func blocks(_ items: [MenuItem]) -> [[MenuItem]] {
        var out: [[MenuItem]] = []
        for it in items {
            // a picture a block of its own, the rest after it another
            if out.isEmpty || it.apart == true || it.picture == true || out.last?.last?.picture == true {
                out.append([it])
            } else {
                out[out.count - 1].append(it)
            }
        }
        return out
    }

    /// The blocks as the phone shows them: a card's call buttons right
    /// under the person's picture, before the names.
    private func ordered(_ bs: [[MenuItem]]) -> [[MenuItem]] {
        guard bs.first?.first?.picture == true,
              let i = bs.firstIndex(where: { $0.contains { ["phone", "video"].contains($0.icon ?? "") } }), i > 1 else { return bs }
        var out = bs
        out.insert(out.remove(at: i), at: 1)
        return out
    }

    /// + : its column opened (a new one's form), or done.
    private func add(_ item: MenuItem) {
        if item.opens == true && item.leaf != true {
            menu.path(keys[0]).wrappedValue.append(MenuPath(keys: keys + [item.key], title: ""))
        } else {
            menu.perform(keys + [item.key], item)
        }
    }
}

extension MenuColumn {
    /// A column on the way was opened from such an item (camera, whole).
    func wants(_ such: (MenuItem) -> Bool) -> Bool {
        keys.indices.contains { i in
            menu.column(Array(keys[..<i])).first { $0.key == keys[i] }.map(such) == true
        }
    }
}

/// Our video while shown (the camera covered as ghost mode covers it,
/// the choice tried at once; Face shape's as it is), in the shape people are
/// shown in, as large as a card's picture (PictureView): the items under it
/// stay on the screen, an iPad's too. whole (a picture is taken from it): its
/// middle square. No frames yet, or no camera: the snow, as in a call.
struct OwnVideo: View {
    let whole: Bool
    var ratio = CGFloat(CallviewFaceRatio(1)) // kept as it is drawn: another, drawn again
    var round = CallviewFaceRound(-1) // -1: none chosen, the list's own corners
    @StateObject private var video = OwnFrames()

    var body: some View {
        Color.black // as a call's video is shown: the camera's middle
            .aspectRatio(whole ? 1 : ratio, contentMode: .fit)
            .overlay {
                if let img = video.image {
                    Image(decorative: img, scale: 1).resizable().scaledToFill()
                } else {
                    Snow()
                }
            }
            .clipped()
            .clipShape(whole || round < 0 ? AnyShape(RoundedRectangle(cornerRadius: 8)) : AnyShape(FaceClip(round: round)))
            .frame(maxWidth: PictureView.side)
            .frame(maxWidth: .infinity)
            .listRowInsets(EdgeInsets())
            .listRowBackground(Color.clear)
            .onAppear { video.start() }
            .onDisappear { video.stop() }
    }
}

/// Our video's frames (api.WatchOwn), each one as the core gives it.
final class OwnFrames: NSObject, ObservableObject, ApiFramesProtocol {
    @Published var image: CGImage?
    private var watching: ApiWatching?

    func start() { if watching == nil { watching = ApiWatchOwn(self) } }

    func stop() {
        watching?.stop()
        watching = nil
        image = nil
    }

    func frame(_ width: Int, height: Int, rgba: Data?) {
        guard let rgba, width > 0, height > 0,
              let provider = CGDataProvider(data: rgba as CFData),
              let img = CGImage(width: width, height: height, bitsPerComponent: 8, bitsPerPixel: 32,
                                bytesPerRow: width * 4, space: CGColorSpaceCreateDeviceRGB(),
                                bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
                                provider: provider, decode: nil, shouldInterpolate: true, intent: .defaultIntent)
        else { return }
        DispatchQueue.main.async { if self.watching != nil { self.image = img } }
    }
}

/// An item of a column.
struct MenuRow: View {
    let keys: [String]
    let item: MenuItem
    @ObservedObject var menu = SayMenu.shared
    @State private var asking = false

    var body: some View {
        Group {
            if item.picture == true, let a = item.avatar {
                Button { // the person's picture: it opens its column (choose another, take one, delete)
                    menu.path(keys[0]).wrappedValue.append(MenuPath(keys: keys, title: item.text ?? ""))
                } label: { PictureView(avatar: a) }
                .buttonStyle(.plain)
            } else if let f = item.field, f.choose != nil {
                ChooseRow(keys: keys, field: f)
            } else if let f = item.field, let max = f.max, max > 0 {
                SlideRow(keys: keys, field: f, max: max)
            } else if let f = item.field {
                MenuField(keys: keys, field: f)
            } else if item.opens == true && item.leaf != true {
                Button { // opens its column: no chevron on the row
                    menu.path(keys[0]).wrappedValue.append(MenuPath(keys: keys, title: item.text ?? ""))
                } label: { label }
                .buttonStyle(.plain)
            } else if item.opens == true {
                Button { menu.enter(keys) } label: { label }.rowButton()
            } else if item.does == true {
                Button {
                    if item.danger == true { asking = true } else { menu.perform(keys, item) }
                    if item.hovers == true { // no pointer here: the tap is the hover (a sample heard)
                        var e: NSError?
                        _ = MenusMenuHover(SayMenu.json(keys), &e)
                    }
                } label: { label }
                .rowButton()
                .confirmationDialog(item.confirm ?? item.text ?? "", isPresented: $asking, titleVisibility: .visible) {
                    Button(item.confirm ?? item.text ?? "", role: .destructive) { menu.perform(keys, item) }
                }
            } else {
                label
            }
        }
        .disabled(item.off == true)
        // blinking: red; the person's picture: no row behind it, on the list's own backdrop
        .rowBehind(blinks: menu.blinking == item.key, clear: item.picture == true)
    }

    private var label: some View {
        HStack(spacing: 10) {
            if item.online == true || item.offline == true || item.asking == true || item.here == true { // being asked, this device: grey
                Circle().fill(item.online == true ? Color.green : item.offline == true ? Color.red : Color.secondary)
                    .frame(width: 8, height: 8)
            }
            Text(menu.flashes[item.key] ?? item.text ?? "")
                .foregroundStyle(item.danger == true ? Color.red : Color.primary)
            Spacer()
            if let a = item.avatar { AvatarView(avatar: a) } // at the right
            if item.icon == "copy" { // it copies
                Image(systemName: "doc.on.doc").foregroundStyle(Color.secondary)
            }
            if item.tick == true || item.state == "on" || item.act == "save" { // a choice made, a switch on
                Image(systemName: "checkmark").foregroundStyle(Color.accentColor)
            }
        }
        .contentShape(Rectangle())
    }
}

/// A slider: its name, the number, the system's slider under them; each step
/// given to the core as it moves.
struct SlideRow: View {
    let keys: [String]
    let field: MenuItem.Field
    let max: Int
    @State private var value = 0.0
    @State private var sent = ""
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(field.placeholder ?? "")
                Spacer()
                Text("\(Int(value))\(field.suffix ?? "")").monospacedDigit().foregroundStyle(.secondary)
            }
            Slider(value: $value, in: 0...Double(max), step: Double(Swift.max(1, field.step ?? 1)))
        }
        .onAppear { sent = field.value; value = Double(field.value) ?? 0 }
        .onChange(of: value) { v in
            let t = String(Int(v))
            guard t != sent else { return }
            sent = t
            menu.set(keys, t)
        }
    }
}

/// The shape people are shown in (Settings → Face shape): a picture's corners,
/// round of 100 round (half its shorter side).
struct FaceClip: Shape {
    let round: Int

    func path(in r: CGRect) -> Path {
        let radius = min(r.width, r.height) / 2 * CGFloat(round) / 100
        return Path(roundedRect: r, cornerRadius: radius)
    }
}

/// A field: its value edited; Return gives it to the core.
struct MenuField: View {
    let keys: [String]
    let field: MenuItem.Field
    @State private var text = ""
    @FocusState private var focused: Bool
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        NamedField(name: field.placeholder ?? "", text: $text)
            .plainTyping()
            .focused($focused)
            .onAppear { text = field.value }
            .onSubmit {
                menu.set(keys, text)
                if field.submit == true { text = "" }
            }
            .onChange(of: text) { t in
                guard field.submit != true && t != field.value else { return }
                if field.live == true && !t.isEmpty { menu.set(keys, t) } else { menu.typing(keys, t) }
            }
            .onChange(of: focused) { on in if !on { keep() } } // left: what was typed kept
            .onDisappear { keep() }
    }

    /// What was typed given to the core as the field is left (a field that
    /// does something with it, an address called, only on Return).
    private func keep() {
        if field.submit != true && text != field.value {
            menu.set(keys, text)
        }
    }
}

/// The first column as tabs at the bottom: each its own navigation, the
/// columns opened from it; a field (an address to call) a tab of its own.
struct MenuTabs: View {
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        let _ = menu.version
        let tabs = menu.column([]).filter { $0.opens == true || $0.field != nil }
        Tabs(items: tabs.map { .init(id: $0.key, title: title($0), icon: icon($0.key)) },
             chosen: Binding(get: { menu.tab.isEmpty ? first(tabs) : menu.tab }, set: { menu.tab = $0 })) { key in
            if let it = tabs.first(where: { $0.key == key }) { MenuTab(item: it, title: title(it)) }
        }
        .onAppear { menu.chose(menu.tab.isEmpty ? first(tabs) : menu.tab) }
        .onChange(of: menu.tab) { menu.chose($0) }
        // The core's menu up after the tabs appeared (it starts aside): the
        // first tab entered then (its Enter: the system's contacts asked for).
        .onChange(of: first(tabs)) { key in
            if menu.tab.isEmpty { menu.chose(key) }
        }
    }

    private func first(_ tabs: [MenuItem]) -> String {
        (tabs.first { $0.start == true } ?? tabs.first)?.key ?? ""
    }

    private func title(_ it: MenuItem) -> String { it.short ?? it.text ?? it.field?.placeholder ?? it.key }

    /// A tab's icon by its item's key (the core's): one for any other.
    private func icon(_ key: String) -> String {
        switch key {
        case "contacts": return "person.2"
        case "dial": return "phone"
        case "settings": return "gearshape"
        default: return "ellipsis.circle"
        }
    }
}

/// A tab: its item's column (or its field), the columns opened from it.
struct MenuTab: View {
    let item: MenuItem
    let title: String // the tab's word
    @ObservedObject var menu = SayMenu.shared
    @ObservedObject var core = Core.shared

    var body: some View {
        NavigationStack(path: menu.path(item.key)) {
            Group {
                if let f = item.field {
                    DialTab(field: f)
                } else {
                    MenuColumn(keys: [item.key])
                }
            }
            .navigationTitle(Platform.tabTitle(item.text ?? item.field?.placeholder ?? "", tab: title))
            .smallTitle() // no large ones
            .navigationDestination(for: MenuPath.self) { p in
                MenuColumn(keys: p.keys).navigationTitle(p.title).smallTitle()
            }
        }
    }
}

/// The menu at rest: its columns (a call being dialled: CallScreen).
struct MenuScreen: View {
    var body: some View {
        MenuTabs() // the first column's items as tabs at the bottom
    }
}

/// A card's picture: the core gives it as the card has it, here it is cut to
/// its middle, width x height pixels; made once for its tag and size.
enum CardPhoto {
    private final class Kept { let image: CGImage; init(_ i: CGImage) { image = i } }
    private static let kept = NSCache<NSString, Kept>()

    static func of(_ a: MenuItem.Avatar, width: CGFloat, height: CGFloat) -> CGImage? {
        let w = Int(width.rounded()), h = Int(height.rounded())
        guard let tag = a.tag, !tag.isEmpty, w > 0, h > 0 else { return nil }
        let key = "\(a.uid)/\(tag)/\(w)x\(h)" as NSString
        if let k = kept.object(forKey: key) { return k.image }
        guard let data = ApiPhoto(a.uid, tag), let source = CGImageSourceCreateWithData(data as CFData, nil), let card = upright(source),
              let c = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: 0, space: CGColorSpaceCreateDeviceRGB(),
                                bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return nil }
        let k = max(CGFloat(w) / CGFloat(card.width), CGFloat(h) / CGFloat(card.height))
        let cw = CGFloat(card.width) * k, ch = CGFloat(card.height) * k
        c.interpolationQuality = .high
        c.draw(card, in: CGRect(x: (CGFloat(w) - cw) / 2, y: (CGFloat(h) - ch) / 2, width: cw, height: ch))
        guard let image = c.makeImage() else { return nil }
        kept.setObject(Kept(image), forKey: key)
        return image
    }

    /// A picture's pixels turned as its camera was held.
    static func upright(_ source: CGImageSource) -> CGImage? {
        CGImageSourceCreateThumbnailAtIndex(source, 0, [
            kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 1 << 14,
        ] as CFDictionary)
    }
}

/// A person's picture in a row, in the shape people are shown in (its own: a
/// circle, as the phone's contacts), a gap above and below: their card's,
/// else their initials on grey.
struct AvatarView: View {
    let avatar: MenuItem.Avatar
    var ratio = CGFloat(CallviewFaceRatio(1)) // kept as it is drawn: another, drawn again
    var round = CallviewFaceRound(100)
    static let side: CGFloat = 42 // drawn; the row takes it as `room` tall, as before
    private var width: CGFloat { Self.side }
    private var height: CGFloat { Self.side / ratio }
    static let room: CGFloat = 34

    var body: some View {
        Group {
            if let image = photo {
                Image(decorative: image, scale: 1).resizable()
            } else {
                Rectangle().fill(Color.grey3)
                    .overlay(Text(avatar.initials ?? "").font(.system(size: 14, weight: .semibold)).foregroundStyle(.white))
            }
        }
        .frame(width: width, height: height)
        .clipShape(FaceClip(round: round))
        .padding(.vertical, (Self.room - height) / 2) // larger, the row's height kept: into its margins
    }

    private var photo: CGImage? { CardPhoto.of(avatar, width: width * Platform.scale, height: height * Platform.scale) }
}

/// A person's picture as a row of its own, as wide as the list (less a
/// margin), in the shape people are shown in (its own: a circle): their
/// card's, else their initials on grey.
struct PictureView: View {
    let avatar: MenuItem.Avatar
    var ratio = CGFloat(CallviewFaceRatio(1))
    var round = CallviewFaceRound(100)
    static let side: CGFloat = 240 // the most it takes: about the width of a phone held upright over φ
    static let px: CGFloat = 720 // its width at 3x

    var body: some View {
        Group {
            if let image = photo {
                Image(decorative: image, scale: 1).resizable().scaledToFill()
            } else {
                GeometryReader { g in
                    Rectangle().fill(Color.grey3)
                        .overlay(Text(avatar.initials ?? "").font(.system(size: g.size.height * 0.35, weight: .semibold)).foregroundStyle(.white))
                }
            }
        }
        .aspectRatio(ratio, contentMode: .fit)
        .clipShape(FaceClip(round: round))
        .frame(maxWidth: Self.side) // not the list's width: a phone on its side has a wide one
        .padding(.horizontal, 24)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity)
        .contentShape(Rectangle())
    }

    private var photo: CGImage? { CardPhoto.of(avatar, width: Self.px, height: Self.px / ratio) }
}

/// A picture asked for (asked): Photos or Files, the one chosen as a JPEG
/// of its own given to done (nil: none chosen).
struct ChooseImage: ViewModifier {
    @Binding var asked: Bool
    let done: (String?) -> Void
    @State private var photo: PhotosPickerItem?
    @State private var pickPhoto = false
    @State private var pickFile = false

    func body(content: Content) -> some View {
        content
            .confirmationDialog("", isPresented: $asked) {
                Button(CallviewAttachPhoto()) { pickPhoto = true }
                Button(CallviewAttachFile()) { pickFile = true }
            }
            .photosPicker(isPresented: $pickPhoto, selection: $photo, matching: .images)
            .onChange(of: photo) { item in
                guard let item else { return }
                photo = nil
                Task { done(await Attachment.copy(item).flatMap(Attachment.jpeg)?.path) }
            }
            .fileImporter(isPresented: $pickFile, allowedContentTypes: [.image]) { result in
                if case .success(let url) = result { done(Attachment.copy(url).flatMap(Attachment.jpeg)?.path) } else { done(nil) }
            }
    }
}

/// A file chosen for an item (a field whose value is a path: a person's
/// picture): a tap asks Photos or Files, the picture chosen goes to the
/// core as a JPEG of its own.
struct ChooseRow: View {
    let keys: [String]
    let field: MenuItem.Field
    @ObservedObject var menu = SayMenu.shared
    @State private var asked = false

    var body: some View {
        Button { asked = true } label: {
            Text(field.placeholder ?? "").foregroundStyle(Color.primary).frame(maxWidth: .infinity, alignment: .leading)
        }
        .rowButton()
        .modifier(ChooseImage(asked: $asked) { path in if let path { menu.set(keys, path) } })
    }
}

/// A way to call as a round button with its icon alone, as the call
/// buttons of a contact's card in iOS; grey where there is no one to call.
struct CallButton: View {
    let keys: [String]
    let item: MenuItem
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        RoundCall(icon: item.icon ?? "phone", off: item.off == true, label: item.text ?? "") { menu.perform(keys, item) }
    }
}

/// A round call button: a handset ("phone": a voice call) or a video camera
/// ("video": a video call).
struct RoundCall: View {
    let icon: String
    let off: Bool
    let label: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: icon == "video" ? "video.fill" : "phone.fill")
                .font(.system(size: 22, weight: .medium))
                .frame(width: 56, height: 56)
                .foregroundStyle(off ? Color.secondary : Color.white)
                .background(Circle().fill(off ? Color.grey5 : Color.grey4))
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(.plain)
        .disabled(off)
        .accessibilityLabel(label)
    }
}

/// Ghost mode's switch as a round button beside the calls: the call
/// screen's eye, lit (white, the icon dark) while on.
struct RoundGhost: View {
    let on: Bool
    let off: Bool
    let label: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: "eye.trianglebadge.exclamationmark.fill")
                .font(.system(size: 22, weight: .medium))
                .frame(width: 56, height: 56)
                .foregroundStyle(off ? Color.secondary : on ? Color.black : Color.white)
                .background(Circle().fill(off ? Color.grey5 : on ? Color.white : Color.grey4))
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(.plain)
        .disabled(off)
        .accessibilityLabel(label)
        .accessibilityValue(on ? "1" : "0")
    }
}

/// The tab of an address to call: the field, and under it a voice call to
/// it and a video call and ghost mode's switch, round buttons; not an
/// address, the field blinks.
struct DialTab: View {
    let field: MenuItem.Field
    @ObservedObject private var menu = SayMenu.shared
    @State private var text = ""
    @State private var bad = false
    @State private var inGhost = false

    var body: some View {
        ColumnList {
            Block {
                TextField(field.placeholder ?? "", text: $text)
                    .addressTyping()
                    .submitLabel(.go)
                    .onSubmit { call(ApiWayVideo) }
                    .onAppear { take(menu.dialed) }
                    .onChange(of: menu.dialed) { take($0) }
                    .rowBehind(blinks: bad, clear: false)
            }
            Bare {
                HStack(spacing: 12) {
                    RoundCall(icon: "phone", off: text.isEmpty, label: "") { call(ApiWayVoice) }
                    RoundCall(icon: "video", off: text.isEmpty, label: "") { call(ApiWayVideo) }
                    RoundGhost(on: inGhost, off: false, label: MenusGhostMode()) { inGhost.toggle() }
                }
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets())
            }
        }
        .scrollContentBackground(.hidden)
        .modifier(ScrollingBackdrop())
        .scrollDismissesKeyboard(.immediately)
    }

    /// The address a say: link gave: in the field, ready to call.
    private func take(_ addr: String) {
        guard !addr.isEmpty else { return }
        text = addr
        menu.dialed = ""
    }

    private func call(_ way: Int) {
        var e: NSError?
        if !ApiCallAddress(text.trimmingCharacters(in: .whitespaces), way, inGhost, &e) {
            bad = true
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { bad = false }
        }
    }
}

/// A list's backdrop moving with it, as Messages' sidebar's: how far it is
/// scrolled the system tells from iOS 18 (before, the backdrop stays).
struct ScrollingBackdrop: ViewModifier {
    @State private var offset: CGFloat = 0

    func body(content: Content) -> some View {
        if #available(iOS 18, macOS 15, *) {
            content
                .onScrollGeometryChange(for: CGFloat.self) { $0.contentOffset.y + $0.contentInsets.top } action: { _, y in
                    offset = y
                }
                .background(Backdrop(offset: offset))
        } else {
            content.background(Backdrop(offset: 0))
        }
    }
}

/// The menus' backdrop: Messages' sidebar's guilloché on the system's own
/// background of lists, scrolled by offset. Drawn once, a step taller than
/// the view, and only shifted: the waves repeat every step.
struct Backdrop: View {
    var offset: CGFloat = 0

    var body: some View {
        let period = BackdropWaves.step
        let phase = (offset.truncatingRemainder(dividingBy: period) + period).truncatingRemainder(dividingBy: period)
        GeometryReader { geometry in
            BackdropWaves()
                .frame(width: geometry.size.width, height: geometry.size.height + period)
                .offset(y: -phase)
        }
        .ignoresSafeArea() // under the bars too, cut there
        .clipped()
        .background(Color.behindLists.ignoresSafeArea())
        .allowsHitTesting(false)
    }
}

/// Guilloché, as on banknotes: two sets of thin horizontal waves in
/// opposite phase, the second half a step lower, so that they weave into a
/// net of scales (Messages' WavePattern; lines of the text's colour).
private struct BackdropWaves: View {
    @Environment(\.displayScale) private var displayScale
    /// Distance between the waves of one set.
    static let step: CGFloat = 8
    private static let amplitude: CGFloat = 5
    private static let wavelength: CGFloat = 80

    /// The middle line of wave line of set 0 or 1 (the second half a step lower).
    static func base(set: Int, line: Int) -> CGFloat {
        CGFloat(line) * step + CGFloat(set) * step / 2
    }

    /// How far a set's wave swings off its middle line at x; the sets in opposite phase.
    static func wave(set: Int, x: CGFloat) -> CGFloat {
        amplitude * sin(2 * .pi * x / wavelength + CGFloat(set) * .pi)
    }

    var body: some View {
        Canvas { context, size in
            var waves = Path()
            for set in 0...1 {
                for line in -1...Int(size.height / Self.step) + 1 {
                    let base = Self.base(set: set, line: line)
                    waves.move(to: CGPoint(x: 0, y: base + Self.wave(set: set, x: 0)))
                    var x: CGFloat = 0
                    while x < size.width {
                        x = min(x + 2, size.width)
                        waves.addLine(to: CGPoint(x: x, y: base + Self.wave(set: set, x: x)))
                    }
                }
            }
            // One device pixel.
            context.stroke(waves, with: .color(.primary.opacity(0.065)), lineWidth: 1 / displayScale)
        }
    }
}

extension URL: Identifiable { public var id: String { absoluteString } }

