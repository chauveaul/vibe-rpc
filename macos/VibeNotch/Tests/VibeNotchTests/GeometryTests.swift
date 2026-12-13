import XCTest
@testable import VibeNotchCore

final class NotchModeSizeTests: XCTestCase {
    /// A 14" MacBook Pro: 1512 pt wide, a 185 x 32 pt notch.
    private let macBook = NotchGeometry(screenFrame: CGRect(x: 0, y: 0, width: 1512, height: 982),
                                        notch: CGRect(x: 663.5, y: 950, width: 185, height: 32),
                                        hasPhysicalNotch: true)

    func testSizes() {
        var narrowEars = macBook
        narrowEars.earWidth = 48
        var wideNotch = macBook
        wideNotch.notch.size.width = 600
        // (geometry, mode, expected size)
        let cases: [(NotchGeometry, NotchMode, CGSize)] = [
            (macBook, .hidden, CGSize(width: 185, height: 32)),
            (macBook, .live, CGSize(width: 185 + 120, height: 32)),
            (narrowEars, .live, CGSize(width: 185 + 96, height: 32)),
            // 2 + header (32 - 4) + body 168 + inset 12
            (macBook, .expanded, CGSize(width: 692, height: 210)),
            // Alerts: at least 480 wide; 32 + 6 + n * 46 - 3 + 8 tall, one row minimum.
            (macBook, .alert(1), CGSize(width: 480, height: 89)),
            (macBook, .alert(2), CGSize(width: 480, height: 135)),
            (macBook, .alert(0), CGSize(width: 480, height: 89)),
            (macBook, .limitAlert(3), CGSize(width: 460, height: 181)),
            // Never wider than the expanded panel.
            (wideNotch, .alert(1), CGSize(width: 692, height: 89)),
        ]
        for (g, mode, want) in cases {
            XCTAssertEqual(mode.size(for: g), want, "\(mode)")
        }
    }

    func testHeaderHeightHasAFloor() {
        let cases: [(CGFloat, CGFloat)] = [(32, 28), (38, 34), (24, 20), (10, 20)]
        for (notch, want) in cases {
            XCTAssertEqual(NotchMode.headerHeight(notch), want)
        }
    }

    func testRadiiAreConcentric() {
        XCTAssertEqual(NotchMode.liveRadius, NotchMode.artRadius + NotchMode.liveInset)
        XCTAssertEqual(NotchMode.alertRadius, NotchRadius.island + NotchMode.alertInset)
        XCTAssertEqual(NotchMode.expandedRadius, NotchRadius.control + NotchMode.expandedInset)
    }

    func testPanelFitsTheTallestShape() {
        let tall = NotchMode.expandedSize(notchHeight: 48)
        XCTAssertGreaterThan(NotchMode.panelSize.width, tall.width)
        XCTAssertGreaterThan(NotchMode.panelSize.height, tall.height)
    }
}
