import CoreGraphics

/// Corner radii the shapes and the views share: makiwm's
/// `geometry-corner-radius 12` / noren's 12px islands, and noren's 8px module
/// radius for buttons and chips.
public enum NotchRadius {
    public static let island: CGFloat = 12
    public static let control: CGFloat = 8
}

/// Where the notch is on screen, in AppKit screen coordinates (origin at the
/// bottom-left). On Macs without a notch we pretend there's one the height of
/// the menu bar at the top center, so VibeNotch still works on external
/// displays. The app fills it in from NSScreen (`NotchGeometry.current()`).
public struct NotchGeometry: Equatable {
    public var screenFrame: CGRect
    public var notch: CGRect
    public var hasPhysicalNotch: Bool
    /// The screen's name as noren and makiwm report it ("Built-in Retina Display").
    public var displayName: String?
    /// Width of each live-activity ear. Shrinks further to end one gap before
    /// noren's islands when noren reserves a narrower `notch-margin`.
    public var earWidth: CGFloat = NotchMode.defaultEarWidth
    /// A status bar (noren) runs along the top of this notch-less display and
    /// shows vibe-rpc's own module there, so the resting pill and ears step
    /// aside: only alerts, banners and the opened panel draw.
    public var yieldsToBar = false

    public var notchWidth: CGFloat { notch.width }
    public var notchHeight: CGFloat { notch.height }

    public init(screenFrame: CGRect, notch: CGRect, hasPhysicalNotch: Bool, displayName: String? = nil,
                earWidth: CGFloat = NotchMode.defaultEarWidth) {
        self.screenFrame = screenFrame
        self.notch = notch
        self.hasPhysicalNotch = hasPhysicalNotch
        self.displayName = displayName
        self.earWidth = earWidth
    }
}

/// The shapes VibeNotch can take.
public enum NotchMode: Equatable {
    case hidden          // exactly the hardware notch
    case live            // notch + "ears" showing a live activity
    case expanded        // the full panel
    case alert(Int)      // N alert slots: agents waiting on a permission prompt or question (see alertSlots)
    case limitAlert(Int) // N transient usage-limit warnings (90% / 95% / 100%)

    // Corners are concentric: each shape's bottom radius is the radius of the
    // content in its corner plus one gap, and that gap is the same at the
    // sides and the bottom. `flare` is the concave top corner; the shape's
    // straight sides start that far in from its frame.

    /// Live ears: the status GIF (6 pt corners) sits 5 pt inside.
    public static let liveFlare: CGFloat = 6
    public static let liveInset: CGFloat = 5
    public static let artRadius: CGFloat = 6
    public static var liveRadius: CGFloat { artRadius + liveInset }

    /// Alerts: rows are islands (12 pt corners), 8 pt inside.
    public static let alertFlare: CGFloat = 10
    public static let alertInset: CGFloat = 8
    public static var alertRadius: CGFloat { NotchRadius.island + alertInset }
    public static var alertPadding: CGFloat { alertFlare + alertInset }

    /// Expanded: the action buttons (8 pt corners) sit 12 pt inside.
    public static let expandedFlare: CGFloat = 14
    public static let expandedInset: CGFloat = 12
    public static var expandedRadius: CGFloat { NotchRadius.control + expandedInset }
    public static var expandedPadding: CGFloat { expandedFlare + expandedInset }
    public static let expandedWidth: CGFloat = 692
    /// The panel below its header: islands, action bar and the gaps between.
    public static let expandedBody: CGFloat = 9 + 124 + 9 + 26

    /// The header shares the menu-bar strip with the hardware notch.
    public static func headerHeight(_ notchHeight: CGFloat) -> CGFloat { max(notchHeight - 4, 20) }
    public static func expandedSize(notchHeight: CGFloat) -> CGSize {
        CGSize(width: expandedWidth, height: 2 + headerHeight(notchHeight) + expandedBody + expandedInset)
    }

    /// The panel window: the tallest expanded shape plus transparent room for its shadow.
    public static let panelSize = CGSize(width: expandedWidth + 64, height: expandedSize(notchHeight: 48).height + 36)
    public static let defaultEarWidth: CGFloat = 60
    public static let alertRowHeight: CGFloat = 46
    /// Rows are inset this much top and bottom inside their 46 pt slot.
    public static let alertRowGap: CGFloat = 3

    /// The `.alert` size for these rows: a row with Allow / Deny takes more
    /// than one slot.
    public static func alertSlots(_ rows: [NotchFeed.Attention]) -> Int {
        rows.reduce(0) { $0 + $1.slots }
    }

    public func size(for g: NotchGeometry) -> CGSize {
        switch self {
        case .hidden where g.yieldsToBar, .live where g.yieldsToBar: return .zero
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
