import AppKit
// The Go core as the screens (Menu.swift, CallScreen.swift) know it: on a
// phone gomobile makes these functions, named by package and function; a
// Mac's Say is a Go program that opened this library, so here they ask it
// (desk/apple's Go: the same names, the arguments as a JSON array, the answer
// {"v": value, "e": error}, and bytes beside it). What Go tells comes to
// sayEvent.
import Foundation

typealias GoCall = @convention(c) (UnsafePointer<CChar>, UnsafePointer<CChar>, UnsafeMutablePointer<UnsafeMutableRawPointer?>,
                                   UnsafeMutablePointer<Int>) -> UnsafeMutablePointer<CChar>?

enum Go {
    nonisolated(unsafe) static var call: GoCall?

    struct Answer {
        var value: Any?
        var data: Data?
        var error: String?
        var string: String { value as? String ?? "" }
        var bool: Bool { value as? Bool ?? false }
        var int: Int { (value as? NSNumber)?.intValue ?? 0 }
        var double: Double { (value as? NSNumber)?.doubleValue ?? 0 }

        /// Done; else the error is given, as gomobile's functions do.
        func done(_ e: NSErrorPointer) -> Bool {
            guard let error else { return true }
            e?.pointee = NSError(domain: "say", code: 1, userInfo: [NSLocalizedDescriptionKey: error])
            return false
        }
    }

    @discardableResult static func ask(_ name: String, _ args: Any...) -> Answer {
        guard let call, let js = try? JSONSerialization.data(withJSONObject: args), let text = String(data: js, encoding: .utf8) else {
            return Answer(error: "no core")
        }
        var bytes: UnsafeMutableRawPointer?
        var n = 0
        guard let out = call(name, text, &bytes, &n) else { return Answer(error: "no answer") }
        defer { free(out) }
        var a = Answer()
        if let bytes { a.data = Data(bytesNoCopy: bytes, count: n, deallocator: .free) }
        let d = Data(bytes: out, count: strlen(out))
        if let o = try? JSONSerialization.jsonObject(with: d) as? [String: Any] {
            a.value = o["v"]
            a.error = o["e"] as? String
        }
        return a
    }
}

// ---- api

let ApiWayVoice = Go.ask("api.WayVoice").int
let ApiWayVideo = Go.ask("api.WayVideo").int
let ApiVideoWidth = Int64(Go.ask("api.VideoWidth").int)
let ApiVideoHeight = Int64(Go.ask("api.VideoHeight").int)
let ApiCallMic = Go.ask("api.CallMic").string
let ApiCallCamera = Go.ask("api.CallCamera").string
let ApiCallGhost = Go.ask("api.CallGhost").string
let ApiCallHangUp = Go.ask("api.CallHangUp").string
let ApiCallSound = Go.ask("api.CallSound").string
let ApiCallVideo = Go.ask("api.CallVideo").string

func MenusOpenURL(_ link: String?, _ e: NSErrorPointer) -> String { let a = Go.ask("menus.OpenURL", link ?? ""); return a.done(e) ? a.string : "" }
func MenusOpenCard(_ path: String?, _ e: NSErrorPointer) -> Bool { Go.ask("menus.OpenCard", path ?? "").done(e) }
func ApiCallAddress(_ addr: String?, _ way: Int, _ inGhost: Bool, _ e: NSErrorPointer) -> Bool { Go.ask("api.CallAddress", addr ?? "", way, inGhost).done(e) }
func MenusBeginPreview(_ id: String?) { Go.ask("menus.BeginPreview", id ?? "") }
func MenusCancelPreview(_ id: String?) { Go.ask("menus.CancelPreview", id ?? "") }
func MenusSetServiceShortcut(_ payload: String, _ on: Bool) -> Bool {
    Go.ask("menus.SetServiceShortcut", payload, on).bool
}

func MenusServiceQuery(_ id: String, _ address: String, _ payload: String) -> String {
    Go.ask("menus.ServiceQuery", id, address, payload).string
}

func MenusServiceDocument(_ id: String, _ address: String, _ path: String, _ rev: String) -> String {
    Go.ask("menus.ServiceDocument", id, address, path, rev).string
}
func MenusServiceLookupEnabled() -> Bool { Go.ask("menus.ServiceLookupEnabled").bool }
func MenusServiceLookupName() -> String { Go.ask("menus.ServiceLookupName").string }
func MenusServiceLookupNotice() -> String { Go.ask("menus.ServiceLookupNotice").string }
func MenusCanLookupService(_ raw: String) -> Bool { Go.ask("menus.CanLookupService", raw).bool }
func MenusGhostMode() -> String { Go.ask("menus.GhostMode").string }
func MenusWalled() -> Bool { Go.ask("menus.Walled").bool }
func ApiHangUp() { Go.ask("api.HangUp") }
func MenusPairingHint() -> String { Go.ask("menus.PairingHint").string }
func MenusPairingCameraError() -> String { Go.ask("menus.PairingCameraError").string }
func MenusPairingCode(_ s: String) -> Bool { Go.ask("menus.PairingCode", s).bool }
func MenusPhoto(_ uid: String?, _ tag: String?) -> Data? { Go.ask("menus.Photo", uid ?? "", tag ?? "").data }
func ApiNoise(_ w: Int, _ h: Int) -> Data? { Go.ask("api.Noise", w, h).data }

protocol MenusClipboardProtocol: AnyObject {
    func copy(_ text: String?)
    func copyFile(_ path: String?)
}
protocol ApiFramesProtocol: AnyObject { func frame(_ width: Int, height: Int, rgba: Data?) }
protocol ApiVideoProtocol: ApiFramesProtocol {
    func self_(_ width: Int, height: Int, rgba: Data?)
    func gone(_ peer: Bool)
}


/// Our video watched.
final class ApiWatching {
    let id: Int
    init(_ id: Int) { self.id = id }
    func stop() {
        Heard.set { $0.frames[id] = nil }
        Go.ask("watch.stop", id)
    }
}
func ApiWatchOwn(_ f: ApiFramesProtocol?) -> ApiWatching? {
    let id = Heard.set { h -> Int in
        h.last += 1
        h.frames[h.last] = f
        return h.last
    }
    Go.ask("watch.own", id)
    return ApiWatching(id)
}

// ---- pageview: the menu as the model shows it (desk/pageview)

protocol PageviewEventsProtocol: AnyObject {
    func changed()
    func sound(_ name: String?)
    func show(_ on: Bool)
    func share(_ what: String?)
    func chooseFile(_ kind: String?)
    func ask(_ question: String?)
}
func PageviewStart(_ ev: PageviewEventsProtocol?) {
    Heard.set { $0.page = ev }
    Go.ask("pageview.Start")
}
func PageviewStop() {
    Heard.set { $0.page = nil }
    Go.ask("pageview.Stop")
}
func PageviewScreen(_ width: Int) -> String { Go.ask("pageview.Screen", width).string }
func PageviewTab(_ key: String?) { Go.ask("pageview.Tab", key ?? "") }
func PageviewPart(_ key: String?) { Go.ask("pageview.Part", key ?? "") }
func PageviewPartAbout(_ key: String?) { Go.ask("pageview.PartAbout", key ?? "") }
func PageviewBack() { Go.ask("pageview.Back") }
func PageviewPlus() { Go.ask("pageview.Plus") }
func PageviewInvitation(_ place: String, _ key: String, _ action: String) -> String { Go.ask("pageview.Invitation", place, key, action).string }
func PageviewPress(_ place: String?, _ i: Int) { Go.ask("pageview.Press", place ?? "", i) }
func PageviewFurther(_ place: String?, _ i: Int) { Go.ask("pageview.Further", place ?? "", i) }
func PageviewChoose(_ place: String?, _ i: Int, _ k: Int) { Go.ask("pageview.Choose", place ?? "", i, k) }
func PageviewEditChoice(_ place: String?, _ i: Int) { Go.ask("pageview.EditChoice", place ?? "", i) }
func PageviewConfirm(_ place: String?, _ i: Int) { Go.ask("pageview.Confirm", place ?? "", i) }
func PageviewConfirmMore(_ place: String?, _ i: Int, _ k: Int) { Go.ask("pageview.ConfirmMore", place ?? "", i, k) }
func PageviewMore(_ place: String?, _ i: Int, _ k: Int) { Go.ask("pageview.More", place ?? "", i, k) }
func PageviewSetField(_ path: String?, _ value: String?, _ done: Bool) { Go.ask("pageview.SetField", path ?? "", value ?? "", done) }
func PageviewTyping(_ path: String?, _ text: String?) { Go.ask("pageview.Typing", path ?? "", text ?? "") }
func PageviewChosen(_ path: String?) { Go.ask("pageview.Chosen", path ?? "") }
func PageviewAnswer(_ yes: Bool) { Go.ask("pageview.Answer", yes) }
func PageviewAt() -> String { Go.ask("pageview.At").string }
func PageviewGoTo(_ path: String?) { Go.ask("pageview.GoTo", path ?? "") }

// ---- menuview, callview

func MenuviewSound(_ name: String?) { Go.ask("menuview.Sound", name ?? "") }

protocol CallviewEventsProtocol: AnyObject { func changed() }
let CallviewSelf = Go.ask("callview.Self").int
let CallviewPeer = Go.ask("callview.Peer").int
func CallviewStart(_ ev: CallviewEventsProtocol?) {
    Heard.set { $0.call = ev }
    Go.ask("callview.Start")
}
func CallviewLayout(_ w: Int, _ h: Int, _ chatMin: Int, _ gap: Int, _ pair: Bool) -> String { Go.ask("callview.Layout", w, h, chatMin, gap, pair).string }
func CallviewSnap(_ from: Int, _ to: Int) -> Int { Go.ask("callview.Snap", from, to).int }
func CallviewTurn(_ key: String?) { Go.ask("callview.Turn", key ?? "") }
func CallviewFileAct(_ local: Bool, _ act: String?) -> Bool { Go.ask("callview.FileAct", local, act ?? "").bool }
func CallviewOn(_ key: String?) -> Bool { Go.ask("callview.On", key ?? "").bool }
func CallviewCaption(_ peer: Bool) -> String { Go.ask("callview.Caption", peer).string }
func CallviewPing() -> String { Go.ask("callview.Ping").string }
func CallviewWho() -> String { Go.ask("callview.Who").string }
func CallviewDialing() -> String { Go.ask("callview.Dialing").string }
func CallviewJoining() -> String { Go.ask("callview.Joining").string }
func CallviewJoinSkip() { Go.ask("callview.JoinSkip") }
func CallviewMessages() -> String { Go.ask("callview.Messages").string }
func CallviewInput() -> String { Go.ask("callview.Input").string }
func CallviewCanSend() -> Bool { Go.ask("callview.CanSend").bool }
func CallviewPlaceholder() -> String { Go.ask("callview.Placeholder").string }
func CallviewSetInput(_ s: String?) { Go.ask("callview.SetInput", s ?? "") }
func CallviewSend() { Go.ask("callview.Send") }
@discardableResult func CallviewSendFile(_ path: String?) -> Bool { Go.ask("callview.SendFile", path ?? "").bool }
func CallviewFaceRatio(_ who: String?, _ own: Double) -> Double { Go.ask("callview.FaceRatio", who ?? "", own).double }
func CallviewFaceRound(_ who: String?, _ own: Int) -> Int { Go.ask("callview.FaceRound", who ?? "", own).int }
func CallviewFaceAll(_ who: String?) -> String { Go.ask("callview.FaceAll", who ?? "").string }
func CallviewFaceEdge(_ who: String?) -> String { Go.ask("callview.FaceEdge", who ?? "").string }
func CallviewFaceNeon(_ who: String?) -> Int { Go.ask("callview.FaceNeon", who ?? "").int }
func CallviewFaceSplitColour(_ who: String?, _ light: Int, _ colour: Int) -> Double { Go.ask("callview.FaceSplitColour", who ?? "", light, colour).double }
func CallviewFaceNoise(_ who: String?) -> Int { Go.ask("callview.FaceNoise", who ?? "").int }
func CallviewFaceNoiseDot(_ w: Int, _ h: Int, _ size: Int) -> Int { Go.ask("callview.FaceNoiseDot", w, h, size).int }
func CallviewFaceNoised(_ rgba: Data?, _ w: Int, _ h: Int) -> Data? {
    guard let rgba, rgba.count >= w * h * 4 else { return nil }
    return rgba.withUnsafeBytes { Go.ask("callview.FaceNoised", Int(bitPattern: $0.baseAddress), w, h).data }
}
func CallviewFaceSplit(_ who: String?) -> Double { Go.ask("callview.FaceSplit", who ?? "").double }
func CallviewFaceHue(_ who: String?) -> Int { Go.ask("callview.FaceHue", who ?? "").int }
func CallviewFaceMotion(_ who: String?) -> Int { Go.ask("callview.FaceMotion", who ?? "").int }
func CallviewFaceMask(_ edge: String?, _ w: Int, _ h: Int, _ round: Int, _ at: Double) -> Data? { Go.ask("callview.FaceMask", edge ?? "", w, h, round, at).data }
func CallviewFaceGlow(_ who: String?, _ edge: String?, _ w: Int, _ h: Int, _ margin: Int, _ round: Int, _ hue: Int, _ power: Int, _ at: Double) -> Data? {
    Go.ask("callview.FaceGlow", who ?? "", edge ?? "", w, h, margin, round, hue, power, at).data
}
func CallviewAttachPhoto() -> String { Go.ask("callview.AttachPhoto").string }
func CallviewAttachFile() -> String { Go.ask("callview.AttachFile").string }
func CallviewFormLeave() -> String { Go.ask("callview.FormLeave").string }
func CallviewFormDiscard() -> String { Go.ask("callview.FormDiscard").string }
func CallviewFormKeep() -> String { Go.ask("callview.FormKeep").string }
func CallviewSettingsAsk() -> String { Go.ask("callview.SettingsAsk").string }
func CallviewSettingsOpen() -> String { Go.ask("callview.SettingsOpen").string }
func CallviewSettingsCancel() -> String { Go.ask("callview.SettingsCancel").string }

// ---- what Go tells

/// Who hears what Go tells (any thread).
struct Heard {
    weak var page: PageviewEventsProtocol?
    weak var call: CallviewEventsProtocol?
    var frames: [Int: ApiFramesProtocol] = [:]
    var last = 0

    nonisolated(unsafe) private static var now = Heard()
    private static let lock = NSLock()
    @discardableResult static func set<T>(_ f: (inout Heard) -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return f(&now)
    }
}

/// An event from Go: its name, its arguments (a JSON array), bytes (ours to free).
@_cdecl("sayEvent")
public func sayEvent(_ name: UnsafePointer<CChar>, _ args: UnsafePointer<CChar>, _ bytes: UnsafeMutableRawPointer?, _ n: Int) {
    let data = bytes.map { Data(bytesNoCopy: $0, count: n, deallocator: .free) }
    let a = (try? JSONSerialization.jsonObject(with: Data(bytes: args, count: strlen(args)))) as? [Any] ?? []
    func text(_ i: Int) -> String? { i < a.count ? a[i] as? String : nil }
    func int(_ i: Int) -> Int { i < a.count ? (a[i] as? NSNumber)?.intValue ?? 0 : 0 }
    func on(_ i: Int) -> Bool { i < a.count ? a[i] as? Bool ?? false : false }
    let h = Heard.set { $0 }
    switch String(cString: name) {
    case "surface.mount", "surface.fallback", "surface.release", "surface.show", "surface.paint":
        let event = String(cString: name), id = int(0), width = int(1), height = int(2)
        let flat = (a.count > 3 ? a[3] as? [NSNumber] : nil)?.map(\.intValue) ?? []
        let rects = stride(from: 0, to: flat.count - 3, by: 4).map { CGRect(x: flat[$0], y: flat[$0 + 1], width: flat[$0 + 2], height: flat[$0 + 3]) }
        DispatchQueue.main.async {
            switch event {
            case "surface.mount": ClassicSurface.mount(id)
            case "surface.fallback": ClassicSurface.current(id)?.fallback()
            case "surface.release": ClassicSurface.current(id)?.releaseView()
            case "surface.show": ClassicSurface.current(id)?.show()
            default: ClassicSurface.current(id)?.paint(data, width: width, height: height, dirty: rects)
            }
        }
    case "page.changed": h.page?.changed()
    case "page.show": h.page?.show(on(0))
    case "page.share": h.page?.share(text(0))
    case "page.choose": h.page?.chooseFile(text(0))
    case "page.ask": h.page?.ask(text(0))
    case "menu.resume":
        guard let keys = a.first as? [String], let value = text(1) else { return }
        let edit = MenuEdit(keys: keys, text: value, cursor: int(2))
        DispatchQueue.main.async { SayMenu.shared.restoreEdit(edit) }
    case "call.changed": h.call?.changed()
    case "call.on": Core.shared.call(on(0))
    case "ring.on", "ring.off": DispatchQueue.main.async { Ringing.shared.changed() }
    case "video.peer": PeerVideo.shared.frame(int(0), height: int(1), rgba: data)
    case "video.self": PeerVideo.shared.self_(int(0), height: int(1), rgba: data)
    case "video.gone": PeerVideo.shared.gone(on(0))
    case "frame": h.frames[int(0)]?.frame(int(1), height: int(2), rgba: data)
    default: break
    }
}

/// The bridge uses Unicode scalars. AppKit's field editor uses UTF-16 offsets.
struct MenuEdit: Equatable {
    let id = UUID()
    let keys: [String]
    let text: String
    let cursor: Int

    var offset: Int {
        String(text.unicodeScalars.prefix(max(0, cursor))).utf16.count
    }

    @MainActor static func report(_ keys: [String], focused: Bool, value: String, initial: String) {
        let pending = SayMenu.shared.resume
        if let pending, !focused || keys != pending.keys || value != pending.text { return }
        guard focused else {
            Go.ask("menu.edit", keys, false)
            return
        }
        guard let editor = SayWindow.shared.window?.firstResponder as? NSTextView,
              editor.isFieldEditor, editor.string == value else { return }
        let position = min(editor.selectedRange().location, value.utf16.count)
        let cursor = String(decoding: value.utf16.prefix(position), as: UTF16.self).unicodeScalars.count
        if let pending, cursor != pending.cursor { return }
        Go.ask("menu.edit", keys, true, value, cursor, value != initial)
    }
}
