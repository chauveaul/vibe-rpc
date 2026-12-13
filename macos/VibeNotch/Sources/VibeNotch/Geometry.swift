import AppKit

/// Where the notch is on screen, in AppKit screen coordinates (origin at the
/// bottom-left). On Macs without a notch we pretend there's one the height of
/// the menu bar at the top center, so VibeNotch still works on external
/// displays.
struct NotchGeometry: Equatable {
    var screenFrame: CGRect
    var notch: CGRect
    var hasPhysicalNotch: Bool
    /// The screen's name as noren and makiwm report it ("Built-in Retina Display").
    var displayName: String?
    /// Width of each live-activity ear. Shrinks further to end one gap before
    /// noren's islands when noren reserves a narrower `notch-margin`.
    var earWidth: CGFloat = NotchMode.defaultEarWidth

    var notchWidth: CGFloat { notch.width }
    var notchHeight: CGFloat { notch.height }

    static func current() -> NotchGeometry {
        let screens = NSScreen.screens
        let screen = screens.first(where: { $0.safeAreaInsets.top > 0 }) ?? NSScreen.main ?? screens.first!
        let frame = screen.frame
        let insetTop = screen.safeAreaInsets.top
        if insetTop > 0,
           let left = screen.auxiliaryTopLeftArea,
           let right = screen.auxiliaryTopRightArea {
            let width = frame.width - left.width - right.width
            let rect = CGRect(x: frame.minX + left.width, y: frame.maxY - insetTop, width: width, height: insetTop)
            return NotchGeometry(screenFrame: frame, notch: rect, hasPhysicalNotch: true, displayName: screen.localizedName)
        }
        let menuBar = max(24, frame.maxY - screen.visibleFrame.maxY)
        let width: CGFloat = 190
        let rect = CGRect(x: frame.midX - width / 2, y: frame.maxY - menuBar, width: width, height: menuBar)
        return NotchGeometry(screenFrame: frame, notch: rect, hasPhysicalNotch: false, displayName: screen.localizedName)
    }
}

/// The shapes VibeNotch can take.
enum NotchMode: Equatable {
    case hidden          // exactly the hardware notch
    case live            // notch + "ears" showing a live activity
    case expanded        // the full panel
    case alert(Int)      // N agents waiting on a permission prompt or question
    case limitAlert(Int) // N transient usage-limit warnings (90% / 95% / 100%)

    // Corners are concentric: each shape's bottom radius is the radius of the
    // content in its corner plus one gap, and that gap is the same at the
    // sides and the bottom. `flare` is the concave top corner; the shape's
    // straight sides start that far in from its frame.

    /// Live ears: the status GIF (6 pt corners) sits 5 pt inside.
    static let liveFlare: CGFloat = 6
    static let liveInset: CGFloat = 5
    static let artRadius: CGFloat = 6
    static var liveRadius: CGFloat { artRadius + liveInset }

    /// Alerts: rows are islands (12 pt corners), 8 pt inside.
    static let alertFlare: CGFloat = 10
    static let alertInset: CGFloat = 8
    static var alertRadius: CGFloat { NotchTheme.islandRadius + alertInset }
    static var alertPadding: CGFloat { alertFlare + alertInset }

    /// Expanded: the action buttons (8 pt corners) sit 12 pt inside.
    static let expandedFlare: CGFloat = 14
    static let expandedInset: CGFloat = 12
    static var expandedRadius: CGFloat { NotchTheme.controlRadius + expandedInset }
    static var expandedPadding: CGFloat { expandedFlare + expandedInset }
    static let expandedWidth: CGFloat = 692
    /// The panel below its header: islands, action bar and the gaps between.
    static let expandedBody: CGFloat = 9 + 124 + 9 + 26

    /// The header shares the menu-bar strip with the hardware notch.
    static func headerHeight(_ notchHeight: CGFloat) -> CGFloat { max(notchHeight - 4, 20) }
    static func expandedSize(notchHeight: CGFloat) -> CGSize {
        CGSize(width: expandedWidth, height: 2 + headerHeight(notchHeight) + expandedBody + expandedInset)
    }

    /// The panel window: the tallest expanded shape plus transparent room for its shadow.
    static let panelSize = CGSize(width: expandedWidth + 64, height: expandedSize(notchHeight: 48).height + 36)
    static let defaultEarWidth: CGFloat = 60
    static let alertRowHeight: CGFloat = 46
    /// Rows are inset this much top and bottom inside their 46 pt slot.
    static let alertRowGap: CGFloat = 3

    func size(for g: NotchGeometry) -> CGSize {
        switch self {
        case .hidden: return CGSize(width: g.notchWidth, height: g.notchHeight)
        case .live: return CGSize(width: g.notchWidth + 2 * g.earWidth, height: g.notchHeight)
        case .expanded: return Self.expandedSize(notchHeight: g.notchHeight)
        case .alert(let n):
            let width = min(Self.expandedWidth, max(g.notchWidth + 2 * g.earWidth, 480))
            return CGSize(width: width, height: Self.alertHeight(n, g))
        case .limitAlert(let n):
            let width = min(Self.expandedWidth, max(g.notchWidth + 2 * g.earWidth, 460))
            return CGSize(width: width, height: Self.alertHeight(n, g))
        }
    }

    /// Rows start 6 pt below the notch; the last row's island ends one inset
    /// above the bottom edge.
    private static func alertHeight(_ n: Int, _ g: NotchGeometry) -> CGFloat {
        g.notchHeight + 6 + CGFloat(max(1, n)) * alertRowHeight - alertRowGap + alertInset
    }
}
