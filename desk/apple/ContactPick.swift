// The system's window of contacts, one chosen (no access to the book
// needed: the user picks, the app gets that card alone), and the system's
// settings of Say: the choosers of the kinds "contact" and "settings"
// (menus' Field.Choose), as ChooseFile asks for them. The card chosen is
// given to the menu as a card's file (.vcf), as a file chosen is.
import SwiftUI
import Contacts
import ContactsUI
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// The card chosen, as a .vcf in the temporary folder (nil: none written).
func contactFile(_ c: CNContact) -> String? {
    guard let data = try? CNContactVCardSerialization.data(with: [c]) else { return nil }
    var card = data
    // The serialization leaves the picture out: put on as vCard 3.0 has it.
    if c.isKeyAvailable(CNContactImageDataKey), let img = c.imageData, !img.isEmpty,
       var s = String(data: data, encoding: .utf8), let end = s.range(of: "END:VCARD", options: .backwards) {
        s.insert(contentsOf: "PHOTO;ENCODING=b;TYPE=JPEG:" + img.base64EncodedString() + "\r\n", at: end.lowerBound)
        card = Data(s.utf8)
    }
    let url = FileManager.default.temporaryDirectory.appendingPathComponent("say-contact-\(UUID().uuidString).vcf")
    do { try card.write(to: url) } catch { return nil }
    return url.path
}

/// Say's own settings in the system's (its access to the contacts there).
func openSystemSettings() {
    #if os(macOS)
    if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Contacts") {
        NSWorkspace.shared.open(url)
    }
    #else
    if let url = URL(string: UIApplication.openSettingsURLString) {
        UIApplication.shared.open(url)
    }
    #endif
}

/// The chooser of a contact: shown while asked, done with the card's file.
struct ChooseContact: ViewModifier {
    @Binding var asked: Bool
    let done: (String?) -> Void

    func body(content: Content) -> some View {
        content.background(ContactPicker(asked: $asked, done: done))
    }
}

#if os(macOS)
/// A Mac's: the system's picker by the window's middle.
struct ContactPicker: NSViewRepresentable {
    @Binding var asked: Bool
    let done: (String?) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(self) }
    func makeNSView(context: Context) -> NSView { NSView() }

    func updateNSView(_ view: NSView, context: Context) {
        context.coordinator.parent = self
        guard asked, context.coordinator.picker == nil else { return }
        DispatchQueue.main.async {
            let p = CNContactPicker()
            p.delegate = context.coordinator
            context.coordinator.picker = p
            let r = NSRect(x: view.bounds.midX, y: view.bounds.midY, width: 1, height: 1)
            p.showRelative(to: r, of: view, preferredEdge: .minY)
        }
    }

    final class Coordinator: NSObject, CNContactPickerDelegate {
        var parent: ContactPicker
        var picker: CNContactPicker?
        var chosen = false
        init(_ p: ContactPicker) { parent = p }

        func contactPicker(_ picker: CNContactPicker, didSelect contact: CNContact) {
            chosen = true
            finish(contactFile(contact))
        }

        func contactPickerDidClose(_ picker: CNContactPicker) {
            if !chosen { finish(nil) }
            chosen = false
            self.picker = nil
        }

        private func finish(_ path: String?) {
            parent.asked = false
            parent.done(path)
        }
    }
}
#else
/// A phone's: the system's window of contacts over the screen.
struct ContactPicker: UIViewControllerRepresentable {
    @Binding var asked: Bool
    let done: (String?) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(self) }
    func makeUIViewController(context: Context) -> UIViewController { UIViewController() }

    func updateUIViewController(_ vc: UIViewController, context: Context) {
        context.coordinator.parent = self
        guard asked, vc.presentedViewController == nil else { return }
        DispatchQueue.main.async {
            let p = CNContactPickerViewController()
            p.delegate = context.coordinator
            vc.present(p, animated: true)
        }
    }

    final class Coordinator: NSObject, CNContactPickerDelegate {
        var parent: ContactPicker
        init(_ p: ContactPicker) { parent = p }

        func contactPicker(_ picker: CNContactPickerViewController, didSelect contact: CNContact) {
            finish(contactFile(contact))
        }

        func contactPickerDidCancel(_ picker: CNContactPickerViewController) { finish(nil) }

        private func finish(_ path: String?) {
            parent.asked = false
            parent.done(path)
        }
    }
}
#endif
