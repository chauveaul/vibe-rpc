import AppKit
import VibeNotchCore

// NotchGeometry, NotchMode and the display choice live in VibeNotchCore (pure
// logic, tested there); this file only reads the real screens.

extension NotchGeometry {
    /// The geometry on the screen `notch.display` picks: the notch on a
    /// notched screen, else a menu-bar-high pill at the top centre.
    static func current(display: NotchDisplay = .builtin, focusedOutput: String? = nil) -> NotchGeometry {
        let screens = NSScreen.screens
        let infos = screens.map {
            ScreenInfo(name: $0.localizedName, hasNotch: $0.safeAreaInsets.top > 0, isBuiltin: $0.isBuiltin)
        }
        let index = DisplayChoice.pick(infos, setting: display, focusedOutput: focusedOutput)
        guard let screen = index.map({ screens[$0] }) ?? NSScreen.main else {
            // No screen at all (e.g. mid display reconfiguration): park it.
            return NotchGeometry(screenFrame: .zero, notch: CGRect(x: 0, y: 0, width: 190, height: 24), hasPhysicalNotch: false)
        }
        let frame = screen.frame
        let insetTop = screen.safeAreaInsets.top
        if insetTop > 0,
            let left = screen.auxiliaryTopLeftArea,
            let right = screen.auxiliaryTopRightArea
        {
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

extension NSScreen {
    /// The Mac's own panel, notched or not (CGDisplayIsBuiltin).
    var isBuiltin: Bool {
        guard let n = deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber else { return false }
        return CGDisplayIsBuiltin(CGDirectDisplayID(n.uint32Value)) != 0
    }
}
