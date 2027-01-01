package dev.viberpc.android.ui

import android.content.Context
import dev.viberpc.android.VibeApp
import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.MobileDashboard
import dev.viberpc.android.model.NotchFeed
import dev.viberpc.android.model.PairingLink
import dev.viberpc.android.model.normalizeFingerprint
import dev.viberpc.android.service.VibeMonitorService
import dev.viberpc.android.widget.WidgetUpdater
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

data class UiBanner(
    val message: String,
    val isError: Boolean = false,
)

class VibeController(private val app: VibeApp) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    val config: StateFlow<ConnectionConfig> = app.store.config
    val feed: StateFlow<NotchFeed?> = app.store.feed
    val dashboard: StateFlow<MobileDashboard?> = app.store.dashboard
    val connected: StateFlow<Boolean> = app.store.connected
    val lastSyncMs: StateFlow<Long> = app.store.lastSyncMs

    private val _loading = MutableStateFlow(false)
    val loading: StateFlow<Boolean> = _loading.asStateFlow()

    private val _banner = MutableStateFlow<UiBanner?>(null)
    val banner: StateFlow<UiBanner?> = _banner.asStateFlow()

    fun clearBanner() {
        _banner.value = null
    }

    fun selectRange(range: String) {
        val cfg = config.value.copy(dashboardRange = range)
        app.store.saveConfig(cfg)
        refreshAll(silent = true)
    }

    fun refreshAll(silent: Boolean = false) {
        val cfg = config.value
        if (!cfg.isConfigured) return
        scope.launch {
            _loading.value = true
            var errorMsg: String? = null
            app.client.fetchFeed(cfg)
                .onSuccess { f ->
                    app.store.saveFeed(f)
                    app.store.setConnected(true)
                    app.notifier.processFeed(f, cfg)
                }
                .onFailure { e ->
                    app.store.setConnected(false)
                    errorMsg = e.message ?: "Could not reach PC"
                }

            app.client.fetchDashboard(cfg, cfg.dashboardRange)
                .onSuccess { d ->
                    app.store.saveDashboard(d)
                }
                .onFailure { e ->
                    if (errorMsg == null) errorMsg = e.message ?: "Dashboard fetch failed"
                }

            WidgetUpdater.updateAll(app)
            _loading.value = false
            if (!silent && errorMsg != null) {
                _banner.value = UiBanner(errorMsg, isError = true)
            }
        }
    }

    fun saveAndTestConnection(
        host: String,
        portText: String,
        token: String,
        certFingerprint: String,
        pcName: String,
    ) {
        val port = portText.trim().toIntOrNull()
        if (host.isBlank() || token.isBlank() || port == null || port !in 1..65535) {
            _banner.value = UiBanner("Enter a valid PC host/IP, port (1–65535), and token.", isError = true)
            return
        }
        val fingerprint = normalizeFingerprint(certFingerprint)
        if (fingerprint == null) {
            _banner.value = UiBanner(
                "Enter the certificate fingerprint that `vibe-rpc mobile pair` prints (64 letters and digits).",
                isError = true,
            )
            return
        }
        val updated = config.value.copy(
            host = host.trim(),
            port = port,
            token = token.trim(),
            certFingerprint = fingerprint,
            pcName = pcName.trim(),
        )
        app.store.saveConfig(updated)
        testAndSync(updated)
    }

    fun importPairingUri(rawUri: String): Boolean {
        when (val link = PairingLink.parse(rawUri)) {
            is PairingLink.Valid -> {
                testAndSync(app.store.applyPairing(link))
                return true
            }

            PairingLink.Unencrypted -> _banner.value = UiBanner(
                "That link is from an older vibe-rpc without encryption. Update vibe-rpc on your PC, then run `vibe-rpc mobile pair` again.",
                isError = true,
            )

            PairingLink.Invalid ->
                _banner.value = UiBanner("Invalid pairing URI. Run `vibe-rpc mobile pair` on your PC.", isError = true)
        }
        return false
    }

    private fun testAndSync(cfg: ConnectionConfig) {
        scope.launch {
            _loading.value = true
            app.client.ping(cfg)
                .onSuccess { ping ->
                    val named = if (cfg.pcName.isBlank() && ping.host.isNotBlank()) {
                        cfg.copy(pcName = ping.host).also { app.store.saveConfig(it) }
                    } else {
                        cfg
                    }
                    app.store.setConnected(true)
                    _banner.value = UiBanner("Connected directly to ${ping.host.ifBlank { named.host }} (vibe-rpc ${ping.version})")
                    if (named.liveMonitoring) {
                        runCatching { VibeMonitorService.start(app) }
                    }
                    refreshAll(silent = true)
                }
                .onFailure { e ->
                    app.store.setConnected(false)
                    _banner.value = UiBanner("Saved, but PC unreachable: ${e.message}", isError = true)
                    _loading.value = false
                }
        }
    }

    fun updateNotificationPrefs(
        liveMonitoring: Boolean = config.value.liveMonitoring,
        notifyAttention: Boolean = config.value.notifyAttention,
        notifyFinished: Boolean = config.value.notifyFinished,
        notifyLimitResets: Boolean = config.value.notifyLimitResets,
    ) {
        val updated = config.value.copy(
            liveMonitoring = liveMonitoring,
            notifyAttention = notifyAttention,
            notifyFinished = notifyFinished,
            notifyLimitResets = notifyLimitResets,
        )
        app.store.saveConfig(updated)
        if (updated.isConfigured && updated.liveMonitoring) {
            runCatching { VibeMonitorService.start(app) }
        } else {
            runCatching { VibeMonitorService.stop(app) }
        }
    }

    fun ensureMonitorRunning(context: Context) {
        val cfg = config.value
        if (cfg.isConfigured && cfg.liveMonitoring) {
            runCatching { VibeMonitorService.start(context) }
        }
    }
}
