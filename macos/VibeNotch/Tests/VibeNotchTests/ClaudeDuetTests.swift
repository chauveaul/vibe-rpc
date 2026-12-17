import XCTest

@testable import VibeNotchCore

final class ClaudeDuetTests: XCTestCase {
    func testParseUsageJSONWithExtraUsageAndDuetCredits() {
        let json = """
            {
              "five_hour": {
                "utilization": 37.0,
                "resets_at": "2026-12-17T06:00:00Z"
              },
              "seven_day": {
                "utilization": 26.0,
                "resets_at": "2026-12-21T00:00:00Z"
              },
              "extra_usage": {
                "is_enabled": true,
                "monthly_limit": 20000,
                "used_credits": 4250,
                "utilization": 21.25
              },
              "duet_weekly": {
                "used_credits": 12500,
                "weekly_limit": 50000,
                "resets_at": "2026-12-21T00:00:00Z"
              }
            }
            """
        let snap = ClaudeDuetParser.parseUsageJSON(Data(json.utf8))
        XCTAssertNotNil(snap)
        XCTAssertEqual(snap?.fiveHour?.pct ?? -1, 0.37, accuracy: 1e-4)
        XCTAssertEqual(snap?.sevenDay?.pct ?? -1, 0.26, accuracy: 1e-4)

        let extra = snap?.dollarWindows.first { $0.kind == .extraUsage }
        XCTAssertNotNil(extra)
        XCTAssertEqual(extra?.usedDollars ?? -1, 42.5, accuracy: 1e-4)
        XCTAssertEqual(extra?.limitDollars ?? -1, 200.0, accuracy: 1e-4)
        XCTAssertEqual(extra?.formattedValue, "$42.5/$200")

        let duet = snap?.dollarWindows.first { $0.kind == .duetWeekly }
        XCTAssertNotNil(duet)
        XCTAssertEqual(duet?.usedDollars ?? -1, 125.0, accuracy: 1e-4)
        XCTAssertEqual(duet?.limitDollars ?? -1, 500.0, accuracy: 1e-4)
        XCTAssertEqual(duet?.formattedValue, "$125/$500")
        XCTAssertEqual(duet?.pct ?? -1, 0.25, accuracy: 1e-4)
    }

    func testParseOverageJSONDividesCentsBy100() {
        let json = """
            {
              "is_enabled": true,
              "used_credits": 1825,
              "monthly_credit_limit": 5000,
              "currency": "USD"
            }
            """
        let win = ClaudeDuetParser.parseOverageJSON(Data(json.utf8))
        XCTAssertNotNil(win)
        XCTAssertEqual(win?.usedDollars ?? -1, 18.25, accuracy: 1e-4)
        XCTAssertEqual(win?.limitDollars ?? -1, 50.0, accuracy: 1e-4)
        XCTAssertEqual(win?.formattedValue, "$18.3/$50")
    }

    func testParseDisabledExtraUsageReturnsNil() {
        let json = """
            {
              "is_enabled": false,
              "used_credits": 0,
              "monthly_credit_limit": 5000
            }
            """
        XCTAssertNil(ClaudeDuetParser.parseOverageJSON(Data(json.utf8)))
    }

    func testParseRenderedUsagePageTextExtractsDuetWeeklyAndDaily() {
        let pageText = """
            Plan usage limits
            Current session 42% used
            Weekly limits 31% used

            Claude Duet
            Weekly promotional credit
            $142.50 / $500.00
            Resets in 3d 4h

            Daily limit
            $18.20 of $75
            Resets in 11h 20m
            """
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let wins = ClaudeDuetParser.parseRenderedUsageText(pageText, now: now)
        XCTAssertEqual(wins.count, 2)

        let weekly = wins.first { $0.kind == .duetWeekly }
        XCTAssertEqual(weekly?.usedDollars ?? -1, 142.5, accuracy: 1e-4)
        XCTAssertEqual(weekly?.limitDollars ?? -1, 500.0, accuracy: 1e-4)
        XCTAssertEqual(weekly?.formattedValue, "$143/$500")
        XCTAssertTrue((weekly?.resetsAt ?? 0) > Int64(now.timeIntervalSince1970 * 1000))

        let daily = wins.first { $0.kind == .duetDaily }
        XCTAssertEqual(daily?.usedDollars ?? -1, 18.2, accuracy: 1e-4)
        XCTAssertEqual(daily?.limitDollars ?? -1, 75.0, accuracy: 1e-4)
        XCTAssertEqual(daily?.formattedValue, "$18.2/$75")
    }

    func testMergeEnrichesClaudeAgentAndTriggersLimitAlert() {
        let claude = AgentRingItem(
            id: "claude", name: "Claude", shortName: "Claude", provider: .claude, active: true,
            windows: [
                NotchFeed.AgentWindow(id: "claude-5h", window: "5h", label: "5h", pct: 0.42, resetsAt: 0),
                NotchFeed.AgentWindow(id: "claude-7d", window: "week", label: "Weekly", pct: 0.31, resetsAt: 0),
            ]
        )
        let snap = ClaudeDuetSnapshot(
            orgName: "Personal",
            dollarWindows: [
                DollarUsageWindow(
                    id: "claude-duet-7d", kind: .duetWeekly, label: "Duet 7d", window: "week",
                    usedDollars: 455, limitDollars: 500, resetsAt: 0)
            ]
        )

        let merged = ClaudeDuetSnapshot.merge(into: [claude], snapshot: snap)
        XCTAssertEqual(merged.count, 1)
        XCTAssertEqual(merged[0].windows.map(\.id), ["claude-5h", "claude-7d", "claude-duet-7d"])
        XCTAssertEqual(merged[0].windows.last?.value, "$455/$500")

        // Verify AlertModel raises a dollar limit alert at 90%+
        let feedWithDuet = ClaudeDuetSnapshot.mergeLimits(into: NotchFeed(), snapshot: snap)
        var alertModel = AlertModel()
        let changes = alertModel.update(feed: feedWithDuet, now: Date(), mode: .live, isUserAway: false, minLimitThreshold: 90) { _ in false }
        XCTAssertEqual(changes.added.count, 1)
        XCTAssertEqual(changes.added[0].title, "Claude Duet 7d at $455/$500")
        XCTAssertEqual(changes.added[0].actionURL, "https://claude.ai/settings/usage")
    }

    func testSanitizeNotificationRejectsNonClaudeURLsAndBuildsBanner() {
        let notif = ClaudeDuetParser.sanitizeNotification(
            title: "Morning brief ready",
            body: "3 items need your review",
            url: "https://claude.ai/duet/task/123"
        )
        XCTAssertNotNil(notif)
        XCTAssertEqual(notif?.url, "https://claude.ai/duet/task/123")
        let banner = notif!.toBanner()
        XCTAssertEqual(banner.kind, .duet)
        XCTAssertEqual(banner.badge, "Duet")
        XCTAssertEqual(banner.actionURL, "https://claude.ai/duet/task/123")

        let unsafe = ClaudeDuetParser.sanitizeNotification(title: "Test", body: "Body", url: "https://evil.example/phish")
        XCTAssertNil(unsafe?.url)
    }

    func testParseSplitLineAndRemainingDollarFormats() {
        let splitText = """
            Claude Duet
            $42.50 spent
            $500.00 weekly limit
            Resets in 2d 3h

            Extra usage
            $38.00 left of $50.00
            """
        let wins = ClaudeDuetParser.parseRenderedUsageText(splitText, now: Date())
        let weekly = wins.first { $0.kind == .duetWeekly }
        XCTAssertEqual(weekly?.usedDollars ?? -1, 42.5, accuracy: 1e-4)
        XCTAssertEqual(weekly?.limitDollars ?? -1, 500.0, accuracy: 1e-4)

        let extra = wins.first { $0.kind == .extraUsage }
        XCTAssertEqual(extra?.usedDollars ?? -1, 12.0, accuracy: 1e-4)
        XCTAssertEqual(extra?.limitDollars ?? -1, 50.0, accuracy: 1e-4)
    }

    func testParseExactClaudeAISettingsUsageScreenshotLayout() {
        let exactPage = """
            Your usage Pro
            Current session
            Resets at 8:40 AM
            2%
            This week >
            Resets Monday 1:00 AM
            72%
            Usage we're covering for you
            It comes from promotional credits, so it doesn't count toward your 5-hour or weekly limit.
            Claude Duet credit >
            Resets Mon 1:00 AM
            $32.68 / $500 USD used
            24-hour limit
            Resets Fri 1:58 AM
            $32.68 / $75 USD used
            """
        let now = Date(timeIntervalSince1970: 1_797_476_823)
        let wins = ClaudeDuetParser.parseRenderedUsageText(exactPage, now: now)
        XCTAssertEqual(wins.count, 2)

        let weekly = wins.first { $0.kind == .duetWeekly }
        XCTAssertEqual(weekly?.usedDollars ?? -1, 32.68, accuracy: 1e-4)
        XCTAssertEqual(weekly?.limitDollars ?? -1, 500.0, accuracy: 1e-4)
        XCTAssertEqual(weekly?.formattedValue, "$32.7/$500")
        XCTAssertTrue((weekly?.resetsAt ?? 0) > Int64(now.timeIntervalSince1970 * 1000))

        let daily = wins.first { $0.kind == .duetDaily }
        XCTAssertEqual(daily?.usedDollars ?? -1, 32.68, accuracy: 1e-4)
        XCTAssertEqual(daily?.limitDollars ?? -1, 75.0, accuracy: 1e-4)
        XCTAssertEqual(daily?.formattedValue, "$32.7/$75")
        XCTAssertTrue((daily?.resetsAt ?? 0) > Int64(now.timeIntervalSince1970 * 1000))
    }

    func testDuetLedgerSeedsIncrementsAndHandlesRollover() {
        var ledger = ClaudeDuetLedger()
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(secondsFromGMT: 0)!
        let day1 = Date(timeIntervalSince1970: 1_797_476_823)  // 2026-12-17
        let wkReset1: Int64 = 1_797_811_200_000

        // 1) Initial seed: $34.32 spent today
        let s1 = ClaudeDuetSnapshot(dollarWindows: [
            DollarUsageWindow(
                id: "claude-duet-7d", kind: .duetWeekly, label: "Duet 7d", window: "week", usedDollars: 34.32, limitDollars: 500, resetsAt: wkReset1),
            DollarUsageWindow(id: "claude-duet-24h", kind: .duetDaily, label: "Duet 24h", window: "24h", usedDollars: 34.32, limitDollars: 75, resetsAt: 0),
        ])
        XCTAssertTrue(ledger.record(snapshot: s1, includeInTokens: true, now: day1, calendar: cal))
        let key1 = ClaudeDuetLedger.dayKey(for: day1, calendar: cal)
        XCTAssertEqual(ledger.byDay[key1]?.costUsd ?? -1, 34.32, accuracy: 1e-4)

        // 2) Same cycle increment: $34.32 -> $42.78 (+$8.46)
        let s2 = ClaudeDuetSnapshot(dollarWindows: [
            DollarUsageWindow(
                id: "claude-duet-7d", kind: .duetWeekly, label: "Duet 7d", window: "week", usedDollars: 42.78, limitDollars: 500, resetsAt: wkReset1)
        ])
        XCTAssertTrue(ledger.record(snapshot: s2, includeInTokens: true, now: day1.addingTimeInterval(600), calendar: cal))
        XCTAssertEqual(ledger.byDay[key1]?.costUsd ?? -1, 42.78, accuracy: 1e-4)

        // 3) Duplicate reading produces no change
        XCTAssertFalse(ledger.record(snapshot: s2, includeInTokens: true, now: day1.addingTimeInterval(900), calendar: cal))

        // 4) Weekly rollover on a new day: resets to $12.50
        let day2 = day1.addingTimeInterval(4 * 86_400)
        let key2 = ClaudeDuetLedger.dayKey(for: day2, calendar: cal)
        let s3 = ClaudeDuetSnapshot(dollarWindows: [
            DollarUsageWindow(
                id: "claude-duet-7d", kind: .duetWeekly, label: "Duet 7d", window: "week",
                usedDollars: 12.50, limitDollars: 500, resetsAt: wkReset1 + 7 * 86_400_000)
        ])
        XCTAssertTrue(ledger.record(snapshot: s3, includeInTokens: true, now: day2, calendar: cal))
        XCTAssertEqual(ledger.byDay[key2]?.costUsd ?? -1, 12.50, accuracy: 1e-4)
        XCTAssertEqual(ledger.byDay[key1]?.costUsd ?? -1, 42.78, accuracy: 1e-4)
    }
}
