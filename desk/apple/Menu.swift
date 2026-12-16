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
        var choose: String? // the value a file's path of a kind ("image", "folder"), chosen, not typed
        var card: Bool? // a line of a person's card: words until its edit button is pressed
        var need: String? // a group of fields of a form one of which must be filled for it to make something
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
    var share: Bool?   // a file or a link for the system's sharing (MenusMenuShare): our card, an invitation
    var danger: Bool?
    var confirm: String?
    var off: Bool?
    var back: Bool?
    var close: Bool?
    var start: Bool? // chosen when its column opens: the first tab
    var apart: Bool? // a block of its own begins with it (a section)
    var view: String? // on a person's card: "read" shown only while it is read, "edit" only while edited
    var camera: Bool? // its column shows our video (ghost mode's Appearance, Face shape)
    var whole: Bool?  // with camera: a picture is taken from it, its middle square kept
    var field: Field?
    var name: String?    // its name alone, where text tells what is chosen after it
    var enters: Bool?    // entered as its column, or its section in place, is shown (the diagnostics checked)
    var inline: String?  // its column shown in its place: "choice" (a picker), "section" (its rows under its name), "menu" (what it does, at its …)
    var items: [MenuItem]? // that column's items
    var more: [MenuItem]?  // a choice's: what its column does besides (Записать), as buttons beside it
    var id: String { key }

}

/// The menu: the core's events, the columns pushed, what is flashed.
final class SayMenu: NSObject, ObservableObject, MenusMenuEventsProtocol, MenusClipboardProtocol {
    static let shared = SayMenu()
    #if os(macOS)
    @Published private(set) var resume: MenuEdit?
    private var editMonitor: Any?
    // Two copies of a row can coexist during a navigation animation.
    // The departing one must never commit the arriving one's draft.
    // Retain the draft until the user takes over, even after focus settles.
    func restoreEdit(_ edit: MenuEdit) {
        finishRestore()
        resume = edit
        editMonitor = NSEvent.addLocalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown, .keyDown]) { [weak self] event in
            if let self, let window = SayWindow.shared.window, event.window === window {
                // AppKit may have kept the same responder across the switch,
                // so there need not have been a new focusChanged callback.
                if self.handedOff == edit.keys { self.handedOff = nil }
                self.finishRestore()
            }
            return event
        }
    }

    private func finishRestore() {
        if let monitor = editMonitor {
            NSEvent.removeMonitor(monitor)
            editMonitor = nil
        }
        if resume != nil { resume = nil }
    }
    // Handing off a draft is not leaving its field. A hidden SwiftUI
    // row can lose focus or disappear long after the switch.
    private var activeField: [String]?
    private var handedOff: [String]?
    func handOffEdits() {
        if let keys = resume?.keys ?? activeField {
            handedOff = keys
            typed[keys] = nil
        }
        finishRestore()
    }

    func canKeep(_ keys: [String]) -> Bool {
        resume?.keys != keys && handedOff != keys
    }

    func focusChanged(_ keys: [String], active: Bool) {
        if active {
            activeField = keys
            if handedOff == keys { handedOff = nil }
        } else if activeField == keys {
            activeField = nil
        }
    }
    #endif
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
        // on top: a tab's first column, or a Mac's part at the right (SidebarTab), with nothing
        // opened over them; else the column opened last
        let over = paths[keys[0]] ?? []
        let top = over.isEmpty ? keys.count <= 2 : over.last?.keys == keys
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

    /// What the item at keys gives the system's sharing: a link (an
    /// invitation, a say: link: as text, not a URL, which would escape its
    /// Braille) or the core's file (a path); nil: nothing now.
    static func shared(_ keys: [String]) -> Shared? {
        var e: NSError?
        let s = MenusMenuShare(json(keys), &e)
        if e != nil || s.isEmpty { return nil }
        return Shared(item: s.hasPrefix("/") ? URL(fileURLWithPath: s) as NSURL : s as NSString)
    }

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
    @Published private var typed: [[String]: String] = [:] // heard: a form's ✓ follows what is typed

    func typing(_ keys: [String], _ text: String) { typed[keys] = text }

    /// A form not filled about to be left: what leaving does, asked first
    /// (MenuScreen's question); nil: none asked.
    @Published var leaving: (() -> Void)?

    /// The column at keys is a form (fields of groups to fill, not a
    /// person's card: its lines are written as they are left); filled: each
    /// group has one; begun: something is typed in it.
    func form(_ keys: [String]) -> (form: Bool, filled: Bool, begun: Bool) {
        let items = column(keys)
        guard items.contains(where: { $0.field?.need != nil }), !items.contains(where: { $0.field?.card == true }) else { return (false, true, false) }
        var groups: [String: Bool] = [:]
        var begun = false
        for it in items {
            guard let f = it.field else { continue }
            let v = (typed[keys + [it.key]] ?? f.value).trimmingCharacters(in: .whitespaces)
            if let g = f.need { groups[g] = (groups[g] ?? false) || !v.isEmpty }
            if (f.max ?? 0) == 0 && !v.isEmpty { begun = true }
        }
        return (true, !groups.values.contains(false), begun)
    }

    /// Leaves the column at keys by go: a form not filled with something
    /// typed in it asked about first, left only if given up.
    func leave(_ keys: [String], _ go: @escaping () -> Void) {
        let f = form(keys)
        if f.form && !f.filled && f.begun { leaving = go } else { go() }
    }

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
        try? listener?.shown(Self.json(new.last?.keys ?? partKeys(key)))
    }

    /// The part of a tab of parts (a Mac's settings, SidebarTab) shown at the
    /// right, by the tab's key: chosen here, by a click or the core's way
    /// (Navigate), not by the view, which may be off the window meanwhile
    /// (the looks switching).
    @Published private var parts: [String: String] = [:]
    /// A tab whose part is shown over its parts: a phone's one column (a
    /// Mac's and a tablet's show both).
    @Published var opened: [String: Bool] = [:]
    /// The tabs of parts show one column (a phone): the part or the parts.
    @Published var oneColumn = true // until measured: begun narrow is no narrowing
    #if os(macOS)
    /// No room for the tabs in the window's bar (one column, or the part at
    /// the right narrow): at the bottom, over what is shown.
    @Published var tabsBelow = false
    #endif

    func part(of tab: String) -> String? { parts[tab] }

    /// A tab's column shown when nothing is opened over it: its part's
    /// (a Mac's settings), else its own.
    private func partKeys(_ tab: String) -> [String] {
        if let p = parts[tab] { return [tab, p] }
        return [tab]
    }

    /// A part chosen at the left of a tab of parts: the one before left,
    /// this one entered (its column shown, as one opened), the core told.
    func part(_ tab: String, _ key: String) {
        guard parts[tab] != key else { return }
        var e: NSError?
        if let old = parts[tab] { _ = MenusMenuLeave(Self.json([tab, old]), &e) }
        parts[tab] = key
        enter([tab, key])
        try? listener?.shown(Self.json(paths[tab]?.last?.keys ?? [tab, key]))
    }

    /// A tab chosen: its item entered (the system's contacts asked for),
    /// its top column shown; the others' columns stay open, as left.
    func chose(_ key: String) {
        guard !key.isEmpty else { return }
        enter([key])
        try? listener?.shown(Self.json(paths[key]?.last?.keys ?? partKeys(key)))
    }

    /// The column the native lists show (its path), for Say's window to go
    /// on from: a phone's one column with nothing opened over the tab, the
    /// tab's own (its parts).
    func at() -> String {
        guard !tab.isEmpty else { return "[]" }
        let seen = opened[tab] == true || !oneColumn
        return Self.json(paths[tab]?.last?.keys ?? (seen ? partKeys(tab) : [tab]))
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
    /// tab, its field ready to call (Say's own look too: the core's field);
    /// the card among the new ones, to confirm.
    func open(_ url: URL) {
        var e: NSError?
        if url.isFileURL {
            let scoped = url.startAccessingSecurityScopedResource() // a file opened in place (Files)
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            _ = MenusOpenCard(url.path, &e)
            return
        }
        let addr = MenusOpenURL(url.absoluteString, &e) // an address not in the book: the Call tab's field
        guard e == nil, !addr.isEmpty, !Platform.classic else { return }
        dialed = addr
        tab = "call" // the Call tab, its address to call shown
        part("call", "dial")
        opened["call"] = true
    }

    func navigate(_ path: String?) {
        guard let data = path?.data(using: .utf8),
              let keys = try? JSONDecoder().decode([String].self, from: data) else { return }
        onMain {
            guard let tab = keys.first else { return } // the first column: the tab as it is
            #if os(macOS)
            if let edit = self.resume, !edit.keys.dropLast().elementsEqual(keys) { self.finishRestore() }
            #endif
            var paths: [MenuPath] = []
            for i in keys.indices.dropFirst() {
                let parent = Array(keys[..<i])
                let it = self.column(parent).first { $0.key == keys[i] }
                if it?.inline != nil, i > 1 { break } // shown in its column's place (a choice, a section): that column is the place
                paths.append(MenuPath(keys: Array(keys[...i]), title: it?.text ?? keys[i]))
            }
            // A Mac's tab of parts: the part is its right side, opened by its key.
            var part: String?
            if Platform.sidebar, keys.count >= 2, self.column([tab]).contains(where: { $0.key == keys[1] }) {
                part = keys[1]
                paths.removeFirst() // its own column is the right side: no page of it over it
            }
            self.moving = true
            self.tab = tab
            self.path(tab).wrappedValue = paths
            self.moving = false
            if let part {
                self.part(tab, part)
                self.opened[tab] = true
            }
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
    @State private var editing = false // a person's card: its fields typed in
    @State private var shared: Shared? // the file or link being shared (the share sheet open)

    var body: some View {
        let _ = menu.version // asked again when the core's menu changed
        let all = menu.shown(keys)
        let plus = all.first { $0.act == "add" }
        // On a Mac x is there only where it goes further than <: past two columns or more.
        let closes = (Platform.sidebar ? (menu.paths[keys[0]]?.count ?? 0) > 1 : keys.count > 1) && all.contains { $0.close == true }
        let trash = all.first { $0.act == "delete" }
        let share = all.first { $0.act == "share" } // our card given away (rows that share stay rows)
        let copy = all.first { $0.act == "copy" }
        let form = menu.form(keys)
        // A card's lines shown only while it is read, or only while edited.
        let card = all.contains { $0.field?.card == true }
        let items = all.filter { $0.back != true && $0.close != true && $0.key != plus?.key && $0.key != trash?.key && $0.key != copy?.key && $0.key != share?.key && (!card || $0.view != (editing ? "read" : "edit")) }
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
                } else if ChooseOpenRow.fits(block) { // each chosen, each opened (the voices): a menu, the chosen one opened by its button
                    Block {
                        ChooseOpenRow(keys: keys, title: parentName ?? "", items: block)
                            .rowBehind(blinks: false, clear: false)
                    }
                } else if block.count == 1, block[0].inline == "section" { // its column here: under its name, and those in place in it after
                    SectionBlocks(keys: keys, item: block[0])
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
        .environment(\.cardEdited, editing)
        .onChange(of: keys) { path in
            #if os(macOS)
            editing = menu.resume?.keys.dropLast().elementsEqual(path) == true
            #else
            editing = false
            #endif
        }
        #if os(macOS)
        .onAppear { if menu.resume?.keys.dropLast().elementsEqual(keys) == true { editing = true } }
        .onChange(of: menu.resume) { edit in
            if edit?.keys.dropLast().elementsEqual(keys) == true { editing = true }
        }
        #endif
        .onAppear { Platform.columnShown() }
        .modifier(Sharing(file: $shared))
        // A sidebar selection is the root. The add form is pushed even at depth two.
        .backButton(Platform.sidebar ? menu.paths[keys[0]]?.last?.keys == keys : keys.count > 1, own: form.form) { // a form's: asked before what is typed is lost
            menu.leave(keys) { _ = menu.path(keys[0]).wrappedValue.popLast() }
        }
        .toolbar {
            // + and x in the navigation bar (< is its own back button).
            ToolbarItemGroup(placement: .columnActions) {
                if form.form { // a form: ✓ makes it, once filled as it must be
                    Button { _ = menu.path(keys[0]).wrappedValue.popLast() } label: { Image(systemName: "checkmark") }
                        .disabled(!form.filled)
                }
                if let plus {
                    Button { add(plus) } label: { Image(systemName: "plus") }
                }
                if all.contains(where: { $0.field?.card == true }) { // a person's card: one ✎ for all its fields
                    Button { editing.toggle() } label: { Image(systemName: editing ? "checkmark" : "pencil") }
                }
                if let share { // our card given away: the system's share sheet with the core's file
                    Button { shared = SayMenu.shared(keys + [share.key]) } label: { Image(systemName: "square.and.arrow.up") }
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
                    Button { menu.leave(keys) { menu.path(keys[0]).wrappedValue = [] } } label: { Image(systemName: "xmark") }
                }
            }
        }
    }

    /// The items cut into blocks where one begins apart.
    private func blocks(_ items: [MenuItem]) -> [[MenuItem]] {
        var out: [[MenuItem]] = []
        for it in items {
            // a picture a block of its own, the rest after it another
            if out.isEmpty || it.apart == true || it.picture == true || out.last?.last?.picture == true ||
                it.inline == "section" || out.last?.last?.inline == "section" { // a column in its place: sections of their own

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
    /// The name of the item this column opened from (Голос): a menu of its items under it.
    var parentName: String? {
        guard let last = keys.last else { return nil }
        let it = menu.column(Array(keys.dropLast())).first { $0.key == last }
        return it?.name ?? it?.text
    }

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
                    FillingImage(image: img)
                } else {
                    Snow()
                }
            }
            .clipped()
            .faceShape(round: whole || round < 0 ? nil : round, large: true) // a frame taken whole, or no shape chosen: the list's corners
            .frame(maxWidth: PictureView.side * min(1, whole ? 1 : ratio))
            .frame(height: PictureView.side) // the same whatever its shape: what is under it stays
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
    @State private var shared: Shared? // its link being shared (the share sheet open)

    var body: some View {
        Group {
            if item.picture == true, let a = item.avatar {
                Button { // the person's picture: it opens its column (choose another, take one, delete)
                    menu.path(keys[0]).wrappedValue.append(MenuPath(keys: keys, title: item.text ?? ""))
                } label: { PictureView(avatar: a).padding(.horizontal, 24) }
                .buttonStyle(.plain)
            } else if let f = item.field, f.choose != nil {
                ChooseRow(keys: keys, field: f)
            } else if let f = item.field, let max = f.max, max > 0 {
                SlideRow(keys: keys, field: f, max: max)
            } else if let f = item.field {
                MenuField(keys: keys, field: f, button: f.submit != true && !f.value.isEmpty) // a value: its line and ✎
            } else if item.inline == "choice" {
                ChoiceRow(keys: keys, item: item)
            } else if item.inline == "scale" {
                ScaleRow(keys: keys, item: item)
            } else if item.inline == "menu" {
                ActsRow(keys: keys, item: item, label: label)
            } else if item.state != nil && item.icon == nil {
                SwitchRow(keys: keys, item: item)
            } else if item.icon == "copy" && item.does == true { // its text, and the button sharing it (the core gives it), else copying it
                HStack(spacing: 8) {
                    Text(item.text ?? "").lineLimit(1).truncationMode(.middle).textSelection(.enabled)
                    Spacer(minLength: 8)
                    if item.share == true {
                        RowIconButton(icon: "square.and.arrow.up") { shared = SayMenu.shared(keys) }
                    } else {
                        RowIconButton(icon: menu.flashes[item.key] == nil ? "doc.on.doc" : "checkmark") { menu.perform(keys, item) }
                    }
                }
                .modifier(Sharing(file: $shared))
            } else if item.opens == true && item.leaf != true && item.avatar == nil {
                // a setting opening its column (a voice, Внешность): its name (ticked: the one chosen;
                // a tap on it does it, choosing it), the button opening it
                HStack(spacing: 8) {
                    if hasDot { // a device's: there or not
                        Circle().fill(item.online == true ? Color.green : item.offline == true ? Color.red : Color.secondary)
                            .frame(width: 8, height: 8)
                    }
                    Text(menu.flashes[item.key] ?? item.text ?? "")
                    Spacer(minLength: 8)
                    if item.tick == true {
                        Image(systemName: "checkmark").foregroundStyle(Color.accentColor)
                    }
                    RowIconButton(icon: "ellipsis") {
                        menu.path(keys[0]).wrappedValue.append(MenuPath(keys: keys, title: item.text ?? ""))
                    }
                }
                .contentShape(Rectangle())
                .onTapGesture { if item.does == true { menu.perform(keys, item) } }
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

    /// A person's or a device's dot: online, not there, being asked, this one.
    private var hasDot: Bool { item.online == true || item.offline == true || item.asking == true || item.here == true }

    private var label: some View {
        HStack(spacing: 10) {
            if hasDot { // being asked, this device: grey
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

/// A row's button at its right (edit, copy, choose a folder, open its
/// column): the system's, its icon in a box of one size, so that every such
/// button is as tall and as wide as the others.
struct RowIconButton: View {
    let icon: String
    let action: () -> Void
    var body: some View {
        Button(action: action) {
            Image(systemName: icon).imageScale(.medium).frame(width: 20, height: 18)
        }
        .buttonStyle(.bordered)
    }
}

/// A knob's values in order (Item.inline "scale"): its name, the value
/// chosen, the system's slider over them; each step heard (its hover) and
/// kept (done) as it moves.
struct ScaleRow: View {
    let keys: [String]
    let item: MenuItem
    @State private var at = 0.0
    @State private var sent = -1
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        let values = item.items ?? []
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(item.name ?? item.text ?? "")
                Spacer()
                Text(values.indices.contains(Int(at)) ? values[Int(at)].text ?? "" : "").monospacedDigit().foregroundStyle(.secondary)
            }
            Slider(value: $at, in: 0...Double(max(1, values.count - 1)), step: 1)
        }
        .onAppear {
            sent = values.firstIndex { $0.tick == true } ?? 0
            at = Double(sent)
        }
        .onChange(of: at) { v in
            let i = Int(v)
            guard i != sent, values.indices.contains(i) else { return }
            sent = i
            var e: NSError?
            _ = MenusMenuHover(SayMenu.json(keys + [values[i].key]), &e) // heard as it is
            menu.perform(keys + [values[i].key], values[i])
        }
    }
}

/// Items each chosen (done) and opened (its column: a voice's knobs), one
/// chosen: the system's menu of them under title (heard as each is chosen)
/// and the button opening the one chosen.
struct ChooseOpenRow: View {
    let keys: [String]
    let title: String
    let items: [MenuItem]
    @ObservedObject var menu = SayMenu.shared

    /// Such a block: every item chosen and opened, nothing else, one chosen.
    static func fits(_ block: [MenuItem]) -> Bool {
        block.count > 1 && block.filter { $0.tick == true }.count == 1 && block.allSatisfy {
            $0.opens == true && $0.does == true && $0.leaf != true && $0.field == nil && $0.avatar == nil
                && $0.online != true && $0.offline != true && $0.asking != true && $0.here != true
        }
    }

    var body: some View {
        let chosen = items.first { $0.tick == true }
        HStack(spacing: 8) {
            ChoicesPicker(keys: keys, title: title, choices: items)
            if let c = chosen {
                RowIconButton(icon: "pencil") {
                    menu.path(keys[0]).wrappedValue.append(MenuPath(keys: keys + [c.key], title: c.text ?? ""))
                }
            }
        }
    }
}

/// What an item does (Item.inline "menu": a received card's confirm, add,
/// delete), in the system's menu at its row's …; the row itself does
/// nothing. One that deletes is asked once more.
struct ActsRow<Label: View>: View {
    let keys: [String]
    let item: MenuItem
    let label: Label
    @ObservedObject var menu = SayMenu.shared
    @State private var asking: MenuItem?

    var body: some View {
        HStack(spacing: 8) {
            label
            Menu {
                ForEach(item.items ?? []) { a in
                    Button(role: a.danger == true ? .destructive : nil) {
                        if a.danger == true { asking = a } else { menu.perform(keys + [a.key], a) }
                    } label: { Text(a.text ?? "") }
                    .disabled(a.off == true)
                }
            } label: { Image(systemName: "ellipsis").imageScale(.medium).frame(width: 20, height: 18) }
            .menuStyle(.button).buttonStyle(.bordered).menuIndicator(.hidden).fixedSize()
        }
        .confirmationDialog(asking?.confirm ?? asking?.text ?? "", isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }),
                            titleVisibility: .visible) {
            if let a = asking {
                Button(a.confirm ?? a.text ?? "", role: .destructive) { menu.perform(keys + [a.key], a) }
            }
        }
    }
}

/// One of a column's choices, chosen in its item's place (Item.inline
/// "choice"): the system's menu under the item's name.
struct ChoiceRow: View {
    let keys: [String]
    let item: MenuItem
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        HStack(spacing: 8) {
            ChoicesPicker(keys: keys, title: item.name ?? item.text ?? "", choices: item.items ?? [])
            ForEach(item.more ?? []) { m in // what its column does besides (Записать)
                Button(menu.flashes[m.key] ?? m.text ?? "") { menu.perform(keys + [m.key], m) }.buttonStyle(.bordered)
            }
        }
    }
}

/// Choices of the column at keys: the system's menu at the right of their
/// name, the one ticked chosen; another chosen is done by its path.
struct ChoicesPicker: View {
    let keys: [String]
    let title: String?
    let choices: [MenuItem]
    @ObservedObject var said = SayMenu.shared

    var body: some View {
        HStack {
            if let title { Text(title) }
            Spacer(minLength: 8)
            Picker(title ?? "", selection: Binding(
                get: { choices.first { $0.tick == true }?.key ?? "" },
                set: { k in
                guard let c = choices.first(where: { $0.key == k }), c.tick != true else { return }
                if c.hovers == true { // heard as it is chosen (a voice, a sample)
                    var e: NSError?
                    _ = MenusMenuHover(SayMenu.json(keys + [k]), &e)
                }
                said.perform(keys + [k], c)
            }
            )) {
                ForEach(choices) { Text(said.flashes[$0.key] ?? $0.text ?? "").tag($0.key) }
            }
            .pickerStyle(.menu).labelsHidden().fixedSize()
        }
    }
}

/// The blocks an item in place makes (sections), each under its heading;
/// titled false: the first, its own, without it (the Mac's list beside
/// names it). Entered as its own is shown (the diagnostics checked).
struct SectionBlocks: View {
    let keys: [String]
    let item: MenuItem
    var titled = true
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        ForEach(sections(item, under: keys)) { s in
            HeadedBlock(title: titled || s.id != item.key ? s.title : "") {
                ForEach(s.parts) { p in
                    if let it = p.item {
                        MenuRow(keys: p.keys + [it.key], item: it)
                    } else { // the section's own choice: a menu under its name, at the right
                        ChoicesPicker(keys: p.keys, title: s.name, choices: p.choices)
                            .rowBehind(blinks: false, clear: false) // a row's padding and line, as the rows beside it
                    }
                }
            }
            .onAppear { if s.id == item.key, item.enters == true { menu.enter(keys + [item.key]) } } // checked as it is shown
        }
    }
}

/// A section shown in an item's place: its name, its rows (an item's, or
/// choices: items ticked one after another).
struct InSection: Identifiable {
    struct Part: Identifiable {
        let id: String
        let keys: [String] // the column they are in
        let item: MenuItem?
        let choices: [MenuItem]
    }
    let id: String
    let title: String // its heading ("": none, its switches name themselves)
    let name: String  // its item's name (its own choice's)
    let parts: [Part]
}

/// The sections an item in place makes (Item.inline "section"), its column
/// at keys + its key: its own, its items under its name (those done with a
/// tap one after another, one of them ticked, a choice: a menu under the
/// section's name; an item's choice in place a row of its own, a menu), then
/// one for each of its sections in place. A section of switches alone has
/// no heading: they name themselves.
func sections(_ item: MenuItem, under keys: [String]) -> [InSection] {
    let here = keys + [item.key]
    let name = item.name ?? item.text ?? ""
    var own: [InSection] = [], parts: [InSection.Part] = [], after: [InSection] = [], run: [MenuItem] = []
    func flush() {
        if run.count > 1, run.filter({ $0.tick == true }).count == 1 {
            parts.append(.init(id: "c:" + run[0].key, keys: here, item: nil, choices: run))
        } else {
            parts += run.map { .init(id: $0.key, keys: here, item: $0, choices: []) }
        }
        run = []
    }
    func block() { // the parts so far a block: the first under the name (but switches alone), the rest without
        flush()
        guard !parts.isEmpty else { return }
        let switches = parts.allSatisfy { $0.item?.state != nil }
        own.append(InSection(id: own.isEmpty ? item.key : item.key + ":" + (parts[0].item?.key ?? parts[0].id),
                             title: own.isEmpty && !switches ? name : "", name: name, parts: parts))
        parts = []
    }
    for it in item.items ?? [] {
        if it.apart == true { block() } // set apart: a block of its own
        switch it.inline {
        case "choice": // a row of the section: its name, a menu of its choices
            flush()
            parts.append(.init(id: it.key, keys: here, item: it, choices: []))
        case "section":
            flush()
            after += sections(it, under: here)
        default:
            if it.does == true && it.opens != true && it.field == nil && it.state == nil && it.act == nil && it.danger != true {
                run.append(it) // done with a tap: a choice if one of those after one another is ticked
            } else {
                flush()
                parts.append(.init(id: it.key, keys: here, item: it, choices: []))
            }
        }
    }
    block()
    return own + after
}

/// A switch: the system's toggle (a Mac's check box, a phone's switch),
/// turned by its path.
struct SwitchRow: View {
    let keys: [String]
    let item: MenuItem
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        SwitchLine(title: menu.flashes[item.key] ?? item.text ?? "",
                   on: Binding(get: { item.state == "on" }, set: { _ in menu.perform(keys, item) }))
            .disabled(item.off == true)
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

extension View {
    /// In the face's shape (Settings → Внешность; round: its corners, nil: a
    /// list's own), its edges fading as chosen. large: with its
    /// colours moved apart, the shape's neon and motion too (a picture in a row stays still, with none).
    /// All read here, as the view is built: a modifier's own reading is not
    /// redone while its inputs stay the same.
    func faceShape(round: Int?, large: Bool = false) -> some View {
        let split = large ? CallviewFaceSplit() : 0
        return modifier(FaceShaped(round: round, edge: CallviewFaceEdge(), split: split > 0 ? SplitLights(by: split, lights: SplitLights.now()) : nil, neon: large ? CallviewFaceNeon() : 0,
                            hue: CallviewFaceHue(), motion: large ? CallviewFaceMotion() : 0))
    }
}

struct FaceShaped: ViewModifier {
    let round: Int?
    let edge: String // the shape's edge as the core names it; empty: a plain rectangle's, its corners round
    let split: SplitLights? // its colours moved apart (FillingImage, Initials do it)
    let neon, hue, motion: Int
    private static let began = Date()

    func body(content: Content) -> some View {
        if let round {
            if motion > 0, neon > 0 || !edge.isEmpty {
                TimelineView(.animation(minimumInterval: 1 / 12)) { t in
                    shaped(content, round, at: max(0.001, t.date.timeIntervalSince(Self.began) * Double(motion) / 40))
                }
            } else {
                shaped(content, round, at: 0)
            }
        } else {
            content.clipShape(RoundedRectangle(cornerRadius: 8))
        }
    }

    private func shaped(_ content: Content, _ round: Int, at: Double) -> some View {
        Group {
            if edge.isEmpty {
                coloured(content).clipShape(FaceClip(round: round))
            } else {
                coloured(content).mask(FaceImage(edge: edge, round: round, at: at))
            }
        }
        .overlay {
            if neon > 0 {
                FaceImage(edge: edge, round: round, at: at, neon: neon, hue: hue)
                    .padding(-FaceImage.margin) // it shines outside the picture too
                    .allowsHitTesting(false)
            }
        }
    }

    /// The picture's colours moved apart, before it is cut.
    @ViewBuilder private func coloured(_ content: Content) -> some View {
        if let split { content.environment(\.split, split) } else { content }
    }
}

/// A picture's colours moved apart, by points: its three lights, the one to
/// the left, the one staying, the one to the right, each red, green, blue.
/// In the picture's own pixels, as every other look of Say does it
/// (look.Split): blended by the screen, in its colours, a light is not pure
/// and the three add up to more than the picture.
struct SplitLights: Equatable {
    let by: CGFloat
    let lights: [[CGFloat]]

    static func now() -> [[CGFloat]] {
        (0..<3).map { i in (0..<3).map { CGFloat(CallviewFaceSplitColour(i, $0)) } }
    }

    /// The image, shown filling size, with its colours apart: a little
    /// larger, so that each still reaches its sides.
    func of(_ image: CGImage, filling size: CGSize) -> CGImage {
        let w = CGFloat(image.width), h = CGFloat(image.height)
        let space = image.colorSpace.flatMap { $0.model == .rgb ? $0 : nil } ?? CGColorSpaceCreateDeviceRGB()
        guard size.width > 0, size.height > 0,
              let out = layer(image, space), let one = layer(image, space) else { return image }
        let d = by / max(size.width / w, size.height / h) // points in the image's pixels
        let whole = CGRect(x: 0, y: 0, width: w, height: h)
        for (i, light) in lights.enumerated() {
            guard let colour = CGColor(colorSpace: space, components: light + [1]) else { return image }
            one.setBlendMode(.copy)
            one.draw(image, in: whole.insetBy(dx: -d, dy: -d * h / w).offsetBy(dx: CGFloat(i - 1) * d, dy: 0))
            one.setBlendMode(.multiply)
            one.setFillColor(colour)
            one.fill(whole)
            guard let lit = one.makeImage() else { return image }
            out.setBlendMode(i == 0 ? .copy : .plusLighter)
            out.draw(lit, in: whole)
        }
        return out.makeImage() ?? image
    }

    private func layer(_ image: CGImage, _ space: CGColorSpace) -> CGContext? {
        CGContext(data: nil, width: image.width, height: image.height, bitsPerComponent: 8, bytesPerRow: 0, space: space,
                  bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
    }
}

private struct SplitKey: EnvironmentKey { static let defaultValue: SplitLights? = nil }

extension EnvironmentValues {
    var split: SplitLights? {
        get { self[SplitKey.self] }
        set { self[SplitKey.self] = newValue }
    }
}

/// An image filling its place, its colours apart as the shape it is in says.
struct FillingImage: View {
    let image: CGImage
    var smooth = true
    @Environment(\.split) private var split

    var body: some View {
        if let split {
            GeometryReader { g in
                filling(split.of(image, filling: g.size)).frame(width: g.size.width, height: g.size.height).clipped()
            }
        } else {
            filling(image)
        }
    }

    private func filling(_ image: CGImage) -> some View {
        Image(decorative: image, scale: 1).interpolation(smooth ? .medium : .none).resizable().scaledToFill()
    }
}

/// A person with no picture: their initials (letters high), or with none a
/// figure, white on grey; its colours apart as a picture's.
struct Initials: View {
    let text: String?
    let letters, figure: CGFloat
    @Environment(\.split) private var split
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        if split != nil {
            GeometryReader { g in
                if let image = drawn(g.size) { FillingImage(image: image) } else { plain }
            }
        } else {
            plain
        }
    }

    private var plain: some View {
        Rectangle().fill(Color.grey3)
            .overlay {
                if let text, !text.isEmpty {
                    Text(text).font(.system(size: letters, weight: .semibold))
                } else {
                    Image(systemName: "person.fill").font(.system(size: figure))
                }
            }
            .foregroundStyle(.white)
    }

    @MainActor private func drawn(_ size: CGSize) -> CGImage? {
        guard size.width > 0, size.height > 0 else { return nil }
        let r = ImageRenderer(content: plain.frame(width: size.width, height: size.height).environment(\.colorScheme, scheme))
        r.scale = Platform.scale
        return r.cgImage
    }
}

/// A shape's mask, or its neon outline (neon > 0: margin wider all around),
/// as the core draws it (look.Edge): small, kept while still, and stretched.
struct FaceImage: View {
    let edge: String
    let round: Int
    let at: Double
    var neon = 0
    var hue = 0
    static let margin: CGFloat = 14

    var body: some View {
        GeometryReader { g in
            if let image = image(g.size) {
                Image(decorative: image, scale: 1).resizable().interpolation(.high)
            }
        }
    }

    private final class Kept { let image: CGImage; init(_ i: CGImage) { image = i } }
    private static let kept = NSCache<NSString, Kept>()

    private func image(_ size: CGSize) -> CGImage? {
        guard size.width > 0, size.height > 0 else { return nil }
        let most: CGFloat = at > 0 ? 256 : 720 // pixels along the longer side: in motion each is drawn anew
        let k = min(Platform.scale, most / max(size.width, size.height))
        let w = max(1, Int((size.width * k).rounded())), h = max(1, Int((size.height * k).rounded()))
        let key = "\(edge)|\(w)x\(h)|\(round)|\(neon)|\(hue)" as NSString
        if at == 0, let k = Self.kept.object(forKey: key) { return k.image }
        let bytes = neon > 0 ? CallviewFaceGlow(edge, w, h, Int((Self.margin * k).rounded()), round, hue, neon, at)
            : CallviewFaceMask(edge, w, h, round, at)
        guard let bytes, bytes.count == w * h * 4, let provider = CGDataProvider(data: bytes as CFData),
              let image = CGImage(width: w, height: h, bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: w * 4,
                                  space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
                                  provider: provider, decode: nil, shouldInterpolate: true, intent: .defaultIntent) else { return nil }
        if at == 0 { Self.kept.setObject(Kept(image), forKey: key) }
        return image
    }
}

private struct CardEdited: EnvironmentKey { static let defaultValue = false }
extension EnvironmentValues {
    /// The person's card shown is being edited (MenuColumn's ✎).
    var cardEdited: Bool {
        get { self[CardEdited.self] }
        set { self[CardEdited.self] = newValue }
    }
}

/// A field: its value edited; Return gives it to the core.
struct MenuField: View {
    let keys: [String]
    let field: MenuItem.Field
    var button = false // a line of its value (its placeholder while empty), edited after its button
    @State private var text = ""
    @State private var editing = false
    @FocusState private var focused: Bool
    @Environment(\.cardEdited) private var cardEdited
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        Group {
            if field.card == true { // its card's button, not one of its own
                if cardEdited { input } else { line }
            } else if button && !editing {
                HStack(spacing: 8) {
                    line
                    RowIconButton(icon: "pencil") { text = field.value; editing = true }
                }
            } else {
                input
            }
        }
        #if os(macOS)
        .onAppear { if menu.resume?.keys == keys { editing = true } }
        .onChange(of: menu.resume) { if $0?.keys == keys { editing = true } }
        #endif
    }

    #if os(macOS)
    // SwiftUI can replace the row while presenting a card. Only the
    // mounted input may consume the edit or request the field editor.
    @MainActor private func resume(_ edit: MenuEdit?) async {
        guard let edit, edit.keys == keys else { return }
        text = edit.text
        var stable = 0
        for _ in 0..<30 {
            do { try await Task.sleep(nanoseconds: 40_000_000) } catch { return }
            guard !Task.isCancelled, menu.resume == edit else { return }
            // Reattaching the hosting controller can send the old field
            // editor's value back through the binding. A real key or click
            // clears menu.resume before that input reaches the field.
            if text != edit.text {
                text = edit.text
                stable = 0
                continue
            }
            guard let window = SayWindow.shared.window else { continue }
            if focused, let editor = window.firstResponder as? NSTextView,
               editor.isFieldEditor, editor.string == edit.text {
                let range = NSRange(location: edit.offset, length: 0)
                if editor.selectedRange() != range {
                    editor.setSelectedRange(range)
                    stable = 0
                }
                MenuEdit.report(keys, focused: true, value: text, initial: field.value)
                stable += 1
                if stable >= 6 { break }
                continue
            }
            stable = 0
            // A row that is being replaced can leave FocusState true
            // while AppKit has handed the editor to a different field.
            focused.toggle()
        }
    }
    #endif

    /// Its words (its placeholder while empty).
    private var line: some View {
        HStack(spacing: 0) {
            Text(field.value.isEmpty ? field.placeholder ?? "" : field.value)
                .foregroundStyle(field.value.isEmpty ? Color.secondary : Color.primary)
            Spacer(minLength: 8)
        }
    }

    private var input: some View {
        TextField(field.placeholder ?? "", text: $text) // the system's text field, its placeholder in it while empty
            .plainInput()
            .plainTyping()
            .focused($focused)
            #if os(macOS)
            .onAppear { if menu.resume?.keys != keys { text = field.value } }
            .task(id: menu.resume?.id) { await resume(menu.resume) }
            .onReceive(NotificationCenter.default.publisher(for: NSTextView.didChangeSelectionNotification)) { _ in
                if focused { MenuEdit.report(keys, focused: true, value: text, initial: field.value) }
            }
            .onChange(of: focused) { active in
                menu.focusChanged(keys, active: active)
                MenuEdit.report(keys, focused: active, value: text, initial: field.value)
            }
            .onChange(of: text) { value in
                if focused { MenuEdit.report(keys, focused: true, value: value, initial: field.value) }
            }
            #else
            .onAppear { text = field.value }
            #endif
            .onSubmit {
                menu.set(keys, text)
                if field.submit == true { text = "" }
                editing = false // Return: the line again
            }
            .onChange(of: text) { t in
                guard field.submit != true && t != field.value else { return }
                #if os(macOS)
                if menu.resume?.keys == keys { return }
                #endif
                if field.live == true && !t.isEmpty { menu.set(keys, t) } else { menu.typing(keys, t) }
            }
            .onChange(of: focused) { on in
                if !on {
                    #if os(macOS)
                    guard menu.resume?.keys != keys else { return }
                    #endif
                    keep()
                    editing = false
                }
            } // left: what was typed kept
            .onDisappear { keep() }
            .onAppear {
                #if os(macOS)
                if menu.resume?.keys == keys { return }
                #endif
                if editing { DispatchQueue.main.async { focused = true } }
            }
    }

    /// What was typed given to the core as the field is left (a field that
    /// does something with it, an address called, only on Return).
    private func keep() {
        #if os(macOS)
        guard menu.canKeep(keys) else { return }
        #endif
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
        case "call", "dial": return "phone"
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
        if Platform.sidebar {
            SidebarTab(item: item) // its parts at the left, the one chosen at the right (a phone's one over the other)
        } else {
            stack
        }
    }

    private var stack: some View {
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

/// A tab of parts (the settings) on a Mac: its items at the left, buttons
/// of a list, the one chosen at the right: a section in place its blocks,
/// one opening a column that column (the columns opened from it pushed on
/// the right, the left staying); a choice or a switch alone, its row.
struct SidebarTab: View {
    let item: MenuItem
    @ObservedObject var menu = SayMenu.shared
    @Environment(\.colorScheme) private var scheme // the system's: the right side's, the parts dark whatever it is
    @State private var narrow = SayMenu.shared.oneColumn // under oneColumn: the parts, or the part over them (the last measured until this one is)
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var size
    /// The parts' width beside the part where the system gives no sidebar (a phone on its side): desk/model.SideFirst.
    private static let sideFirst: CGFloat = 220
    #else
    @State private var side: CGFloat = .infinity // the part's width at the right, side by side
    /// The least width of the part at the right with the tabs in the window's bar beside its name.
    private static let tabsAbove: CGFloat = 520
    #endif
    /// The width under which a Mac's window shows one column (desk/model.OneColumn: Windows' and Linux' too).
    static let oneColumn: CGFloat = 600

    var body: some View {
        let _ = menu.version
        let tab = item.key
        let column = item.field != nil ? [item] : Self.parts(menu.column([tab]))
        let plus = column.first { $0.act == "add" }
        let parts = column.filter { $0.act != "add" }
        let at = menu.part(of: tab) ?? (parts.first { $0.start == true } ?? parts.first)?.key
        split(tab) {
            ScrollView { // the parts: buttons on cards, the one chosen in the system's colour
                VStack(spacing: 4) {
                    ForEach(parts) { p in
                        let on = p.key == at && !oneColumn // one column: the list alone, none chosen in it
                        Button {
                            menu.leave(menu.paths[tab]?.last?.keys ?? [tab]) { // a form open over the part asked about first
                                menu.path(tab).wrappedValue = [] // another part: what was opened in the one before closes
                                if item.field == nil { menu.part(tab, p.key) } // a tab that is a field alone: no part
                                menu.opened[tab] = true // a phone: the part over the parts
                            }
                        } label: {
                            PartButton(part: p, on: on)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(12)
            }
            .modifier(ScrollingBackdrop()) // our waves behind the parts
            #if os(iOS)
            .navigationTitle(item.short ?? item.text ?? "") // a phone's parts on a page of their own
            .smallTitle()
            .toolbarColorScheme(.dark, for: .navigationBar) // its bar too: the colour scheme below stops at the bar
            #endif
            .environment(\.threadBehind, false)
            .environment(\.colorScheme, .dark) // the list of parts dark, whatever the system's
            .toolbar {
                if let plus, menu.paths[tab]?.isEmpty ?? true {
                    ToolbarItem(placement: .navigation) {
                        Button {
                            menu.path(tab).wrappedValue = [MenuPath(keys: [tab, plus.key], title: plus.text ?? "")]
                            menu.opened[tab] = true
                        } label: { Image(systemName: "plus").foregroundStyle(.white) } // the parts' bar is dark: the system's would draw it black
                    }
                }
            }
        } detail: {
            NavigationStack(path: menu.path(tab)) {
                Group {
                    if let it = parts.first(where: { $0.key == at }) { part(it, tab) }
                }
                .navigationTitle(parts.first { $0.key == at }.map { $0.name ?? $0.text ?? "" } ?? "")
                .smallTitle()
                .backButton(alone) { menu.opened[tab] = false } // one column: back to the parts
                .navigationDestination(for: MenuPath.self) { p in
                    MenuColumn(keys: p.keys).navigationTitle(p.title).smallTitle()
                }
            }
            // Its own backdrop and colours: in a phone's one column the parts'
            // (dark, their waves) would reach it.
            .environment(\.threadBehind, Platform.threadBehind)
            .environment(\.colorScheme, scheme)
        }
        .onAppear { if let at, item.field == nil { menu.part(tab, at) } } // the part shown first: the core told
        .background(GeometryReader { g in // one column or two by the width, as everywhere
            Color.clear
                .onAppear { measured(g.size.width) }
                .onChange(of: g.size.width) { measured($0) }
        })
    }

    /// The parts and the part chosen side by side; where there is room for
    /// one column (a phone) the part over the parts, its back button the
    /// parts again.
    @ViewBuilder private func split<Parts: View, Part: View>(_ tab: String, @ViewBuilder parts: () -> Parts, @ViewBuilder detail: () -> Part) -> some View {
        #if os(macOS)
        if narrow { // the window's own one column: the system's split has none; the part slides over the parts, as a phone's
            ZStack {
                if menu.opened[tab] == true {
                    detail().transition(.move(edge: .trailing))
                } else {
                    NavigationStack { parts() }.transition(.move(edge: .leading))
                }
            }
            .clipped()
            .animation(.easeInOut(duration: 0.3), value: menu.opened[tab] == true)
        } else {
            NavigationSplitView(columnVisibility: .constant(.all)) { parts().keptSidebar() } detail: {
                detail().background(GeometryReader { g in
                    Color.clear
                        .onAppear { side = g.size.width; tabsPlaced() }
                        .onChange(of: g.size.width) { side = $0; tabsPlaced() }
                })
            }
        }
        #else
        if !narrow, size == .compact { // wide, the system's split still one column (a phone on its side): the parts beside the part
            HStack(spacing: 0) {
                NavigationStack { parts() }.frame(width: Self.sideFirst)
                Divider()
                detail()
            }
        } else if #available(iOS 17, *) {
            NavigationSplitView(columnVisibility: .constant(.all), preferredCompactColumn: Binding(
                get: { menu.opened[tab] == true ? .detail : .sidebar },
                set: { menu.opened[tab] = $0 == .detail })) {
                parts()
            } detail: {
                detail()
            }
            .ignoresSafeArea(.container, edges: .top) // under the status bar too (its columns' bars place themselves), not the tab's white above it
        } else {
            NavigationSplitView(columnVisibility: .constant(.all)) { parts() } detail: { detail() }
                .ignoresSafeArea(.container, edges: .top)
        }
        #endif
    }

    /// One column, a phone's or a narrow Mac's: the parts or the part, never side by side.
    private var oneColumn: Bool { narrow }

    /// One column on a Mac: the part over the parts (back: the parts).
    private var alone: Bool {
        #if os(macOS)
        narrow
        #else
        false // a phone's: the system's back
        #endif
    }

    private func measured(_ width: CGFloat) {
        let one = width < Self.oneColumn
        if one, !menu.oneColumn { menu.opened = [item.key: true] } // narrowed: the tab shown keeps its page, the others show their parts
        if menu.oneColumn != one { menu.oneColumn = one }
        narrow = one
        #if os(macOS)
        tabsPlaced()
        #endif
    }

    #if os(macOS)
    private func tabsPlaced() {
        let below = narrow || side < Self.tabsAbove
        if menu.tabsBelow != below { menu.tabsBelow = below }
    }
    #endif

    /// A tab's column as its parts: without back and close, those at the bottom last.
    private static func parts(_ column: [MenuItem]) -> [MenuItem] {
        let shown: [MenuItem] = column.filter { (it: MenuItem) -> Bool in it.back != true && it.close != true }
        return shown.filter { $0.bottom != true } + shown.filter { $0.bottom == true }
    }

    /// A part at the right.
    @ViewBuilder private func part(_ it: MenuItem, _ tab: String) -> some View {
        if let f = it.field { // the tab's field (an address to call)
            DialTab(field: f)
        } else if it.inline == "section" {
            ColumnList { SectionBlocks(keys: [tab], item: it, titled: false) }.modifier(ScrollingBackdrop())
        } else if it.opens == true {
            MenuColumn(keys: [tab, it.key])
        } else {
            ColumnList { Block { MenuRow(keys: [tab, it.key], item: it) } }.modifier(ScrollingBackdrop())
        }
    }
}

/// A sidebar row: the person's picture, their name, at the right edge whether they are there.
struct PartButton: View {
    let part: MenuItem
    let on: Bool

    private var person: Bool { part.online == true || part.offline == true || part.asking == true || part.here == true }
    private var dot: Color { part.online == true ? .green : part.offline == true ? .red : .secondary }
    private var ink: Color { on ? .white : .primary }
    private var name: String { part.name ?? part.text ?? part.field?.placeholder ?? part.key }

    /// The icon of a part that is not a person, by its key.
    private var icon: String {
        switch part.key {
        case "dial": return "phone"
        case "invite": return "envelope"
        case "me": return "person.crop.circle"
        case "pending": return "person.badge.plus"
        case "contacts": return "person.2"
        case "device": return "laptopcomputer"
        case "interface": return "paintpalette"
        case "look": return "person.crop.square"
        case "voices": return "mic"
        case "diag": return "waveform.path.ecg"
        default: return "folder"
        }
    }

    var body: some View {
        HStack(spacing: 8) {
            if let avatar = part.avatar {
                AvatarView(avatar: avatar, sidebar: true).fixedSize()
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            } else {
                Image(systemName: icon).frame(width: AvatarView.sidebarSide)
            }
            Text(name).lineLimit(1)
            Spacer(minLength: 0)
            if person { // whether they are there, at the right edge
                Circle().fill(dot).frame(width: 9, height: 9).padding(1.5)
            }
        }
        .foregroundStyle(ink)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.leading, 5)
        .padding(.trailing, 12)
        .frame(minHeight: AvatarView.sidebarSide + 8)
        .background(on ? Color.accentColor : Color.clear) // a plate under the one chosen alone
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .contentShape(Rectangle())
    }
}

/// The menu at rest: its columns (a call being dialled: CallScreen).
struct MenuScreen: View {
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        MenuTabs() // the first column's items as tabs at the bottom
            .confirmationDialog(CallviewFormLeave(), isPresented: Binding(get: { menu.leaving != nil }, set: { if !$0 { menu.leaving = nil } }), titleVisibility: .visible) {
                Button(CallviewFormDiscard(), role: .destructive) { // a form not filled left, what is typed lost
                    let go = menu.leaving
                    menu.leaving = nil
                    go?()
                }
                Button(CallviewFormKeep(), role: .cancel) { menu.leaving = nil }
            }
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
        guard let data = MenusPhoto(a.uid, tag), let source = CGImageSourceCreateWithData(data as CFData, nil), let card = upright(source),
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
    var sidebar = false
    static let sidebarSide = Platform.partSide
    private var ratio: CGFloat { CGFloat(CallviewFaceRatio(1)) }
    private var width: CGFloat { sidebar ? Self.sidebarSide : 42 * min(1, ratio) } // in a square of 42
    private var height: CGFloat { sidebar ? Self.sidebarSide : width / ratio }

    var body: some View {
        if sidebar {
            picture
        } else {
            picture.faceShape(round: CallviewFaceRound(100))
                .padding(.vertical, (34 - height) / 2)
        }
    }

    private var picture: some View {
        Group {
            if let image = photo {
                Image(decorative: image, scale: 1).resizable()
            } else {
                Rectangle().fill(Color.grey3)
                    .overlay(Text(avatar.initials ?? "").font(.system(size: 14, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.6).foregroundStyle(.white))
            }
        }
        .frame(width: width, height: height)
    }

    private var photo: CGImage? { CardPhoto.of(avatar, width: width * Platform.scale, height: height * Platform.scale) }
}

/// The portrait on a contact card and while dialling. The camera preview
/// in appearance settings uses the same width.
struct PictureView: View {
    let avatar: MenuItem.Avatar?
    var ratio = CGFloat(CallviewFaceRatio(1))
    var round = CallviewFaceRound(100)
    static let side: CGFloat = 240 // the most it takes: about the width of a phone held upright over φ
    static let px = side * 3

    var body: some View {
        Group {
            if let image = photo {
                FillingImage(image: image)
            } else {
                GeometryReader { g in
                    Initials(text: avatar?.initials, letters: g.size.height * 0.35, figure: g.size.height * 0.45)
                }
            }
        }
        .aspectRatio(ratio, contentMode: .fit)
        .faceShape(round: round, large: true)
        .frame(maxWidth: Self.side * min(1, ratio)) // in a square of side; not the list's width: a phone on its side has a wide one
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity)
        .contentShape(Rectangle())
    }

    private var photo: CGImage? {
        guard let avatar else { return nil }
        return CardPhoto.of(avatar, width: Self.px, height: Self.px / ratio)
    }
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
        Group {
            if field.choose == "folder" { // the folder's path, the system's button choosing another
                HStack(spacing: 8) {
                    Image(systemName: "folder").foregroundStyle(.secondary)
                    Text(field.placeholder ?? "").lineLimit(1).truncationMode(.middle).foregroundStyle(.secondary)
                    Spacer(minLength: 8)
                    RowIconButton(icon: "folder.badge.gearshape") { asked = true }
                }
            } else {
                Button { asked = true } label: {
                    Text(field.placeholder ?? "").foregroundStyle(Color.primary).frame(maxWidth: .infinity, alignment: .leading)
                }
                .rowButton()
            }
        }
        .modifier(ChooseFile(kind: field.choose ?? "", asked: $asked) { path in if let path { menu.set(keys, path) } })
    }
}

/// The system's chooser for a row's kind: a folder's (the system's
/// folders), else a picture's (Photos or Files).
struct ChooseFile: ViewModifier {
    let kind: String
    @Binding var asked: Bool
    let done: (String?) -> Void

    func body(content: Content) -> some View {
        if kind == "folder" {
            content.fileImporter(isPresented: $asked, allowedContentTypes: [.folder]) { result in
                if case .success(let url) = result { done(url.path) } else { done(nil) }
            }
        } else {
            content.modifier(ChooseImage(asked: $asked, done: done))
        }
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
        RoundButton(icon: icon == "video" ? "video.fill" : "phone.fill", look: .plain, size: 56, bare: true, action: action)
            .frame(maxWidth: .infinity)
            .disabled(off)
            .accessibilityLabel(label)
    }
}

/// Ghost mode's switch as a round button beside the calls: the call
/// screen's shield, with its colours reversed while on.
struct RoundGhost: View {
    let on: Bool
    let off: Bool
    let label: String
    let action: () -> Void

    var body: some View {
        RoundButton(icon: "shield.lefthalf.filled", look: on ? .lit : .plain, size: 56, bare: true, action: action)
            .frame(maxWidth: .infinity)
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
                    .onAppear { take(menu.dialed.isEmpty ? field.value : menu.dialed) }
                    .onChange(of: field.value) { v in
                        if v.isEmpty {
                            if menu.dialed.isEmpty { text = "" }
                        } else {
                            take(v)
                        }
                    }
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
    @Environment(\.threadBehind) private var thread

    func body(content: Content) -> some View {
        if #available(iOS 18, macOS 15, *) {
            content
                .onScrollGeometryChange(for: CGFloat.self) { $0.contentOffset.y + $0.contentInsets.top } action: { _, y in
                    offset = y
                }
                .background(thread ? AnyView(ThreadBackdrop(offset: offset)) : AnyView(Backdrop(offset: offset)))
        } else {
            content.background(thread ? AnyView(ThreadBackdrop(offset: 0)) : AnyView(Backdrop(offset: 0)))
        }
    }
}

/// Messages' thread's backdrop (ThreadBackdrop) in place of the waves: a
/// Mac's settings' right side, beside the waves of its list.
private struct ThreadBehind: EnvironmentKey { static let defaultValue = Platform.threadBehind }

extension EnvironmentValues {
    var threadBehind: Bool {
        get { self[ThreadBehind.self] }
        set { self[ThreadBehind.self] = newValue }
    }
}

/// Messages' thread's backdrop: old porcelain (a dark grey in the dark),
/// vertical waves in pairs bulging towards each other without touching, as
/// a banknote's guilloché; scrolled by offset.
struct ThreadBackdrop: View {
    var offset: CGFloat = 0
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let period = ThreadWaves.period
        let phase = (offset.truncatingRemainder(dividingBy: period) + period).truncatingRemainder(dividingBy: period)
        GeometryReader { geometry in
            ThreadWaves(dark: scheme == .dark)
                .frame(width: geometry.size.width, height: geometry.size.height + period)
                .offset(y: -phase)
        }
        .clipped()
        .background((scheme == .dark ? Color(white: 0.13) : Color(red: 0xDC / 255, green: 0xE1 / 255, blue: 0xE0 / 255)).ignoresSafeArea())
        .ignoresSafeArea()
        .allowsHitTesting(false)
    }
}

/// Messages' ThreadWaves: wave A of column k at x = step·k + a·sin(πy/h),
/// wave B at x = step·k + step/2 − a·sin(πy/h); a step-15 golden-ratio
/// cell's size on a step of 21.
private struct ThreadWaves: View {
    let dark: Bool
    @Environment(\.displayScale) private var displayScale
    static let step: CGFloat = 21
    static let amplitude: CGFloat = 3.5 * 15 / 22
    static let cellHeight: CGFloat = 7.5 * 1.618034
    static let period: CGFloat = 2 * cellHeight // the pattern repeats every full wave

    static func waveA(_ column: Int, _ y: CGFloat) -> CGFloat { step * CGFloat(column) + amplitude * sin(.pi * y / cellHeight) }
    static func waveB(_ column: Int, _ y: CGFloat) -> CGFloat { step * CGFloat(column) + step / 2 - amplitude * sin(.pi * y / cellHeight) }

    var body: some View {
        Canvas { context, size in
            var waves = Path()
            for column in -1...Int(size.width / Self.step) + 1 {
                for wave in [Self.waveA, Self.waveB] {
                    waves.move(to: CGPoint(x: wave(column, 0), y: 0))
                    var y: CGFloat = 0
                    while y < size.height {
                        y = min(y + 1, size.height)
                        waves.addLine(to: CGPoint(x: wave(column, y), y: y))
                    }
                }
            }
            context.stroke(waves, with: .color(dark ? .white.opacity(0.10) : .black.opacity(0.22)), lineWidth: 1 / displayScale)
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
        .clipped() // its own height and a step: cut there, before it reaches under the bars
        .ignoresSafeArea() // under the bars too (cut after this, the waves stopped at them)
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

/// What is given to the system's sharing: a file's URL, or a link as text.
struct Shared: Identifiable {
    let id = UUID()
    let item: NSObject
}

