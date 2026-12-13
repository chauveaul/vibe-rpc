import XCTest

@testable import VibeNotchCore

/// A fixed "now" well clear of the epoch, so drift windows can't underflow.
private let t0: Int64 = 1_800_000_000_000
private let now0 = Date(timeIntervalSince1970: Double(t0) / 1000)
private let hour: Int64 = 3_600_000

private typealias Window = NotchFeed.Usage.Window

/// A feed carrying only usage windows, as a statusline-fed vibe-rpc sends them.
private func usageFeed(
    claude5h: Window? = nil, claude7d: Window? = nil,
    agyPool: String? = nil, agy5h: Window? = nil, agy7d: Window? = nil,
    claudeSource: String = "statusline", agySource: String = "statusline"
) -> NotchFeed {
    var f = NotchFeed()
    f.usage.claude.source = claudeSource
    f.usage.claude.session = claude5h
    f.usage.claude.week = claude7d
    f.usage.antigravity.source = agySource
    f.usage.antigravity.pool = agyPool
    f.usage.antigravity.session = agy5h
    f.usage.antigravity.week = agy7d
    return f
}

private func resetsFeed(_ resets: [NotchFeed.LimitReset]) -> NotchFeed {
    var f = NotchFeed()
    f.limitResets = resets
    return f
}

private func finishedFeed(_ finished: [NotchFeed.Finished]) -> NotchFeed {
    var f = NotchFeed()
    f.finished = finished
    return f
}

private func finished(_ id: String, agoMs: Int64 = 1_000, turnMs: Int64 = 0, pid: Int32? = nil) -> NotchFeed.Finished {
    NotchFeed.Finished(id: id, source: "claude", project: "vibe-rpc", at: t0 - agoMs, turnMs: turnMs, hostAppPid: pid)
}

private extension AlertModel {
    /// `update` with the usual defaults: notch at rest, user present, no
    /// host frontmost unless its pid is listed.
    mutating func run(
        _ feed: NotchFeed?, at now: Date = now0, mode: NotchMode = .hidden, away: Bool = false,
        frontmostPids: Set<Int32> = []
    ) -> Changes {
        update(feed: feed, now: now, mode: mode, isUserAway: away) { f in
            f.hostAppPid.map(frontmostPids.contains) ?? false
        }
    }

    var bannerIds: [String] { banners.map(\.id) }
}

final class UsageLimitTests: XCTestCase {
    func testThresholdForPercentage() {
        // (fraction used, expected tier or nil for no banner)
        let cases: [(Double, Int?)] = [
            (0.00, nil), (0.50, nil), (0.85, nil), (0.894, nil),
            (0.896, 90), (0.90, 90), (0.94, 90),
            (0.946, 95), (0.95, 95), (0.99, 95),
            (0.996, 100), (1.00, 100), (1.30, 100),
        ]
        for (pct, tier) in cases {
            var m = AlertModel()
            let c = m.run(usageFeed(claude5h: Window(pct: pct, resetsAt: t0 + hour)))
            XCTAssertEqual(c.added.first?.threshold, tier, "pct \(pct)")
            XCTAssertEqual(c.added.count, tier == nil ? 0 : 1, "pct \(pct)")
        }
    }

    func testTitlesAndIds() {
        // (feed, expected id, title, subtitle)
        let resetAt = t0 + 2 * hour + 14 * 60_000
        let cases: [(NotchFeed, String, String, String)] = [
            (
                usageFeed(claude5h: Window(pct: 0.92, resetsAt: resetAt)),
                "claude-5h:\(resetAt):90", "Claude 5h limit at 92%", "5-hour window · resets in 2h 14m"
            ),
            (
                usageFeed(claude5h: Window(pct: 1.0, resetsAt: t0 + 30 * 60_000)),
                "claude-5h:\(t0 + 30 * 60_000):100", "Claude 5h limit reached", "5-hour window · resets in 30m"
            ),
            (
                usageFeed(claude7d: Window(pct: 0.97, resetsAt: 0)),
                "claude-7d:0:95", "Claude weekly limit at 97%", "Weekly"
            ),
            (
                usageFeed(agy5h: Window(pct: 0.9, resetsAt: resetAt)),
                "agy-gemini-5h:\(resetAt):90", "Antigravity 5h limit at 90%", "Gemini pool · resets in 2h 14m"
            ),
            (
                usageFeed(agyPool: "3p", agy5h: Window(pct: 0.95, resetsAt: 0)),
                "agy-3p-5h:0:95", "Antigravity 5h limit at 95%", "3P pool"
            ),
            (
                usageFeed(agyPool: "3p", agy7d: Window(pct: 1.0, resetsAt: 0)),
                "agy-3p-7d:0:100", "Antigravity weekly limit reached", "3P weekly"
            ),
        ]
        for (feed, id, title, subtitle) in cases {
            var m = AlertModel()
            let c = m.run(feed)
            XCTAssertEqual(c.added.map(\.id), [id])
            XCTAssertEqual(c.added.first?.title, title)
            XCTAssertEqual(c.added.first?.subtitle, subtitle)
            XCTAssertEqual(c.added.first?.kind, .limit)
            XCTAssertEqual(c.added.first?.lifetime, 10)
            XCTAssertTrue(c.tiersChanged)
        }
    }

    func testOnlyStatuslineSourcesCount() {
        // (claude source, antigravity source, banners expected)
        let cases: [(String, String, Int)] = [
            ("statusline", "statusline", 2),
            ("waiting", "statusline", 1),
            ("statusline", "setup", 1),
            ("other", "waiting", 0),
        ]
        for (cs, ags, n) in cases {
            var m = AlertModel()
            let f = usageFeed(
                claude5h: Window(pct: 0.95, resetsAt: t0 + hour),
                agy5h: Window(pct: 0.95, resetsAt: t0 + hour), claudeSource: cs, agySource: ags)
            XCTAssertEqual(m.run(f).added.count, n, "\(cs)/\(ags)")
        }
    }

    func testOncePerThresholdPerCycle() {
        let reset = t0 + hour
        // Each step: fraction used and resetsAt, then the tier expected to show (nil: none).
        let steps: [(Double, Int64, Int?)] = [
            (0.91, reset, 90),
            (0.92, reset, nil),  // same tier again
            (0.96, reset, 95),  // escalates
            (0.91, reset, nil),  // drops back: no repeat of 90
            (1.00, reset, 100),
            (1.00, reset, nil),
            (0.91, reset + 5 * hour, 90),  // a new cycle starts over
        ]
        var m = AlertModel()
        for (i, (pct, resetsAt, tier)) in steps.enumerated() {
            let c = m.run(usageFeed(claude5h: Window(pct: pct, resetsAt: resetsAt)))
            XCTAssertEqual(c.added.first?.threshold, tier, "step \(i)")
        }
    }

    func testHigherTierReplacesLowerBannerForSameWindow() {
        var m = AlertModel()
        let reset = t0 + hour
        _ = m.run(usageFeed(claude5h: Window(pct: 0.9, resetsAt: reset), claude7d: Window(pct: 0.9, resetsAt: 0)))
        let c = m.run(usageFeed(claude5h: Window(pct: 0.95, resetsAt: reset), claude7d: Window(pct: 0.9, resetsAt: 0)))
        XCTAssertEqual(c.removed, ["claude-5h:\(reset):90"])
        XCTAssertEqual(c.added.map(\.id), ["claude-5h:\(reset):95"])
        XCTAssertEqual(m.bannerIds, ["claude-5h:\(reset):95", "claude-7d:0:90"])
    }

    func testExpandedPanelMarksSeenWithoutBanner() {
        var m = AlertModel()
        let f = usageFeed(claude5h: Window(pct: 0.95, resetsAt: t0 + hour))
        let c = m.run(f, mode: .expanded)
        XCTAssertTrue(c.added.isEmpty)
        XCTAssertTrue(c.tiersChanged)
        XCTAssertEqual(m.notifiedTiers, ["claude-5h:\(t0 + hour)": 95])
        // Collapsing again doesn't replay it.
        XCTAssertTrue(m.run(f).added.isEmpty)
    }

    func testPersistedTiersSuppressRepeatsAfterRelaunch() {
        var m = AlertModel(notifiedTiers: ["claude-5h:\(t0 + hour)": 95])
        XCTAssertTrue(m.run(usageFeed(claude5h: Window(pct: 0.97, resetsAt: t0 + hour))).added.isEmpty)
        XCTAssertEqual(m.run(usageFeed(claude5h: Window(pct: 1.0, resetsAt: t0 + hour))).added.first?.threshold, 100)
    }

    func testExpiredCycleKeysArePruned() {
        // (stored key, kept after an update at t0)
        let cases: [(String, Bool)] = [
            ("claude-5h:\(t0 - 1)", false),
            ("claude-5h:\(t0)", false),
            ("claude-5h:\(t0 + 1)", true),
            ("claude-7d:0", true),  // unknown reset time: never expires by date
            ("agy-3p-5h:\(t0 - hour)", false),
        ]
        for (key, kept) in cases {
            var m = AlertModel(notifiedTiers: [key: 90])
            let c = m.run(usageFeed())
            XCTAssertEqual(m.notifiedTiers[key] != nil, kept, key)
            XCTAssertEqual(c.tiersChanged, !kept, key)
        }
    }

    func testUnknownResetTimeClearsOnceUsageDropsBelow85() {
        // (fraction the window falls back to, whether 90% notifies again afterwards)
        let cases: [(Double, Bool)] = [(0.84, true), (0.50, true), (0.85, false), (0.89, false)]
        for (low, again) in cases {
            var m = AlertModel()
            _ = m.run(usageFeed(claude5h: Window(pct: 0.9, resetsAt: 0)))
            _ = m.run(usageFeed(claude5h: Window(pct: low, resetsAt: 0)))
            let c = m.run(usageFeed(claude5h: Window(pct: 0.9, resetsAt: 0)))
            XCTAssertEqual(!c.added.isEmpty, again, "fell to \(low)")
            // Re-raised under the same id: its timer restarts, it isn't "removed".
            XCTAssertTrue(c.removed.isEmpty, "fell to \(low)")
        }
    }

    func testNilFeedDoesNothing() {
        var m = AlertModel(notifiedTiers: ["claude-5h:\(t0 - 1)": 90])
        XCTAssertEqual(m.run(nil), AlertModel.Changes())
        XCTAssertEqual(m.notifiedTiers.count, 1, "no feed, no pruning")
    }
}

final class LimitResetTests: XCTestCase {
    private func reset(
        _ id: String = "r1", source: String = "claude", pool: String? = nil,
        window: String = "5h", at: Int64 = t0 - 1_000
    ) -> NotchFeed.LimitReset {
        NotchFeed.LimitReset(id: id, source: source, pool: pool, window: window, resetAt: at)
    }

    func testDriftDeDuplication() {
        let prev = t0 - hour
        // (new resetAt relative to the last notified one, shown?)
        let cases: [(Int64, Bool)] = [
            (-hour, false),  // older
            (-1, false),
            (0, false),  // same
            (60_000, false),  // drift
            (120_000, false),  // edge of the drift window
            (120_001, true),  // a genuinely new reset
            (5 * hour, true),
        ]
        for (delta, shown) in cases {
            var m = AlertModel(notifiedLimitResets: ["claude-5h": prev])
            let c = m.run(resetsFeed([reset(at: prev + delta)]))
            XCTAssertEqual(!c.added.isEmpty, shown, "delta \(delta)")
            XCTAssertEqual(c.resetsChanged, shown, "delta \(delta)")
            XCTAssertEqual(m.notifiedLimitResets["claude-5h"], shown ? prev + delta : prev, "delta \(delta)")
        }
    }

    func testWindowKeys() {
        // (source, pool, window, key)
        let cases: [(String, String?, String, String)] = [
            ("claude", nil, "5h", "claude-5h"),
            ("claude", "3p", "7d", "claude-7d"),
            ("antigravity", nil, "5h", "agy-gemini-5h"),
            ("antigravity", "", "7d", "agy-gemini-7d"),
            ("antigravity", "3p", "5h", "agy-3p-5h"),
        ]
        for (source, pool, window, key) in cases {
            XCTAssertEqual(AlertModel.limitWindowKey(source: source, pool: pool, window: window), key)
        }
    }

    func testBannerText() {
        var m = AlertModel()
        let c = m.run(resetsFeed([reset("x", source: "antigravity", pool: "3p", window: "7d", at: t0 - 1_000)]))
        let a = try! XCTUnwrap(c.added.first)
        XCTAssertEqual(a.id, "reset-x")
        XCTAssertEqual(a.kind, .limitReset)
        XCTAssertEqual(a.title, "Antigravity weekly limit reset")
        XCTAssertEqual(a.subtitle, "3P weekly · ready to use")
        XCTAssertEqual(a.badge, "0%")
        XCTAssertEqual(a.lifetime, 10)
    }

    func testWaitsWhileUserIsAway() {
        var m = AlertModel()
        let f = resetsFeed([reset()])
        let away = m.run(f, away: true)
        XCTAssertTrue(away.added.isEmpty)
        XCTAssertFalse(away.resetsChanged, "not marked seen while away")
        XCTAssertEqual(m.run(f).added.map(\.id), ["reset-r1"])
    }

    func testUserPresence() {
        // (system asleep, displays asleep, locked, away)
        let cases: [(Bool, Bool, Bool, Bool)] = [
            (false, false, false, false),
            (true, false, false, true),
            (false, true, false, true),
            (false, false, true, true),
            (true, true, true, true),
        ]
        for (sys, screens, locked, away) in cases {
            XCTAssertEqual(UserPresence(systemAsleep: sys, screensAsleep: screens, screenLocked: locked).isAway, away)
        }
    }

    func testExpandedPanelMarksSeenWithoutBanner() {
        var m = AlertModel()
        let c = m.run(resetsFeed([reset()]), mode: .expanded)
        XCTAssertTrue(c.added.isEmpty)
        XCTAssertTrue(c.resetsChanged)
        XCTAssertTrue(m.run(resetsFeed([reset()])).added.isEmpty)
    }

    func testReplacesThatWindowsLimitWarning() {
        var m = AlertModel()
        _ = m.run(usageFeed(claude5h: Window(pct: 0.95, resetsAt: t0 + hour), claude7d: Window(pct: 0.9, resetsAt: 0)))
        var f = usageFeed(claude5h: Window(pct: 0.95, resetsAt: t0 + hour), claude7d: Window(pct: 0.9, resetsAt: 0))
        f.limitResets = [reset()]
        let c = m.run(f)
        XCTAssertEqual(c.removed, ["claude-5h:\(t0 + hour):95"])
        XCTAssertEqual(m.bannerIds, ["reset-r1", "claude-7d:0:90"])
    }

    func testWaitsForAFreeSlot() {
        var m = AlertModel()
        _ = m.run(finishedFeed([finished("a"), finished("b"), finished("c")]))
        XCTAssertEqual(m.banners.count, AlertModel.maxVisibleBanners)

        let f = resetsFeed([reset()])
        let full = m.run(f)
        XCTAssertTrue(full.added.isEmpty)
        XCTAssertFalse(full.resetsChanged, "a reset that couldn't show isn't marked seen")

        XCTAssertTrue(m.dismiss(id: "finished-a"))
        let freed = m.checkLimitResets(feed: f, now: now0, mode: .hidden, isUserAway: false)
        XCTAssertEqual(freed.added.map(\.id), ["reset-r1"])
        XCTAssertTrue(freed.removed.isEmpty)
    }

    func testReplacingAWarningNeedsNoFreeSlot() {
        var m = AlertModel()
        _ = m.run(usageFeed(claude5h: Window(pct: 0.95, resetsAt: t0 + hour)))
        _ = m.run(finishedFeed([finished("a"), finished("b")]))
        XCTAssertEqual(m.banners.count, 3)
        var f = NotchFeed()
        f.limitResets = [reset()]
        let c = m.run(f)
        XCTAssertEqual(c.added.map(\.id), ["reset-r1"])
        XCTAssertEqual(c.removed, ["claude-5h:\(t0 + hour):95"])
    }

    func testOnlyFillsTheSlotsLeft() {
        var m = AlertModel()
        _ = m.run(finishedFeed([finished("a")]))
        let c = m.run(
            resetsFeed([
                reset("r1", source: "claude", window: "5h"),
                reset("r2", source: "claude", window: "7d"),
                reset("r3", source: "antigravity", window: "5h"),
            ]))
        XCTAssertEqual(c.added.map(\.id), ["reset-r2", "reset-r1"])
        XCTAssertNil(m.notifiedLimitResets["agy-gemini-5h"], "the overflow reset waits")
    }

    func testResetSubtitles() {
        // (source, pool, window, resetAt, expected)
        let cases: [(String, String?, String, Int64, String)] = [
            ("claude", nil, "5h", 0, "5-hour window · ready to use"),
            ("claude", nil, "7d", t0 - 119_000, "Weekly window · ready to use"),
            ("antigravity", "gemini", "5h", t0, "Gemini pool · ready to use"),
            ("antigravity", "3p", "7d", t0, "3P weekly · ready to use"),
            ("antigravity", nil, "5h", t0, "5-hour window · ready to use"),
            ("claude", "3p", "5h", t0, "5-hour window · ready to use"),
        ]
        for (source, pool, window, at, want) in cases {
            XCTAssertEqual(
                AlertModel.limitResetSubtitle(
                    source: source, pool: pool, window: window,
                    resetAtMs: at, now: now0), want)
        }
        // Older than two minutes: shows when it reset instead.
        let old = AlertModel.limitResetSubtitle(source: "claude", pool: nil, window: "5h", resetAtMs: t0 - hour, now: now0)
        XCTAssertTrue(old.hasPrefix("5-hour window · reset "), old)
    }
}

final class FinishedTurnTests: XCTestCase {
    func testShowsEachTurnOnce() {
        var m = AlertModel()
        let f = finishedFeed([finished("a", turnMs: 134_000)])
        let c = m.run(f)
        let a = try! XCTUnwrap(c.added.first)
        XCTAssertEqual(a.id, "finished-a")
        XCTAssertEqual(a.title, "Claude Code finished")
        XCTAssertEqual(a.subtitle, "vibe-rpc · ready for your next prompt")
        XCTAssertEqual(a.badge, "2m 14s")
        XCTAssertEqual(a.kind, .finished)
        XCTAssertEqual(a.lifetime, 6)
        XCTAssertTrue(m.run(f).added.isEmpty)
        // Even after its banner is gone.
        m.dismissAll()
        XCTAssertTrue(m.run(f).added.isEmpty)
    }

    func testSkipped() {
        // (how long ago it finished, notch mode, host frontmost, shown)
        let cases: [(Int64, NotchMode, Bool, Bool)] = [
            (0, .hidden, false, true),
            (19_999, .live, false, true),
            (20_000, .hidden, false, false),  // stale
            (600_000, .hidden, false, false),
            (1_000, .expanded, false, false),  // already looking at the panel
            (1_000, .alert(1), false, true),
            (1_000, .hidden, true, false),  // its terminal is frontmost
        ]
        for (ago, mode, front, shown) in cases {
            var m = AlertModel()
            let f = finishedFeed([finished("a", agoMs: ago, pid: 42)])
            let c = m.run(f, mode: mode, frontmostPids: front ? [42] : [])
            XCTAssertEqual(!c.added.isEmpty, shown, "ago \(ago) mode \(mode) front \(front)")
            // Skipped turns are still marked seen.
            XCTAssertTrue(m.run(f).added.isEmpty)
        }
    }

    func testProjectlessSubtitle() {
        let a = AlertModel.finishedAlert(id: "x", source: "codex", project: "", turnMs: 0, isPreview: false)
        XCTAssertEqual(a.title, "Codex finished")
        XCTAssertEqual(a.subtitle, "Ready for your next prompt")
        XCTAssertEqual(a.badge, "done")
    }

    func testSeenSetIsCapped() {
        var m = AlertModel()
        let many = (0..<AlertModel.seenFinishedCap).map { finished("old\($0)", agoMs: hour) }
        _ = m.run(finishedFeed(many))
        XCTAssertEqual(m.seenFinished.count, AlertModel.seenFinishedCap)
        _ = m.run(finishedFeed([finished("new", agoMs: hour)]))
        XCTAssertEqual(m.seenFinished, ["new"], "past the cap only the feed's ids are kept")
    }

    func testTurnLength() {
        let cases: [(Int64, String)] = [
            (0, "done"), (-5, "done"), (999, "done"), (1_000, "1s"), (45_000, "45s"),
            (59_999, "59s"), (60_000, "1m 0s"), (134_000, "2m 14s"), (3_599_000, "59m 59s"),
            (3_600_000, "1h 0m"), (3_780_000, "1h 3m"), (90_000_000, "25h 0m"),
        ]
        for (ms, want) in cases {
            XCTAssertEqual(AlertModel.turnLength(ms: ms), want, "\(ms) ms")
        }
    }

    func testAgentNames() {
        let cases = [
            ("claude", "Claude Code"), ("opencode", "OpenCode"), ("codex", "Codex"),
            ("copilot", "Copilot"), ("jcode", "jcode"), ("antigravity", "Antigravity"), ("", "Antigravity"),
        ]
        for (source, name) in cases {
            XCTAssertEqual(Agents.name(for: source), name)
        }
    }
}

final class BannerSlotTests: XCTestCase {
    func testAtMostThreeNewestFirst() {
        var m = AlertModel()
        let c = m.run(finishedFeed([finished("a"), finished("b"), finished("c"), finished("d")]))
        XCTAssertEqual(m.bannerIds, ["finished-a", "finished-b", "finished-c"])
        XCTAssertEqual(c.added.map(\.id), m.bannerIds)
        XCTAssertTrue(c.removed.isEmpty, "a banner that never showed isn't reported removed")
    }

    func testNewBannersPushOutTheOldest() {
        var m = AlertModel()
        _ = m.run(finishedFeed([finished("a"), finished("b"), finished("c")]))
        let c = m.run(usageFeed(claude5h: Window(pct: 0.9, resetsAt: t0 + hour)))
        XCTAssertEqual(c.added.map(\.id), ["claude-5h:\(t0 + hour):90"])
        XCTAssertEqual(c.removed, ["finished-c"])
        XCTAssertEqual(m.bannerIds, ["claude-5h:\(t0 + hour):90", "finished-a", "finished-b"])
    }

    func testOrderAcrossRulesInOneUpdate() {
        var m = AlertModel()
        var f = usageFeed(claude5h: Window(pct: 0.9, resetsAt: t0 + hour))
        f.limitResets = [NotchFeed.LimitReset(id: "r", source: "claude", window: "7d", resetAt: t0)]
        f.finished = [finished("a")]
        _ = m.run(f)
        // Warnings first, then resets, then finished turns, each inserted on top.
        XCTAssertEqual(m.bannerIds, ["finished-a", "reset-r", "claude-5h:\(t0 + hour):90"])
    }

    func testDismiss() {
        var m = AlertModel()
        _ = m.run(finishedFeed([finished("a"), finished("b")]))
        XCTAssertFalse(m.dismiss(id: "nope"))
        XCTAssertTrue(m.dismiss(id: "finished-a"))
        XCTAssertFalse(m.dismiss(id: "finished-a"))
        XCTAssertEqual(m.bannerIds, ["finished-b"])
        XCTAssertEqual(m.dismissAll(), ["finished-b"])
        XCTAssertEqual(m.dismissAll(), [])
    }

    func testPreviewBypassesRules() {
        var m = AlertModel()
        let p = AlertModel.finishedAlert(id: "preview-finished", source: "claude", project: "", turnMs: 0, isPreview: true)
        m.showPreview([p])
        XCTAssertEqual(m.banners, [p])
        XCTAssertTrue(m.dismiss(id: "preview-finished"))
    }
}

final class LimitSubtitleTests: XCTestCase {
    func testRelativeAndUnknown() {
        // (pool, weekly, resetsAt, expected)
        let cases: [(String?, Bool, Int64, String)] = [
            (nil, false, 0, "5-hour window"),
            (nil, true, 0, "Weekly"),
            ("gemini", false, 0, "Gemini pool"),
            ("3p", true, 0, "3P weekly"),
            (nil, false, t0 + 45 * 60_000, "5-hour window · resets in 45m"),
            (nil, false, t0 + 4 * hour + 59_000, "5-hour window · resets in 4h 0m"),
            ("3p", false, t0 + hour + 60_000, "3P pool · resets in 1h 1m"),
            (nil, false, t0 - hour, "5-hour window · resets in 0m"),  // already past
        ]
        for (pool, week, at, want) in cases {
            XCTAssertEqual(AlertModel.limitSubtitle(pool: pool, isWeek: week, resetsAt: at, now: now0), want)
        }
        let weekly = AlertModel.limitSubtitle(pool: nil, isWeek: true, resetsAt: t0 + 3 * 24 * hour, now: now0)
        XCTAssertTrue(weekly.hasPrefix("Weekly · resets "), weekly)
    }
}

private func limitsFeed(_ limits: [NotchFeed.Limit]) -> NotchFeed {
    var f = NotchFeed()
    f.limits = limits
    return f
}

final class LimitsListTests: XCTestCase {
    func testDecodesLimits() throws {
        let json = #"""
            [{"id":"codex-5h","agent":"codex","window":"5h","label":"Codex 5h","pct":0.4,"resetsAt":1800000600000},
             {"id":"copilot-month","agent":"copilot","window":"month","label":"Copilot mo","pct":0,"resetsAt":0,"value":"6 req","noPct":true}]
            """#
        let list = try JSONDecoder().decode([NotchFeed.Limit].self, from: Data(json.utf8))
        XCTAssertEqual(list.map(\.id), ["codex-5h", "copilot-month"])
        XCTAssertTrue(list[0].hasPct)
        XCTAssertFalse(list[0].isLong)
        XCTAssertNil(list[0].pool)
        XCTAssertFalse(list[1].hasPct)
        XCTAssertEqual(list[1].value, "6 req")
        XCTAssertTrue(list[1].isLong)
    }

    func testOlderFeedsRebuildTheListFromUsage() {
        // An older vibe-rpc sends no list: rebuilt from usage, with the ids
        // alerts were keyed on before.
        let f = usageFeed(
            claude5h: Window(pct: 0.5, resetsAt: 1), claude7d: Window(pct: 0.2, resetsAt: 2),
            agyPool: "3p", agy5h: Window(pct: 0.9, resetsAt: 3))
        XCTAssertNil(f.limits)
        XCTAssertEqual(f.allLimits.map(\.id), ["claude-5h", "claude-7d", "agy-3p-5h"])
        XCTAssertEqual(f.allLimits.map(\.label), ["Claude 5h", "Claude 7d", "Agy 5h"])
        XCTAssertEqual(f.allLimits.map(\.window), ["5h", "week", "5h"])
        XCTAssertEqual(f.allLimits[2].pool, "3p")
        // Not set up: nothing.
        XCTAssertTrue(usageFeed(claude5h: Window(pct: 0.5, resetsAt: 1), claudeSource: "waiting", agySource: "setup").allLimits.isEmpty)
    }

    func testAnyAgentRaisesBanners() {
        let reset = t0 + 2 * hour + 14 * 60_000
        // (limit, expected id, title, subtitle)
        let cases: [(NotchFeed.Limit, String, String, String)] = [
            (
                .init(id: "codex-5h", agent: "codex", window: "5h", label: "Codex 5h", pct: 0.92, resetsAt: reset),
                "codex-5h:\(reset):90", "Codex 5h limit at 92%", "5-hour window · resets in 2h 14m"
            ),
            (
                .init(id: "codex-week", agent: "codex", window: "week", label: "Codex 7d", pct: 1, resetsAt: 0),
                "codex-week:0:100", "Codex weekly limit reached", "Weekly"
            ),
            (
                .init(id: "copilot-month", agent: "copilot", window: "month", label: "Copilot mo", pct: 0.96, resetsAt: 0, value: "288/300"),
                "copilot-month:0:95", "Copilot monthly limit at 96%", "Monthly"
            ),
            (
                .init(id: "newagent-30d", agent: "newagent", window: "30d", label: "New 30d", pct: 0.9, resetsAt: 0),
                "newagent-30d:0:90", "\(Agents.name(for: "newagent")) 30d limit at 90%", "30d window"
            ),
        ]
        for (limit, id, title, subtitle) in cases {
            var m = AlertModel()
            let c = m.run(limitsFeed([limit]))
            XCTAssertEqual(c.added.map(\.id), [id])
            XCTAssertEqual(c.added.first?.title, title)
            XCTAssertEqual(c.added.first?.subtitle, subtitle)
            XCTAssertEqual(c.added.first?.source, limit.agent)
        }
    }

    func testCountsWithoutALimitNeverAlert() {
        var m = AlertModel()
        let l = NotchFeed.Limit(
            id: "copilot-month", agent: "copilot", window: "month", label: "Copilot mo",
            pct: 1, resetsAt: 0, value: "900 req", noPct: true)
        XCTAssertTrue(m.run(limitsFeed([l])).added.isEmpty)
    }

    func testListWinsOverUsageAndKeepsOldKeys() {
        // The list is authoritative when present, and a tier persisted under
        // an old key ("claude-5h:<reset>") still suppresses a repeat.
        var m = AlertModel(notifiedTiers: ["claude-5h:\(t0 + hour)": 95])
        var f = usageFeed(agy5h: Window(pct: 0.99, resetsAt: t0 + hour))
        f.limits = [.init(id: "claude-5h", agent: "claude", window: "5h", label: "Claude 5h", pct: 0.97, resetsAt: t0 + hour)]
        XCTAssertTrue(m.run(f).added.isEmpty)
    }

    func testMonthlySubtitleUsesTheDate() {
        let s = AlertModel.limitSubtitle(pool: nil, window: "month", resetsAt: t0 + 20 * 24 * hour, now: now0)
        let f = DateFormatter()
        f.dateFormat = "MMM d"
        XCTAssertEqual(s, "Monthly · resets " + f.string(from: Date(timeIntervalSince1970: Double(t0 + 20 * 24 * hour) / 1000)))
        XCTAssertEqual(AlertModel.limitWindowKey(source: "codex", pool: nil, window: "week"), "codex-week")
        XCTAssertEqual(
            AlertModel.limitResetSubtitle(source: "copilot", pool: nil, window: "month", resetAtMs: t0, now: now0),
            "Monthly window · ready to use")
        XCTAssertEqual(
            AlertModel.limitResetAlert(
                id: "r", source: "codex", pool: nil, window: "week", resetAtMs: t0,
                isPreview: false, now: now0
            ).title, "Codex weekly limit reset")
    }
}
