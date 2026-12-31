// A call's screen in the system's look, as FaceTime's: our view and the
// peer's as round cornered cards, each with its switches over its picture
// as round glass buttons (ours: the camera, the microphone, ghost mode and
// the end of the call; the peer's: its video and its sound; a tap turns
// them, no menu), the peer's name at the top of its card, the chat as a
// card of bubbles with its line under them. All three fit: the screen is
// theirs; they do not: it scrolls a whole card at a time (a short drag goes
// back, a long one on; the core's callview.Snap), a scroll hiding the
// keyboard. A call being dialled: who, where it is, the red button that
// ends it. The model is the core's (callview: desk/model.Call), the same
// Say's own look draws.
import SwiftUI
import ImageIO
import PhotosUI
import UniformTypeIdentifiers
#if canImport(Api)
import Api // the Go core: a phone's, bound by gomobile (a Mac's: mac/Bridge.swift)
#endif

/// The call's screen as the core's model has it (callview), asked again as
/// it changes.
final class CallScreenModel: NSObject, ObservableObject, CallviewEventsProtocol {
    static let shared = CallScreenModel()
    @Published var version = 0

    func start() { CallviewStart(self) }

    /// Shown again: what the core has changed outside the model (CallKit's mute).
    func refresh() { DispatchQueue.main.async { self.version += 1 } }

    func changed() {
        DispatchQueue.main.async {
            self.version += 1
            Platform.microphone(CallviewOn(ApiCallMic))
        }
    }

    struct Caption: Decodable {
        var line: String
        var a: String
        var v: String
        var fps: String
        var audio: String?
        var video: String?
        var off: String? // our microphone is off, and we speak
    }
    struct Ping: Decodable {
        var path: String?
        var latency: String?
    }
    struct Who: Decodable {
        var name: String?
        var label: String?
        var host: String
        var avatar: MenuItem.Avatar?

        var uid: String { avatar?.uid ?? "" } // whose look (faceShape(of:)); "": as everyone
        var displayName: String {
            let person = name?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let title = person.isEmpty ? host : person
            let device = label?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            guard !device.isEmpty, device != title else { return title }
            return "\(title) · \(device)"
        }
    }
    struct Dial: Decodable {
        var head: String
        var target: String?
        var detail: String?
    }
    struct Line: Decodable {
        struct Act: Decodable {
            var key: String  // accept, decline, cancel
            var text: String
        }
        var text: String
        var local: Bool?
        var acts: [Act]? // a file's: take, decline or stop it now
    }
    struct Layout: Decodable {
        struct Rect: Decodable { var x, y, w, h: Int }
        var panes: [Rect]
        var across: Bool // left to right, the scroll sideways
        var length: Int  // all of them, along the way they stand
        var stops: [Int]
    }

    func caption(peer: Bool) -> Caption? { decode(CallviewCaption(peer)) }
    var who: Who? { decode(CallviewWho()) }
    var ping: Ping? { decode(CallviewPing()) }
    var dial: Dial? { decode(CallviewDialing()) }
    var messages: [Line] { decode(CallviewMessages()) ?? [] }

    private func decode<T: Decodable>(_ s: String?) -> T? {
        guard let s, !s.isEmpty, let d = s.data(using: .utf8) else { return nil }
        return try? JSONDecoder().decode(T.self, from: d)
    }
}

/// The call: being dialled (who, where it is, the end button) or talking.
struct CallScreen: View {
    @ObservedObject var core = Core.shared
    @ObservedObject var menu = SayMenu.shared // its steps: the dialling's step changed
    @ObservedObject var model = CallScreenModel.shared

    var body: some View {
        Group {
            if !core.inCall {
                DialView(who: model.who, dial: model.dial)
            } else {
                CallView()
            }
        }
        // a Mac's: Messages' thread's backdrop, as the menu's right side
        .background { if Platform.threadBehind { ThreadBackdrop(offset: 0) } else { Color.page.ignoresSafeArea() } }
    }
}

/// A call being dialled, as FaceTime's: the picture, the name, where it
/// is, and the red round button that ends it.
struct DialView: View {
    let who: CallScreenModel.Who?
    let dial: CallScreenModel.Dial?

    var body: some View {
        CallingView(avatar: who?.avatar, name: who?.name ?? dial?.target ?? "", label: who?.label,
                    head: dial?.head, detail: dial?.detail) {
            #if os(macOS)
            CallingButton(icon: "phone.down.fill", tint: .red) { ApiHangUp() }.keyboardShortcut(.cancelAction)
            #else
            EndButton { ApiHangUp() }
            #endif
        }
    }
}

/// A call not yet talked, made or coming in: the person's picture, their
/// name, what goes on, and the round buttons for it.
struct CallingView<Buttons: View>: View {
    let avatar: MenuItem.Avatar?
    let name: String
    let label: String?
    let head: String?
    var detail: String?
    @ViewBuilder let buttons: () -> Buttons

    var body: some View {
        #if os(macOS)
        GeometryReader { g in
            let compact = g.size.height < 500
            VStack(spacing: 0) {
                PictureView(avatar: avatar)
                    .padding(.bottom, compact ? 0 : 8)
                    .layoutPriority(-1)
                Text(name)
                    .font(.largeTitle.weight(.semibold))
                    .lineLimit(2).truncationMode(.middle)
                if let label, !label.isEmpty {
                    Text(label).font(.title3).foregroundStyle(.secondary)
                        .lineLimit(1).padding(.top, 4)
                }
                VStack(spacing: 4) {
                    if let head, !head.isEmpty {
                        Text(head).font(.headline)
                    }
                    if let detail, !detail.isEmpty {
                        Text(detail).foregroundStyle(.secondary).lineLimit(2)
                    }
                }
                .padding(.top, compact ? 10 : 18)
                HStack(spacing: 40) { buttons() }
                    .padding(.top, compact ? 12 : min(44, g.size.height * 0.055))
            }
            .multilineTextAlignment(.center)
            .padding(.horizontal, 24)
            .padding(.vertical, 12)
            .frame(width: g.size.width, height: g.size.height)
        }
        #else
        VStack(spacing: 16) {
            Spacer()
            PictureView(avatar: avatar).layoutPriority(-1)
            Text(name).font(.largeTitle.weight(.semibold)).multilineTextAlignment(.center)
            if let label, !label.isEmpty { Text(label).font(.title3).foregroundStyle(.secondary) }
            Text([head ?? "", detail ?? ""].filter { !$0.isEmpty }.joined(separator: "\n"))
                .font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center)
            Spacer()
            HStack(spacing: 40) { buttons() }.padding(.bottom, 48)
        }
        .padding(.horizontal, 24)
        .frame(maxWidth: .infinity)
        #endif
    }
}

#if os(macOS)
/// A round button of such a call: of its colour, else (nil) the page's.
struct CallingButton: View {
    let icon: String
    let tint: Color?
    let action: () -> Void

    var body: some View {
        RoundButton(icon: icon, look: tint == nil ? .plain : tint == .red ? .end : .accept, size: 64, page: true, action: action)
    }
}
#endif

/// A person's picture, in the shape people are shown in (its own: a circle),
/// as large whatever its shape: their card's, else their initials, else a
/// figure.
struct Portrait: View {
    let who: CallScreenModel.Who?
    let size: CGFloat
    @ObservedObject private var style = FaceUpdates.shared
    private var ratio: CGFloat { CGFloat(CallviewFaceRatio(who?.uid ?? "", 1)) }
    private var round: Int { CallviewFaceRound(who?.uid ?? "", 100) }

    private var width: CGFloat { size * ratio.squareRoot() }
    private var height: CGFloat { size / ratio.squareRoot() }

    var body: some View {
        PortraitImage(who: who, width: width, height: height)
            .faceShape(of: who?.uid ?? "", round: round)
    }
}

/// A centre crop without a mask. A full-size portrait uses the video's mask.
private struct PortraitImage: View {
    let who: CallScreenModel.Who?
    let width, height: CGFloat
    private var size: CGFloat { (width * height).squareRoot() }

    var body: some View {
        Group {
            if let image = photo {
                FillingImage(image: image)
            } else {
                Initials(text: who?.avatar?.initials, letters: size * 0.4, figure: size * 0.45)
            }
        }
        .frame(width: width, height: height)
        .clipped()
    }

    private var photo: CGImage? {
        guard let a = who?.avatar else { return nil }
        return CardPhoto.of(a, width: width * Platform.scale, height: height * Platform.scale)
    }
}

/// Keep the symbol and its backing together so even a bright video frame
/// behind dark-mode glass cannot wash out the controls.
struct RoundButton: View {
    enum Look { case plain, off, lit, end, accept }
    let icon: String
    let look: Look
    var size: CGFloat = 52
    var page = false // on a page, no video behind: a solid disc with an edge, the pattern never through it
    let action: () -> Void
    @Environment(\.colorScheme) private var scheme
    @Environment(\.isEnabled) private var enabled

    private var dark: Bool { (scheme == .dark) != (look == .lit) }

    private var ink: Color {
        switch look {
        case .end, .accept: return .white
        case .off:
            return dark ? Color(red: 1, green: 0.58, blue: 0.58) : Color(red: 0.65, green: 0.03, blue: 0.08)
        default: return dark ? .white : .black
        }
    }

    var body: some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: size * 0.38, weight: .semibold))
                .foregroundStyle(ink.opacity(enabled ? 1 : 0.62))
                .frame(width: size, height: size)
                .background { back }
                .contentShape(Circle())
        }
        .buttonStyle(RoundStyle())
    }

    // Keep the backing opaque enough even when the action is unavailable.
    private struct RoundStyle: ButtonStyle {
        func makeBody(configuration: Configuration) -> some View {
            configuration.label.scaleEffect(configuration.isPressed ? 0.95 : 1)
        }
    }

    @ViewBuilder private var back: some View {
        switch look {
        case .end:
            Circle().fill(Color(red: 0.83, green: 0.1, blue: 0.14))
        case .accept:
            Circle().fill(Color(red: 0.02, green: 0.49, blue: 0.24))
        default:
            if page {
                Circle().fill(look == .lit ? (dark ? Color.black : .white) : dark ? NotYet.rgb(0x303033) : .white)
                    .overlay { Circle().strokeBorder((dark ? Color.white : .black).opacity(0.22), lineWidth: 0.75) }
            } else {
                glass.overlay {
                    // Leave the glass rim clear. The centre sets a lower bound
                    // on contrast even when the underlying image changes.
                    Circle().inset(by: 1).fill((dark ? Color.black : .white).opacity(look == .lit ? 0.85 : 0.7))
                    Circle().strokeBorder((dark ? Color.white : .black).opacity(0.22), lineWidth: 0.75)
                }
            }
        }
    }

    @ViewBuilder private var glass: some View {
        if #available(iOS 26.0, macOS 26.0, *) {
            Color.clear.glassEffect(Glass.regular.interactive(enabled), in: Circle())
        } else {
            Circle().fill(.ultraThinMaterial)
        }
    }
}

/// The red round button that ends a call (dialled or talking).
struct EndButton: View {
    var size: CGFloat = 72
    let action: () -> Void

    var body: some View { RoundButton(icon: "xmark", look: .end, size: size, action: action) }
}

/// The call talking: the cards laid out by the core, scrolled a card at a
/// time when they do not all fit; each view's switches on its card.
struct CallView: View {
    @State private var editing = false

    static let pad: CGFloat = 12
    static let corner: CGFloat = 22

    // On its side the cards go down to the screen's bottom: the home
    // indicator's strip is not kept clear (it is, upright, for the chat's
    // line typed in).
    var body: some View {
        GeometryReader { screen in
            cards.ignoresSafeArea(.container, edges: screen.size.width > screen.size.height ? .bottom : [])
        }
    }

    private var cards: some View {
        GeometryReader { g in
            let w = g.size.width - 2 * Self.pad, h = g.size.height - 2 * Self.pad
            let l = layout(w: w, h: h)
            let size = l.across ? CGSize(width: CGFloat(l.length), height: h) : CGSize(width: w, height: CGFloat(l.length))
            SnapScroll(size: CGSize(width: size.width + 2 * Self.pad, height: size.height + 2 * Self.pad), across: l.across, stops: l.stops.map { CGFloat($0) }, toEnd: editing) {
                ZStack(alignment: .topLeading) {
                    card(l.panes[0], cut: !glows(nil)) { VideoCard(pane: CallviewSelf) }
                    card(l.panes[1], cut: !glows(CallScreenModel.shared.who)) { VideoCard(pane: CallviewPeer) }
                    card(l.panes[2], cut: true) { ChatCard(editing: $editing) }
                }
                .frame(width: size.width, height: size.height, alignment: .topLeading) // the cards where the core put them
                .padding(Self.pad)
            }
        }
    }

    /// The panes on a screen w x h: the views in the shape people are shown in (a square), the chat at least a
    /// third of the screen along the way they stand; a tablet's, the views
    /// side by side, the chat under them at least a third of its short side
    /// (held on its side as upright, the views as wide as the screen lets).
    private func layout(w: CGFloat, h: CGFloat) -> CallScreenModel.Layout {
        let pair = Platform.wide
        let s = CallviewLayout(Int(w), Int(h), Int((pair ? min(w, h) : max(w, h)) / 3), Int(Self.pad), pair)
        if let d = s.data(using: .utf8), let l = try? JSONDecoder().decode(CallScreenModel.Layout.self, from: d) { return l }
        return .init(panes: Array(repeating: .init(x: 0, y: 0, w: Int(w), h: Int(h)), count: 3), across: false, length: Int(h), stops: [0])
    }

    /// The views' neon outline shines past their edges: not cut to the card then (the picture has its own shape).
    private func glows(_ who: CallScreenModel.Who?) -> Bool { CallviewFaceNeon(who?.uid ?? "") > 0 }

    private func card<V: View>(_ r: CallScreenModel.Layout.Rect, cut: Bool, @ViewBuilder _ v: () -> V) -> some View {
        v()
            .frame(width: CGFloat(r.w), height: CGFloat(r.h))
            .clipShape(RoundedRectangle(cornerRadius: cut ? Self.corner : 0, style: .continuous).inset(by: cut ? 0 : -FaceImage.margin))
            .contentShape(Rectangle())
            .offset(x: CGFloat(r.x), y: CGFloat(r.y))
    }
}

/// A view's card: its picture filling it; over it, at the right, its
/// switches as round buttons (ours: the camera, the microphone, ghost mode
/// and the end of the call; the peer's: its video and its sound).
struct VideoCard: View {
    @ObservedObject private var style = FaceUpdates.shared
    let pane: Int
    @ObservedObject var model = CallScreenModel.shared

    private var peer: Bool { pane == CallviewPeer }
    private var shown: String { peer ? model.who?.uid ?? "" : "" } // whose look: the peer may have their own

    var body: some View {
        Picture(peer: peer, who: model.who, on: CallviewOn(peer ? ApiCallVideo : ApiCallCamera))
        .faceShape(of: shown, round: CallviewFaceRound(shown, 0), large: true) // the picture alone: the buttons over it stay whole
        // A scaled-to-fill picture can extend over the other card's buttons even when clipped.
        .allowsHitTesting(false)
        .overlay {
            // The switches, as large as the card has room for (five of ours
            // in a low card: smaller, never past its top and bottom); i over them shows the figures (this view's,
            // kept from call to call) at the left of what they go with:
            // the route and the ping by i, the frames a second and the
            // video's rate by the camera's switch (the peer's: its
            // video's), the sound's by the microphone's (its sound's).
            GeometryReader { g in
                let n: CGFloat = peer ? 3 : 5, gap: CGFloat = 10
                let s = max(24, min(52, (g.size.height - 2 * gap - (n - 1) * gap) / n))
                TimelineView(.periodic(from: .now, by: 1)) { _ in
                    let now = info || !peer ? model.caption(peer: peer) : nil
                    let c = info ? now : nil
                    let p = info ? model.ping : nil
                    VStack(alignment: .trailing, spacing: gap) {
                        row([p?.path ?? "", p?.latency ?? ""].filter { !$0.isEmpty }.joined(separator: " ")) {
                            RoundButton(icon: "info", look: info ? .lit : .plain, size: s) { info.toggle() }
                        }
                        if peer {
                            row(c?.fps, c?.video) { Switch(key: ApiCallVideo, on: "eye.fill", off: "eye.slash.fill", size: s) }
                            row(c?.audio) { Switch(key: ApiCallSound, on: "speaker.wave.2.fill", off: "speaker.slash.fill", size: s) }
                        } else {
                            row(c?.fps, c?.video) { Switch(key: ApiCallCamera, on: "video.fill", off: "video.slash.fill", size: s) }
                            row(now?.off ?? c?.audio) { Switch(key: ApiCallMic, on: "mic.fill", off: "mic.slash.fill", size: s) }
                            RoundButton(icon: "shield.lefthalf.filled", look: CallviewOn(ApiCallGhost) ? .lit : .plain, size: s) {
                                CallviewTurn(ApiCallGhost)
                            }
                            EndButton(size: s) { CallviewTurn(ApiCallHangUp) }
                        }
                    }
                }
                .padding(gap)
                .frame(width: g.size.width, height: g.size.height, alignment: .trailing)
            }
        }
    }

    @AppStorage("callInfoSelf") private var infoSelf = false
    @AppStorage("callInfoPeer") private var infoPeer = false
    private var info: Bool {
        get { peer ? infoPeer : infoSelf }
        nonmutating set { if peer { infoPeer = newValue } else { infoSelf = newValue } }
    }

    /// A switch with its figures at its left (none: nothing, or switched off).
    private func row<B: View>(_ figures: String?..., @ViewBuilder button: () -> B) -> some View {
        HStack(spacing: 6) {
            ForEach(Array(figures.compactMap { $0 }.filter { !$0.isEmpty }.enumerated()), id: \.offset) { Chip(text: $0.element) }
            button()
        }
    }

}

/// A figure apart in a glass capsule: "23 fps", "12 kBps", "P2P 42 ms".
struct Chip: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.caption.monospacedDigit().weight(.semibold)).lineLimit(1)
            .padding(.horizontal, 10).padding(.vertical, 6)
            .background { GlassCapsule() }
    }
}

/// Glass in a capsule (Liquid Glass from iOS 26).
struct GlassCapsule: View {
    var body: some View {
        if #available(iOS 26.0, macOS 26.0, *) {
            Color.clear.glassEffect(.regular, in: Capsule())
        } else {
            Capsule().fill(.ultraThinMaterial)
        }
    }
}

/// A view's picture as it comes (the only part a frame draws again); none
/// yet, or switched off: the person's portrait on the snow (ours: a figure).
struct Picture: View {
    let peer: Bool
    let who: CallScreenModel.Who?
    let on: Bool // the video shown (theirs) or sent (ours): off, the last frame is not
    @ObservedObject var frames = Frames.shared

    // The card's size, whatever the frame's shape: a frame other than the
    // card's fills it, cut (an overlay, not laid out with the card: the
    // buttons over the card stay on it).
    var body: some View {
        Color.black
            .overlay {
                if on, let image = peer ? frames.peer : frames.me {
                    FillingImage(image: image)
                } else if !CallviewFaceEdge(peer ? who?.uid ?? "" : "").isEmpty {
                    GeometryReader { g in
                        PortraitImage(who: peer ? who : nil, width: g.size.width, height: g.size.height)
                    }
                } else {
                    Snow().overlay {
                        GeometryReader { g in
                            Portrait(who: peer ? who : nil, size: min(g.size.width, g.size.height) / 2)
                                .frame(maxWidth: .infinity, maxHeight: .infinity)
                        }
                    }
                }
            }
            .clipped()
    }
}

/// The no-signal snow (the core's, as Say's window draws it): at the
/// peer's video's pixels, new at each of the screen's frames, as the
/// window's at each of its own: under a portrait while there is no video.
struct Snow: View {
    var body: some View {
        TimelineView(.animation) { _ in
            let w = Int(ApiVideoWidth), h = Int(ApiVideoHeight)
            if let image = PeerVideo.shared.image(w, h, ApiNoise(w, h)) {
                FillingImage(image: image, smooth: false)
            }
        }
        .clipped()
    }
}

/// A view's switch as a round button: on, its icon white on glass; off,
/// the crossed one red (as FaceTime's).
struct Switch: View {
    let key: String
    let on: String
    let off: String
    var size: CGFloat = 52
    @ObservedObject var model = CallScreenModel.shared

    var body: some View {
        let isOn = CallviewOn(key)
        RoundButton(icon: isOn ? on : off, look: isOn ? .plain : .off, size: size) { CallviewTurn(key) }
    }
}

/// The chat as a card: the conversation as bubbles (ours at the right,
/// blue), the line to type under it with its send button.
struct ChatCard: View {
    @Binding var editing: Bool
    @ObservedObject var model = CallScreenModel.shared
    @State private var text = ""
    @FocusState private var focused: Bool
    @State private var pickPhoto = false
    @State private var pickFile = false

    var body: some View {
        let lines = model.messages
        VStack(spacing: 0) {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(spacing: 6) {
                        ForEach(Array(lines.enumerated()), id: \.offset) { i, m in
                            Bubble(text: m.text, ours: m.local == true, acts: m.acts ?? []).id(i)
                        }
                    }
                    .padding(12)
                }
                .scrollDismissesKeyboard(.immediately) // a scroll hides the keyboard
                .onChange(of: lines.count) { n in
                    if n > 0 { withAnimation { proxy.scrollTo(n - 1, anchor: .bottom) } }
                }
            }
            HStack(alignment: .bottom, spacing: 8) {
                // A file to send: a photo or a video from the library, or
                // one from Files.
                Menu {
                    Button { pickPhoto = true } label: { Label(CallviewAttachPhoto(), systemImage: "photo.on.rectangle") }
                    Button { pickFile = true } label: { Label(CallviewAttachFile(), systemImage: "folder") }
                } label: {
                    Image(systemName: "paperclip").font(.system(size: 22)).frame(width: 32, height: 36)
                }
                .iconMenu(size: 22)
                .disabled(!CallviewCanSend())
                TextField(CallviewPlaceholder(), text: $text, axis: .vertical)
                    .lineLimit(1...4)
                    .plainField()
                    .focused($focused)
                    .padding(.horizontal, 12).padding(.vertical, 8)
                    .background(Capsule().stroke(Color.grey3))
                    .onAppear { text = CallviewInput() }
                    .onChange(of: text) { CallviewSetInput($0) }
                    .onSubmit(send)
                Button(action: send) {
                    Image(systemName: "arrow.up.circle.fill")
                        .font(.system(size: 32))
                        .foregroundStyle(.white, Color(red: 0.04, green: 0.35, blue: 0.78))
                }
                .iconButton()
                .disabled(!CallviewCanSend() || text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            .padding(10)
        }
        .background(Color.card)
        .onChange(of: focused) { editing = $0 }
        .modifier(AttachPickers(photo: $pickPhoto, file: $pickFile))
    }

    private func send() {
        CallviewSend()
        text = CallviewInput()
    }
}

/// The choosers of a file to send to the peer (both looks' chats): a
/// photo or a video from the library, or a file from Files; send: the
/// copy's path (the system look's: sent; Say's window: its chooser's
/// answer).
struct AttachPickers: ViewModifier {
    @Binding var photo: Bool
    @Binding var file: Bool
    var send: (String) -> Void = { CallviewSendFile($0) }
    @State private var item: PhotosPickerItem?

    func body(content: Content) -> some View {
        content
            .photosPicker(isPresented: $photo, selection: $item, matching: .any(of: [.images, .videos]))
            .onChange(of: item) { picked in
                guard let picked else { return }
                item = nil
                Task { if let url = await Attachment.copy(picked) { send(url.path) } }
            }
            .fileImporter(isPresented: $file, allowedContentTypes: [.item]) { result in
                if case .success(let url) = result, let copy = Attachment.copy(url) { send(copy.path) }
            }
    }
}

/// A file to send, copied where the core reads it while it goes (the
/// app's temporary folder, a folder of its own each, its name kept).
enum Attachment {
    /// A photo or video from the library: the file it is (a video not
    /// held in memory), else its data.
    static func copy(_ item: PhotosPickerItem) async -> URL? {
        if let f = try? await item.loadTransferable(type: Picked.self) { return f.url }
        guard let data = try? await item.loadTransferable(type: Data.self) else { return nil }
        let ext = item.supportedContentTypes.first?.preferredFilenameExtension ?? "jpg"
        let url = place("Photo.\(ext)")
        return (try? data.write(to: url)) != nil ? url : nil
    }

    /// A file from Files (outside the app: reached while it is copied).
    static func copy(_ from: URL) -> URL? {
        let reached = from.startAccessingSecurityScopedResource()
        defer { if reached { from.stopAccessingSecurityScopedResource() } }
        let url = place(from.lastPathComponent)
        return (try? FileManager.default.copyItem(at: from, to: url)) != nil ? url : nil
    }

    /// A picture (HEIC, PNG, any the system reads) as a JPEG beside it:
    /// the core reads JPEG, PNG and GIF.
    static func jpeg(_ url: URL) -> URL? {
        guard let source = CGImageSourceCreateWithURL(url as CFURL, nil), let image = CardPhoto.upright(source) else { return nil }
        let out = place("Picture.jpg")
        guard let to = CGImageDestinationCreateWithURL(out as CFURL, UTType.jpeg.identifier as CFString, 1, nil) else { return nil }
        CGImageDestinationAddImage(to, image, [kCGImageDestinationLossyCompressionQuality: 0.9] as CFDictionary)
        return CGImageDestinationFinalize(to) ? out : nil
    }

    static func place(_ name: String) -> URL {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("send").appendingPathComponent(UUID().uuidString)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir.appendingPathComponent(name)
    }

    /// A library's item as the file it is.
    struct Picked: Transferable {
        let url: URL
        static var transferRepresentation: some TransferRepresentation {
            FileRepresentation(importedContentType: .item) { got in
                let url = Attachment.place(got.file.lastPathComponent)
                try FileManager.default.copyItem(at: got.file, to: url)
                return Picked(url: url)
            }
        }
    }
}

/// A message as a bubble: ours at the right on blue, the peer's at the
/// left on grey.
struct Bubble: View {
    let text: String
    let ours: Bool
    var acts: [CallScreenModel.Line.Act] = []

    var body: some View {
        HStack {
            if ours { Spacer(minLength: 48) }
            VStack(alignment: ours ? .trailing : .leading, spacing: 6) {
                Text(text)
                    .padding(.horizontal, 12).padding(.vertical, 8)
                    .foregroundStyle(ours ? Color.white : Color.primary)
                    .background(RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .fill(ours ? Color.blue : Color.grey5))
                if !acts.isEmpty { // a file's: the system's buttons, take it the one stressed
                    HStack(spacing: 8) {
                        ForEach(acts, id: \.key) { a in
                            if a.key == "accept" {
                                Button(a.text) { _ = CallviewFileAct(ours, a.key) }.buttonStyle(.borderedProminent)
                            } else {
                                Button(a.text, role: .destructive) { _ = CallviewFileAct(ours, a.key) }.buttonStyle(.bordered)
                            }
                        }
                    }
                }
            }
            if !ours { Spacer(minLength: 48) }
        }
    }
}

/// The call's pictures as they come, apart from the rest of the screen: a
/// frame draws its picture alone.
final class Frames: ObservableObject {
    static let shared = Frames()
    @Published var peer: CGImage?  // the peer's picture in a call
    @Published var me: CGImage?    // our camera's
}

/// The call's pictures: the core's RGBA frames to the screen.
final class PeerVideo: NSObject, ApiVideoProtocol {
    static let shared = PeerVideo()
    private let space = CGColorSpaceCreateDeviceRGB()

    func image(_ width: Int, _ height: Int, _ rgba: Data?) -> CGImage? {
        guard let rgba, width > 0, height > 0,
              let provider = CGDataProvider(data: rgba as CFData),
              let cg = CGImage(width: width, height: height, bitsPerComponent: 8, bitsPerPixel: 32,
                               bytesPerRow: width * 4, space: space,
                               bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.noneSkipLast.rawValue),
                               provider: provider, decode: nil, shouldInterpolate: true, intent: .defaultIntent)
        else { return nil }
        return cg
    }

    func frame(_ width: Int, height: Int, rgba: Data?) {
        guard let img = image(width, height, rgba) else { return }
        DispatchQueue.main.async { Frames.shared.peer = img }
    }

    func self_(_ width: Int, height: Int, rgba: Data?) {
        guard let img = image(width, height, rgba) else { return }
        DispatchQueue.main.async { Frames.shared.me = img }
    }

    /// No frames for a while (the camera off, the video lost): the picture
    /// goes, the person's portrait or the crossed camera shows, not the
    /// last frame frozen.
    func gone(_ peer: Bool) {
        DispatchQueue.main.async {
            if peer { Frames.shared.peer = nil } else { Frames.shared.me = nil }
        }
    }
}
