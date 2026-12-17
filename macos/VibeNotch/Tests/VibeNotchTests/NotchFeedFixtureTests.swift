import Foundation
import XCTest

@testable import VibeNotchCore

/// testdata/notchfeed at the repo root: the golden feeds Go writes from
/// server.NotchFeed (internal/server/notchfeed_golden_test.go). Read in
/// place, so a Go change that breaks the decoder fails here.
private let fixtureDir = URL(fileURLWithPath: #filePath)
    .deletingLastPathComponent()  // VibeNotchTests
    .deletingLastPathComponent()  // Tests
    .deletingLastPathComponent()  // VibeNotch
    .deletingLastPathComponent()  // macos
    .deletingLastPathComponent()  // repo root
    .appendingPathComponent("testdata/notchfeed")

/// Decodes a fixture the way Feed.swift decodes a notch-feed line.
private func fixture(_ name: String) throws -> NotchFeed {
    let data = try Data(contentsOf: fixtureDir.appendingPathComponent(name))
    return try JSONDecoder().decode(NotchFeed.self, from: data)
}

final class NotchFeedFixtureTests: XCTestCase {
    func testEveryFixtureDecodes() throws {
        let names = try FileManager.default.contentsOfDirectory(atPath: fixtureDir.path)
            .filter { $0.hasSuffix(".json") }
        XCTAssertTrue(Set(names).isSuperset(of: ["minimal.json", "full.json", "legacy.json"]), "\(names)")
        for name in names {
            XCTAssertNoThrow(try fixture(name), name)
        }
    }

    func testMinimal() throws {
        let f = try fixture("minimal.json")
        XCTAssertTrue(f.enabled)
        XCTAssertFalse(f.daemonUp)
        XCTAssertFalse(f.active)
        XCTAssertEqual(f.status, "idle")
        XCTAssertEqual(f.theme, "auto")
        XCTAssertEqual(f.display, "builtin")
        XCTAssertEqual(f.quietDuringFocus, true)
        XCTAssertNil(f.pausedUntil)
        XCTAssertNil(f.sessionStart)
        XCTAssertNil(f.gifPath)
        XCTAssertEqual(f.today.hours, "0h")
        XCTAssertNil(f.today.goalLabel)
        XCTAssertEqual(f.usage.claude.source, "setup")
        XCTAssertNil(f.usage.claude.session)
        XCTAssertEqual(f.usage.antigravity.windowHours, "0h")
        XCTAssertTrue(f.running.isEmpty)
        XCTAssertTrue(f.attention.isEmpty)
        XCTAssertEqual(f.finished, [])
        XCTAssertEqual(f.limitResets, [])
        XCTAssertEqual(f.limits, [])
        XCTAssertTrue(f.allLimits.isEmpty)
    }

    func testFull() throws {
        let f = try fixture("full.json")
        XCTAssertEqual(f.version, "2.11.2")
        XCTAssertTrue(f.enabled && f.daemonUp && f.active && f.antigravity && f.claude)
        XCTAssertTrue(f.paused)
        XCTAssertEqual(f.pausedUntil, 1_780_326_900_000)
        XCTAssertEqual(f.theme, "mono")
        XCTAssertEqual(f.display, "focused")
        XCTAssertEqual(f.quietDuringFocus, true)

        XCTAssertEqual(f.status, "working")
        XCTAssertEqual(f.statusLabel, "Editing main.go")
        XCTAssertEqual(f.appName, "Claude Code")
        XCTAssertEqual(f.state, "demo-app · Opus 4.5")
        XCTAssertEqual(f.source, "claude")
        XCTAssertEqual(f.model, "Opus 4.5")
        XCTAssertEqual(f.project, "demo-app")
        XCTAssertEqual(f.hostApp, "/Applications/Ghostty.app")
        XCTAssertEqual(f.hostAppPid, 4242)
        XCTAssertEqual(f.sessionStart, 1_780_321_680_000)
        XCTAssertEqual(f.gifPath, "/tmp/vibe-rpc-fixture/gifs/working.gif")
        XCTAssertEqual(f.gifUrl, "https://example.com/vibe-rpc/working.gif")

        XCTAssertEqual(f.today.hours, "3.2h")
        XCTAssertEqual(f.today.activeMs, 11_520_000)
        XCTAssertEqual(f.today.prompts, 42)
        XCTAssertEqual(f.today.tokens, "1.2M")
        XCTAssertEqual(f.today.cost, "$4.20")
        XCTAssertEqual(f.today.streak, 9)
        XCTAssertEqual(f.today.goalLabel, "3.2h / 4h · 80%")
        XCTAssertEqual(f.today.goalPct, 0.8, accuracy: 1e-9)
        XCTAssertEqual(f.today.dualHours, "0.5h")

        XCTAssertEqual(f.running.count, 2)
        XCTAssertEqual(
            f.running[0],
            NotchFeed.Session(
                source: "claude", project: "demo-app", status: "working", statusText: "Working",
                doing: "Editing main.go", elapsed: "42m", onDiscord: true,
                hostApp: "/Applications/Ghostty.app", hostAppPid: 4242))
        XCTAssertNil(f.running[1].doing)
        XCTAssertFalse(f.running[1].onDiscord)

        let claude = f.usage.claude
        XCTAssertEqual(claude.source, "statusline")
        XCTAssertEqual(claude.session, .init(pct: 0.42, resetsAt: 1_780_331_400_000))
        XCTAssertEqual(claude.week, .init(pct: 0.91, resetsAt: 1_780_583_400_000))
        XCTAssertEqual(claude.updatedAt, 1_780_324_140_000)
        let agy = f.usage.antigravity
        XCTAssertEqual(agy.source, "statusline")
        XCTAssertEqual(agy.pool, "gemini")
        XCTAssertEqual(agy.session, .init(pct: 0.15, resetsAt: 1_780_335_000_000))
        XCTAssertEqual(agy.week, .init(pct: 0.33, resetsAt: 1_780_756_200_000))
        XCTAssertEqual(agy.updatedAt, 1_780_324_080_000)
        XCTAssertEqual(agy.windowActiveMs, 5_400_000)
        XCTAssertEqual(agy.windowHours, "1.5h")
        XCTAssertEqual(agy.pct, 0.3, accuracy: 1e-9)

        XCTAssertEqual(
            f.attention,
            [
                .init(
                    id: "sess-a1:1780324170000", source: "claude", project: "demo-app", kind: "permission",
                    text: "Run go test ./...", since: 1_780_324_170_000,
                    hostApp: "/Applications/Terminal.app", hostAppPid: 4242,
                    decidable: true, requestId: "abcdefghijklmnopqrstuvwx23", tool: "Bash",
                    detail: "go test ./...", decideBy: 1_780_324_230_000),
                .init(
                    id: "sess-b2:1780324110000", source: "antigravity", project: "sample-api", kind: "question",
                    text: "Which database should I use?", since: 1_780_324_110_000),
            ])
        XCTAssertEqual(
            f.finished,
            [
                .init(
                    id: "sess-c3:1780324195000", source: "codex", project: "demo-app", at: 1_780_324_195_000,
                    turnMs: 95_000, hostApp: "/Applications/Terminal.app", hostAppPid: 4243)
            ])
        XCTAssertEqual(
            f.limitResets,
            [
                .init(id: "claude-5h:1780323600", source: "claude", window: "5h", resetAt: 1_780_323_600_000, prevPct: 87),
                .init(
                    id: "agy-gemini-7d:1780320600", source: "antigravity", pool: "gemini", window: "7d",
                    resetAt: 1_780_320_600_000, prevPct: 64),
            ])
        XCTAssertEqual(
            f.allLimits.map(\.id),
            ["claude-5h", "claude-7d", "agy-gemini-5h", "agy-gemini-7d", "codex-5h", "codex-week", "copilot-month"])
        XCTAssertEqual(
            f.allLimits[0],
            .init(
                id: "claude-5h", agent: "claude", window: "5h", label: "Claude 5h",
                pct: 0.42, resetsAt: 1_780_331_400_000))
        XCTAssertEqual(f.allLimits[2].pool, "gemini")
        XCTAssertEqual(f.allLimits[4].pct, 0.64, accuracy: 1e-9)
        XCTAssertEqual(
            f.allLimits[6],
            .init(
                id: "copilot-month", agent: "copilot", window: "month", label: "Copilot mo",
                pct: 0, resetsAt: 1_782_864_000_000, value: "37 req", noPct: true))
        XCTAssertEqual(f.models?.map(\.id), ["gpt-5-3-codex", "sonnet-5-5", "gemini-4-neon"])
        XCTAssertEqual(f.models?[1].todayCost ?? 0, 2.44, accuracy: 1e-6)
        XCTAssertEqual(f.agents?.map(\.agent), ["claude", "antigravity", "copilot"])
        XCTAssertEqual(f.agents?[1].windows.count, 4)
    }

    /// A v2.2.0 daemon: no theme, finished or limitResets keys at all.
    func testLegacy() throws {
        let f = try fixture("legacy.json")
        XCTAssertEqual(f.version, "2.2.0")
        XCTAssertEqual(f.status, "working")
        XCTAssertTrue(f.active)
        XCTAssertNil(f.theme)
        XCTAssertNil(f.display)
        XCTAssertNil(f.quietDuringFocus)
        XCTAssertNil(f.finished)
        XCTAssertNil(f.limitResets)
        // No limits list: rebuilt from usage.
        XCTAssertNil(f.limits)
        XCTAssertEqual(f.allLimits.map(\.id), ["claude-5h", "claude-7d"])
        XCTAssertNil(f.hostApp)
        XCTAssertNil(f.hostAppPid)
        XCTAssertEqual(f.sessionStart, 1_780_321_680_000)
        XCTAssertEqual(f.today.prompts, 42)
        XCTAssertNil(f.today.goalLabel)
        XCTAssertEqual(f.running.count, 1)
        XCTAssertEqual(f.usage.claude.session?.pct, 0.42)
        XCTAssertEqual(f.usage.antigravity.source, "setup")
        XCTAssertNil(f.usage.antigravity.session)
        XCTAssertEqual(f.attention.map(\.id), ["sess-a1:1780324170000"])
        XCTAssertEqual(f.attention.first?.hostAppPid, 4242)
        // An old daemon never offers Allow / Deny: the row keeps Jump.
        XCTAssertNil(f.attention.first?.decidable)
        XCTAssertEqual(f.attention.first?.canDecide, false)
    }
}
