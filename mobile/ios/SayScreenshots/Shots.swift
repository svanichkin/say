// The App Store's screenshots, taken by going through Say as a person
// would: SHOTS_DIR (TEST_RUNNER_SHOTS_DIR to xcodebuild) is where they go,
// SAY_CAMERA the video file Say's camera plays. Run by
// screenshots-src/shots.sh; never part of the app.
import XCTest

final class Shots: XCTestCase {
    private var dir: String { ProcessInfo.processInfo.environment["SHOTS_DIR"] ?? NSTemporaryDirectory() }

    private func launch() -> XCUIApplication {
        let app = XCUIApplication()
        if let cam = ProcessInfo.processInfo.environment["SAY_CAMERA"] {
            app.launchEnvironment["SAY_CAMERA"] = cam
        }
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        if ProcessInfo.processInfo.environment["LANDSCAPE"] == "1" { XCUIDevice.shared.orientation = .landscapeLeft }
        return app
    }

    private func shot(_ name: String) {
        let png = XCUIScreen.main.screenshot().pngRepresentation
        try? png.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + ".png"))
    }

    /// The system's look: the contacts, Sam's card, a video call to Sam.
    func testSystem() throws {
        let app = launch()
        sleep(25) // the book read, who is online asked and answered
        shot("1-contacts")
        app.staticTexts["Sam Carter"].tap()
        sleep(2)
        shot("card")
        let video = app.buttons["Video call"].firstMatch
        if video.waitForExistence(timeout: 5) { video.tap() }
        sleep(40) // dialled, answered, the video come (the path found may take its time)
        shot("2-call")
        hangUp(app)
    }

    /// The call ended (x): none left over in the system's calls for the next run.
    private func hangUp(_ app: XCUIApplication) {
        let end = app.buttons.matching(NSPredicate(format: "label IN %@", ["Close", "xmark"])).firstMatch
        if end.exists { end.tap() }
        sleep(2)
    }

    /// Say's own look: the first column, Contacts, Sam's card, a video call to
    /// Sam. In its menus a swipe is an arrow and a tap anywhere is on the
    /// chosen item; DOWNS: how far down the contacts Sam is.
    func testClassic() throws {
        let app = launch()
        sleep(25) // the network found, who is online asked and answered
        shot("classic-home")
        tap(app) // Contacts
        for _ in 0..<(Int(ProcessInfo.processInfo.environment["DOWNS"] ?? "") ?? 1) { down(app) }
        shot("3-contacts-classic")
        tap(app) // Sam Carter: his card, at the call made last (a video call)
        shot("classic-card")
        tap(app)
        sleep(40)
        shot("4-call-classic")
    }

    private func tap(_ app: XCUIApplication) {
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85)).tap()
        sleep(2)
    }

    private func down(_ app: XCUIApplication) {
        let from = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7))
        from.press(forDuration: 0.02, thenDragTo: from.withOffset(CGVector(dx: 0, dy: 90)))
        sleep(1)
    }
}
