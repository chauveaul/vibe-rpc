import XCTest

@testable import VibeNotchCore

final class SidebarModelTests: XCTestCase {
    func testDemoItemsMatchReelFiguresForToday() {
        let s = SidebarSettings(ringDisplay: .percent, dataSource: .demo, period: .today, currency: .eur)
        let items = SidebarModelBuilder.items(feed: nil, settings: s)
        XCTAssertEqual(items.count, 3)
        XCTAssertEqual(items.map(\.usedPct), [21, 73, 52])
        XCTAssertEqual(items.map { $0.formattedSpent(currency: .eur) }, ["€0.58", "€2.44", "€2.60"])
        XCTAssertEqual(items.map { $0.formattedLeft(currency: .eur) }, ["€2.19", "€0.89", "€2.39"])

        let totals = SidebarTotals(items: items)
        XCTAssertEqual(totals.usedPct, 51)
        XCTAssertEqual(ModelRingItem.formatMoney(totals.spent, currency: .eur), "€5.62")
        XCTAssertEqual(ModelRingItem.formatMoney(totals.left, currency: .eur), "€5.47")
    }

    func testRingCaptionsAcrossDisplayModes() {
        let item = ModelRingItem(
            id: "sonnet-5-5", name: "Claude Sonnet 5.5", provider: .claude,
            spent: 2.44, budget: 3.33, tokens: 1_250_000)
        XCTAssertEqual(item.ringCaption(display: .percent, currency: .usd), "73%")
        XCTAssertEqual(item.ringCaption(display: .costAndPercent, currency: .usd), "$2.44·73%")
        XCTAssertEqual(item.ringCaption(display: .costAndPercent, currency: .eur), "€2.44·73%")
        XCTAssertEqual(item.ringCaption(display: .tokens, currency: .usd), "1.2M")
    }

    func testLiveFeedUsesModelsAcrossPeriods() {
        var feed = NotchFeed()
        feed.models = [
            NotchFeed.ModelUsage(
                id: "sonnet-5-5", name: "Claude Sonnet 5.5", provider: "claude",
                todayTokens: 500_000, todayCost: 2.50,
                week7dTokens: 3_500_000, week7dCost: 17.50,
                month30dTokens: 12_000_000, month30dCost: 60.00,
                inputRate: 2.0, outputRate: 10.0)
        ]

        let todayItems = SidebarModelBuilder.items(
            feed: feed, settings: SidebarSettings(dataSource: .live, period: .today))
        XCTAssertEqual(todayItems.count, 1)
        XCTAssertEqual(todayItems[0].spent, 2.50, accuracy: 1e-6)
        XCTAssertEqual(todayItems[0].budget, 5.00, accuracy: 1e-6)
        XCTAssertEqual(todayItems[0].usedPct, 50)

        let weekItems = SidebarModelBuilder.items(
            feed: feed, settings: SidebarSettings(dataSource: .live, period: .last7Days))
        XCTAssertEqual(weekItems[0].spent, 17.50, accuracy: 1e-6)
        XCTAssertEqual(weekItems[0].budget, 35.00, accuracy: 1e-6)
        XCTAssertEqual(weekItems[0].usedPct, 50)

        let monthItems = SidebarModelBuilder.items(
            feed: feed, settings: SidebarSettings(dataSource: .live, period: .last30Days))
        XCTAssertEqual(monthItems[0].spent, 60.00, accuracy: 1e-6)
        XCTAssertEqual(monthItems[0].budget, 150.00, accuracy: 1e-6)
        XCTAssertEqual(monthItems[0].usedPct, 40)
    }

    func testLiveFallbackPadsToThreeCoreRings() {
        let items = SidebarModelBuilder.items(feed: NotchFeed(), settings: SidebarSettings(dataSource: .live))
        XCTAssertEqual(items.count, 3)
        XCTAssertEqual(items.map(\.provider), [.openai, .claude, .gemini])
    }

    func testProviderClassification() {
        XCTAssertEqual(ModelProvider(raw: "gpt-5-3-codex"), .openai)
        XCTAssertEqual(ModelProvider(raw: "claude-sonnet-5-5"), .claude)
        XCTAssertEqual(ModelProvider(raw: "gemini-4-neon"), .gemini)
        XCTAssertEqual(ModelProvider(raw: "antigravity"), .gemini)
        XCTAssertEqual(ModelProvider(raw: "copilot"), .copilot)
        XCTAssertEqual(ModelProvider(raw: "opencode"), .opencode)
        XCTAssertEqual(ModelProvider(raw: "jcode"), .jcode)
        XCTAssertEqual(ModelProvider(raw: "unknown"), .other)
    }

    func testManualModeHonorsOverrides() {
        var settings = SidebarSettings(dataSource: .manual, period: .today)
        settings.dailyBudgets["claude-default"] = 10.0
        settings.manualSpent["claude-default"] = 4.0
        let items = SidebarModelBuilder.items(feed: NotchFeed(), settings: settings)
        let claude = items.first { $0.id == "claude-default" }
        XCTAssertEqual(claude?.spent, 4.0)
        XCTAssertEqual(claude?.left, 6.0)
        XCTAssertEqual(claude?.usedPct, 40)
    }

    func testAgentLimitsOnlyShowsUsedAgentsAndBothAntigravityPools() {
        var feed = NotchFeed()
        feed.agents = [
            NotchFeed.AgentUsage(
                agent: "claude", name: "Claude", active: true, primaryPct: 0.42,
                windows: [
                    NotchFeed.AgentWindow(id: "claude-5h", window: "5h", label: "5h", pct: 0.42, resetsAt: 0),
                    NotchFeed.AgentWindow(id: "claude-7d", window: "week", label: "Weekly", pct: 0.31, resetsAt: 0),
                ]),
            NotchFeed.AgentUsage(
                agent: "antigravity", name: "Antigravity", active: false, primaryPct: 0.27, activePool: "gemini",
                windows: [
                    NotchFeed.AgentWindow(id: "agy-gemini-5h", window: "5h", label: "5h", pool: "gemini", pct: 0.27, resetsAt: 0),
                    NotchFeed.AgentWindow(id: "agy-gemini-7d", window: "week", label: "Weekly", pool: "gemini", pct: 0.19, resetsAt: 0),
                    NotchFeed.AgentWindow(id: "agy-3p-5h", window: "5h", label: "5h", pool: "3p", pct: 0.58, resetsAt: 0),
                    NotchFeed.AgentWindow(id: "agy-3p-7d", window: "week", label: "Weekly", pool: "3p", pct: 0.34, resetsAt: 0),
                ]),
        ]

        let items = AgentLimitBuilder.items(feed: feed, settings: SidebarSettings(dataSource: .live))
        XCTAssertEqual(items.map(\.id), ["claude", "antigravity"])
        XCTAssertEqual(items[0].primaryPct(), 42)
        XCTAssertEqual(items[0].windows.map(\.label), ["5h", "Weekly"])

        let agy = items[1]
        XCTAssertTrue(agy.hasThirdPartyPool)
        XCTAssertEqual(agy.primaryPct(), 27)
        XCTAssertEqual(agy.primaryPct(selectedPool: "3p"), 58)
        XCTAssertEqual(agy.windows(forPool: "gemini").count, 2)
        XCTAssertEqual(agy.windows(forPool: "3p").count, 2)
        XCTAssertEqual(agy.secondaryFraction(selectedPool: "gemini") ?? -1, 0.19, accuracy: 1e-6)
        XCTAssertEqual(agy.secondaryFraction(selectedPool: "3p") ?? -1, 0.34, accuracy: 1e-6)
        XCTAssertEqual(agy.maxFraction(selectedPool: "3p"), 0.58, accuracy: 1e-6)
        XCTAssertEqual(agy.remainingPct(selectedPool: "3p"), 42)
        XCTAssertEqual(agy.ringCaption(display: .remaining, currency: .usd, selectedPool: "3p"), "42%")
    }

    func testPaceFractionAndWindowDurations() {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        // 5h window with 2.5h remaining -> 50% elapsed
        let fiveHReset = Int64((now.timeIntervalSince1970 + 2.5 * 3600) * 1000)
        let fiveH = NotchFeed.AgentWindow(id: "c-5h", window: "5h", label: "5h", pct: 0.42, resetsAt: fiveHReset)
        XCTAssertEqual(AgentLimitBuilder.paceFraction(window: fiveH, now: now) ?? -1, 0.5, accuracy: 1e-4)

        // 7d window with 3.5d remaining -> 50% elapsed
        let weekReset = Int64((now.timeIntervalSince1970 + 3.5 * 86_400) * 1000)
        let week = NotchFeed.AgentWindow(id: "c-7d", window: "week", label: "Weekly", pct: 0.30, resetsAt: weekReset)
        XCTAssertEqual(AgentLimitBuilder.paceFraction(window: week, now: now) ?? -1, 0.5, accuracy: 1e-4)

        // Unknown reset time -> nil
        let unknown = NotchFeed.AgentWindow(id: "c-u", window: "5h", label: "5h", pct: 0.30, resetsAt: 0)
        XCTAssertNil(AgentLimitBuilder.paceFraction(window: unknown, now: now))
    }

    func testSidebarSettingsDecodesLegacyPayloadWithDefaults() throws {
        let legacyJSON = Data(#"{"ringDisplay":"percent","dataSource":"live","period":"today","currency":"usd"}"#.utf8)
        let decoded = try JSONDecoder().decode(SidebarSettings.self, from: legacyJSON)
        XCTAssertEqual(decoded.ringStyle, .dual)
        XCTAssertEqual(decoded.limitAlertThreshold, .at90)
        XCTAssertEqual(decoded.idleMode, .hidden)
    }

    func testCustomLimitAlertThreshold80AndOff() {
        var feed = NotchFeed()
        feed.limits = [
            NotchFeed.Limit(id: "claude-5h", agent: "claude", window: "5h", label: "Claude 5h", pct: 0.83, resetsAt: 0)
        ]
        var modelAt90 = AlertModel()
        let c90 = modelAt90.update(feed: feed, now: Date(), mode: .live, isUserAway: false, minLimitThreshold: 90) { _ in false }
        XCTAssertTrue(c90.added.isEmpty)

        var modelAt80 = AlertModel()
        let c80 = modelAt80.update(feed: feed, now: Date(), mode: .live, isUserAway: false, minLimitThreshold: 80) { _ in false }
        XCTAssertEqual(c80.added.count, 1)
        XCTAssertEqual(c80.added[0].threshold, 80)

        var modelOff = AlertModel()
        let cOff = modelOff.update(feed: feed, now: Date(), mode: .live, isUserAway: false, minLimitThreshold: nil) { _ in false }
        XCTAssertTrue(cOff.added.isEmpty)
    }
}
