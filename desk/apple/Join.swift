// Say's first screen in the system's look, an iPhone's, an iPad's and a
// Mac's: its node coming into the network, as Say's own look shows it
// (the core's model.Join through callview): the heading, then a line for
// each step, a green check when done, a spinner while waited for. It goes
// when the network is found, after a while without it (the contacts and
// the settings are of use all the same), or at a tap (a click).
import SwiftUI
#if canImport(Api)
import Api // the Go core: a phone's, bound by gomobile (a Mac's: mac/Bridge.swift)
#endif

/// The screen as the core has it, asked again now and then while it is shown.
final class Joining: ObservableObject {
    static let shared = Joining()

    struct Now: Decodable, Equatable {
        struct Line: Decodable, Equatable {
            var text: String
            var done: Bool
        }
        var head: String
        var lines: [Line]
    }

    @Published private(set) var now: Now?
    private var timer: Timer?
    private var seen = false // shown once: asked no more after it is over
    private let begun = Date()

    /// Asked from the screen's start (a phone's: before its core may have
    /// begun the screen) until it has come and gone, or never came (and is
    /// not to come after the first start's steps).
    private init() {
        timer = Timer.scheduledTimer(withTimeInterval: 0.3, repeats: true) { [weak self] _ in self?.ask() }
        ask()
    }

    private func ask() {
        let s = CallviewJoining()
        let n = s.data(using: .utf8).flatMap { try? JSONDecoder().decode(Now.self, from: $0) }
        if n != now { now = n }
        if n != nil { seen = true }
        if n == nil && (seen || Date().timeIntervalSince(begun) > 30) { timer?.invalidate(); timer = nil }
    }

    /// The menu at once.
    func skip() {
        CallviewJoinSkip()
        ask()
    }
}

struct JoinView: View {
    let now: Joining.Now

    var body: some View {
        VStack(spacing: 20) {
            Spacer()
            Text(now.head).font(.title2.weight(.semibold)).multilineTextAlignment(.center)
            VStack(alignment: .leading, spacing: 12) {
                ForEach(now.lines.indices, id: \.self) { i in
                    let line = now.lines[i]
                    HStack(spacing: 10) {
                        if line.done {
                            Image(systemName: "checkmark.circle.fill").foregroundStyle(.green)
                        } else {
                            ProgressView().controlSize(.small)
                        }
                        Text(line.text).font(.body).foregroundStyle(line.done ? .primary : .secondary)
                            .textSelection(.enabled)
                    }
                }
            }
            Spacer()
        }
        .padding(.horizontal, 24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background {
            if Platform.threadBehind {
                ThreadBackdrop()
            } else {
                Color.page.ignoresSafeArea()
            }
        }
        .contentShape(Rectangle())
        .onTapGesture { Joining.shared.skip() }
    }
}
