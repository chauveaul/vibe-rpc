import Foundation
import VibeNotchCore

/// Listens for `vibe-rpc notch toggle|jump` on a Unix socket in vibe-rpc's
/// state dir (internal/notch/control.go is the client). VibeNotch never grabs
/// a global hotkey itself: makiwm, skhd or Raycast bind those commands.
///
/// Only this user can connect: the socket sits in the per-user temp dir, is
/// created owner-only (mode 0600), and each connection's peer UID is checked.
final class ControlServer: @unchecked Sendable {
    /// Runs an action on the main thread and returns the reply.
    typealias Handler = @MainActor (NotchAction) -> NotchControlReply

    let path: String
    private let handler: Handler
    private var listenFd: Int32 = -1

    init(handler: @escaping Handler) {
        path = ControlServer.socketPath()
        self.handler = handler
    }

    /// `$VIBE_RPC_STATE_DIR/notch.sock`, else `<temp dir>/vibe-rpc/notch.sock`,
    /// matching Go's paths.StateDir() (os.TempDir() is $TMPDIR, the same
    /// per-user folder NSTemporaryDirectory() returns).
    static func socketPath() -> String {
        let env = ProcessInfo.processInfo.environment
        let dir: String
        if let d = env["VIBE_RPC_STATE_DIR"], !d.isEmpty {
            dir = d
        } else {
            dir = (NSTemporaryDirectory() as NSString).appendingPathComponent("vibe-rpc")
        }
        return (dir as NSString).appendingPathComponent("notch.sock")
    }

    /// Binds the socket and serves it on a background thread. Logs and gives
    /// up (VibeNotch works fine without hotkeys) when it can't.
    func start() {
        let dir = (path as NSString).deletingLastPathComponent
        do {
            try FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true,
                                                    attributes: [.posixPermissions: 0o700])
        } catch {
            log("can't create \(dir): \(error.localizedDescription)")
            return
        }
        // Another VibeNotch already answering here keeps its socket.
        if let fd = UnixSocket.connect(path, timeout: 0.3) {
            close(fd)
            log("another VibeNotch already listens on \(path)")
            return
        }
        unlink(path) // left over from a crash
        let fd = socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else { return }
        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        let bytes = Array(path.utf8)
        guard bytes.count < MemoryLayout.size(ofValue: addr.sun_path) else {
            log("socket path too long: \(path)")
            close(fd)
            return
        }
        withUnsafeMutableBytes(of: &addr.sun_path) { buf in
            buf.copyBytes(from: bytes)
            buf[bytes.count] = 0
        }
        addr.sun_len = UInt8(MemoryLayout<sockaddr_un>.size)
        // Owner-only from the moment it exists.
        let oldMask = umask(0o077)
        let rc = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                bind(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        umask(oldMask)
        guard rc == 0, listen(fd, 8) == 0 else {
            log("can't listen on \(path): \(String(cString: strerror(errno)))")
            close(fd)
            return
        }
        chmod(path, 0o600)
        listenFd = fd
        let thread = Thread { [self] in serve(fd) }
        thread.name = "VibeNotch control socket"
        thread.qualityOfService = .userInitiated
        thread.start()
    }

    /// Removes the socket so `vibe-rpc notch jump` reports "not running".
    func stop() {
        guard listenFd >= 0 else { return }
        close(listenFd)
        listenFd = -1
        unlink(path)
    }

    private func serve(_ fd: Int32) {
        while true {
            let conn = accept(fd, nil, nil)
            if conn < 0 {
                if errno == EINTR { continue }
                return // closed by stop()
            }
            handle(conn)
            close(conn)
        }
    }

    private func handle(_ conn: Int32) {
        var one: Int32 = 1
        setsockopt(conn, SOL_SOCKET, SO_NOSIGPIPE, &one, socklen_t(MemoryLayout<Int32>.size))
        var tv = timeval(tv_sec: 1, tv_usec: 0)
        setsockopt(conn, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        setsockopt(conn, SOL_SOCKET, SO_SNDTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        // The file mode already keeps others out; this also covers a socket
        // reached some other way (e.g. a lax parent folder).
        var uid: uid_t = 0, gid: gid_t = 0
        guard getpeereid(conn, &uid, &gid) == 0, uid == getuid() else { return }
        var reader = LineReader(fd: conn)
        guard let line = reader.next() else { return }
        let reply: NotchControlReply
        if let action = NotchAction(requestLine: line) {
            reply = DispatchQueue.main.sync { MainActor.assumeIsolated { handler(action) } }
        } else {
            reply = .failure("unknown request; this VibeNotch understands toggle and jump")
        }
        let data = reply.line
        _ = data.withUnsafeBytes { write(conn, $0.baseAddress, $0.count) }
    }

    private func log(_ s: String) {
        FileHandle.standardError.write(Data("VibeNotch control: \(s)\n".utf8))
    }
}
