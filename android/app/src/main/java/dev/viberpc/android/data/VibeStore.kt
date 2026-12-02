package dev.viberpc.android.data

import android.content.Context
import android.net.Uri
import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.MobileDashboard
import dev.viberpc.android.model.NotchFeed
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

/**
 * Local-only persistent store for PC pairing config, seen notification IDs,
 * and the most recent feed/dashboard snapshots (shared with all home widgets).
 * Backups are disabled in AndroidManifest so nothing leaves the device.
 */
class VibeStore(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
        encodeDefaults = true
    }

    private val _config = MutableStateFlow(readConfig())
    val config: StateFlow<ConnectionConfig> = _config.asStateFlow()

    private val _feed = MutableStateFlow(readFeed())
    val feed: StateFlow<NotchFeed?> = _feed.asStateFlow()

    private val _dashboard = MutableStateFlow(readDashboard())
    val dashboard: StateFlow<MobileDashboard?> = _dashboard.asStateFlow()

    private val _connected = MutableStateFlow(false)
    val connected: StateFlow<Boolean> = _connected.asStateFlow()

    private val _lastSyncMs = MutableStateFlow(prefs.getLong(KEY_LAST_SYNC, 0L))
    val lastSyncMs: StateFlow<Long> = _lastSyncMs.asStateFlow()

    private fun readConfig(): ConnectionConfig {
        val raw = prefs.getString(KEY_CONFIG, null) ?: return ConnectionConfig()
        return runCatching { json.decodeFromString<ConnectionConfig>(raw) }.getOrDefault(ConnectionConfig())
    }

    fun saveConfig(cfg: ConnectionConfig) {
        prefs.edit().putString(KEY_CONFIG, json.encodeToString(cfg)).apply()
        _config.value = cfg
    }

    fun applyPairingUri(rawUri: String): ConnectionConfig? {
        val uri = runCatching { Uri.parse(rawUri.trim()) }.getOrNull() ?: return null
        if (uri.scheme != "viberpc" || uri.host != "pair") return null
        val host = uri.getQueryParameter("host")?.trim().orEmpty()
        val token = uri.getQueryParameter("token")?.trim().orEmpty()
        val port = uri.getQueryParameter("port")?.toIntOrNull() ?: 47476
        val name = uri.getQueryParameter("name")?.trim().orEmpty()
        if (host.isBlank() || token.isBlank() || port !in 1..65535) return null
        val updated = _config.value.copy(
            host = host,
            port = port,
            token = token,
            pcName = name.ifBlank { _config.value.pcName },
        )
        saveConfig(updated)
        return updated
    }

    private fun readFeed(): NotchFeed? {
        val raw = prefs.getString(KEY_FEED, null) ?: return null
        return runCatching { json.decodeFromString<NotchFeed>(raw) }.getOrNull()
    }

    fun saveFeed(feed: NotchFeed) {
        val now = System.currentTimeMillis()
        prefs.edit()
            .putString(KEY_FEED, json.encodeToString(feed))
            .putLong(KEY_LAST_SYNC, now)
            .apply()
        _feed.value = feed
        _lastSyncMs.value = now
    }

    private fun readDashboard(): MobileDashboard? {
        val raw = prefs.getString(KEY_DASHBOARD, null) ?: return null
        return runCatching { json.decodeFromString<MobileDashboard>(raw) }.getOrNull()
    }

    fun saveDashboard(dash: MobileDashboard) {
        val now = System.currentTimeMillis()
        prefs.edit()
            .putString(KEY_DASHBOARD, json.encodeToString(dash))
            .putLong(KEY_LAST_SYNC, now)
            .apply()
        _dashboard.value = dash
        _lastSyncMs.value = now
    }

    fun setConnected(isConnected: Boolean) {
        _connected.value = isConnected
    }

    // Deduplication store for VibeNotch-parity alerts (capped at 120 recent IDs)
    fun hasSeenAlert(id: String): Boolean {
        if (id.isBlank()) return true
        return readSeenIds().contains(id)
    }

    fun markAlertSeen(id: String) {
        if (id.isBlank()) return
        val list = readSeenIds().toMutableList()
        if (list.contains(id)) return
        list.add(id)
        val trimmed = if (list.size > 120) list.takeLast(120) else list
        prefs.edit().putString(KEY_SEEN_ALERTS, trimmed.joinToString("\n")).apply()
    }

    private fun readSeenIds(): List<String> {
        val raw = prefs.getString(KEY_SEEN_ALERTS, null).orEmpty()
        if (raw.isBlank()) return emptyList()
        return raw.split('\n').filter { it.isNotBlank() }
    }

    companion object {
        private const val PREFS_NAME = "vibe_rpc_companion"
        private const val KEY_CONFIG = "config_json"
        private const val KEY_FEED = "feed_json"
        private const val KEY_DASHBOARD = "dashboard_json"
        private const val KEY_LAST_SYNC = "last_sync_ms"
        private const val KEY_SEEN_ALERTS = "seen_alert_ids"
    }
}
