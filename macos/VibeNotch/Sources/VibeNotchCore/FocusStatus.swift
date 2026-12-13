import Foundation

/// Reads whether a macOS Focus (Do Not Disturb, Work, Sleep, …) is on.
///
/// There is no public API for this that works without special entitlements:
/// `INFocusStatusCenter` needs the Focus Status capability (a provisioning
/// profile) plus the user's authorization, and the private DoNotDisturb
/// framework's state service refuses unentitled clients over XPC. What does
/// work is the file `donotdisturbd` keeps its active "mode assertions" in,
/// `~/Library/DoNotDisturb/DB/Assertions.json`: a Focus turned on by hand,
/// by a schedule or by Sleep adds a record to `storeAssertionRecords`, and
/// turning it off moves that record to the invalidation lists.
///
/// Limits: the format is undocumented and may change with macOS; macOS can
/// require Full Disk Access to read the folder (then the state is unknown and
/// banners show as usual); and a Focus only shared from another device shows
/// up once it syncs to this Mac.
public enum FocusStatus {
    /// `~/Library/DoNotDisturb/DB/Assertions.json` under `home`.
    public static func assertionsPath(home: String) -> String {
        (home as NSString).appendingPathComponent("Library/DoNotDisturb/DB/Assertions.json")
    }

    /// Whether the assertions file says a Focus is on; nil when it doesn't
    /// parse as the expected shape.
    public static func isActive(assertionsJSON data: Data) -> Bool? {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
            let stores = root["data"] as? [[String: Any]]
        else { return nil }
        for store in stores {
            if let records = store["storeAssertionRecords"] as? [Any], !records.isEmpty {
                return true
            }
        }
        return false
    }

    /// Whether quiet rules apply right now: the setting is on (the default
    /// for an older vibe-rpc that doesn't send it) and a Focus is known to be
    /// on. An unknown Focus state never holds banners back.
    public static func isQuiet(focusActive: Bool?, setting: Bool?) -> Bool {
        (setting ?? true) && (focusActive ?? false)
    }
}
