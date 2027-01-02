// Say's menu in the system's look, an iPhone's, an iPad's and a Mac's: the
// screen as Say's model gives it (desk/pageview: the tabs, the parts of the
// tab chosen, the pages opened over the part, each line the control it is),
// drawn with the system's own elements, as Windows', Linux' and Android's
// looks draw it; what is done to it goes back to the model. Where things go
// and what each line is, Go decides (desk/model): nothing of it here. The
// system's navigation stays (its split, its stack, its back and swipe), its
// path the model's pages.
import SwiftUI
import ImageIO
import PhotosUI
import UniformTypeIdentifiers
#if canImport(Api)
import Api // the Go core: a phone's, bound by gomobile (a Mac's: mac/Bridge.swift)
#endif

/// An item as the core gives it (api.Item).
struct MenuItem: Decodable, Identifiable {
    struct Field: Decodable {
        var value: String
        var placeholder: String?
        var suffix: String?
        var submit: Bool?
        var live: Bool?   // set as typed (an emptied one as it is left)
        var typed: Bool?  // set as typed, an emptied one too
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
    var icon: String?   // "phone", "ghost": drawn as a round button
    var short: String?  // its name where there is little room (a tab's)
    var hovers: Bool?   // heard as it is chosen (a voice, a sample): a tap plays it
    var state: String?  // a switch: "on" or "off"
    var act: String?      // what one without words does: "add", "delete", "share", "copy"; or "save"
    var opens: Bool?
    var leaf: Bool?
    var does: Bool?
    var about: Bool? // what it does is what it is for; what it opens tells about it: its button reads i
    var flash: String?
    var sound: String? // heard as it is done (MenuviewSound)
    var share: Bool?   // a file or a link for the system's sharing (MenusMenuShare): our card, an invitation
    var danger: Bool?
    var confirm: String?
    var off: Bool?
    var busy: Bool? // pressed, what it gives being made: a spinner on its button, no press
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

/// The screen as Say's model gives it (Pageview.screen).
struct MenuScreenData: Decodable {
    struct Tab: Decodable {
        var key: String
        var title: String
        var icon: String
    }

    struct Part: Decodable, Identifiable {
        var key: String
        var name: String
        var icon: String?
        var avatar: MenuItem.Avatar?
        var avatarStyle: String?
        var about: Bool? // pressed it does what it is for (a call back); its i opens what tells about it
        var id: String { key }
    }

    struct Field: Decodable {
        var placeholder: String?
        var value: String?
    }

    struct Line: Decodable {
        var kind: String // link, check, field, slider, choice, label, picture, bar, round, value, act, menu, title, words, next (desk/model.Rows)
        var text: String // as it reads now: a flash, a delete pressed once
        var item: MenuItem
        var avatarStyle: String?
        var keys: [String]?
        var choices: [MenuItem]?
        var ticked: Int?
        var more: [MenuItem]?
        var head: String?
        var foot: String? // under the section it ends: what it is for
        var apart: Bool?
        var read: Bool?
        var further: Bool? // its … opens what it opens
        var blink: Bool?
        var edit: Bool? // a choice whose one chosen opens a column of its own

        /// It stands on the page itself, no row behind it.
        var bare: Bool { ["picture", "title", "words", "next"].contains(kind) }

        /// Its item's path: its column's keys and its own.
        var path: [String] { (keys ?? []) + [item.key] }
    }

    struct Page: Decodable {
        var place: String
        var title: String
        var kind: String // lines, dial (an address to call: its field), hello (the welcome)
        var invitation: InvitationPage?
        var field: Field?
        var lines: [Line]?
    }

    var tabs: [Tab]?
    var tab: String?
    var alone: Bool? // one column: the parts, or the page over them
    var list: Bool?  // in it, the parts shown
    var parts: [Part]?
    var part: String?
    var plus: Bool?
    var pages: [Page]? // the part's page, those opened over it, the one on top last
    var wall: [Page]?  // the first start's steps: their pages in place of the tabs, until done
    var camera: Bool?
    var whole: Bool?
}

/// A line of a page with its place among the page's lines (the model's
/// actions name it so).
struct PageLine: Identifiable {
    let at: Int
    let line: MenuScreenData.Line
    let id: String
}

/// A sync update can change the style while the contact and photo stay identical.
/// Only invalidate visible portraits when the face settings actually change.
final class FaceUpdates: ObservableObject {
    static let shared = FaceUpdates()
    @Published private var current = ""

    func refresh() {
        let next = CallviewFaceAll("")
        if current != next { current = next }
    }
}

/// The menu: the model's screen and what it tells, the clipboard.
final class SayMenu: NSObject, ObservableObject, PageviewEventsProtocol, MenusClipboardProtocol {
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

    /// No room for the tabs in the window's bar (one column, or the part at
    /// the right narrow): at the bottom, over what is shown.
    @Published var tabsBelow = false
    #endif

    @Published private(set) var screen = MenuScreenData()
    /// The first start's steps not done yet, as last asked: changed, the
    /// screens are drawn again (Root asks MenusWalled itself, drawn or not).
    @Published private(set) var walled = MenusWalled()
    @Published private(set) var version = 0 // the screen given again
    @Published var dialing = false          // a call being dialled from the menu
    @Published var sharing: Shared?         // the system's sharing asked for: a file or a link
    @Published var choosing = false         // the system's chooser asked for,
    @Published private(set) var chooseKind = "image" // of a kind
    @Published var question: String?        // a question asked (a form not filled left)

    /// Pages as last given, by place: one leaving (the stack's back sliding
    /// it out) is drawn as it was.
    private var kept: [String: MenuScreenData.Page] = [:]
    private var width = 0
    private var soon = false

    /// The native lists show Say's menu (again: Say's own look left).
    func listen() {
        PageviewStart(self)
        refreshSoon()
    }

    /// They show it no more (Say's own look shown).
    func unlisten() { PageviewStop() }

    /// The width the menu has (points): one column under the model's OneColumn.
    func measured(_ w: CGFloat) {
        let n = Int(w.rounded())
        guard n > 0, n != width else { return }
        width = n
        refreshSoon()
    }

    /// The screen asked again (the main thread's).
    func refresh() {
        FaceUpdates.shared.refresh()
        let w = MenusWalled()
        if w != walled { walled = w }
        guard width > 0, let data = PageviewScreen(width).data(using: .utf8),
              let s = try? JSONDecoder().decode(MenuScreenData.self, from: data) else { return }
        var now: [String: MenuScreenData.Page] = [:]
        for p in screen.pages ?? [] { now[p.place] = p }
        for p in s.pages ?? [] { now[p.place] = p }
        kept = now
        screen = s
        version += 1
    }

    /// Asked again soon, once (any thread).
    func refreshSoon() {
        DispatchQueue.main.async {
            guard !self.soon else { return }
            self.soon = true
            DispatchQueue.main.async {
                self.soon = false
                self.refresh()
            }
        }
    }

    /// Something done to the menu (the main thread's): the screen as it is after it.
    func act(_ f: () -> Void) {
        f()
        refresh()
    }

    /// The page at place, as given now or last.
    func page(_ place: String) -> MenuScreenData.Page? {
        screen.pages?.first { $0.place == place } ?? screen.wall?.first { $0.place == place } ?? kept[place]
    }

    /// The window's title: the page shown, the tab's.
    var title: String {
        let s = screen
        let tab = s.tabs?.first { $0.key == s.tab }?.title ?? "Say"
        if s.list == true { return tab }
        let page = s.pages?.last?.title ?? ""
        return page.isEmpty ? tab : page
    }

    /// The page the native lists show (its path), for Say's window to go on from.
    func at() -> String { PageviewAt() }

    /// The native lists at the page path, where Say's window left the menu.
    func navigate(_ path: String?) {
        PageviewGoTo(path)
        refreshSoon()
    }

    /// A say: link or a card's file the system opened in Say: the core goes
    /// where it is (the Call tab's address, ready to call; the card among the
    /// new ones, to confirm).
    func open(_ url: URL) {
        var e: NSError?
        if url.isFileURL {
            let scoped = url.startAccessingSecurityScopedResource() // a file opened in place (Files)
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            _ = MenusOpenCard(url.path, &e)
        } else {
            _ = MenusOpenURL(url.absoluteString, &e)
        }
        refreshSoon()
    }

    static func json(_ keys: [String]) -> String {
        (try? String(data: JSONEncoder().encode(keys), encoding: .utf8) ?? "[]") ?? "[]"
    }

    // MARK: what the model tells (any thread; drawn after, on the main one)

    func changed() { refreshSoon() }

    func sound(_ name: String?) { MenuviewSound(name) } // a phone's (a Mac's Go plays them itself)

    func show(_ on: Bool) {
        DispatchQueue.main.async {
            self.dialing = !on
            Platform.dialling(!on)
        }
    }

    /// The system's sharing: a file (a path) or a link (an invitation, a
    /// say: link: as text, not a URL, which would escape its Braille).
    func share(_ what: String?) {
        guard let s = what, !s.isEmpty else { return }
        DispatchQueue.main.async {
            self.sharing = Shared(item: s.hasPrefix("/") ? URL(fileURLWithPath: s) as NSURL : s as NSString)
        }
    }

    func chooseFile(_ kind: String?) {
        DispatchQueue.main.async {
            self.chooseKind = kind ?? "image"
            self.choosing = true
        }
    }

    func ask(_ question: String?) { DispatchQueue.main.async { self.question = question ?? "" } }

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

/// A sign by what it is (desk/model.Icon), the system's symbol of it.
enum Signs {
    static func of(_ name: String?) -> String {
        switch name ?? "" {
        case "people": return "person.2"
        case "phone": return "phone"
        case "settings": return "gearshape"
        case "person": return "person.crop.circle"
        case "person-add": return "person.badge.plus"
        case "laptop": return "laptopcomputer"
        case "palette": return "paintpalette"
        case "face": return "person.crop.square"
        case "mic": return "mic"
        case "pulse": return "waveform.path.ecg"
        case "mail": return "envelope"
        case "clock": return "clock"
        default: return "folder"
        }
    }

    /// A bar's button by what it does (a line of kind "bar" without words).
    static func bar(_ act: String?) -> String? {
        switch act ?? "" {
        case "add": return "plus"
        case "delete": return "trash"
        case "share": return "square.and.arrow.up"
        case "copy": return "doc.on.doc"
        case "qrcode": return "qrcode"
        case "edit": return "pencil"
        case "done", "save": return "checkmark"
        default: return nil
        }
    }
}

// MARK: - The tabs

/// The menu at rest (a call being dialled: CallScreen): its tabs, the tab
/// chosen; what the model asks of the system (sharing, a file, a question).
struct MenuScreen: View {
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        let s = menu.screen
        Group {
            if let wall = s.wall, !wall.isEmpty {
                WallScreen() // the first start's steps: nothing else until they are done
            } else {
                Tabs(items: (s.tabs ?? []).map { TabMark(id: $0.key, title: $0.title, icon: Signs.of($0.icon)) },
                     chosen: Binding(get: { s.tab ?? "" }, set: { k in
                         if k != menu.screen.tab { menu.act { PageviewTab(k) } }
                     })) { key in
                    TabScreen(tab: key)
                }
            }
        }
        .background(GeometryReader { g in
            Color.clear
                .onAppear { menu.measured(g.size.width) }
                .onChange(of: g.size.width) { menu.measured($0) }
        })
        .modifier(Sharing(file: $menu.sharing))
        .modifier(ChooseFile(kind: menu.chooseKind, asked: $menu.choosing) { PageviewChosen($0 ?? "") })
        .confirmationDialog(menu.question ?? "", isPresented: Binding(get: { menu.question != nil }, set: { if !$0 { menu.question = nil } }),
                            titleVisibility: .visible) {
            Button(CallviewFormDiscard(), role: .destructive) { // a form not filled left, what is typed lost
                menu.question = nil
                menu.act { PageviewAnswer(true) }
            }
            Button(CallviewFormKeep(), role: .cancel) {
                menu.question = nil
                PageviewAnswer(false)
            }
        }
    }
}

/// A tab: its parts at the left, the part's pages at the right (the
/// system's stack, its path the model's pages); one column (a phone, a
/// narrow window): the parts, or the pages over them.
struct TabScreen: View {
    let tab: String
    @ObservedObject var menu = SayMenu.shared
    @Environment(\.colorScheme) private var scheme // the system's: the right side's, the parts dark whatever it is
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var size
    /// The parts' width beside the part where the system gives no sidebar (a phone on its side): desk/model.SideFirst.
    private static let sideFirst: CGFloat = 220
    #else
    @State private var side: CGFloat = .infinity // the part's width at the right, side by side
    /// The least width of the part at the right with the tabs in the window's bar beside its name.
    private static let tabsAbove: CGFloat = 520
    #endif

    var body: some View {
        let s = menu.screen
        if s.tab == tab {
            split(s)
            #if os(macOS)
                .onAppear { tabsPlaced(s) }
                .onChange(of: s.alone == true) { _ in tabsPlaced(menu.screen) }
            #endif
        } else {
            Color.clear // another tab's: the model shows the one chosen
        }
    }

    /// The parts and the part side by side; one column: the part over the
    /// parts, its back the parts again.
    @ViewBuilder private func split(_ s: MenuScreenData) -> some View {
        let alone = s.alone == true, list = s.list == true
        #if os(macOS)
        if alone { // the window's own one column: the system's split has none; the part slides over the parts, as a phone's
            ZStack {
                if list {
                    NavigationStack { parts(s) }.transition(.move(edge: .leading))
                } else {
                    detail(s).transition(.move(edge: .trailing))
                }
            }
            .clipped()
            .animation(.easeInOut(duration: 0.3), value: list)
        } else {
            NavigationSplitView(columnVisibility: .constant(.all)) { parts(s).keptSidebar() } detail: {
                detail(s).background(GeometryReader { g in
                    Color.clear
                        .onAppear { side = g.size.width; tabsPlaced(menu.screen) }
                        .onChange(of: g.size.width) { side = $0; tabsPlaced(menu.screen) }
                })
            }
        }
        #else
        if !alone, size == .compact { // wide, the system's split still one column (a phone on its side): the parts beside the part
            HStack(spacing: 0) {
                NavigationStack { parts(s) }.frame(width: Self.sideFirst)
                Divider()
                detail(s)
            }
        } else if #available(iOS 17, *) {
            NavigationSplitView(columnVisibility: .constant(.all), preferredCompactColumn: Binding(
                get: { list ? .sidebar : .detail },
                set: { c in
                    if c == .sidebar, menu.screen.list != true { menu.act { PageviewBack() } } // the system's back to the parts
                })) {
                parts(s)
            } detail: {
                detail(s)
            }
            .ignoresSafeArea(.container, edges: .top) // under the status bar too (its columns' bars place themselves), not the tab's white above it
        } else {
            NavigationSplitView(columnVisibility: .constant(.all)) { parts(s) } detail: { detail(s) }
                .ignoresSafeArea(.container, edges: .top)
        }
        #endif
    }

    #if os(macOS)
    private func tabsPlaced(_ s: MenuScreenData) {
        let below = s.alone == true || side < Self.tabsAbove
        if menu.tabsBelow != below { menu.tabsBelow = below }
    }
    #endif

    /// The parts: buttons on cards, the one chosen in the system's colour
    /// (one column: none), dark over our waves; the tab's + in their bar.
    private func parts(_ s: MenuScreenData) -> some View {
        ScrollView {
            VStack(spacing: 4) {
                ForEach(s.parts ?? []) { p in
                    HStack(spacing: 6) {
                        Button { menu.act { PageviewPart(p.key) } } label: {
                            PartButton(part: p, on: p.key == s.part && s.alone != true)
                        }
                        .buttonStyle(.plain)
                        if p.about == true { // a call in the history: its contact
                            RowIconButton(icon: "info.circle") { menu.act { PageviewPartAbout(p.key) } }
                        }
                    }
                }
            }
            .padding(12)
        }
        .modifier(ScrollingBackdrop()) // our waves behind the parts
        #if os(iOS)
        .navigationTitle(s.tabs?.first { $0.key == tab }?.title ?? "") // a phone's parts on a page of their own
        .smallTitle()
        .toolbarColorScheme(.dark, for: .navigationBar) // its bar too: the colour scheme below stops at the bar
        #endif
        .environment(\.threadBehind, false)
        .environment(\.colorScheme, .dark) // the list of parts dark, whatever the system's
        .toolbar {
            if s.plus == true {
                ToolbarItem(placement: .navigation) {
                    Button { menu.act { PageviewPlus() } } label: {
                        #if os(iOS)
                        Image(systemName: "plus").foregroundStyle(.white) // the parts' bar is dark: the system's would draw it black
                        #else
                        Image(systemName: "plus") // a Mac's: in the window's title bar, light or dark as the system's
                        #endif
                    }
                }
            }
        }
    }

    /// The part's page, those opened over it pushed on the system's stack:
    /// its back (or a swipe) is the model's back.
    private func detail(_ s: MenuScreenData) -> some View {
        let pages = s.pages ?? []
        return NavigationStack(path: Binding(get: { pages.dropFirst().map { PagePlace(place: $0.place) } }, set: { new in
            let gone = (menu.screen.pages?.count ?? 1) - 1 - new.count
            if gone > 0 { menu.act { for _ in 0..<gone { PageviewBack() } } }
        })) {
            Group {
                if let root = pages.first { PageScreen(place: root.place, root: true) }
            }
            .navigationDestination(for: PagePlace.self) { p in PageScreen(place: p.place, root: false) }
        }
        // Its own backdrop and colours: in a phone's one column the parts'
        // (dark, their waves) would reach it.
        .environment(\.threadBehind, Platform.threadBehind)
        .environment(\.colorScheme, scheme)
    }
}

/// A page on the system's stack, by its place.
struct PagePlace: Hashable { let place: String }

/// The first start's steps (menus.Walled): the step's page, those opened
/// from it pushed on the system's stack, its back the model's; no tabs.
struct WallScreen: View {
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        let pages = menu.screen.wall ?? []
        NavigationStack(path: Binding(get: { pages.dropFirst().map { PagePlace(place: $0.place) } }, set: { new in
            let gone = (menu.screen.wall?.count ?? 1) - 1 - new.count
            if gone > 0 { menu.act { for _ in 0..<gone { PageviewBack() } } }
        })) {
            Group {
                if let page = pages.first {
                    if page.kind == "hello" { WelcomeHello(page: page) } else { PageScreen(place: page.place, root: true) }
                }
            }
            .navigationDestination(for: PagePlace.self) { p in PageScreen(place: p.place, root: false) }
        }
    }
}

/// A welcome (a page of kind hello) as the system's own: Say's icon, its name
/// large and what is said under it in the middle, its button at the bottom.
struct WelcomeHello: View {
    let page: MenuScreenData.Page

    var body: some View {
        let lines = PageScreen.indexed(page.lines ?? [])
        VStack(spacing: 0) {
            Spacer()
            Self.icon
                .resizable()
                .scaledToFit()
                .frame(width: 128, height: 128)
                .clipShape(RoundedRectangle(cornerRadius: 28, style: .continuous))
                .shadow(color: .black.opacity(0.15), radius: 12, y: 4)
                .padding(.bottom, 16)
            ForEach(lines.filter { $0.line.kind != "next" }) { LineRow(place: page.place, at: $0.at, line: $0.line).padding(.top, 8) }
            Spacer()
            ForEach(lines.filter { $0.line.kind == "next" }) { LineRow(place: page.place, at: $0.at, line: $0.line) }
        }
        .frame(maxWidth: 420)
        .padding(.horizontal, 32)
        .padding(.bottom, 40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .modifier(ScrollingBackdrop()) // the waves, as under the lists
        .toolbar(.hidden)
    }

    /// Say's icon: the app's own on a Mac, the asset catalog's Logo on a phone.
    private static var icon: Image {
        #if os(macOS)
        Image(nsImage: NSApplication.shared.applicationIconImage)
        #else
        Image("Logo")
        #endif
    }
}

/// A sidebar row: the person's picture, their name.
struct PartButton: View {
    let part: MenuScreenData.Part
    let on: Bool

    private var ink: Color { on ? .white : .primary }

    var body: some View {
        HStack(spacing: 8) {
            if let avatar = part.avatar {
                AvatarView(avatar: avatar, sidebar: true).id(part.avatarStyle).fixedSize()
            } else {
                Image(systemName: Signs.of(part.icon)).frame(width: AvatarView.sidebarSide)
            }
            Text(part.name).lineLimit(1)
            Spacer(minLength: 0)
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

// MARK: - A page

/// A page of the model: the address to call, or its lines in blocks; the
/// bar's buttons (+, ✎, ✓, share, copy, 🗑) at the right; back to the page
/// under it (root: one column's, to the parts).
struct PageScreen: View {
    let place: String
    let root: Bool
    @ObservedObject var menu = SayMenu.shared
    @State private var deleting: PageLine?

    var body: some View {
        let s = menu.screen
        let page = menu.page(place)
        let lines = Self.indexed(page?.lines ?? [])
        let bar = lines.filter { $0.line.kind == "bar" && ($0.line.item.text ?? "").isEmpty && Signs.bar($0.line.item.act) != nil }
        let rows = lines.filter { l in !bar.contains { $0.at == l.at } }
        let top = (s.wall?.last ?? s.pages?.last)?.place == place
        Group {
            if let camera = lines.first?.line, camera.item.key == "pair-camera" {
                if top {
                    scanner(path: camera.path)
                }
            } else if let page, page.kind == "dial" {
                DialTab(placeholder: page.field?.placeholder ?? "", value: page.field?.value ?? "")
            } else {
                ColumnList {
                    if top, s.camera == true { // our video over the page, as the window's and the tray's
                        Bare { OwnVideo(whole: s.whole == true) }
                    }
                    if let invitation = page?.invitation {
                        InvitationView(place: place, data: invitation)
                    } else {
                        ForEach(Self.blocks(rows.filter { $0.line.item.bottom != true }), id: \.first!.id) { block in
                            LineBlock(place: place, block: block)
                        }
                    }
                    let bottom = rows.filter { $0.line.item.bottom == true }
                    if !bottom.isEmpty {
                        Block { ForEach(bottom) { LineRow(place: place, at: $0.at, line: $0.line) } }
                    }
                }
                .modifier(ScrollingBackdrop())
                .scrollDismissesKeyboard(.immediately) // a scroll hides the keyboard
            }
        }
        .navigationTitle(page?.title ?? "")
        .smallTitle()
        .onAppear { Platform.columnShown() }
        // Back: the system's, its swipe with it; a form's ours (the model
        // asks before what is typed is lost); a Mac's one column, to the parts.
        .backButton(root ? s.alone == true && backToParts : true, own: Self.form(page)) { menu.act { PageviewBack() } }
        .toolbar {
            ToolbarItemGroup(placement: .columnActions) {
                ForEach(bar) { l in
                    let item = l.line.item
                    let copied = item.act == "copy" && item.flash != nil && l.line.text == item.flash
                    Button(role: item.danger == true ? .destructive : nil) {
                        if item.danger == true { deleting = l } else { menu.act { PageviewPress(place, l.at) } }
                    } label: {
                        let icon = Image(systemName: copied ? "checkmark" : Signs.bar(item.act) ?? "")
                        if let name = item.name {
                            icon.accessibilityLabel(Text(name)).help(name)
                        } else {
                            icon
                        }
                    }
                    .disabled(item.off == true || item.busy == true)
                }
            }
        }
        .confirmationDialog(deleting?.line.item.confirm ?? deleting?.line.text ?? "",
                            isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }), titleVisibility: .hidden) {
            if let l = deleting {
                Button(l.line.item.confirm ?? l.line.text, role: .destructive) { menu.act { PageviewConfirm(place, l.at) } }
            }
        }
    }

    private func scanner(path: [String]) -> some View {
        let submit: (String?) -> Void = { link in
            guard let link, menu.screen.pages?.last?.place == place else { return }
            menu.act { PageviewSetField(SayMenu.json(path), link, true) }
        }
        #if os(iOS)
        return PairingScanner(embedded: true, done: submit)
        #else
        return MacPairingScanner(done: submit)
        #endif
    }

    /// One column's part has a back of ours to the parts: a Mac's (a
    /// phone's is the system's split's).
    private var backToParts: Bool {
        #if os(macOS)
        true
        #else
        false
        #endif
    }

    /// A form to fill (fields of groups one of which must be filled, not a
    /// person's card): its back is ours, the model asking first.
    static func form(_ page: MenuScreenData.Page?) -> Bool {
        let ls = page?.lines ?? []
        return ls.contains { $0.item.field?.need != nil } && !ls.contains { $0.item.field?.card == true }
    }

    /// The lines with their places, each told apart by its path.
    static func indexed(_ lines: [MenuScreenData.Line]) -> [PageLine] {
        var seen: Set<String> = []
        return lines.enumerated().map { i, l in
            var id = l.kind + ":" + l.path.joined(separator: "/")
            if !seen.insert(id).inserted { id += "#\(i)" }
            return PageLine(at: i, line: l, id: id)
        }
    }

    /// The lines cut into blocks: where one begins apart or under a heading;
    /// a picture alone, as the page's name and its button (bare); the ways to
    /// call one row of round buttons.
    static func blocks(_ lines: [PageLine]) -> [[PageLine]] {
        var out: [[PageLine]] = []
        for l in lines {
            let last = out.last?.last?.line
            let alone = l.line.bare || last?.bare == true || (l.line.kind == "round") != (last?.kind == "round")
            if out.isEmpty || l.line.apart == true || l.line.head != nil || alone {
                out.append([l])
            } else {
                out[out.count - 1].append(l)
            }
        }
        return out
    }
}

/// A block of a page.
struct LineBlock: View {
    let place: String
    let block: [PageLine]
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        let first = block[0].line
        if first.kind == "round" { // a call's ways: round buttons in a row, as a contact's card's; ghost mode's switch lit while on
            Bare {
                HStack(spacing: 12) {
                    ForEach(block) { l in
                        let item = l.line.item, press = { menu.act { PageviewPress(place, l.at) } }
                        if item.state != nil {
                            RoundGhost(on: item.state == "on", off: item.off == true, label: l.line.text, action: press)
                        } else {
                            RoundCall(icon: item.icon ?? "phone", off: item.off == true, label: l.line.text, action: press)
                        }
                    }
                }
            }
        } else if first.bare { // the person's picture, the page's name, its button: on its own, no row behind it
            Bare {
                LineRow(place: place, at: block[0].at, line: first)
                    .padding(.top, first.kind == "picture" ? 0 : 12)
                    .padding(first.kind == "next" ? [.horizontal, .bottom] : [], 12)
            }
        } else if first.head != nil || block.last?.line.foot != nil {
            HeadedBlock(title: first.head ?? "", foot: block.last?.line.foot) { ForEach(block) { LineRow(place: place, at: $0.at, line: $0.line) } }
        } else {
            Block { ForEach(block) { LineRow(place: place, at: $0.at, line: $0.line) } }
        }
    }
}

// MARK: - Rows

/// A line of a page, the control its kind is (desk/model.Rows).
struct LineRow: View {
    @Environment(\.colorScheme) private var scheme
    let place: String
    let at: Int
    let line: MenuScreenData.Line
    @ObservedObject var menu = SayMenu.shared
    @State private var asking = false

    private var item: MenuItem { line.item }

    var body: some View {
        Group {
            switch line.kind {
            case "picture": // the person's picture: it opens its column (choose another, take one, delete)
                if let a = item.avatar, a.uid == "menu:qr" {
                    MenuQRImage(tag: a.tag ?? "")
                } else {
                    Button(action: press) { PictureView(avatar: item.avatar, busy: item.busy == true).id(line.avatarStyle).padding(.horizontal, 24) }
                        .buttonStyle(.plain)
                }
            case "check":
                SwitchLine(title: line.text, on: Binding(get: { item.state == "on" }, set: { _ in press() }))
            case "field":
                if let f = item.field {
                    FieldRow(line: line, field: f)
                }
            case "value": // a card's field read: its words (its name while empty)
                HStack(spacing: 0) {
                    Text(line.text).foregroundStyle((item.field?.value ?? "").isEmpty ? Color.secondary : Color.primary)
                    Spacer(minLength: 8)
                }
            case "slider":
                if !(line.choices ?? []).isEmpty {
                    ScaleRow(place: place, at: at, line: line)
                } else if let f = item.field {
                    SlideRow(path: line.path, field: f)
                }
            case "choice":
                HStack(spacing: 8) {
                    ChoicesPicker(title: item.name ?? line.text, choices: line.choices ?? []) { k in menu.act { PageviewChoose(place, at, k) } }
                    if line.edit == true { // the one chosen opened (a voice's knobs)
                        RowIconButton(icon: "pencil") { menu.act { PageviewEditChoice(place, at) } }
                    }
                    ForEach(Array((line.more ?? []).enumerated()), id: \.offset) { k, m in // what its column does besides (Записать)
                        Button(m.text ?? "") { menu.act { PageviewMore(place, at, k) } }.buttonStyle(.bordered)
                    }
                }
            case "act": // its words, the button doing it: sharing, choosing a file, copying
                HStack(spacing: 8) {
                    Text(line.text).lineLimit(1).truncationMode(.middle).textSelection(.enabled)
                    Spacer(minLength: 8)
                    RowIconButton(icon: actSign, busy: item.busy == true, action: press)
                }
            case "menu":
                HStack(spacing: 8) {
                    label
                    ActsMenu(place: place, at: at, more: line.more ?? [])
                }
            case "link", "bar":
                if line.further == true {
                    HStack(spacing: 8) {
                        if item.does == true {
                            label.onTapGesture { press() }
                        } else {
                            label
                        }
                        RowIconButton(icon: furtherIcon) { menu.act { PageviewFurther(place, at) } }
                            .accessibilityLabel(line.text)
                    }
                } else {
                    Button { if item.danger == true { asking = true } else { press() } } label: { label }.rowButton()
                        .disabled(item.busy == true)
                }
            case "title": // the page's own name: the joining screen's type (Join.swift)
                Text(line.text).font(.title2.weight(.semibold)).frame(maxWidth: .infinity).multilineTextAlignment(.center)
            case "words": // what is said under it
                Text(line.text).font(.body).foregroundStyle(.secondary).frame(maxWidth: .infinity).multilineTextAlignment(.center)
            case "next":
                next
            case "label":
                label
            default: // no other: desk/pageview's TestEveryLook
                EmptyView()
            }
        }
        .disabled(item.off == true && line.kind != "next")
        .rowBehind(blinks: line.blink == true, clear: line.bare) // blinking: red
        .confirmationDialog(item.confirm ?? line.text, isPresented: $asking, titleVisibility: .visible) {
            Button(item.confirm ?? line.text, role: .destructive) { menu.act { PageviewConfirm(place, at) } }
        }
    }

    private func press() { menu.act { PageviewPress(place, at) } }

    /// The page's one button, wide; not yet: solid grey, seen on the page.
    private var next: some View {
        let off = item.off == true
        return Button(action: press) {
            Text(line.text).font(.headline).frame(maxWidth: .infinity).padding(.vertical, 6)
                .foregroundStyle(off ? NotYet.ink(scheme) : Color.white)
        }
        .buttonStyle(.borderedProminent)
        .tint(off ? NotYet.fill(scheme) : Color.accentColor)
        .controlSize(.large)
        .keyboardShortcut(.defaultAction)
        .allowsHitTesting(!off)
        .frame(maxWidth: 420)
    }

    /// An act's button: sharing, a folder chosen, a picture, copied (a tick for a moment), copying.
    private var actSign: String {
        if item.share == true { return "square.and.arrow.up" }
        if item.field?.choose == "folder" { return "folder.badge.gearshape" }
        if item.field?.choose == "contact" { return "person.crop.circle.badge.plus" }
        if item.field?.choose == "settings" { return "gearshape" }
        if item.field?.choose != nil { return "photo" }
        if item.flash != nil && line.text == item.flash { return "checkmark" }
        return "doc.on.doc"
    }

    /// The diagnostics' dot: there, not, being asked.
    private var hasDot: Bool { item.online == true || item.offline == true || item.asking == true }

    private var furtherIcon: String {
        if item.icon == "scan-qr" { return "qrcode.viewfinder" }
        return item.about == true ? "info.circle" : "ellipsis"
    }

    private var rowSymbol: String? {
        switch item.icon {
        case "share": return "square.and.arrow.up"
        case "copy-link": return line.text == item.flash ? "checkmark" : "doc.on.doc"
        case "copy": return "doc.on.doc"
        case "qrcode": return "qrcode"
        case "add-link": return "plus.circle"
        case "links": return "list.bullet"
        default: return nil
        }
    }

    private var label: some View {
        HStack(spacing: 10) {
            if hasDot { // being asked: grey
                Circle().fill(item.online == true ? Color.green : item.offline == true ? Color.red : Color.secondary)
                    .frame(width: 8, height: 8)
            }
            Text(line.text)
                .fontWeight(item.icon == "share" ? .semibold : nil)
                .foregroundStyle(item.danger == true ? Color.red : Color.primary)
            Spacer()
            if let a = item.avatar { AvatarView(avatar: a).id(line.avatarStyle) } // at the right
            if item.busy == true {
                ProgressView().controlSize(.small)
            } else if let symbol = rowSymbol {
                Image(systemName: symbol)
                    .foregroundStyle(item.share == true ? Color.accentColor : Color.secondary)
                    .frame(width: 22)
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
    var busy = false // the system's spinner in place of the icon, no press
    let action: () -> Void
    var body: some View {
        Button(action: action) {
            Group {
                if busy {
                    ProgressView().controlSize(.small)
                } else {
                    Image(systemName: icon).imageScale(.medium)
                }
            }
            .frame(width: 20, height: 18)
        }
        .buttonStyle(.bordered)
        .disabled(busy)
    }
}

/// A knob's values in order: its name, the value chosen, the system's
/// slider over them; each step heard and kept as it moves (the model's).
struct ScaleRow: View {
    let place: String
    let at: Int
    let line: MenuScreenData.Line
    @State private var value = 0.0
    @State private var sent = -1
    @ObservedObject var menu = SayMenu.shared

    var body: some View {
        let values = line.choices ?? []
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(line.item.name ?? line.text)
                Spacer()
                Text(values.indices.contains(Int(value)) ? values[Int(value)].text ?? "" : "").monospacedDigit().foregroundStyle(.secondary)
            }
            Slider(value: $value, in: 0...Double(max(1, values.count - 1)), step: 1)
        }
        .onAppear {
            sent = line.ticked ?? 0
            value = Double(sent)
        }
        .onChange(of: value) { v in
            let i = Int(v)
            guard i != sent, values.indices.contains(i) else { return }
            sent = i
            menu.act { PageviewChoose(place, at, i) }
        }
    }
}

/// What a line does (its kind "menu": a received card's confirm, add,
/// delete), in the system's menu at its row's …; one that deletes is asked
/// once more.
struct ActsMenu: View {
    let place: String
    let at: Int
    let more: [MenuItem]
    @ObservedObject var menu = SayMenu.shared
    @State private var asking: Int?

    var body: some View {
        Menu {
            ForEach(Array(more.enumerated()), id: \.offset) { k, a in
                Button(role: a.danger == true ? .destructive : nil) {
                    if a.danger == true { asking = k } else { menu.act { PageviewMore(place, at, k) } }
                } label: { Text(a.text ?? "") }
                .disabled(a.off == true)
            }
        } label: { Image(systemName: "ellipsis").imageScale(.medium).frame(width: 20, height: 18) }
        .menuStyle(.button).buttonStyle(.bordered).menuIndicator(.hidden).fixedSize()
        .confirmationDialog(asking.map { more[$0].confirm ?? more[$0].text ?? "" } ?? "",
                            isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }), titleVisibility: .visible) {
            if let k = asking {
                Button(more[k].confirm ?? more[k].text ?? "", role: .destructive) { menu.act { PageviewConfirmMore(place, at, k) } }
            }
        }
    }
}

/// Choices: the system's menu at the right of their name, the one ticked
/// chosen; another chosen is told by its place.
struct ChoicesPicker: View {
    let title: String?
    let choices: [MenuItem]
    let choose: (Int) -> Void

    var body: some View {
        HStack {
            if let title { Text(title) }
            Spacer(minLength: 8)
            Picker(title ?? "", selection: Binding(
                get: { choices.firstIndex { $0.tick == true } ?? 0 },
                set: { k in
                    guard choices.indices.contains(k), choices[k].tick != true else { return }
                    choose(k)
                }
            )) {
                ForEach(choices.indices, id: \.self) { Text(choices[$0].text ?? "").tag($0) }
            }
            .pickerStyle(.menu).labelsHidden().fixedSize()
        }
    }
}

/// A slider: its name, the number, the system's slider under them; each step
/// given to the model as it moves.
struct SlideRow: View {
    let path: [String]
    let field: MenuItem.Field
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
            Slider(value: $value, in: 0...Double(field.max ?? 1), step: Double(Swift.max(1, field.step ?? 1)))
        }
        .onAppear { sent = field.value; value = Double(field.value) ?? 0 }
        .onChange(of: value) { v in
            let t = String(Int(v))
            guard t != sent else { return }
            sent = t
            menu.act { PageviewSetField(SayMenu.json(path), t, true) }
        }
    }
}

/// A field: its value edited; Return gives it to the model, so does leaving
/// it; what is typed meanwhile is told (Typing: a form left asks first). A
/// value set, not a card's, not one done with: its line and ✎.
struct FieldRow: View {
    let line: MenuScreenData.Line
    let field: MenuItem.Field
    @State private var text = ""
    @State private var editing = false
    @FocusState private var focused: Bool
    @ObservedObject var menu = SayMenu.shared

    private var keys: [String] { line.path }
    private var path: String { SayMenu.json(keys) }

    var body: some View {
        Group {
            if line.item.key == "enter-code" {
                VStack(alignment: .leading, spacing: 8) {
                    input
                    if line.text != field.placeholder && !line.text.isEmpty {
                        Text(line.text).font(.callout).foregroundStyle(.red)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            } else if field.card != true && field.submit != true && !field.value.isEmpty && !editing {
                HStack(spacing: 8) {
                    words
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
    private var words: some View {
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
            .onSubmit(submit)
            .onChange(of: text) { t in
                guard field.submit != true || field.typed == true else { return }
                guard t != field.value else { return }
                #if os(macOS)
                if menu.resume?.keys == keys { return }
                #endif
                if field.typed == true || field.live == true && !t.isEmpty { menu.act { PageviewSetField(path, t, false) } } else { PageviewTyping(path, t) }
            }
            .onChange(of: focused) { on in
                if on { editing = true } // typed in, not words, while its value comes with each letter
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

    private func submit() {
        menu.act { PageviewSetField(path, text, true) }
        // A valid code replaces this field with the confirmation. Keep an
        // invalid one in place so it can be corrected without retyping.
        if field.submit == true && line.item.key != "enter-code" { text = "" }
        editing = false
    }

    /// What was typed given to the model as the field is left (a field that
    /// does something with it, an address called, only on Return): by its
    /// path, the page may have changed under it.
    private func keep() {
        #if os(macOS)
        guard menu.canKeep(keys) else { return }
        #endif
        if field.submit != true && text != field.value {
            PageviewSetField(path, text, true)
            menu.refreshSoon()
        }
    }
}

/// The page of an address to call: the field (a say: link's address in it,
/// the core's), under it a voice call to it and a video call and ghost
/// mode's switch, round buttons; not an address, the field blinks.
struct DialTab: View {
    let placeholder: String
    let value: String
    @State private var text = ""
    @State private var bad = false
    @State private var inGhost = false

    private struct ServicePage: Codable {
        struct Pin: Codable {
            let label, payload: String
            let on: Bool
        }
        let pins: [Pin]?
        struct Line: Codable {
            let field, value, kind, submit: String?
            let checked: Bool?
            let text: String
            let heading: Bool?
            let target: String?
        }
        let lines: [Line]
        let rev: Int
    }

    private struct Query: Encodable {
        let page: ServicePage
        let at: Int
        let edits: [String:String]
    }
    @State private var pins: [String:Bool] = [:]
    @State private var fields: [String:String] = [:]
    @State private var pages: [ServicePage] = []
    @State private var generation: String?
    @State private var edited = false
    @State private var failed = false

    private func stopPreview() {
        if let generation { MenusCancelPreview(generation) }
        generation = nil
        failed = false
    }

    private func update(_ next: String, user: Bool) {
        let pasted = next.count > text.count + 1
        stopPreview()
        pins.removeAll(); fields.removeAll(); pages.removeAll()
        text = next
        edited = user
        if user && pasted && MenusServiceLookupEnabled() { discover() }
    }

    private func discover(path: String = "", at: Int? = nil) {
        guard edited, !inGhost, generation == nil, pages.count <= 16,
              path.isEmpty == pages.isEmpty, MenusCanLookupService(text) else { return }
        let id = UUID().uuidString, raw = text, rev = String(pages.last?.rev ?? 0)
        var payload: String?
        if let at, let page = pages.last {
            guard let data = try? JSONEncoder().encode(Query(page: page, at: at, edits: fields)) else { return }
            payload = String(decoding: data, as: UTF8.self)
        }
        let request = payload
        MenusBeginPreview(id)
        failed = false
        generation = id
        DispatchQueue.global(qos: .userInitiated).async {
            let result = request.map { MenusServiceQuery(id, raw, $0) } ?? MenusServiceDocument(id, raw, path, rev)
            let page = try? JSONDecoder().decode(ServicePage.self, from: Data(result.utf8))
            DispatchQueue.main.async {
                guard generation == id else { return }
                generation = nil
                if let page { fields.removeAll(); pages.append(page) } else { failed = true }
            }
        }
    }

    @ViewBuilder
    private func serviceRow(_ page: ServicePage, _ line: ServicePage.Line, _ i: Int) -> some View {
        let key = String(i)
        if let field = line.field {
            if let kind = line.kind {
                let on = fields[key].map { $0 == "1" } ?? (line.checked == true)
                HStack {
                    Text(verbatim: line.text)
                    Spacer()
                    RowIconButton(icon: on ? "checkmark.circle.fill" : "circle") {
                        if kind == "radio" {
                            for j in page.lines.indices where page.lines[j].field == field { fields[String(j)] = "0" }
                        }
                        fields[key] = on && kind != "radio" ? "0" : "1"
                    }
                }
            } else {
                TextField(line.text, text: Binding(get: { fields[key] ?? line.value ?? "" }, set: { fields[key] = $0 }))
            }
        } else {
            HStack {
                Text(verbatim: line.text).fontWeight(line.heading == true ? .semibold : .regular)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if let path = line.target, pages.count <= 16 {
                    RowIconButton(icon: line.submit == nil ? "ellipsis" : "paperplane") {
                        discover(path: path, at: line.submit == nil ? nil : i)
                    }
                }
            }
        }
    }

    var body: some View {
        ColumnList {
            Block {
                TextField(placeholder, text: Binding(get: { text }, set: { update($0, user: true) }))
                    .addressTyping()
                    .submitLabel(.go)
                    .onSubmit { if MenusServiceLookupEnabled() { discover() } }
                    .onAppear { if !value.isEmpty { update(value, user: false) } }
                    .onChange(of: value) { update($0, user: false) }
                    .rowBehind(blinks: bad, clear: false)
            }
            if generation != nil {
                Bare { ProgressView().controlSize(.small) }
            } else if let page = pages.last {
                Block {
                    if pages.count > 1 {
                        HStack {
                            RowIconButton(icon: "chevron.left") { fields.removeAll(); pages.removeLast(); failed = false }
                            Text(verbatim: pages[pages.count - 2].lines.first?.text ?? "")
                        }
                    }
                    ForEach(page.pins ?? [], id: \.payload) { pin in
                        Toggle(isOn: Binding(get: { pins[pin.payload] ?? pin.on }, set: { value in
                            if MenusSetServiceShortcut(pin.payload, value) { pins[pin.payload] = value }
                        })) { Text(verbatim: pin.label) }
                    }
                    ForEach(page.lines.indices, id: \.self) { i in
                        let line = page.lines[i]
                        serviceRow(page, line, i)
                    }
                }
            } else if edited && !inGhost && MenusCanLookupService(text) {
                Block {
                    HStack {
                        Text(verbatim: MenusServiceLookupName())
                        Spacer()
                        RowIconButton(icon: "magnifyingglass") { discover() }
                    }
                    if !MenusServiceLookupEnabled() {
                        Text(verbatim: MenusServiceLookupNotice()).font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
            if failed {
                Bare { Image(systemName: "exclamationmark.triangle").foregroundStyle(.secondary) }
            }
            Bare {
                HStack(spacing: 12) {
                    RoundCall(icon: "phone", off: text.isEmpty, label: "") { call(ApiWayVoice) }
                    RoundCall(icon: "video", off: text.isEmpty, label: "") { call(ApiWayVideo) }
                    RoundGhost(on: inGhost, off: false, label: MenusGhostMode()) { stopPreview(); pins.removeAll(); fields.removeAll(); pages.removeAll(); inGhost.toggle() }
                }
            }
        }
        .onDisappear { stopPreview() }
        .modifier(ScrollingBackdrop())
        .scrollDismissesKeyboard(.immediately)
    }

    private func call(_ way: Int) {
        stopPreview()
        var e: NSError?
        if !ApiCallAddress(text.trimmingCharacters(in: .whitespaces), way, inGhost, &e) {
            bad = true
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { bad = false }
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
    @ObservedObject private var style = FaceUpdates.shared
    private var ratio: CGFloat { CGFloat(CallviewFaceRatio("", 1)) }
    private var round: Int { CallviewFaceRound("", -1) } // -1: none chosen, the list's own corners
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
    /// list's own), its edges fading as chosen, in blue noise. large: with its
    /// colours moved apart, the shape's neon and motion too. Small portraits keep the effects still.
    /// All read here, as the view is built: a modifier's own reading is not
    /// redone while its inputs stay the same. who: the person shown (their
    /// avatar's uid), who may have a look of their own; "": as everyone.
    func faceShape(of who: String = "", round: Int?, large: Bool = false, stillEffects: Bool = false) -> some View {
        let effects = large || stillEffects
        let split = effects ? CallviewFaceSplit(who) : 0
        return modifier(FaceShaped(who: who, round: round, edge: CallviewFaceEdge(who), noise: CallviewFaceNoise(who), split: split > 0 ? SplitLights(by: split, lights: SplitLights.now(who)) : nil, neon: effects ? CallviewFaceNeon(who) : 0,
                            hue: CallviewFaceHue(who), motion: large ? CallviewFaceMotion(who) : 0))
    }
}

struct FaceShaped: ViewModifier {
    let who: String
    let round: Int?
    let edge: String // the shape's edge as the core names it; empty: a plain rectangle's, its corners round
    let noise: Int // in black and white points so large, 0: not (FillingImage does it)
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
                FaceImage(who: who, edge: edge, round: round, at: at, neon: neon, hue: hue)
                    .padding(-FaceImage.margin) // it shines outside the picture too
                    .allowsHitTesting(false)
            }
        }
    }

    /// The picture in blue noise, its colours moved apart, before it is cut.
    @ViewBuilder private func coloured(_ content: Content) -> some View {
        if let split { content.environment(\.noise, noise).environment(\.split, split) } else { content.environment(\.noise, noise) }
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

    static func now(_ who: String) -> [[CGFloat]] {
        (0..<3).map { i in (0..<3).map { CGFloat(CallviewFaceSplitColour(who, i, $0)) } }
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
private struct NoiseKey: EnvironmentKey { static let defaultValue = 0 }

extension EnvironmentValues {
    var noise: Int {
        get { self[NoiseKey.self] }
        set { self[NoiseKey.self] = newValue }
    }
    var split: SplitLights? {
        get { self[SplitKey.self] }
        set { self[SplitKey.self] = newValue }
    }
}

/// An image in blue noise (look.Noised), filling size: a pixel for each of
/// its points, which the screen makes larger whole.
private struct NoisedImage: View {
    let image: CGImage
    let size: CGSize
    let noise: Int // the points' size: another, and they are made anew
    var split: SplitLights?

    var body: some View {
        if let (img, dot) = made {
            let w = CGFloat(img.width) * dot, h = CGFloat(img.height) * dot
            let shown = split.flatMap { s in Self.larger(img, by: Int(dot * Platform.scale)).map { s.of($0, filling: CGSize(width: w, height: h)) } } ?? img
            Image(decorative: shown, scale: 1).interpolation(.none).resizable()
                .frame(width: w, height: h)
                .frame(width: size.width, height: size.height, alignment: .topLeading)
                .clipped()
        }
    }

    /// The points, and a point's side as the screen measures.
    private var made: (CGImage, CGFloat)? {
        let pw = Int((size.width * Platform.scale).rounded()), ph = Int((size.height * Platform.scale).rounded())
        guard pw > 0, ph > 0 else { return nil }
        let dot = max(1, CallviewFaceNoiseDot(pw, ph, noise))
        let w = (pw + dot - 1) / dot, h = (ph + dot - 1) / dot
        guard let c = Self.layer(w, h) else { return nil }
        let k = max(CGFloat(w) / CGFloat(image.width), CGFloat(h) / CGFloat(image.height))
        let iw = CGFloat(image.width) * k, ih = CGFloat(image.height) * k
        c.interpolationQuality = .medium
        c.draw(image, in: CGRect(x: (CGFloat(w) - iw) / 2, y: (CGFloat(h) - ih) / 2, width: iw, height: ih))
        guard let at = c.data, let out = CallviewFaceNoised(Data(bytes: at, count: w * h * 4), w, h), out.count == w * h * 4,
              let provider = CGDataProvider(data: out as CFData),
              let img = CGImage(width: w, height: h, bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: w * 4, space: CGColorSpaceCreateDeviceRGB(),
                                bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.noneSkipLast.rawValue),
                                provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent) else { return nil }
        return (img, CGFloat(dot) / Platform.scale)
    }

    /// In the screen's pixels: its colours go apart by less than a point.
    private static func larger(_ image: CGImage, by n: Int) -> CGImage? {
        guard n > 1 else { return image }
        guard let c = layer(image.width * n, image.height * n) else { return nil }
        c.interpolationQuality = .none
        c.draw(image, in: CGRect(x: 0, y: 0, width: image.width * n, height: image.height * n))
        return c.makeImage()
    }

    private static func layer(_ w: Int, _ h: Int) -> CGContext? {
        CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4, space: CGColorSpaceCreateDeviceRGB(),
                  bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
    }
}

/// An image filling its place, in blue noise and its colours apart as the
/// shape it is in says.
struct FillingImage: View {
    let image: CGImage
    var smooth = true
    @Environment(\.split) private var split
    @Environment(\.noise) private var noise

    var body: some View {
        if noise > 0 {
            GeometryReader { g in NoisedImage(image: image, size: g.size, noise: noise, split: split) }
        } else if let split {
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
    @Environment(\.noise) private var noise
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        if split != nil || noise > 0 {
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
    var who = "" // whose neon it is: how it moves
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
        let bytes = neon > 0 ? CallviewFaceGlow(who, edge, w, h, Int((Self.margin * k).rounded()), round, hue, neon, at)
            : CallviewFaceMask(edge, w, h, round, at)
        guard let bytes, bytes.count == w * h * 4, let provider = CGDataProvider(data: bytes as CFData),
              let image = CGImage(width: w, height: h, bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: w * 4,
                                  space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
                                  provider: provider, decode: nil, shouldInterpolate: true, intent: .defaultIntent) else { return nil }
        if at == 0 { Self.kept.setObject(Kept(image), forKey: key) }
        return image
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
    @ObservedObject private var style = FaceUpdates.shared
    let avatar: MenuItem.Avatar
    var sidebar = false
    private let look: String // kept as it is drawn: another, drawn again
    static let sidebarSide = Platform.partSide
    private var ratio: CGFloat { CGFloat(CallviewFaceRatio(avatar.uid, 1)) }

    init(avatar: MenuItem.Avatar, sidebar: Bool = false) {
        self.avatar = avatar
        self.sidebar = sidebar
        look = CallviewFaceAll(avatar.uid)
    }

    private var side: CGFloat { sidebar ? Self.sidebarSide : 42 }
    private var width: CGFloat { side * min(1, ratio) }
    private var height: CGFloat { width / ratio }

    var body: some View {
        let round = CallviewFaceRound(avatar.uid, sidebar ? -1 : 100)
        let shaped = picture.faceShape(of: avatar.uid, round: round < 0 ? nil : round, stillEffects: true)
        if sidebar {
            shaped.frame(width: side, height: side)
        } else {
            shaped.padding(.vertical, (34 - height) / 2)
        }
    }

    private var picture: some View {
        Group {
            if let image = photo {
                FillingImage(image: image)
            } else {
                Initials(text: avatar.initials, letters: min(14, width * 0.45), figure: height * 0.45)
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
    var busy = false // another picture being put: the system's spinner over it
    @ObservedObject private var style = FaceUpdates.shared
    private var ratio: CGFloat { CGFloat(CallviewFaceRatio(avatar?.uid ?? "", 1)) }
    private var round: Int { CallviewFaceRound(avatar?.uid ?? "", 100) }
    private let look: String
    static let side: CGFloat = 240 // the most it takes: about the width of a phone held upright over φ
    static let px = side * 3

    init(avatar: MenuItem.Avatar?, busy: Bool = false) {
        self.avatar = avatar
        self.busy = busy
        look = CallviewFaceAll(avatar?.uid ?? "")
    }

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
        .overlay {
            if busy {
                ZStack {
                    Color.black.opacity(0.5)
                    ProgressView().controlSize(.large).colorScheme(.dark) // white
                }
            }
        }
        .faceShape(of: avatar?.uid ?? "", round: round, large: true)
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

/// The system's chooser for a row's kind: a folder's (the system's
/// folders), a contact's (the system's window of contacts: ContactPick.swift),
/// the system's settings of Say opened, else a picture's (Photos or Files).
struct ChooseFile: ViewModifier {
    let kind: String
    @Binding var asked: Bool
    let done: (String?) -> Void

    func body(content: Content) -> some View {
        if kind == "contact" {
            content.modifier(ChooseContact(asked: $asked, done: done))
        } else if kind == "settings" {
            // Why first (the access refused can be given only there), then the
            // system's settings of Say, or not.
            content.alert(CallviewSettingsAsk(), isPresented: $asked) {
                Button(CallviewSettingsOpen()) { openSystemSettings(); done(nil) }
                Button(CallviewSettingsCancel(), role: .cancel) { done(nil) }
            }
        } else if kind == "folder" {
            content.fileImporter(isPresented: $asked, allowedContentTypes: [.folder]) { result in
                if case .success(let url) = result { done(url.path) } else { done(nil) }
            }
        } else {
            content.modifier(ChooseImage(asked: $asked, done: done))
        }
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
        RoundButton(icon: icon == "video" ? "video.fill" : "phone.fill", look: .plain, size: 56, page: true, action: action)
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
        RoundButton(icon: "shield.lefthalf.filled", look: on ? .lit : .plain, size: 56, page: true, action: action)
            .frame(maxWidth: .infinity)
            .disabled(off)
            .accessibilityLabel(label)
            .accessibilityValue(on ? "1" : "0")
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

/// A button that cannot be pressed yet, and its words: darker than what is
/// behind the pages (lighter in the dark), never see-through (desk/paint's
/// NotYet).
enum NotYet {
    static func fill(_ s: ColorScheme) -> Color { s == .dark ? rgb(0x4C4C50) : rgb(0xB9BDBC) }
    static func ink(_ s: ColorScheme) -> Color { s == .dark ? rgb(0xB8B8BD) : rgb(0x4A4D4C) }
    static func rgb(_ c: Int) -> Color {
        Color(red: Double(c >> 16 & 255) / 255, green: Double(c >> 8 & 255) / 255, blue: Double(c & 255) / 255)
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


/// A QR code bypasses all portrait processing, including the face mask.
private struct QRArtwork: View {
    let image: CGImage

    static func load(_ tag: String) -> CGImage? {
        guard let data = MenusPhoto("menu:qr", tag),
              let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        return CGImageSourceCreateImageAtIndex(source, 0, nil)
    }

    var body: some View {
        Image(decorative: image, scale: 1)
            .renderingMode(.original)
            .resizable().interpolation(.none)
            .aspectRatio(1, contentMode: .fit)
            .background(Color.white)
            .frame(maxWidth: 300)
    }
}

private struct MenuQRImage: View {
    let tag: String
    @State private var code: CGImage?
    @State private var failed = false

    var body: some View {
        // A real view must exist before the load task can run.
        ZStack {
            if let code { QRArtwork(image: code) }
            else if failed { Image(systemName: "exclamationmark.triangle") }
            else { ProgressView() }
        }
        .aspectRatio(1, contentMode: .fit)
        .frame(maxWidth: 300)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity)
        .task(id: tag) {
            code = QRArtwork.load(tag)
            failed = code == nil
        }
    }
}

struct InvitationPage: Decodable {
    struct Link: Decodable, Identifiable {
        let key, title, status, name, usage: String
        let active, copied: Bool
        let expires: Int64
        var id: String { key }
    }
    let heading, add, expires, language, copy, copied, share, qr, edit, delete, confirm, failed: String
    let links: [Link]
    let busy: Bool
}

private struct InvitationView: View {
    let place: String
    let data: InvitationPage
    @State private var deleting: InvitationPage.Link?
    @State private var failed = false

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Block {
                HStack {
                    Text(data.add)
                    Spacer()
                    RowIconButton(icon: "plus") { run("", "add") }
                        .accessibilityLabel(data.add)
                }
                .contentShape(Rectangle())
                .rowBehind(blinks: false, clear: false)
            }
            if !data.links.isEmpty {
                HeadedBlock(title: data.heading) {
                    ForEach(data.links) { link in
                        HStack(spacing: 10) {
                            VStack(alignment: .leading, spacing: 2) {
                                if !link.name.isEmpty { Text(link.name) }
                                Text(link.copied ? data.copied : status(link))
                                    .foregroundStyle(link.name.isEmpty ? Color.primary : Color.secondary)
                                if !link.usage.isEmpty {
                                    Text(link.usage).foregroundStyle(.secondary)
                                }
                            }
                            Spacer(minLength: 4)
                            if link.active {
                                RowIconButton(icon: "ellipsis") { run(link.key, "edit") }
                                    .accessibilityLabel(data.edit)
                            } else {
                                RowIconButton(icon: "trash") { deleting = link }
                                    .accessibilityLabel(data.delete)
                            }
                        }
                        .rowBehind(blinks: false, clear: false)
                    }
                }
            }
        }
        .confirmationDialog(data.confirm, isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }),
                            titleVisibility: .visible, presenting: deleting) { link in
            Button(data.delete, role: .destructive) { run(link.key, "delete") }
        } message: { link in Text(link.title) }
        .alert(data.failed, isPresented: $failed) {}
        .task(id: data.links.map(\.expires)) {
            while !Task.isCancelled, let end = data.links.map(\.expires).filter({ $0 > 0 }).min() {
                let seconds = max(1, min(60, Double(end) - Date().timeIntervalSince1970))
                do { try await Task.sleep(nanoseconds: UInt64(seconds * 1e9)) } catch { return }
                SayMenu.shared.refresh()
            }
        }
    }

    private func status(_ link: InvitationPage.Link) -> String {
        guard link.expires > 0 else { return link.status }
        let seconds = Double(link.expires) - Date().timeIntervalSince1970
        guard seconds > 0 else { return link.status }
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = Locale(identifier: data.language)
        formatter.dateTimeStyle = .numeric
        let interval: DateComponents
        if seconds > 86400 { interval = DateComponents(day: Int(ceil(seconds / 86400))) }
        else if seconds > 3600 { interval = DateComponents(hour: Int(ceil(seconds / 3600))) }
        else { interval = DateComponents(minute: Int(ceil(seconds / 60))) }
        return data.expires.replacingOccurrences(of: "%@", with: formatter.localizedString(from: interval))
    }

    private func run(_ key: String, _ action: String) {
        let result = PageviewInvitation(place, key, action)
        if result.isEmpty { failed = true }
        SayMenu.shared.refresh()
    }
}
