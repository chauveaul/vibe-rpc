import AppKit
import VibeNotchCore

// NotchGeometry and NotchMode live in VibeNotchCore (pure size math, tested
// there); this file only reads the real screen.

extension NotchGeometry {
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
