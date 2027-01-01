// Say for iOS: the Go core (Api.xcframework, ebitenmobile) and the native parts a
// phone's calls need: PushKit's VoIP push wakes the app, CallKit shows the
// call. First step: the node up, its address on the screen, the push token
// registered with the relay; a wake shows an incoming call.
import SwiftUI
import PushKit
import CallKit
import Contacts
import AVFoundation
import Api // the Go core (Api.xcframework)

@main
struct SayApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) var delegate
    @StateObject private var core = Core.shared

    var body: some Scene {
        WindowGroup {
            // Say's own look: Say's window (ClassicWindow.swift). The
            // system's: in a call, or one being dialled, its screen
            // (CallScreen.swift); at rest, Say's menu (Menu.swift).
            Root()
                .onOpenURL { SayMenu.shared.open($0) } // a say: link, a card's file
                .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
                    if core.answering || core.inCall { CoreLog.shared.log("[CallKit] Say in foreground") }
                }
        }
    }
}

/// Say's window, or the call's screen or the menu.
struct Root: View {
    @ObservedObject var core = Core.shared
    @ObservedObject var menu = SayMenu.shared
    @ObservedObject var look = Look.shared
    @ObservedObject var joining = Joining.shared

    var body: some View {
        if let f = core.failure {
            FailView(error: f) // the core did not start: why, in either look
        } else if core.answering && !core.inCall {
            VStack(spacing: 24) {
                ProgressView()
                EndButton { Calls.shared.cancelAnswer() }
            }
        } else if look.classic {
            ClassicWindow() // Say's own look: the menu and the calls (ClassicWindow.swift)
        } else if core.inCall || menu.dialing {
            CallScreen()
        } else if let j = joining.now, !MenusWalled() {
            JoinView(now: j) // Say's first screen: into the network (Join.swift), the first start's steps over it
        } else {
            MenuScreen() // Say's menu (Menu.swift)
        }
    }
}

/// Why Say cannot go on, as Say's own look says it: its heading, the error.
struct FailView: View {
    let error: String

    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "exclamationmark.triangle.fill").font(.system(size: 44)).foregroundStyle(.red)
            Text(CallviewFailure()).font(.title2.weight(.semibold))
            Text(error).font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center).textSelection(.enabled)
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// The Go core and what the screen shows of it.
final class Core: ObservableObject {
    static let shared = Core()
    @Published var address = ""
    @Published var failure: String? // why the core did not start (nil: it did)
    @Published var inCall = false  // a call's sound runs
    @Published var answering = false

    private let queue = DispatchQueue(label: "say.core")
    private var started = false
    private var lastRegistration: (token: String, time: TimeInterval)?

    /// Starts the node (once), its key in the app's own folder.
    /// The node's folder (its key, Say's settings) and the contacts' (vCards
    /// in Documents/Contacts, which the Files app shows).
    static let dir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
    static let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
    static let contactsDir = docs.appendingPathComponent("Contacts")
    /// The node's key (api.PhoneSettings' Key).
    static let keyFile = dir.appendingPathComponent("ygg.json")

    func start() {
        queue.async {
            if self.started { return }
            let dir = Self.dir
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            let contacts = Self.contactsDir
            try? FileManager.default.createDirectory(at: contacts, withIntermediateDirectories: true)
            var err: NSError?
            if !ApiConfigure(MenuviewSettings(dir.path, contacts.path), &err) {
                self.fail("core: \(err?.localizedDescription ?? "?")")
                return
            }
            // The menu first, its words in the phone's language: the node's
            // way into the network is shown meanwhile, and with no network
            // the contacts and the settings are there all the same.
            LangSetLanguages(Locale.preferredLanguages.joined(separator: ","))
            MenusSetClipboard(SayMenu.shared)
            if !MenusStartMenu(&err) {
                self.fail("menu: \(err?.localizedDescription ?? "?")")
            }
            SayMenu.shared.listen() // the native lists hear it (Say's own look: Look unlistens them)
            Look.shared.start(dir: dir.path) // Say's own look or the native lists (ClassicWindow.swift)
            err = nil
            CallviewStartJoin() // Say's first screen, in either look: into the network (the first start's steps over it)
            // The first start's steps before anything of the network: no
            // node, no peers, no relay until they are done (the push token
            // waits on this queue meanwhile).
            MenusWaitWall()
            if !ApiStart(&err) {
                self.fail("core: \(err?.localizedDescription ?? "?")")
                return
            }
            self.started = true
            ApiSetLogger(CoreLog.shared)
            // A video file as the camera (say's -camera FILE): screenshots
            // in the simulator, which has none.
            if let file = ProcessInfo.processInfo.environment["SAY_CAMERA"], !file.isEmpty {
                ApiSetCameraFile(file)
            }
            ApiSetVideo(PeerVideo.shared)
            if !ApiListen(Calls.shared, &err) {
                self.fail("calls: \(err?.localizedDescription ?? "?")")
            }
            ApiSetDownloads(Self.docs.appendingPathComponent("Downloads").path) // the files received in a call's chat, in Files
            CallScreenModel.shared.start()    // the call's screen (CallScreen.swift)
            let addr = ApiAddress()
            DispatchQueue.main.async { self.address = addr }
            self.show(status: "finding the network")
            _ = ApiWaitReady(60, &err)
            self.show(status: err == nil ? "on the network" : "no network yet")
        }
    }

    // A local Release build can be development-signed too. App Store
    // installations have no embedded provisioning profile.
    static var pushSandbox: Bool {
        guard let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
              let data = try? Data(contentsOf: url),
              let start = data.range(of: Data("<?xml".utf8)),
              let end = data.range(of: Data("</plist>".utf8), in: start.upperBound..<data.endIndex),
              let profile = try? PropertyListSerialization.propertyList(from: data[start.lowerBound..<end.upperBound], format: nil) as? [String: Any],
              let entitlements = profile["Entitlements"] as? [String: Any]
        else { return false }
        return entitlements["aps-environment"] as? String == "development"
    }

    /// Renew on foreground entry even if PushKit has not changed the token.
    func register(token: String) {
        queue.async {
            guard !token.isEmpty else { return }
            let now = ProcessInfo.processInfo.systemUptime
            if let last = self.lastRegistration, last.token == token, now - last.time < 10 { return }
            var err: NSError?
            let sandbox = Self.pushSandbox
            // The core asks the relay in the background until it takes
            // the token (its log and Settings → Diagnostics tell it).
            if ApiRegisterPush("apns", token, sandbox, &err) {
                self.lastRegistration = (token, now)
                CoreLog.shared.log("[push] registering APNs \(sandbox ? "sandbox" : "production"), token …\(token.suffix(8))")
                self.show(status: "registering with the relay")
            } else {
                CoreLog.shared.log("[push] not registered: \(err?.localizedDescription ?? "?")")
                self.show(status: err?.localizedDescription ?? "relay: ?")
            }
        }
    }

    /// Where the core is, in the log (the screen shows the menu or the call).
    func show(status: String) {
        NSLog("say: %@", status)
    }

    /// The core did not start: why, in the log and on the screen.
    private func fail(_ why: String) {
        show(status: why)
        DispatchQueue.main.async { self.failure = why }
    }
}

/// The core's log, to Xcode's console and to Documents/say.log (begun anew
/// at each start; the Mac takes it with devicectl's copy from the app's
/// container, without the debugger).
final class CoreLog: NSObject, ApiLoggerProtocol {
    static let shared = CoreLog()
    private let file: FileHandle? = {
        let url = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("say.log")
        FileManager.default.createFile(atPath: url.path, contents: nil)
        return try? FileHandle(forWritingTo: url)
    }()
    private let queue = DispatchQueue(label: "say.log")

    func log(_ line: String?) {
        let l = line ?? ""
        NSLog("%@", l)
        guard let data = (l.hasSuffix("\n") ? l : l + "\n").data(using: .utf8) else { return }
        queue.async { self.file?.write(data) }
    }
}

/// The calls: CallKit's screen for Say's calls, the core's events in, the
/// user's answers out (ApiAnswer, ApiHangUp). One call at a time.
final class Calls: NSObject, ApiEventsProtocol, CXProviderDelegate {
    static let shared = Calls()

    let provider: CXProvider = {
        let c = CXProviderConfiguration()
        c.supportsVideo = true
        c.maximumCallsPerCallGroup = 1
        c.supportedHandleTypes = [.generic, .phoneNumber, .emailAddress]
        c.iconTemplateImageData = UIImage(named: "CallIcon")?.pngData() // the button to Say on the call's screen
        return CXProvider(configuration: c)
    }()
    private(set) var current: UUID?   // the call CallKit shows
    private var woke: (id: UUID, host: String)? // the call the wake showed already with who calls
    private var talking = false  // its sound runs
    private var muted = false    // CallKit's mute, as it was last told
    private let controller = CXCallController()
    /// A call shown on a wake ends by itself if the caller's call never
    /// comes (it gave up before the phone woke): the caller dials a woken
    /// phone for 45 s.
    private var noCall: DispatchWorkItem?
    private let noCallAfter: TimeInterval = 60

    override init() {
        super.init()
        provider.setDelegate(self, queue: .main)
    }

    /// What CallKit is told of a call: Say has no hold, no conferences and
    /// no digits to dial in one, so its screen shows no buttons for them.
    private static func update() -> CXCallUpdate {
        let u = CXCallUpdate()
        u.supportsHolding = false
        u.supportsGrouping = false
        u.supportsUngrouping = false
        u.supportsDTMF = false
        return u
    }

    /// Shows an incoming call (a wake, or a call that came while awake).
    /// handle: who calls as CallKit knows them (nil: who, bare; a wake
    /// does not know yet); video: a video call, else a voice call.
    func report(who: String, handle: CXHandle? = nil, video: Bool = true, then: (() -> Void)? = nil) {
        if current != nil { then?(); return }
        let id = UUID()
        current = id
        let update = Self.update()
        update.remoteHandle = handle ?? CXHandle(type: .generic, value: who)
        update.localizedCallerName = who
        update.hasVideo = video
        provider.reportNewIncomingCall(with: id, update: update) { err in
            CoreLog.shared.log("[CallKit] incoming call: \(err?.localizedDescription ?? "reported")")
            if err != nil {
                DispatchQueue.main.async { if self.current == id { self.current = nil } }
            }
            then?()
        }
        waitForCall(id)
    }

    /// A wake: iOS wants a call reported for every VoIP push, or it kills
    /// the app and, after a few, stops giving it pushes at all. With a call
    /// shown already (the same caller woke it again) one more is reported
    /// and ended at once.
    /// The push says who calls (sealed for this phone: ApiWakePeer), so the
    /// call shows them, their name and picture, from its first ring; an
    /// older caller's push says none: "Say" until the call itself comes.
    /// With a call shown already (the call itself came first) the same call
    /// is told again: nothing else shows.
    func reportWake(_ peer: CallScreenModel.Who?, then: @escaping () -> Void) {
        if let id = current {
            let update = Self.update()
            update.remoteHandle = CXHandle(type: .generic, value: "Say")
            provider.reportNewIncomingCall(with: id, update: update) { err in
                CoreLog.shared.log("[CallKit] wake with the call shown: \(err?.localizedDescription ?? "reported")")
                then()
            }
            return
        }
        guard let peer else {
            report(who: "Say", then: then)
            return
        }
        let name = peer.displayName
        CoreLog.shared.log("[CallKit] wake from [\(peer.host)]\(peer.name == nil ? ", not in contacts" : "")")
        report(who: name, handle: Self.systemHandle(peer.host) ?? handle(name, peer: peer), then: then)
        if let id = current { woke = (id, peer.host) }
    }

    // PushKit still requires a report. Keep stale pushes out of current
    // and never end an unrelated call already on the screen.
    func staleWake(then: @escaping () -> Void) {
        let id = current ?? UUID()
        let transient = current == nil
        let update = Self.update()
        update.remoteHandle = CXHandle(type: .generic, value: "Say")
        provider.reportNewIncomingCall(with: id, update: update) { err in
            if transient && err == nil {
                self.provider.reportCall(with: id, endedAt: Date(), reason: .remoteEnded)
            }
            then()
        }
    }

    func watchWake(_ token: String) {
        guard let id = current, noCall != nil else { return }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) { [weak self] in
            guard let self, self.current == id, self.noCall != nil, !self.talking else { return }
            if ApiWakeEnded(token) { self.ended(.remoteEnded) }
            else { self.watchWake(token) }
        }
    }

    private func waitForCall(_ id: UUID) {
        let w = DispatchWorkItem { [weak self] in
            guard let self, self.current == id, !self.talking else { return }
            NSLog("say: no call came after the wake: CallKit's call ended")
            self.ended(.unanswered)
        }
        noCall?.cancel()
        noCall = w
        DispatchQueue.main.asyncAfter(deadline: .now() + noCallAfter, execute: w)
    }

    func cancelAnswer() {
        guard Core.shared.answering else { return }
        ApiHangUp()
        ended(.remoteEnded)
    }

    // CallKit gets its photo from Contacts. A file-backed Say card's UID
    // may not be the identifier of the unified contact on this device.
    private static func contactHandle(_ contact: CNContact) -> CXHandle? {
        if let phone = contact.phoneNumbers.first?.value.stringValue, !phone.isEmpty {
            return CXHandle(type: .phoneNumber, value: phone)
        }
        if let email = contact.emailAddresses.first?.value as String?, !email.isEmpty {
            return CXHandle(type: .emailAddress, value: email)
        }
        return nil
    }

    private func handle(_ name: String, peer: CallScreenModel.Who?) -> CXHandle {
        let keys = [CNContactPhoneNumbersKey, CNContactEmailAddressesKey] as [CNKeyDescriptor]
        if let uid = peer?.avatar?.uid, !uid.isEmpty,
           let card = try? CNContactStore().unifiedContact(withIdentifier: uid, keysToFetch: keys),
           let handle = Self.contactHandle(card) { return handle }
        return CXHandle(type: .generic, value: name)
    }

    // Match a unique Say address, never a display name. Keep the contact
    // scan off the main queue and never delay reporting the incoming call.
    private func resolvePhoto(_ peer: CallScreenModel.Who, id: UUID) {
        DispatchQueue.global(qos: .userInitiated).async {
            guard let handle = Self.systemHandle(peer.host) else { return }
            DispatchQueue.main.async {
                guard self.current == id, CallScreenModel.shared.who?.host.lowercased() == peer.host.lowercased() else {
                    CoreLog.shared.log("[CallKit] photo: the call changed"); return
                }
                let update = Self.update()
                update.remoteHandle = handle
                update.localizedCallerName = peer.displayName
                self.provider.reportCall(with: id, updated: update)
            }
        }
    }

    /// Who calls from host as CallKit shows them with their picture: the
    /// phone or email of the one card in the system's Contacts with host's
    /// Say address, when it has a picture (CallKit takes it from there
    /// alone); nil, the reason logged.
    static func systemHandle(_ peerHost: String) -> CXHandle? {
        let host = peerHost.lowercased()
        let status = CNContactStore.authorizationStatus(for: .contacts)
        guard !host.isEmpty else { CoreLog.shared.log("[CallKit] photo: no host"); return nil }
        if status != .authorized {
            guard #available(iOS 18, *), status == .limited else {
                CoreLog.shared.log("[CallKit] photo: contacts not allowed (\(status.rawValue))"); return nil
            }
        }
        func matches(_ raw: String, service: Bool = false) -> Bool {
            var value = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if value.hasPrefix("say:") {
                value.removeFirst(4)
                if value.hasPrefix("//") { value.removeFirst(2) }
            } else if !service { return false }
            if value == host || value == "[\(host)]" { return true }
            let prefix = "[\(host)]:"
            return value.hasPrefix(prefix) && UInt16(value.dropFirst(prefix.count)) != nil
        }
        let store = CNContactStore()
        let request = CNContactFetchRequest(keysToFetch: [
            CNContactIdentifierKey, CNContactUrlAddressesKey, CNContactInstantMessageAddressesKey
        ] as [CNKeyDescriptor])
        var identifiers = Set<String>()
        do {
            try store.enumerateContacts(with: request) { card, stop in
                if card.urlAddresses.contains(where: { matches($0.value as String) }) ||
                    card.instantMessageAddresses.contains(where: {
                        matches($0.value.username, service: $0.value.service.lowercased() == "say")
                    }) {
                    identifiers.insert(card.identifier)
                    if identifiers.count > 1 { stop.pointee = true }
                }
            }
            guard identifiers.count == 1, let uid = identifiers.first else {
                CoreLog.shared.log("[CallKit] photo: \(identifiers.count) cards for [\(host)]"); return nil
            }
            let keys = [CNContactPhoneNumbersKey, CNContactEmailAddressesKey, CNContactImageDataAvailableKey] as [CNKeyDescriptor]
            let card = try store.unifiedContact(withIdentifier: uid, keysToFetch: keys)
            guard card.imageDataAvailable else { CoreLog.shared.log("[CallKit] photo: the card has no picture"); return nil }
            guard let handle = contactHandle(card) else { CoreLog.shared.log("[CallKit] photo: the card has no phone or email"); return nil }
            CoreLog.shared.log("[CallKit] photo: by \(handle.type == .phoneNumber ? "phone" : "email")")
            return handle
        } catch {
            CoreLog.shared.log("[CallKit] contact lookup unavailable")
            return nil
        }
    }

    /// Our microphone turned in Say (its menu, its button): CallKit's
    /// mute told the same.
    func syncMute(microphoneOn on: Bool) {
        guard let id = current, talking, muted == on else { return }
        muted = !on
        controller.request(CXTransaction(action: CXSetMutedCallAction(call: id, muted: !on))) { _ in }
    }

    private func ended(_ reason: CXCallEndedReason) {
        Core.shared.answering = false
        noCall?.cancel()
        noCall = nil
        UIApplication.shared.isIdleTimerDisabled = false
        Ear.shared.stop()
        guard let id = current else { return }
        provider.reportCall(with: id, endedAt: Date(), reason: reason)
        current = nil
        talking = false
        muted = false
    }

    // MARK: the core's events (any thread)

    func ringing(_ who: String?, host: String?, video: Bool, peerGhost: Bool, ghostFirst: Bool) {
        DispatchQueue.main.async {
            let peer = CallScreenModel.shared.who.flatMap { $0.host == host ? $0 : nil }
            let fallback = who.flatMap { $0.isEmpty ? nil : $0 } ?? "Say"
            let name = peer.flatMap { $0.name == nil ? nil : $0.displayName } ?? fallback
            if let id = self.current, let w = self.woke, w.id == id, w.host == host { // shown as it is by the wake
                let u = Self.update()
                u.hasVideo = video
                self.provider.reportCall(with: id, updated: u)
                self.noCall?.cancel()
                self.noCall = nil
                return
            }
            let handle = self.handle(name, peer: peer)
            if let id = self.current {
                let u = Self.update()
                u.remoteHandle = handle
                u.localizedCallerName = name
                u.hasVideo = video
                self.provider.reportCall(with: id, updated: u)
            } else {
                self.report(who: name, handle: handle, video: video)
            }
            if handle.type == .generic, !peerGhost, let id = self.current, let peer, peer.name != nil {
                self.resolvePhoto(peer, id: id)
            }
            self.noCall?.cancel()
            self.noCall = nil
        }
    }

    func ringingOver() {
        DispatchQueue.main.async {
            // The core stops ringing on acceptance, before the media starts.
            if !Core.shared.answering && !self.talking { self.ended(.remoteEnded) }
        }
    }

    func callStarting(_ host: String?) {
        // Answering the push before the peer connects skips ringing().
        DispatchQueue.main.async {
            guard let id = self.current, let peer = CallScreenModel.shared.who,
                  peer.host == host, peer.name != nil else { return }
            if let w = self.woke, w.id == id, w.host == host { return } // shown as it is by the wake
            let update = Self.update()
            update.localizedCallerName = peer.displayName
            let handle = self.handle(peer.displayName, peer: peer)
            update.remoteHandle = handle
            self.provider.reportCall(with: id, updated: update)
            if handle.type == .generic { self.resolvePhoto(peer, id: id) }
        }
    }

    func callStarted(_ host: String?) {
        DispatchQueue.main.async {
            self.talking = true
            self.noCall?.cancel()
            self.noCall = nil
            // A video call: the screen stays on, as FaceTime's (else it
            // dims and locks, and the camera stops).
            UIApplication.shared.isIdleTimerDisabled = true
            Ear.shared.start()
            Core.shared.inCall = true
            Core.shared.answering = false
            Core.shared.show(status: "in a call")
        }
    }

    func callEnded(_ host: String?) {
        DispatchQueue.main.async {
            self.ended(.remoteEnded)
            Core.shared.inCall = false
            Frames.shared.peer = nil
            Frames.shared.me = nil
            Core.shared.show(status: "on the network")
        }
    }

    // MARK: CallKit

    func providerDidReset(_ provider: CXProvider) {
        Core.shared.answering = false
        UIApplication.shared.isIdleTimerDisabled = false
        Ear.shared.stop()
        ApiHangUp()
        current = nil
        talking = false
    }

    func provider(_ provider: CXProvider, perform action: CXAnswerCallAction) {
        guard current == action.callUUID else { action.fail(); return }
        Core.shared.answering = true
        waitForCall(action.callUUID)
        let s = AVAudioSession.sharedInstance()
        try? s.setCategory(.playAndRecord, mode: .voiceChat, options: [.allowBluetooth])
        ApiAnswer(true, false)
        Core.shared.show(status: "answered, connecting")
        action.fulfill()
        let app = UIApplication.shared
        // On a single-scene iPhone, CallKit owns the foreground transition.
        guard app.supportsMultipleScenes, app.applicationState != .active else { return }
        let session = app.openSessions.first { $0.role == .windowApplication }
        let failed: (Error) -> Void = { error in
            CoreLog.shared.log("[CallKit] scene activation: \(error.localizedDescription)")
        }
        if #available(iOS 17.0, *) {
            let request = session.map { UISceneSessionActivationRequest(session: $0) } ?? UISceneSessionActivationRequest()
            app.activateSceneSession(for: request, errorHandler: failed)
        } else {
            app.requestSceneSessionActivation(session, userActivity: nil, options: nil, errorHandler: failed)
        }
    }

    func provider(_ provider: CXProvider, perform action: CXEndCallAction) {
        if talking || Core.shared.answering { ApiHangUp() } else { ApiAnswer(false, false) }
        Core.shared.answering = false
        UIApplication.shared.isIdleTimerDisabled = false
        Ear.shared.stop()
        current = nil
        talking = false
        action.fulfill()
    }

    /// CallKit's mute (its screen, the lock screen): the microphone's
    /// switch, the call menu's.
    func provider(_ provider: CXProvider, perform action: CXSetMutedCallAction) {
        muted = action.isMuted
        ApiSetMicrophone(!action.isMuted)
        CallScreenModel.shared.refresh()
        action.fulfill()
    }

    func provider(_ provider: CXProvider, didActivate audioSession: AVAudioSession) {
        Ear.shared.route() // the session is CallKit's now: the speaker or the ear
    }
}

/// Where a call's sound goes, as FaceTime's: the loudspeaker while the phone
/// is held in front (a video call), its ear speaker and no camera while it
/// is held to the ear (the proximity sensor; the screen goes dark), the
/// headphones whenever they are on. The speaker or the ear chosen on
/// CallKit's screen (its Audio button) stays while the phone is held in front.
/// The voice goes on either way.
final class Ear: NSObject {
    static let shared = Ear()
    private var on = false
    private var asked: AVAudioSession.Port?  // the one route() put last
    private var chosen: AVAudioSession.Port? // the one the user did, for the phone held in front
    private var turnedOff = false // the ear turned the camera off: away, it is turned on again

    func start() {
        guard !on else { return }
        on = true
        UIDevice.current.isProximityMonitoringEnabled = true
        NotificationCenter.default.addObserver(self, selector: #selector(changed),
            name: UIDevice.proximityStateDidChangeNotification, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(rerouted(_:)),
            name: AVAudioSession.routeChangeNotification, object: nil)
        route()
    }

    func stop() {
        guard on else { return }
        on = false
        NotificationCenter.default.removeObserver(self)
        UIDevice.current.isProximityMonitoringEnabled = false
        try? AVAudioSession.sharedInstance().overrideOutputAudioPort(.none)
        asked = nil
        chosen = nil
        turnedOff = false // the next call puts the camera as it is made (on, or off in a voice call)
    }

    @objc private func changed() {
        DispatchQueue.main.async { self.route() }
    }

    /// The sound goes another way. Put there by an override not ours, in front:
    /// the user chose it. Any other change (the session set anew, headphones
    /// taken off) is put right by route().
    @objc private func rerouted(_ note: Notification) {
        let why = (note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt).flatMap(AVAudioSession.RouteChangeReason.init(rawValue:))
        DispatchQueue.main.async {
            let outs = AVAudioSession.sharedInstance().currentRoute.outputs.map(\.portType)
            CoreLog.shared.log("[audio] route \(outs.map(\.rawValue)), reason \(why?.rawValue ?? 0)")
            if self.on, why == .override, !UIDevice.current.proximityState, let asked = self.asked, outs != [asked],
               outs == [.builtInReceiver] || outs == [.builtInSpeaker] {
                self.chosen = outs[0]
            }
            self.route()
        }
    }

    /// Applies where the phone is held: at the ear, the ear speaker and the
    /// camera off; in front, the loudspeaker (or the one chosen) and the camera on again if the
    /// ear turned it off (a voice call's stays off).
    func route() {
        guard on else { return }
        let atEar = UIDevice.current.proximityState
        if atEar, CallviewOn(ApiCallCamera) {
            ApiSetCamera(false)
            turnedOff = true
        } else if !atEar, turnedOff {
            ApiSetCamera(true)
            turnedOff = false
        }
        CallScreenModel.shared.refresh() // the camera's button
        let s = AVAudioSession.sharedInstance()
        let outs = s.currentRoute.outputs.map(\.portType)
        guard outs.allSatisfy({ $0 == .builtInReceiver || $0 == .builtInSpeaker }) else { return } // headphones: theirs
        let want: AVAudioSession.Port = atEar ? .builtInReceiver : chosen ?? .builtInSpeaker
        asked = want
        if outs != [want] { // else the change would tell us again, and again
            try? s.overrideOutputAudioPort(want == .builtInSpeaker ? .speaker : .none)
        }
    }
}

final class AppDelegate: NSObject, UIApplicationDelegate, PKPushRegistryDelegate {
    private let registry = PKPushRegistry(queue: .main)

    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        _ = Calls.shared
        Core.shared.start()
        registry.delegate = self
        registry.desiredPushTypes = [.voIP]
        NotificationCenter.default.addObserver(self, selector: #selector(refreshPush),
            name: UIApplication.willEnterForegroundNotification, object: nil)
        let known = registry.pushToken(for: .voIP)
        CoreLog.shared.log("[push] launched; VoIP token \(known.map { "…" + $0.map { String(format: "%02x", $0) }.joined().suffix(8) } ?? "not yet"), \(Core.pushSandbox ? "sandbox" : "production")")
        refreshPush() // a token known from before: PushKit may not tell it again
        return true
    }

    // MARK: PushKit

    @objc private func refreshPush() {
        if let token = registry.pushToken(for: .voIP) {
            register(token)
        }
    }

    private func register(_ data: Data) {
        Core.shared.register(token: data.map { String(format: "%02x", $0) }.joined())
    }

    func pushRegistry(_ registry: PKPushRegistry, didInvalidatePushTokenFor type: PKPushType) {
        CoreLog.shared.log("[push] PushKit took the token back")
    }

    func pushRegistry(_ registry: PKPushRegistry, didUpdate credentials: PKPushCredentials, for type: PKPushType) {
        CoreLog.shared.log("[push] PushKit gave the token")
        register(credentials.token)
    }

    /// A wake: iOS wants the call shown at once (or it stops waking the
    /// app), so it is, while the node comes up and the call reaches it
    /// (an answer given before then waits for it: ApiAnswer).
    func pushRegistry(_ registry: PKPushRegistry, didReceiveIncomingPushWith payload: PKPushPayload,
                      for type: PKPushType, completion: @escaping () -> Void) {
        CoreLog.shared.log("[push] received VoIP push")
        var err: NSError?
        let note = payload.dictionaryPayload["say"] as? String ?? ""
        let said = ApiWakePeer(Core.keyFile.path, Core.contactsDir.path, note, &err)
        let peer = said.data(using: .utf8).flatMap { try? JSONDecoder().decode(CallScreenModel.Who.self, from: $0) }
        if said == "-" {
            Calls.shared.staleWake(then: completion)
            return
        }
        let idle = Calls.shared.current == nil
        Calls.shared.reportWake(peer?.host.isEmpty == true ? nil : peer, then: completion)
        if idle, let raw = said.data(using: .utf8),
           let fields = try? JSONSerialization.jsonObject(with: raw) as? [String: Any],
           let token = fields["wake"] as? String {
            Calls.shared.watchWake(token)
        }
        Core.shared.start()
    }
}
