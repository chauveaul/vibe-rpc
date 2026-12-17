import AppKit
import Combine
import SwiftUI
import VibeNotchCore
import WebKit

/// Manages native `WKWebView` sign-in to `claude.ai`, gentle background polling
/// of Claude Duet / Extra Usage dollar limits, and live Claude Duet browser
/// notifications surfaced in VibeNotch.
///
/// Privacy & auth:
/// - The user signs in directly in a visible macOS `WKWebView` window.
/// - Session cookies live strictly in WebKit's own persistent store; VibeNotch
///   never extracts or writes credentials to disk.
/// - Only numeric usage/credit/limit endpoints and `window.Notification` titles
///   are read; conversation messages and prompts are never accessed.
@MainActor
final class ClaudeDuetService: NSObject, ObservableObject {
    enum ConnectionStatus: Equatable {
        case signedOut
        case signingIn
        case connected(orgName: String?)
        case error(String)

        var isConnected: Bool {
            if case .connected = self { return true }
            return false
        }

        var label: String {
            switch self {
            case .signedOut: return "Not connected"
            case .signingIn: return "Sign in to claude.ai…"
            case .connected(let org):
                if let org, !org.isEmpty { return "Connected · \(org)" }
                return "Connected"
            case .error(let msg): return msg
            }
        }
    }

    @Published private(set) var status: ConnectionStatus = .signedOut
    @Published private(set) var snapshot: ClaudeDuetSnapshot?
    @Published private(set) var lastUpdated: Date?

    var onSnapshotUpdated: ((ClaudeDuetSnapshot?) -> Void)?
    var onNotification: ((ClaudeDuetNotification) -> Void)?
    var onLedgerUpdated: (() -> Void)?
    var includeInTokens: Bool = true {
        didSet {
            if oldValue != includeInTokens {
                syncLedger(snapshot: snapshot)
            }
        }
    }

    private static let enabledKey = "vibeNotchClaudeDuetConnectedV1"
    private static let snapshotKey = "vibeNotchClaudeDuetSnapshotV1"
    private static let usageURL = URL(string: "https://claude.ai/settings/usage")!
    private static let duetURL = URL(string: "https://claude.ai/duet")!
    private static let safariUA =
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"

    private var signInWindow: NSWindow?
    private var signInWebView: WKWebView?
    private var popupWindows: [NSWindow] = []
    private var bgWindow: NSWindow?
    private var bgWebView: WKWebView?
    private var pollTimer: Timer?
    private var isPolling = false
    private var seenNotifIds: Set<String> = []

    override init() {
        super.init()
        if let data = UserDefaults.standard.data(forKey: Self.snapshotKey),
            let cached = try? JSONDecoder().decode(ClaudeDuetSnapshot.self, from: data)
        {
            self.snapshot = cached
            self.lastUpdated = cached.updatedAt
        }
        if UserDefaults.standard.bool(forKey: Self.enabledKey) {
            self.status = .connected(orgName: self.snapshot?.orgName)
        }
    }

    func start() {
        guard UserDefaults.standard.bool(forKey: Self.enabledKey) else { return }
        ensureBackgroundWebView()
        startPollTimer()
    }

    func stop() {
        pollTimer?.invalidate()
        pollTimer = nil
        teardownBackgroundWebView()
        closeSignInWindow()
    }

    func handleWake() {
        guard status.isConnected else { return }
        refreshNow()
    }

    /// Opens a native macOS sign-in window pointed at `https://claude.ai/settings/usage`
    /// so the user can authenticate cleanly (including Google/Apple SSO or 2FA).
    func openSignInWindow() {
        if let existing = signInWindow {
            NSApp.activate(ignoringOtherApps: true)
            existing.makeKeyAndOrderFront(nil)
            return
        }

        if !status.isConnected {
            status = .signingIn
        }

        let webView = makeWebView()
        self.signInWebView = webView

        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 540, height: 720),
            styleMask: [.titled, .closable, .resizable, .miniaturizable],
            backing: .buffered,
            defer: false
        )
        window.title = "Claude Duet — VibeNotch"
        window.center()
        window.isReleasedWhenClosed = false
        window.delegate = self

        let content = ClaudeDuetSignInView(
            service: self,
            webView: webView,
            onRefresh: { [weak self] in self?.refreshFrom(webView: webView, reloadPage: true) },
            onOpenDuet: { [weak self] in self?.openInBrowser(urlString: Self.duetURL.absoluteString) },
            onDone: { [weak self] in self?.closeSignInWindow() }
        )
        window.contentView = NSHostingView(rootView: content)
        self.signInWindow = window

        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        webView.load(URLRequest(url: Self.usageURL))
    }

    func closeSignInWindow() {
        for pop in popupWindows { pop.close() }
        popupWindows.removeAll()
        if let win = signInWindow {
            win.delegate = nil
            win.close()
        }
        signInWindow = nil
        if let wv = signInWebView {
            wv.configuration.userContentController.removeScriptMessageHandler(forName: "vibeNotchDuet")
            wv.navigationDelegate = nil
            wv.uiDelegate = nil
        }
        signInWebView = nil

        if status.isConnected {
            ensureBackgroundWebView()
            startPollTimer()
        } else if case .signingIn = status {
            status = .signedOut
        }
    }

    func refreshNow() {
        if let wv = signInWebView {
            refreshFrom(webView: wv, reloadPage: true)
            return
        }
        guard UserDefaults.standard.bool(forKey: Self.enabledKey) else { return }
        ensureBackgroundWebView()
        if let bg = bgWebView {
            // Reload /settings/usage so Claude's SPA fetches fresh Duet credit totals
            // (and pollScript also fires automatically once hydrated).
            bg.load(URLRequest(url: Self.usageURL))
        }
    }

    func signOut() {
        pollTimer?.invalidate()
        pollTimer = nil
        teardownBackgroundWebView()
        closeSignInWindow()

        UserDefaults.standard.removeObject(forKey: Self.enabledKey)
        UserDefaults.standard.removeObject(forKey: Self.snapshotKey)
        snapshot = nil
        lastUpdated = nil
        status = .signedOut
        onSnapshotUpdated?(nil)

        let store = WKWebsiteDataStore.default()
        store.fetchDataRecords(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes()) { records in
            let claudeRecords = records.filter {
                let name = $0.displayName.lowercased()
                return name.contains("claude") || name.contains("anthropic")
            }
            guard !claudeRecords.isEmpty else { return }
            store.removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), for: claudeRecords) {}
        }
    }

    func openInBrowser(urlString: String? = nil) {
        let target = urlString.flatMap(URL.init(string:)) ?? Self.duetURL
        NSWorkspace.shared.open(target)
    }

    // MARK: Background WebView & Polling

    private func ensureBackgroundWebView() {
        guard bgWebView == nil else { return }
        let wv = makeWebView()
        let rect = NSRect(x: 0, y: 0, width: 1024, height: 800)
        wv.frame = NSRect(origin: .zero, size: rect.size)

        // Hosting the background WKWebView in a click-through window on-screen
        // at 0.001 alpha ensures macOS WindowServer treats it as non-occluded so
        // WebKit performs full CSS layout & React hydration for
        // `claude.ai/settings/usage` while remaining completely invisible.
        let win = NSWindow(
            contentRect: rect,
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        win.isOpaque = false
        win.backgroundColor = .clear
        win.alphaValue = 0.001
        win.hasShadow = false
        win.ignoresMouseEvents = true
        win.isReleasedWhenClosed = false
        win.collectionBehavior = [.canJoinAllSpaces, .stationary, .ignoresCycle]
        win.contentView = wv
        win.orderBack(nil)

        self.bgWindow = win
        self.bgWebView = wv
        wv.load(URLRequest(url: Self.usageURL))
    }

    private func teardownBackgroundWebView() {
        if let bg = bgWebView {
            bg.configuration.userContentController.removeScriptMessageHandler(forName: "vibeNotchDuet")
            bg.navigationDelegate = nil
            bg.uiDelegate = nil
        }
        bgWebView = nil
        bgWindow?.close()
        bgWindow = nil
    }

    private func startPollTimer() {
        pollTimer?.invalidate()
        pollTimer = Timer.scheduledTimer(withTimeInterval: 120, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.refreshNow() }
        }
    }

    private func makeWebView() -> WKWebView {
        let ucc = WKUserContentController()
        ucc.add(WeakScriptHandler(self), name: "vibeNotchDuet")
        ucc.addUserScript(WKUserScript(source: Self.bridgeScript, injectionTime: .atDocumentStart, forMainFrameOnly: false))

        let cfg = WKWebViewConfiguration()
        cfg.websiteDataStore = .default()
        cfg.userContentController = ucc
        cfg.preferences.javaScriptCanOpenWindowsAutomatically = true

        let wv = WKWebView(frame: .zero, configuration: cfg)
        wv.customUserAgent = Self.safariUA
        wv.navigationDelegate = self
        wv.uiDelegate = self
        return wv
    }

    private func refreshFrom(webView: WKWebView, reloadPage: Bool) {
        if reloadPage {
            webView.load(URLRequest(url: Self.usageURL))
            return
        }
        guard !isPolling else { return }
        guard let host = webView.url?.host?.lowercased(), host == "claude.ai" || host.hasSuffix(".claude.ai") else {
            return
        }
        isPolling = true

        webView.callAsyncJavaScript(Self.pollScript, arguments: [:], in: nil, in: .page) { [weak self] result in
            Task { @MainActor in
                guard let self else { return }
                self.isPolling = false
                switch result {
                case .success(let value):
                    self.handlePollResult(value, from: webView)
                case .failure:
                    break
                }
            }
        }
    }

    private func handlePollResult(_ raw: Any?, from webView: WKWebView) {
        guard let dict = raw as? [String: Any] else { return }
        let signedIn = (dict["signedIn"] as? Bool) ?? false
        if !signedIn {
            if UserDefaults.standard.bool(forKey: Self.enabledKey) && signInWindow == nil {
                status = .error("Session expired — sign in")
            }
            return
        }

        let now = Date()
        var merged = snapshot ?? ClaudeDuetSnapshot(updatedAt: now)
        merged.updatedAt = now
        if let orgId = dict["orgId"] as? String, !orgId.isEmpty { merged.orgId = orgId }
        if let orgName = dict["orgName"] as? String, !orgName.isEmpty { merged.orgName = orgName }

        if let usageStr = dict["usageJSON"] as? String, let data = usageStr.data(using: .utf8),
            let parsed = ClaudeDuetParser.parseUsageJSON(data, now: now)
        {
            merged.merge(with: parsed)
        }
        if let overageStr = dict["overageJSON"] as? String, let data = overageStr.data(using: .utf8),
            let win = ClaudeDuetParser.parseOverageJSON(data, now: now)
        {
            merged.merge(with: ClaudeDuetSnapshot(dollarWindows: [win], updatedAt: now))
        }
        if let prepaidStr = dict["prepaidJSON"] as? String, let data = prepaidStr.data(using: .utf8),
            let bal = ClaudeDuetParser.parsePrepaidJSON(data)
        {
            merged.prepaidBalanceDollars = bal
        }
        if let pageText = dict["pageText"] as? String, !pageText.isEmpty {
            let domWins = ClaudeDuetParser.parseRenderedUsageText(pageText, now: now)
            if !domWins.isEmpty {
                merged.merge(with: ClaudeDuetSnapshot(dollarWindows: domWins, updatedAt: now))
            }
        }

        markConnected(with: merged)
    }

    private func markConnected(with newSnapshot: ClaudeDuetSnapshot) {
        UserDefaults.standard.set(true, forKey: Self.enabledKey)
        snapshot = newSnapshot
        lastUpdated = newSnapshot.updatedAt
        status = .connected(orgName: newSnapshot.orgName)
        if let encoded = try? JSONEncoder().encode(newSnapshot) {
            UserDefaults.standard.set(encoded, forKey: Self.snapshotKey)
        }
        syncLedger(snapshot: newSnapshot)
        onSnapshotUpdated?(newSnapshot)
        startPollTimer()
    }

    /// Writes monotonic daily Claude Duet USD spend into `~/.vibe-rpc/duet-usage.json`
    /// so `vibe-rpc` folds Duet cloud spend & estimated tokens into Today / 7d /
    /// Dashboard / Discord RPC totals.
    private func syncLedger(snapshot: ClaudeDuetSnapshot?) {
        let url = Self.duetLedgerURL()
        var ledger: ClaudeDuetLedger = {
            if let data = try? Data(contentsOf: url),
                let decoded = try? JSONDecoder().decode(ClaudeDuetLedger.self, from: data)
            {
                return decoded
            }
            return ClaudeDuetLedger(includeInTokens: includeInTokens)
        }()

        let changed: Bool
        if let snapshot, !snapshot.dollarWindows.isEmpty {
            changed = ledger.record(snapshot: snapshot, includeInTokens: includeInTokens)
        } else if ledger.includeInTokens != includeInTokens {
            ledger.includeInTokens = includeInTokens
            ledger.updatedAt = Int64(Date().timeIntervalSince1970 * 1000)
            changed = true
        } else {
            changed = false
        }

        guard changed || (!FileManager.default.fileExists(atPath: url.path) && !ledger.byDay.isEmpty) else {
            return
        }
        do {
            let dir = url.deletingLastPathComponent()
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            let encoder = JSONEncoder()
            encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
            let data = try encoder.encode(ledger)
            try data.write(to: url, options: .atomic)
            try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
            onLedgerUpdated?()
        } catch {}
    }

    private static func duetLedgerURL() -> URL {
        if let override = ProcessInfo.processInfo.environment["VIBE_RPC_DATA_DIR"], !override.isEmpty {
            return URL(fileURLWithPath: override, isDirectory: true).appendingPathComponent("duet-usage.json")
        }
        return FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent(".vibe-rpc", isDirectory: true)
            .appendingPathComponent("duet-usage.json")
    }

    fileprivate func handleBridgeMessage(_ body: Any) {
        guard let dict = body as? [String: Any], let kind = dict["type"] as? String else { return }
        switch kind {
        case "notification":
            let title = (dict["title"] as? String) ?? ""
            let msg = (dict["body"] as? String) ?? ""
            let url = dict["url"] as? String
            guard let notif = ClaudeDuetParser.sanitizeNotification(title: title, body: msg, url: url) else { return }
            guard !seenNotifIds.contains(notif.id) else { return }
            seenNotifIds.insert(notif.id)
            if seenNotifIds.count > 100 { seenNotifIds.removeAll() }
            onNotification?(notif)

        case "usagePayload":
            guard let jsonStr = dict["json"] as? String, let data = jsonStr.data(using: .utf8) else { return }
            let urlPath = (dict["url"] as? String)?.lowercased() ?? ""
            let now = Date()
            var merged = snapshot ?? ClaudeDuetSnapshot(updatedAt: now)
            var changed = false

            if urlPath.contains("overage_spend_limit") {
                if let win = ClaudeDuetParser.parseOverageJSON(data, now: now) {
                    merged.merge(with: ClaudeDuetSnapshot(dollarWindows: [win], updatedAt: now))
                    changed = true
                }
            } else if urlPath.contains("prepaid/credits") {
                if let bal = ClaudeDuetParser.parsePrepaidJSON(data) {
                    merged.prepaidBalanceDollars = bal
                    merged.updatedAt = now
                    changed = true
                }
            } else if let parsed = ClaudeDuetParser.parseUsageJSON(data, now: now) {
                merged.merge(with: parsed)
                changed = true
            }

            if changed {
                markConnected(with: merged)
            }

        case "usageText":
            guard let text = dict["text"] as? String, !text.isEmpty else { return }
            let now = Date()
            let domWins = ClaudeDuetParser.parseRenderedUsageText(text, now: now)
            guard !domWins.isEmpty else { return }
            var merged = snapshot ?? ClaudeDuetSnapshot(updatedAt: now)
            merged.merge(with: ClaudeDuetSnapshot(dollarWindows: domWins, updatedAt: now))
            markConnected(with: merged)

        default:
            break
        }
    }

    // MARK: JavaScript Bridge (Read-Only Usage & Browser Notifications)

    /// Passively intercepts `window.Notification` and usage/credit JSON fetches
    /// on `claude.ai` — never reading chat messages, prompts, or credentials.
    private static let bridgeScript = """
        (function() {
          if (window.__vibeNotchDuetInstalled) return;
          window.__vibeNotchDuetInstalled = true;
          function post(payload) {
            try {
              window.webkit.messageHandlers.vibeNotchDuet.postMessage(payload);
            } catch (_) {}
          }

          // 1) Forward browser Notification events from Claude Duet to VibeNotch
          try {
            const NativeNotif = window.Notification;
            function WrappedNotification(title, options) {
              const opts = options || {};
              post({
                type: 'notification',
                title: String(title || ''),
                body: String(opts.body || ''),
                url: String(location.href || '')
              });
              if (NativeNotif) {
                try { return new NativeNotif(title, options); } catch (_) {}
              }
              return { close: function() {} };
            }
            WrappedNotification.permission = 'granted';
            WrappedNotification.requestPermission = function(cb) {
              if (cb) cb('granted');
              return Promise.resolve('granted');
            };
            window.Notification = WrappedNotification;
          } catch (_) {}

          // 2) Passively tap usage/credit JSON responses on claude.ai (never chat messages)
          try {
            const origFetch = window.fetch.bind(window);
            window.fetch = function(input, init) {
              const url = (typeof input === 'string') ? input : (input && input.url ? input.url : '');
              const p = origFetch(input, init);
              const isChat = url && (
                url.includes('/chat_conversations') ||
                url.includes('/completion') ||
                url.includes('/messages')
              );
              if (url && !isChat && (
                url.includes('/usage') ||
                url.includes('overage') ||
                url.includes('credit') ||
                url.includes('spend') ||
                url.includes('quota') ||
                url.includes('duet')
              )) {
                p.then(function(resp) {
                  if (!resp || !resp.ok) return;
                  const ct = (resp.headers && resp.headers.get('content-type')) || '';
                  if (!ct.includes('json')) return;
                  resp.clone().text().then(function(txt) {
                    if (txt && txt.length < 250000) {
                      post({ type: 'usagePayload', url: url, json: txt });
                    }
                  }).catch(function() {});
                }).catch(function() {});
              }
              return p;
            };
          } catch (_) {}

          // 3) Watch the Settings -> Usage modal DOM (note: claude.ai renders
          //    /settings/usage as an overlay over /new, so check modal content
          //    for the usage/credit heading rather than location.pathname).
          try {
            let lastSent = '';
            let timer = null;
            function extractUsageModalText() {
              const dialog = document.querySelector('[role="dialog"]');
              const root = dialog || document.body;
              if (!root) return '';
              const txt = root.innerText || '';
              if (!txt || !txt.includes('$')) return '';
              if (!txt.includes('Usage') && !txt.includes('Duet') && !txt.includes('credit')) return '';
              return txt.slice(0, 16000);
            }
            function scanUsageDOM() {
              const slice = extractUsageModalText();
              if (!slice || slice === lastSent) return;
              lastSent = slice;
              post({ type: 'usageText', text: slice });
            }
            function scheduleScan() {
              if (timer) clearTimeout(timer);
              timer = setTimeout(scanUsageDOM, 500);
            }
            window.addEventListener('DOMContentLoaded', function() {
              scheduleScan();
              if (document.body && typeof MutationObserver !== 'undefined') {
                const mo = new MutationObserver(scheduleScan);
                mo.observe(document.body, { childList: true, subtree: true, characterData: true });
              }
            });
            setTimeout(scanUsageDOM, 1500);
            setTimeout(scanUsageDOM, 3500);
          } catch (_) {}
        })();
        """

    /// Runs inside the authenticated `claude.ai` page context to fetch usage,
    /// extra-usage overage, prepaid credits, and rendered `/settings/usage` text.
    private static let pollScript = """
        const res = { signedIn: false };
        try {
          const orgResp = await fetch('/api/organizations', { credentials: 'include' });
          if (!orgResp.ok) return res;
          const orgs = await orgResp.json();
          if (!Array.isArray(orgs) || orgs.length === 0) return res;

          const cookieMatch = document.cookie.match(/(?:^|;\\s*)lastActiveOrg=([^;]+)/);
          const preferredId = cookieMatch ? decodeURIComponent(cookieMatch[1]) : '';
          const org = orgs.find(o => o.uuid === preferredId)
            || orgs.find(o => Array.isArray(o.capabilities) && o.capabilities.includes('chat'))
            || orgs[0];
          if (!org || !org.uuid) return res;

          res.signedIn = true;
          res.orgId = org.uuid;
          res.orgName = org.name || '';

          async function getText(path) {
            try {
              const r = await fetch(path, { credentials: 'include' });
              if (!r.ok) return null;
              return await r.text();
            } catch (_) { return null; }
          }

          const base = '/api/organizations/' + encodeURIComponent(org.uuid);
          const [usageJSON, overageJSON, prepaidJSON] = await Promise.all([
            getText(base + '/usage'),
            getText(base + '/overage_spend_limit'),
            getText(base + '/prepaid/credits')
          ]);
          if (usageJSON) res.usageJSON = usageJSON;
          if (overageJSON) res.overageJSON = overageJSON;
          if (prepaidJSON) res.prepaidJSON = prepaidJSON;

          const dialog = document.querySelector('[role="dialog"]');
          const usageRoot = dialog || document.body;
          if (usageRoot) {
            const txt = usageRoot.innerText || '';
            if (txt.includes('$') && (txt.includes('Usage') || txt.includes('Duet') || txt.includes('credit'))) {
              res.pageText = txt.slice(0, 16000);
            }
          }
        } catch (_) {}
        return res;
        """
}

// MARK: - Weak WKScriptMessageHandler Proxy

private final class WeakScriptHandler: NSObject, WKScriptMessageHandler {
    weak var owner: ClaudeDuetService?
    init(_ owner: ClaudeDuetService) { self.owner = owner }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        let body = message.body
        Task { @MainActor [weak self] in
            self?.owner?.handleBridgeMessage(body)
        }
    }
}

// MARK: - WKNavigationDelegate, WKUIDelegate & NSWindowDelegate

extension ClaudeDuetService: WKNavigationDelegate, WKUIDelegate, NSWindowDelegate {
    nonisolated func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            guard let host = webView.url?.host?.lowercased(), host == "claude.ai" || host.hasSuffix(".claude.ai") else {
                return
            }
            // Give React hydration time on /settings/usage and /duet, then poll,
            // plus a follow-up check if dollar credit cards hydrate slightly later.
            try? await Task.sleep(nanoseconds: 1_400_000_000)
            self.refreshFrom(webView: webView, reloadPage: false)
            if self.snapshot?.dollarWindows.isEmpty ?? true {
                try? await Task.sleep(nanoseconds: 2_200_000_000)
                self.refreshFrom(webView: webView, reloadPage: false)
            }
        }
    }

    nonisolated func webView(
        _ webView: WKWebView,
        createWebViewWith configuration: WKWebViewConfiguration,
        for navigationAction: WKNavigationAction,
        windowFeatures: WKWindowFeatures
    ) -> WKWebView? {
        // Support OAuth SSO popups (Continue with Google / Apple) cleanly in a visible window.
        MainActor.assumeIsolated {
            let popupWebView = WKWebView(frame: CGRect(x: 0, y: 0, width: 480, height: 640), configuration: configuration)
            popupWebView.customUserAgent = Self.safariUA
            popupWebView.uiDelegate = self
            let win = NSWindow(
                contentRect: NSRect(x: 0, y: 0, width: 480, height: 640),
                styleMask: [.titled, .closable, .resizable],
                backing: .buffered,
                defer: false
            )
            win.title = "Sign in — Claude"
            win.contentView = popupWebView
            win.center()
            win.isReleasedWhenClosed = false
            win.makeKeyAndOrderFront(nil)
            popupWindows.append(win)
            return popupWebView
        }
    }

    nonisolated func webViewDidClose(_ webView: WKWebView) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            if let idx = self.popupWindows.firstIndex(where: { $0.contentView === webView }) {
                self.popupWindows[idx].close()
                self.popupWindows.remove(at: idx)
            }
        }
    }

    nonisolated func windowWillClose(_ notification: Notification) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            if (notification.object as? NSWindow) === self.signInWindow {
                self.closeSignInWindow()
            }
        }
    }
}

// MARK: - Sign-In Window SwiftUI Chrome

private struct ClaudeDuetSignInView: View {
    @ObservedObject var service: ClaudeDuetService
    let webView: WKWebView
    let onRefresh: () -> Void
    let onOpenDuet: () -> Void
    let onDone: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Circle()
                    .fill(service.status.isConnected ? Color.green : Color(red: 0.851, green: 0.467, blue: 0.341))
                    .frame(width: 8, height: 8)
                VStack(alignment: .leading, spacing: 1) {
                    Text(service.status.isConnected ? "Claude Duet connected" : "Sign in to claude.ai")
                        .font(.system(size: 12.5, weight: .semibold))
                    Text(statusSubtitle)
                        .font(.system(size: 10.5))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
                Spacer()
                if service.status.isConnected {
                    Button("Refresh", action: onRefresh)
                        .controlSize(.small)
                    Button("Open Duet", action: onOpenDuet)
                        .controlSize(.small)
                }
                Button("Done", action: onDone)
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(Color(nsColor: .windowBackgroundColor))

            Divider()

            WebViewContainer(webView: webView)
        }
    }

    private var statusSubtitle: String {
        if let snap = service.snapshot, service.status.isConnected {
            var parts: [String] = []
            if let fh = snap.fiveHour { parts.append("5h \(Int((fh.pct * 100).rounded()))%") }
            if let sd = snap.sevenDay { parts.append("7d \(Int((sd.pct * 100).rounded()))%") }
            for w in snap.dollarWindows {
                parts.append("\(w.label) \(w.formattedValue)")
            }
            if !parts.isEmpty { return parts.joined(separator: " · ") }
            return "Connected · reading Claude usage…"
        }
        if service.status.isConnected {
            return "Reading Claude usage & Duet credits…"
        }
        return "Sign in once — VibeNotch reads your dollar usage and Duet alerts."
    }
}

private struct WebViewContainer: NSViewRepresentable {
    let webView: WKWebView
    func makeNSView(context: Context) -> WKWebView { webView }
    func updateNSView(_ nsView: WKWebView, context: Context) {}
}
