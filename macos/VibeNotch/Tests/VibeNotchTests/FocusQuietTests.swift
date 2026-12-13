import XCTest

@testable import VibeNotchCore

private let t0: Int64 = 1_800_000_000_000
private let now0 = Date(timeIntervalSince1970: Double(t0) / 1000)
private let hour: Int64 = 3_600_000

private func feed(
    finished: [NotchFeed.Finished] = [], resets: [NotchFeed.LimitReset] = [],
    claude5hPct: Double? = nil
) -> NotchFeed {
    var f = NotchFeed()
    f.finished = finished
    f.limitResets = resets
    if let pct = claude5hPct {
        f.usage.claude.source = "statusline"
        f.usage.claude.session = .init(pct: pct, resetsAt: t0 + hour)
    }
    return f
}

private func finished(
    _ id: String, project: String = "vibe-rpc", agoMs: Int64 = 1_000,
    pid: Int32? = nil
) -> NotchFeed.Finished {
    NotchFeed.Finished(id: id, source: "claude", project: project, at: t0 - agoMs, turnMs: 0, hostAppPid: pid)
}

private extension AlertModel {
    mutating func run(
        _ feed: NotchFeed?, at now: Date = now0, mode: NotchMode = .hidden, away: Bool = false,
        quiet: Bool, frontmostPids: Set<Int32> = []
    ) -> Changes {
        update(feed: feed, now: now, mode: mode, isUserAway: away, isQuiet: quiet) { f in
            f.hostAppPid.map(frontmostPids.contains) ?? false
        }
    }
}

final class FocusQuietTests: XCTestCase {
    func testFinishedWaitsForFocusToEnd() {
        var m = AlertModel()
        let f = feed(finished: [finished("a")])
        XCTAssertTrue(m.run(f, quiet: true).added.isEmpty, "held during Focus")
        XCTAssertEqual(m.heldFinished.map(\.id), ["a"])
        // Long after the feed dropped it, the Focus ends: it shows then.
        let later = Date(timeInterval: 3600, since: now0)
        XCTAssertEqual(m.run(feed(), at: later, quiet: false).added.map(\.id), ["finished-a"])
        XCTAssertTrue(m.heldFinished.isEmpty)
        XCTAssertTrue(m.run(f, at: later, quiet: false).added.isEmpty, "shown once")
    }

    func testHeldFinishedKeepsNewestPerProject() {
        var m = AlertModel()
        _ = m.run(feed(finished: [finished("a1")]), quiet: true)
        _ = m.run(feed(finished: [finished("a2"), finished("b", project: "makiwm")]), quiet: true)
        XCTAssertEqual(Set(m.heldFinished.map(\.id)), ["a2", "b"])
        let shown = m.run(feed(), quiet: false).added.map(\.id)
        XCTAssertEqual(Set(shown), ["finished-a2", "finished-b"])
    }

    func testHeldFinishedWaitsWhileAwayAndSkipsWhatTheUserSaw() {
        var m = AlertModel()
        _ = m.run(feed(finished: [finished("a", pid: 7), finished("b", project: "makiwm", pid: 8)]), quiet: true)
        // Focus ended while the Mac sleeps: keep holding.
        XCTAssertTrue(m.run(feed(), away: true, quiet: false).added.isEmpty)
        XCTAssertEqual(m.heldFinished.count, 2)
        // Back at the Mac with a's terminal in front: only b shows.
        XCTAssertEqual(m.run(feed(), quiet: false, frontmostPids: [7]).added.map(\.id), ["finished-b"])
    }

    func testLimitResetWaitsForFocusToEnd() {
        var m = AlertModel()
        let f = feed(resets: [NotchFeed.LimitReset(id: "r1", source: "claude", window: "5h", resetAt: t0 - 1_000)])
        let quiet = m.run(f, quiet: true)
        XCTAssertTrue(quiet.added.isEmpty)
        XCTAssertFalse(quiet.resetsChanged, "not marked seen during Focus")
        XCTAssertEqual(m.run(f, quiet: false).added.map(\.id), ["reset-r1"])
        // The standalone reset check honours Focus too.
        var m2 = AlertModel()
        XCTAssertTrue(m2.checkLimitResets(feed: f, now: now0, mode: .hidden, isUserAway: false, isQuiet: true).added.isEmpty)
    }

    func testLimitWarningsStillShow() {
        var m = AlertModel()
        let c = m.run(feed(claude5hPct: 0.95), quiet: true)
        XCTAssertEqual(c.added.map(\.kind), [.limit])
    }

    func testQuietNeedsSettingAndKnownFocus() {
        // (Focus on?, setting, quiet)
        let cases: [(Bool?, Bool?, Bool)] = [
            (true, nil, true),  // older vibe-rpc: on by default
            (true, true, true),
            (true, false, false),  // turned off in Settings
            (false, true, false),
            (nil, true, false),  // unknown (can't read the state): never hold
        ]
        for (focus, setting, want) in cases {
            XCTAssertEqual(FocusStatus.isQuiet(focusActive: focus, setting: setting), want, "\(String(describing: focus)) \(String(describing: setting))")
        }
    }

    func testAssertionsParsing() {
        let on =
            #"{"data":[{"storeAssertionRecords":[{"assertionDetails":{"assertionDetailsModeIdentifier":"com.apple.donotdisturb.mode.default"}}],"storeInvalidationRecords":[]}],"header":{"version":8}}"#
        // What this Mac's file held with every Focus off: only invalidations.
        let off =
            #"{"data":[{"storeInvalidationRequestRecords":[],"storeInvalidationRecords":[{"invalidationReason":"user-changed-state"}]}],"header":{"version":8}}"#
        let emptyList = #"{"data":[{"storeAssertionRecords":[]}]}"#
        XCTAssertEqual(FocusStatus.isActive(assertionsJSON: Data(on.utf8)), true)
        XCTAssertEqual(FocusStatus.isActive(assertionsJSON: Data(off.utf8)), false)
        XCTAssertEqual(FocusStatus.isActive(assertionsJSON: Data(emptyList.utf8)), false)
        XCTAssertNil(FocusStatus.isActive(assertionsJSON: Data("not json".utf8)))
        XCTAssertNil(FocusStatus.isActive(assertionsJSON: Data(#"{"something":"else"}"#.utf8)))
        XCTAssertEqual(
            FocusStatus.assertionsPath(home: "/Users/me"),
            "/Users/me/Library/DoNotDisturb/DB/Assertions.json")
    }
}

final class DisplayChoiceTests: XCTestCase {
    private let builtin = ScreenInfo(name: "Built-in Retina Display", hasNotch: true, isBuiltin: true)
    private let studio = ScreenInfo(name: "Studio Display", hasNotch: false, isBuiltin: false)
    private let dell = ScreenInfo(name: "DELL U2723QE", hasNotch: false, isBuiltin: false)
    private let air = ScreenInfo(name: "Built-in Retina Display", hasNotch: false, isBuiltin: true)

    func testPick() {
        // (screens in NSScreen order, setting, makiwm's focused output, expected index)
        let cases: [([ScreenInfo], NotchDisplay, String?, Int?, String)] = [
            ([], .builtin, nil, nil, "no screens"),
            ([studio, builtin], .builtin, nil, 1, "the notch, even when it isn't the main display"),
            ([studio, dell], .builtin, nil, 0, "lid closed: the main display"),
            ([studio, air], .builtin, nil, 1, "no notch: the built-in display"),
            ([studio, builtin], .main, nil, 0, "main: the menu bar's display"),
            ([builtin, studio, dell], .focused, "DELL U2723QE", 2, "follows makiwm"),
            ([builtin, studio], .focused, nil, 0, "no makiwm: like builtin"),
            ([studio, builtin], .focused, "Gone Display", 1, "unknown output: like builtin"),
        ]
        for (screens, setting, focused, want, label) in cases {
            XCTAssertEqual(DisplayChoice.pick(screens, setting: setting, focusedOutput: focused), want, label)
        }
    }

    func testSettingParsing() {
        XCTAssertEqual(NotchDisplay(setting: nil), .builtin)
        XCTAssertEqual(NotchDisplay(setting: "main"), .main)
        XCTAssertEqual(NotchDisplay(setting: "focused"), .focused)
        XCTAssertEqual(NotchDisplay(setting: "sideways"), .builtin)
    }

    func testRestingShapesStepAsideForABar() {
        var g = NotchGeometry(
            screenFrame: CGRect(x: 0, y: 0, width: 2560, height: 1440),
            notch: CGRect(x: 1185, y: 1415, width: 190, height: 25), hasPhysicalNotch: false)
        g.yieldsToBar = true
        XCTAssertEqual(NotchMode.hidden.size(for: g), .zero)
        XCTAssertEqual(NotchMode.live.size(for: g), .zero)
        XCTAssertNotEqual(NotchMode.alert(1).size(for: g), .zero, "alerts still show")
        XCTAssertNotEqual(NotchMode.limitAlert(1).size(for: g), .zero, "banners still show")
        XCTAssertNotEqual(NotchMode.expanded.size(for: g), .zero, "the panel still opens")
    }
}

final class NotchControlTests: XCTestCase {
    func testParsesRequests() {
        XCTAssertEqual(NotchAction(requestLine: Data(#"{"action":"toggle"}"#.utf8)), .toggle)
        XCTAssertEqual(NotchAction(requestLine: Data(#"{"action":"jump"}"#.utf8)), .jump)
        XCTAssertNil(NotchAction(requestLine: Data(#"{"action":"quit"}"#.utf8)))
        XCTAssertNil(NotchAction(requestLine: Data("toggle".utf8)))
    }

    func testReplyLine() throws {
        let line = NotchControlReply(ok: true, message: "Opened").line
        XCTAssertEqual(line.last, 0x0A)
        let obj = try XCTUnwrap(JSONSerialization.jsonObject(with: line.dropLast()) as? [String: Any])
        XCTAssertEqual(obj["ok"] as? Bool, true)
        XCTAssertEqual(obj["message"] as? String, "Opened")
        XCTAssertNil(obj["error"], "nil fields are left out")
    }

    func testOldestWaiting() {
        func a(_ id: String, _ since: Int64) -> NotchFeed.Attention {
            NotchFeed.Attention(id: id, source: "claude", project: "p", kind: "permission", text: "", since: since)
        }
        let old = a("old", 100)
        let mid = a("mid", 200)
        let new = a("new", 300)
        let all = [new, mid, old]
        XCTAssertEqual(
            Waiting.oldest(attention: all, showing: [new, mid], dismissed: [])?.id, "mid",
            "the oldest alert on screen first (old's window is already focused)")
        XCTAssertEqual(Waiting.oldest(attention: all, showing: [], dismissed: [])?.id, "old")
        XCTAssertEqual(Waiting.oldest(attention: all, showing: [], dismissed: ["old"])?.id, "mid")
        XCTAssertNil(Waiting.oldest(attention: [], showing: [], dismissed: []))
    }
}
