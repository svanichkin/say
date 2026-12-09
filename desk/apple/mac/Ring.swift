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
        c.body = [r.who.name ?? "", r.who.host].filter { !$0.isEmpty }.joined(separator: "\n")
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

/// A call coming in, as a call dialled is shown: the picture, the name,
/// the address and the heading, and the three answers as round buttons
/// with their words: green takes it, the grey ghost's takes it in ghost
/// mode, red declines.
struct RingView: View {
    let ring: RingNow

    var body: some View {
        VStack(spacing: 16) {
            Spacer()
            Portrait(who: ring.who, size: 120)
            Text(ring.who.name ?? ring.who.host).font(.largeTitle.weight(.semibold)).multilineTextAlignment(.center)
            Text([ring.head, ring.who.name == nil ? "" : ring.who.host].filter { !$0.isEmpty }.joined(separator: "\n"))
                .font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center)
            Spacer()
            HStack(alignment: .top, spacing: 40) {
                choice(ring.decline, icon: "xmark", look: .end) { Ringing.shared.answer(yes: false, ghost: false) }
                choice(ring.ghost, icon: "eye.trianglebadge.exclamationmark.fill", look: .grey) {
                    Ringing.shared.answer(yes: true, ghost: true)
                }
                choice(ring.accept, icon: "video.fill", look: .accept) { Ringing.shared.answer(yes: true, ghost: false) }
            }
            .padding(.bottom, 48)
        }
        .padding(.horizontal, 24)
        .frame(maxWidth: .infinity)
        .background(Color.page.ignoresSafeArea())
    }

    private func choice(_ text: String, icon: String, look: RoundButton.Look, _ action: @escaping () -> Void) -> some View {
        VStack(spacing: 8) {
            RoundButton(icon: icon, look: look, size: 72, action: action)
            Text(text).font(.callout).foregroundStyle(.secondary).multilineTextAlignment(.center).frame(width: 120)
        }
    }
}
