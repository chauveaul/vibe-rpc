import Foundation
import VibeNotchCore

// NotchFeed (the decoded JSON) lives in VibeNotchCore.

/// Runs `vibe-rpc notch-feed` and publishes each JSON line it prints.
/// Restarts the feed if it exits (e.g. after `vibe-rpc upgrade`).
@MainActor
final class FeedClient: ObservableObject {
    @Published private(set) var feed: NotchFeed?
    @Published private(set) var problem: String?

    let binary: URL?
    private var process: Process?
    private var buffer = Data()
    private var stopped = false

    init(binary: URL?) {
        self.binary = binary
        if binary == nil {
            problem = "vibe-rpc not found. Install it, then relaunch with `vibe-rpc notch`."
        }
    }

    func start() {
        guard let binary, process == nil, !stopped else { return }
        let p = Process()
        p.executableURL = binary
        p.arguments = ["notch-feed"]
        let out = Pipe()
        p.standardOutput = out
        p.standardError = FileHandle.nullDevice
        out.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let chunk = handle.availableData
            guard !chunk.isEmpty else { return }
            Task { @MainActor in self?.ingest(chunk) }
        }
        p.terminationHandler = { [weak self] _ in
            Task { @MainActor in
                guard let self else { return }
                out.fileHandleForReading.readabilityHandler = nil
                self.process = nil
                self.buffer.removeAll()
                if !self.stopped {
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                    self.start()
                }
            }
        }
        do {
            try p.run()
            process = p
        } catch {
            problem = "Couldn't start \(binary.path): \(error.localizedDescription)"
        }
    }

    func stop() {
        stopped = true
        process?.terminate()
        process = nil
    }

    private func ingest(_ chunk: Data) {
        buffer.append(chunk)
        while let nl = buffer.firstIndex(of: 0x0A) {
            let line = buffer.subdata(in: buffer.startIndex..<nl)
            buffer.removeSubrange(buffer.startIndex...nl)
            guard !line.isEmpty else { continue }
            if let decoded = try? JSONDecoder().decode(NotchFeed.self, from: line) {
                if decoded != feed { feed = decoded }
                problem = nil
            }
        }
    }

    /// Answers a permission prompt with `vibe-rpc decide <id> allow|deny`.
    /// Going through the binary rather than opening the socket here keeps the
    /// state dir lookup, the peer-UID check and the id rules in one audited
    /// place (internal/decide), the same way pause and settings work. `done`
    /// gets true once the waiting hook has taken the answer, false when the
    /// prompt isn't waiting any more.
    func decide(_ requestId: String, allow: Bool, done: @escaping @MainActor (Bool) -> Void) {
        let args = ["decide", requestId, allow ? "allow" : "deny"]
        if ProcessInfo.processInfo.environment["VIBENOTCH_DRYRUN"] != nil {
            run(args)
            done(true)
            return
        }
        guard let binary else {
            done(false)
            return
        }
        let p = Process()
        p.executableURL = binary
        p.arguments = args
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        p.terminationHandler = { proc in
            let ok = proc.terminationStatus == 0
            Task { @MainActor in done(ok) }
        }
        do { try p.run() } catch { done(false) }
    }

    /// Runs a vibe-rpc subcommand in the background (pause, serve, …).
    func run(_ args: [String]) {
        // VIBENOTCH_DRYRUN=<file> appends button actions to <file> instead of running them (testing).
        if let log = ProcessInfo.processInfo.environment["VIBENOTCH_DRYRUN"] {
            let line = "\(Date().timeIntervalSince1970) \(args.joined(separator: " "))\n"
            if let h = FileHandle(forWritingAtPath: log) {
                h.seekToEndOfFile()
                h.write(Data(line.utf8))
                try? h.close()
            } else {
                try? line.write(toFile: log, atomically: true, encoding: .utf8)
            }
            return
        }
        guard let binary else { return }
        let p = Process()
        p.executableURL = binary
        p.arguments = args
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        try? p.run()
    }
}

/// Finds the vibe-rpc binary: --vibe-rpc <path> (passed by `vibe-rpc notch`),
/// $VIBE_RPC_BIN, the last path that worked, then common install locations.
enum BinaryLocator {
    private static let defaultsKey = "vibeRpcBinary"

    static func locate() -> URL? {
        var candidates: [String] = []
        let args = CommandLine.arguments
        if let i = args.firstIndex(of: "--vibe-rpc"), i + 1 < args.count {
            candidates.append(args[i + 1])
        }
        if let env = ProcessInfo.processInfo.environment["VIBE_RPC_BIN"] {
            candidates.append(env)
        }
        if let saved = UserDefaults.standard.string(forKey: defaultsKey) {
            candidates.append(saved)
        }
        let home = FileManager.default.homeDirectoryForCurrentUser.path
        candidates += [
            "/opt/homebrew/bin/vibe-rpc",
            "/usr/local/bin/vibe-rpc",
            home + "/.local/bin/vibe-rpc",
            home + "/go/bin/vibe-rpc",
        ]
        for c in candidates where FileManager.default.isExecutableFile(atPath: c) {
            UserDefaults.standard.set(c, forKey: defaultsKey)
            return URL(fileURLWithPath: c)
        }
        return nil
    }
}
