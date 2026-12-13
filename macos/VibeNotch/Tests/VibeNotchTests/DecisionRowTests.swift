import XCTest

@testable import VibeNotchCore

/// Which alert rows offer Allow once / Deny, and how much room they take.
final class DecisionRowTests: XCTestCase {
    private let id = "abcdefghijklmnopqrstuvwx23"

    private func row(
        decidable: Bool? = true, kind: String = "permission", requestId: String? = nil,
        detail: String? = "git push origin main"
    ) -> NotchFeed.Attention {
        .init(
            id: "s:1", source: "claude", project: "app", kind: kind, text: "Claude needs your permission",
            since: 0, decidable: decidable, requestId: requestId ?? id, tool: "Bash", detail: detail,
            decideBy: 30_000)
    }

    func testOnlyWellFormedPermissionPromptsAreDecidable() {
        XCTAssertTrue(row().canDecide)
        XCTAssertFalse(row(decidable: nil).canDecide)  // older vibe-rpc
        XCTAssertFalse(row(decidable: false).canDecide)
        XCTAssertFalse(row(kind: "question").canDecide)
        XCTAssertFalse(row(requestId: "../../tmp/x").canDecide)
        XCTAssertFalse(row(requestId: "ABCDEFGHIJKLMNOPQRSTUVWX23").canDecide)
        XCTAssertFalse(row(requestId: "short").canDecide)
    }

    func testDetailThatCannotBeShownInFullKeepsJump() {
        let fits = String(repeating: "x", count: NotchFeed.Attention.detailLineChars * NotchFeed.Attention.maxDetailLines)
        XCTAssertTrue(row(detail: fits).canDecide)
        XCTAssertFalse(row(detail: fits + "x").canDecide)
        let manyLines = Array(repeating: "echo hi", count: NotchFeed.Attention.maxDetailLines + 1).joined(separator: "\n")
        XCTAssertFalse(row(detail: manyLines).canDecide)
    }

    func testSlots() {
        XCTAssertEqual(row(decidable: false).slots, 1)
        XCTAssertEqual(row().slots, 2)
        XCTAssertEqual(row(detail: nil).slots, 2)
        XCTAssertEqual(row(detail: "a\nb\nc").slots, 3)
        XCTAssertEqual(NotchMode.alertSlots([row(), row(decidable: false)]), 3)
    }
}
