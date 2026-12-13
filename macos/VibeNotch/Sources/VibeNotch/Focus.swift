import Foundation
import VibeNotchCore

/// Follows whether a macOS Focus is on, by watching the file donotdisturbd
/// keeps its active assertions in (see FocusStatus in VibeNotchCore for why
/// that file and what it can't see). A stat every couple of seconds is cheap,
/// and survives the daemon replacing the file, which a file watcher wouldn't.
@MainActor
final class FocusWatcher: ObservableObject {
    /// true / false once read; nil when the state can't be read (e.g. macOS
    /// wants Full Disk Access for ~/Library/DoNotDisturb), so nothing waits.
    @Published private(set) var isActive: Bool?

    private let path = FocusStatus.assertionsPath(home: FileManager.default.homeDirectoryForCurrentUser.path)
    private let queue = DispatchQueue(label: "VibeNotch Focus watcher", qos: .utility)
    private var timer: Timer?
    private var lastStamp: Date?
    private var warned = false

    func start() {
        poll()
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.poll() }
        }
    }

    private func poll() {
        let path = path
        let last = lastStamp
        queue.async { [weak self] in
            let stamp = (try? FileManager.default.attributesOfItem(atPath: path))?[.modificationDate] as? Date
            guard stamp == nil || stamp != last else { return }
            let state = (try? Data(contentsOf: URL(fileURLWithPath: path))).flatMap(FocusStatus.isActive)
            Task { @MainActor in
                guard let self else { return }
                self.lastStamp = stamp
                if state == nil, !self.warned {
                    self.warned = true
                    FileHandle.standardError.write(Data("VibeNotch: can't read \(path); banners ignore Focus\n".utf8))
                }
                if state != self.isActive { self.isActive = state }
            }
        }
    }
}
