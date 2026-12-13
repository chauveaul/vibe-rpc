import Foundation

/// Which screen VibeNotch lives on: vibe-rpc's `notch.display`.
public enum NotchDisplay: String, Equatable {
    /// The notched built-in display; with the lid closed (or on a Mac
    /// without a notch) the display with the menu bar, as a pill.
    case builtin
    /// The display with the menu bar (the main one in System Settings).
    case main
    /// makiwm's focused output; `builtin` when makiwm isn't running or names
    /// a display macOS doesn't list.
    case focused

    /// Parses the feed's value; anything unknown (or an older vibe-rpc that
    /// sends nothing) is `builtin`.
    public init(setting: String?) {
        self = setting.flatMap(NotchDisplay.init(rawValue:)) ?? .builtin
    }
}

/// What VibeNotch needs to know about one screen to choose between them.
public struct ScreenInfo: Equatable {
    /// `NSScreen.localizedName`, which is also the output name makiwm and
    /// noren report.
    public var name: String
    public var hasNotch: Bool
    public var isBuiltin: Bool

    public init(name: String, hasNotch: Bool, isBuiltin: Bool) {
        self.name = name
        self.hasNotch = hasNotch
        self.isBuiltin = isBuiltin
    }
}

public enum DisplayChoice {
    /// The index in `screens` (in `NSScreen.screens` order, so index 0 is the
    /// display with the menu bar) to put VibeNotch on; nil only when there
    /// are no screens.
    public static func pick(_ screens: [ScreenInfo], setting: NotchDisplay, focusedOutput: String?) -> Int? {
        guard !screens.isEmpty else { return nil }
        switch setting {
        case .main:
            return 0
        case .focused:
            if let name = focusedOutput, let i = screens.firstIndex(where: { $0.name == name }) {
                return i
            }
            return pick(screens, setting: .builtin, focusedOutput: nil)
        case .builtin:
            if let i = screens.firstIndex(where: \.hasNotch) { return i }
            if let i = screens.firstIndex(where: \.isBuiltin) { return i }
            return 0
        }
    }
}
