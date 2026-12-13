import AppKit
import Foundation
import VibeNotchCore

// VibeNotch's side of the makiwm + noren ecosystem. Both speak newline-
// delimited JSON over a Unix socket owned by the same user:
//
// - makiwm (niri-ipc): an event stream tells VibeNotch which window belongs to
//   a waiting agent, which window is focused and whether Overview is open.
//   VibeNotch focuses that window when you click an alert, and marks it urgent
//   while the agent waits, so noren's workspace pill turns `.urgent`.
// - noren: `state` gives the live style sheet (VibeNotch takes its palette and
//   font from it) and config (its `notch-margin` and `spacing` size the ears).
//
// Everything here is optional: with neither running, VibeNotch behaves as
// before.

// MARK: - Unix socket

enum UnixSocket {
    /// Connects to `path`; nil when nothing listens there.
    static func connect(_ path: String, timeout: TimeInterval?) -> Int32? {
        let fd = socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else { return nil }
        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        let bytes = Array(path.utf8)
        guard bytes.count < MemoryLayout.size(ofValue: addr.sun_path) else {
            close(fd)
            return nil
        }
        withUnsafeMutableBytes(of: &addr.sun_path) { buf in
            buf.copyBytes(from: bytes)
            buf[bytes.count] = 0
        }
        addr.sun_len = UInt8(MemoryLayout<sockaddr_un>.size)
        let rc = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                Darwin.connect(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        guard rc == 0 else {
            close(fd)
            return nil
        }
        var one: Int32 = 1
        setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, socklen_t(MemoryLayout<Int32>.size))
        if let timeout {
            var tv = timeval(tv_sec: Int(timeout), tv_usec: Int32((timeout - floor(timeout)) * 1_000_000))
            setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
            setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        }
        return fd
    }

    static func write(_ fd: Int32, line: String) -> Bool {
        let data = Array((line + "\n").utf8)
        var sent = 0
        while sent < data.count {
            let n = data[sent...].withUnsafeBytes { Darwin.write(fd, $0.baseAddress, $0.count) }
            if n <= 0 { return false }
            sent += n
        }
        return true
    }

    /// One request, one reply line, decoded as JSON.
    static func request(_ path: String, line: String, timeout: TimeInterval = 0.5) -> Any? {
        guard let fd = connect(path, timeout: timeout) else { return nil }
        defer { close(fd) }
        guard write(fd, line: line) else { return nil }
        var reader = LineReader(fd: fd)
        guard let reply = reader.next() else { return nil }
        return try? JSONSerialization.jsonObject(with: reply)
    }
}

/// Reads `\n`-terminated lines from a blocking socket.
struct LineReader {
    let fd: Int32
    private var buffer = Data()
    private var chunk = [UInt8](repeating: 0, count: 64 * 1024)

    init(fd: Int32) { self.fd = fd }

    /// The next line, or nil on EOF, error or timeout.
    mutating func next() -> Data? {
        while true {
            if let nl = buffer.firstIndex(of: 0x0A) {
                let line = buffer.subdata(in: buffer.startIndex..<nl)
                buffer.removeSubrange(buffer.startIndex...nl)
                return line
            }
            let n = chunk.withUnsafeMutableBytes { Darwin.read(fd, $0.baseAddress, $0.count) }
            if n <= 0 { return nil }
            buffer.append(contentsOf: chunk[0..<n])
            // A runaway line (no newline in 8 MiB) means something is wrong: drop it.
            if buffer.count > 8 << 20 { buffer.removeAll() }
        }
    }
}

// MARK: - makiwm

struct MakiWindow: Equatable, Sendable {
    var id: UInt64
    var pid: Int32?
    var appId: String?
    var title: String
    var isFocused: Bool
    var isUrgent: Bool

    init?(_ obj: Any?) {
        guard let d = obj as? [String: Any], let id = (d["id"] as? NSNumber)?.uint64Value else { return nil }
        self.id = id
        pid = (d["pid"] as? NSNumber)?.int32Value
        appId = d["app_id"] as? String
        title = d["title"] as? String ?? ""
        isFocused = d["is_focused"] as? Bool ?? false
        isUrgent = d["is_urgent"] as? Bool ?? false
    }
}

enum MakiEvent: Sendable {
    case connected(Bool)
    case windows([MakiWindow])
    case windowChanged(MakiWindow)
    case windowClosed(UInt64)
    case focus(UInt64?)
    case overview(Bool)
    case urgency(UInt64, Bool)
    /// Every workspace: its id, its output's name and whether it's focused.
    case workspaces([(id: UInt64, output: String?, focused: Bool)])
    case workspaceActivated(UInt64, focused: Bool)
}

/// Follows makiwm's niri-ipc event stream and sends it actions.
@MainActor
final class MakiClient: ObservableObject {
    @Published private(set) var connected = false
    @Published private(set) var windows: [UInt64: MakiWindow] = [:]
    @Published private(set) var focusedId: UInt64?
    @Published private(set) var overviewOpen = false
    /// The output (display name, as NSScreen.localizedName) holding the
    /// focused workspace, for `notch.display` "focused".
    @Published private(set) var focusedOutput: String?
    /// Workspace id -> output name, to resolve WorkspaceActivated.
    private var workspaceOutputs: [UInt64: String] = [:]

    nonisolated let socketPath: String

    init() {
        let env = ProcessInfo.processInfo.environment
        if let p = env["MAKIWM_SOCKET"], !p.isEmpty {
            socketPath = p
        } else if let p = env["NIRI_SOCKET"], !p.isEmpty {
            socketPath = p
        } else {
            socketPath = "/tmp/makiwm-\(getuid()).sock"
        }
    }

    func start() {
        let path = socketPath
        let sink: @Sendable (MakiEvent) -> Void = { [weak self] event in
            Task { @MainActor in self?.apply(event) }
        }
        let thread = Thread { MakiClient.streamForever(path: path, deliver: sink) }
        thread.name = "VibeNotch makiwm event stream"
        thread.qualityOfService = .utility
        thread.start()
    }

    /// Connects, subscribes, decodes events; reconnects quietly when makiwm
    /// isn't running or restarts.
    private nonisolated static func streamForever(path: String, deliver: @escaping @Sendable (MakiEvent) -> Void) {
        while true {
            if FileManager.default.fileExists(atPath: path),
                let fd = UnixSocket.connect(path, timeout: nil)
            {
                if UnixSocket.write(fd, line: "\"EventStream\"") {
                    var reader = LineReader(fd: fd)
                    var announced = false
                    while let line = reader.next() {
                        guard let obj = try? JSONSerialization.jsonObject(with: line) as? [String: Any] else { continue }
                        if !announced, obj["Ok"] != nil {
                            announced = true
                            deliver(.connected(true))
                            continue
                        }
                        if let event = decode(obj) { deliver(event) }
                    }
                }
                close(fd)
                deliver(.connected(false))
            }
            Thread.sleep(forTimeInterval: 3)
        }
    }

    private nonisolated static func decode(_ obj: [String: Any]) -> MakiEvent? {
        if let e = obj["WindowsChanged"] as? [String: Any], let list = e["windows"] as? [Any] {
            return .windows(list.compactMap(MakiWindow.init))
        }
        if let e = obj["WindowOpenedOrChanged"] as? [String: Any], let w = MakiWindow(e["window"]) {
            return .windowChanged(w)
        }
        if let e = obj["WindowClosed"] as? [String: Any], let id = (e["id"] as? NSNumber)?.uint64Value {
            return .windowClosed(id)
        }
        if let e = obj["WindowFocusChanged"] as? [String: Any] {
            return .focus((e["id"] as? NSNumber)?.uint64Value)
        }
        if let e = obj["OverviewOpenedOrClosed"] as? [String: Any] {
            return .overview(e["is_open"] as? Bool ?? false)
        }
        if let e = obj["WindowUrgencyChanged"] as? [String: Any], let id = (e["id"] as? NSNumber)?.uint64Value {
            return .urgency(id, e["urgent"] as? Bool ?? false)
        }
        if let e = obj["WorkspacesChanged"] as? [String: Any], let list = e["workspaces"] as? [[String: Any]] {
            return .workspaces(
                list.compactMap { w in
                    guard let id = (w["id"] as? NSNumber)?.uint64Value else { return nil }
                    return (id: id, output: w["output"] as? String, focused: w["is_focused"] as? Bool ?? false)
                })
        }
        if let e = obj["WorkspaceActivated"] as? [String: Any], let id = (e["id"] as? NSNumber)?.uint64Value {
            return .workspaceActivated(id, focused: e["focused"] as? Bool ?? false)
        }
        return nil
    }

    private func apply(_ event: MakiEvent) {
        switch event {
        case .connected(let up):
            connected = up
            if !up {
                windows = [:]
                focusedId = nil
                overviewOpen = false
                focusedOutput = nil
                workspaceOutputs = [:]
            }
        case .windows(let list):
            windows = Dictionary(list.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
            if let f = list.first(where: \.isFocused) { focusedId = f.id }
        case .windowChanged(let w):
            windows[w.id] = w
            if w.isFocused { focusedId = w.id }
        case .windowClosed(let id):
            windows.removeValue(forKey: id)
            if focusedId == id { focusedId = nil }
        case .focus(let id):
            focusedId = id
        case .overview(let open):
            overviewOpen = open
        case .urgency(let id, let urgent):
            windows[id]?.isUrgent = urgent
        case .workspaces(let list):
            workspaceOutputs = Dictionary(
                list.compactMap { w in w.output.map { (w.id, $0) } },
                uniquingKeysWith: { a, _ in a })
            if let f = list.first(where: \.focused), let out = f.output, out != focusedOutput { focusedOutput = out }
        case .workspaceActivated(let id, let focused):
            if focused, let out = workspaceOutputs[id], out != focusedOutput { focusedOutput = out }
        }
    }

    /// The window an agent runs in: the only makiwm window of its host app, or
    /// the only one of them whose title names the project. nil when it can't
    /// tell, so VibeNotch never focuses or flags the wrong window.
    func window(pid: Int32?, project: String) -> MakiWindow? {
        guard connected, let pid, pid > 0 else { return nil }
        let mine = windows.values.filter { $0.pid == pid }
        if mine.count == 1 { return mine[0] }
        let p = project.lowercased()
        guard !p.isEmpty else { return nil }
        let named = mine.filter { $0.title.lowercased().contains(p) }
        return named.count == 1 ? named[0] : nil
    }

    /// Sends `{"Action":{"<name>":{"id":N}}}`; `done` gets whether makiwm accepted it.
    nonisolated func action(_ name: String, id: UInt64, done: (@Sendable (Bool) -> Void)? = nil) {
        let path = socketPath
        DispatchQueue.global(qos: .userInitiated).async {
            let ok = MakiClient.sendAction(path: path, name: name, id: id)
            done?(ok)
        }
    }

    /// Blocking variant, for cleanup at quit.
    nonisolated static func sendAction(path: String, name: String, id: UInt64) -> Bool {
        let reply = UnixSocket.request(path, line: "{\"Action\":{\"\(name)\":{\"id\":\(id)}}}", timeout: 0.4)
        return (reply as? [String: Any])?["Ok"] != nil
    }
}

// MARK: - noren

/// Tracks noren (or a plain waybar-style sheet) for VibeNotch's palette, font
/// and ear width. Polls every few seconds on a background queue; a style or
/// palette edit recolors the notch without a restart, like noren's own
/// `reload_style_on_change`.
@MainActor
final class NorenBridge: ObservableObject {
    /// The palette to draw with; `.mono` unless the theme is "auto" and a style sheet parses.
    @Published private(set) var theme: NotchTheme = .mono
    /// Ear width that ends one `spacing` before noren's islands, when noren
    /// runs a bar on the notched display; nil otherwise.
    @Published private(set) var earWidth: CGFloat?
    /// noren shows a bar on VibeNotch's display.
    @Published private(set) var barOnDisplay = false
    /// VibeNotch's display, as NSScreen.localizedName (set by NotchController).
    var displayName: String? {
        didSet { if displayName != oldValue { refresh(force: false) } }
    }

    /// "auto" | "mono", from the feed (vibe-rpc's `notch.theme`).
    var mode = "auto" {
        didSet { if mode != oldValue { refresh(force: true) } }
    }

    private let queue = DispatchQueue(label: "VibeNotch noren bridge", qos: .utility)
    private var timer: Timer?
    private var stamps: [String: Date] = [:]
    private var lastStyle: String?
    private var parsed: NotchTheme?

    func start() {
        refresh(force: true)
        timer = Timer.scheduledTimer(withTimeInterval: 3, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.refresh(force: false) }
        }
        NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.accessibilityDisplayOptionsDidChangeNotification, object: nil, queue: .main
        ) { [weak self] _ in
            Task { @MainActor in self?.publish() }
        }
    }

    private func refresh(force: Bool) {
        let notchDisplay = displayName
        let known = stamps
        let lastStyle = lastStyle
        queue.async { [weak self] in
            let probe = NorenProbe.run(notchDisplay: notchDisplay)
            let files = probe.stylePath.map { [$0] } ?? []
            var changed = force || probe.stylePath != lastStyle
            var result: (theme: NotchTheme, files: [String])?
            if !changed {
                for (path, stamp) in known where NorenProbe.mtime(path) != stamp {
                    changed = true
                    break
                }
            }
            if changed, let style = probe.stylePath {
                result = PaletteParser.parse(stylePath: style).map { (NotchTheme(palette: $0.palette), $0.files) }
            }
            let watched = result?.files ?? files
            let newStamps = Dictionary(watched.map { ($0, NorenProbe.mtime($0) ?? .distantPast) }, uniquingKeysWith: { a, _ in a })
            Task { @MainActor in
                guard let self else { return }
                self.earWidth = probe.earWidth
                if self.barOnDisplay != probe.barOnDisplay { self.barOnDisplay = probe.barOnDisplay }
                if changed {
                    self.lastStyle = probe.stylePath
                    self.stamps = newStamps
                    self.parsed = result?.theme
                    self.publish()
                }
            }
        }
    }

    private func publish() {
        var t = (mode == "mono" ? nil : parsed) ?? .mono
        if NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast { t = t.increasedContrast() }
        if t != theme { theme = t }
    }
}

/// One look at noren: its socket's `state`, else the files it would read.
enum NorenProbe {
    struct Result {
        var stylePath: String?
        var earWidth: CGFloat?
        var barOnDisplay = false
    }

    static func socketPath() -> String {
        let env = ProcessInfo.processInfo.environment
        if let p = env["NOREN_SOCKET"], !p.isEmpty { return p }
        let tmp = (NSTemporaryDirectory() as NSString).appendingPathComponent("noren-\(getuid()).sock")
        return tmp.utf8.count < 104 ? tmp : "/tmp/noren-\(getuid()).sock"
    }

    static func run(notchDisplay: String?) -> Result {
        let home = FileManager.default.homeDirectoryForCurrentUser.path
        let fm = FileManager.default
        guard let reply = UnixSocket.request(socketPath(), line: "\"state\"") as? [String: Any],
            let ok = reply["ok"] as? [String: Any], let state = ok["state"] as? [String: Any]
        else {
            // noren isn't running: still use its style sheet (or waybar's, which it falls back to).
            let style = ["\(home)/.config/noren/style.css", "\(home)/.config/waybar/style.css"].first(where: fm.fileExists)
            return Result(stylePath: style, earWidth: nil)
        }
        let style = state["style"] as? String
        var ear: CGFloat?
        let bars = state["bars"] as? [[String: Any]] ?? []
        let onNotch = bars.contains { ($0["visible"] as? Bool ?? true) && ($0["display"] as? String) == notchDisplay }
        if onNotch, let config = state["config"] as? String {
            ear = NorenConfig.earWidth(
                margin: NorenConfig.number("notch-margin", config: config),
                spacing: NorenConfig.number("spacing", config: config))
        }
        return Result(stylePath: style, earWidth: ear, barOnDisplay: onNotch)
    }

    static func mtime(_ path: String) -> Date? {
        (try? FileManager.default.attributesOfItem(atPath: path))?[.modificationDate] as? Date
    }
}
