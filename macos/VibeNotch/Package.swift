// swift-tools-version:5.10
// VibeNotch: a live vibe-rpc status panel that lives in the MacBook notch.
import PackageDescription

let package = Package(
    name: "VibeNotch",
    platforms: [.macOS(.v14)],
    targets: [
        // The app: windows, hover, AppKit/SwiftUI views and the feed process.
        .executableTarget(
            name: "VibeNotch",
            dependencies: ["VibeNotchCore"],
            path: "Sources/VibeNotch"
        ),
        // Pure logic with no AppKit: the feed model, the alert rules, shape
        // sizes and noren palette parsing. Kept apart so it can be tested.
        .target(
            name: "VibeNotchCore",
            path: "Sources/VibeNotchCore"
        ),
        .testTarget(
            name: "VibeNotchTests",
            dependencies: ["VibeNotchCore"],
            path: "Tests/VibeNotchTests"
        ),
    ]
)
