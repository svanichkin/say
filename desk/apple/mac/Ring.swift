// A call coming in on a Mac in the system's look: the system's notification
// with its three answers (take it, take it in ghost mode, decline), and the
// window's screen of the same, as a call being dialled is shown (DialView).
// A click on the notification opens the window; without the permission to
// notify, the window opens itself. The ring is Say's own, heard as it rings.
import AppKit
import SwiftUI
import UserNotifications

/// The call ringing as the core tells it (ring.now).
struct RingNow: Decodable {
    var who: CallScreenModel.Who
    var head: String
    var accept: String
    var ghost: String
    var decline: String
}

@MainActor
final class Ringing: NSObject, ObservableObject, UNUserNotificationCenterDelegate {
    static let shared = Ringing()
    @Published var now: RingNow?

    private let center = UNUserNotificationCenter.current()
    private let id = "say.ring"
    private var asked = false

    /// The permission to notify, asked once (as the window is first shown:
    /// before the first call comes, not as it rings).
    func ask() {
        guard !asked else { return }
        asked = true
        center.delegate = self
        center.requestAuthorization(options: [.alert]) { _, _ in }
    }

    /// The call ringing now, asked of the core (the window opened: its answers).
    @discardableResult func refresh() -> RingNow? {
        let s = Go.ask("ring.now").string
        now = s.data(using: .utf8).flatMap { try? JSONDecoder().decode(RingNow.self, from: $0) }
        return now
    }

    /// A call rings (ring.on): notified, or the window opened; or is over (ring.off).
    func changed() {
        guard let r = refresh() else {
            center.removeDeliveredNotifications(withIdentifiers: [id])
            center.removePendingNotificationRequests(withIdentifiers: [id])
            return
        }
        ask()
        center.getNotificationSettings { settings in
            let allowed = settings.authorizationStatus == .authorized || settings.authorizationStatus == .provisional
            DispatchQueue.main.async { allowed ? self.notify(r) : SayWindow.shared.show() }
        }
    }

    private func notify(_ r: RingNow) {
        center.setNotificationCategories([UNNotificationCategory(identifier: id, actions: [
            UNNotificationAction(identifier: "accept", title: r.accept, options: [.foreground]),
            UNNotificationAction(identifier: "ghost", title: r.ghost, options: [.foreground]),
            UNNotificationAction(identifier: "decline", title: r.decline, options: [.destructive]),
        ], intentIdentifiers: [])])
        let c = UNMutableNotificationContent()
        c.title = r.head
        c.body = r.who.displayName
        c.categoryIdentifier = id
        c.interruptionLevel = .timeSensitive // as time sensitive where the app may be (else as active)
        center.add(UNNotificationRequest(identifier: id, content: c, trigger: nil))
    }

    /// The user's answer, from the notification or the window: given once
    /// (the core's ring.answer), the screen gone.
    func answer(yes: Bool, ghost: Bool) {
        Go.ask("ring.answer", yes, ghost)
        now = nil
        center.removeDeliveredNotifications(withIdentifiers: [id])
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                                            withCompletionHandler done: @escaping () -> Void) {
        let action = response.actionIdentifier
        DispatchQueue.main.async {
            switch action {
            case "accept": self.answer(yes: true, ghost: false)
            case "ghost": self.answer(yes: true, ghost: true)
            case "decline": self.answer(yes: false, ghost: false)
            default: SayWindow.shared.show() // the notification clicked: its answers in the window
            }
            done()
        }
    }

    /// Shown while Say is in front too, unless its window already shows the call.
    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                                            withCompletionHandler done: @escaping (UNNotificationPresentationOptions) -> Void) {
        DispatchQueue.main.async { done(SayWindow.shared.inFront ? [] : [.banner, .list]) }
    }
}

/// A call coming in, on the screen of a call dialled (CallingView): red
/// declines, the shield takes it in ghost mode, green takes it; their words
/// as the pointer stays on them.
struct RingView: View {
    let ring: RingNow

    var body: some View {
        CallingView(avatar: ring.who.avatar, name: ring.who.name ?? ring.who.host, label: ring.who.label, head: ring.head) {
            choice(ring.decline, icon: "phone.down.fill", tint: .red) { Ringing.shared.answer(yes: false, ghost: false) }
            choice(ring.ghost, icon: "shield.lefthalf.filled", tint: nil) { Ringing.shared.answer(yes: true, ghost: true) }
            choice(ring.accept, icon: "video.fill", tint: .green) { Ringing.shared.answer(yes: true, ghost: false) }
        }
        .background { ThreadBackdrop(offset: 0) }
    }

    private func choice(_ text: String, icon: String, tint: Color?, _ action: @escaping () -> Void) -> some View {
        CallingButton(icon: icon, tint: tint, action: action).help(text).accessibilityLabel(text)
    }
}
