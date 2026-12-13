import Foundation

/// Actions `vibe-rpc notch toggle|jump` send to the running VibeNotch over
/// its control socket (internal/notch/control.go): one JSON line each way,
/// `{"action":"jump"}` in and `{"ok":true,"message":"…"}` out.
public enum NotchAction: String, Equatable {
    /// Open the panel, or close it when it's open.
    case toggle
    /// Focus the agent that has waited longest, like clicking its alert.
    case jump

    /// Parses one request line; nil for anything else.
    public init?(requestLine: Data) {
        guard let obj = try? JSONSerialization.jsonObject(with: requestLine) as? [String: Any],
              let name = obj["action"] as? String, let action = NotchAction(rawValue: name) else { return nil }
        self = action
    }
}

/// VibeNotch's answer to an action.
public struct NotchControlReply: Equatable, Encodable {
    public var ok: Bool
    public var message: String?
    public var error: String?

    public init(ok: Bool, message: String? = nil, error: String? = nil) {
        self.ok = ok
        self.message = message
        self.error = error
    }

    public static func failure(_ error: String) -> NotchControlReply { NotchControlReply(ok: false, error: error) }

    /// The reply as one JSON line, newline included.
    public var line: Data {
        var d = (try? JSONEncoder().encode(self)) ?? Data(#"{"ok":false}"#.utf8)
        d.append(0x0A)
        return d
    }
}

public enum Waiting {
    /// The prompt `jump` goes to: the oldest one still showing as an alert,
    /// else (its window is already focused, so nothing shows) the oldest one
    /// not dismissed. nil when no agent waits.
    public static func oldest(attention: [NotchFeed.Attention], showing: [NotchFeed.Attention],
                              dismissed: Set<String>) -> NotchFeed.Attention? {
        if let a = showing.min(by: { $0.since < $1.since }) { return a }
        return attention.filter { !dismissed.contains($0.id) }.min(by: { $0.since < $1.since })
    }
}
