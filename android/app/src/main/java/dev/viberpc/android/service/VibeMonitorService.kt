package dev.viberpc.android.service

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import dev.viberpc.android.VibeApp
import dev.viberpc.android.network.AuthException
import dev.viberpc.android.network.UntrustedPcException
import dev.viberpc.android.widget.WidgetUpdater
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/**
 * Persistent foreground service maintaining a direct SSE connection to the
 * user's PC (`/api/mobile/stream`) for real-time VibeNotch-parity alerts and
 * live Home Screen Widget updates. Zero cloud servers or push relays.
 */
class VibeMonitorService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var streamJob: Job? = null
    private val reconnectSignal = Channel<Unit>(Channel.CONFLATED)
    private var lastDashboardFetchMs = 0L
    private var foregroundFailed = false

    private val networkCallback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            reconnectSignal.trySend(Unit)
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        val app = application as VibeApp
        app.notifier.ensureChannels()
        val cfg = app.store.config.value
        val notif = app.notifier.buildLiveNotification(app.store.feed.value, false, cfg.pcName)
        val started = runCatching {
            when {
                Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE -> startForeground(
                    NotchNotifier.LIVE_NOTIFICATION_ID,
                    notif,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
                )

                Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q -> startForeground(
                    NotchNotifier.LIVE_NOTIFICATION_ID,
                    notif,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
                )

                else -> startForeground(NotchNotifier.LIVE_NOTIFICATION_ID, notif)
            }
        }.isSuccess
        if (!started) {
            // The OS refused the foreground start (e.g. background/boot restrictions).
            // Bail out quietly instead of crashing the whole app.
            foregroundFailed = true
            app.store.setConnected(false)
            stopSelf()
            return
        }

        runCatching {
            val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
            cm.registerDefaultNetworkCallback(networkCallback)
        }

        startStreamingLoop()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (foregroundFailed || intent?.action == ACTION_STOP) {
            stopSelf()
            return START_NOT_STICKY
        }
        reconnectSignal.trySend(Unit)
        return START_STICKY
    }

    /** Android 15+: called if a time-limited FGS type hits its daily cap. Stop gracefully. */
    override fun onTimeout(startId: Int, fgsType: Int) {
        stopSelf()
    }

    override fun onDestroy() {
        val app = application as VibeApp
        app.store.setConnected(false)
        runCatching {
            val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
            cm.unregisterNetworkCallback(networkCallback)
        }
        streamJob?.cancel()
        scope.cancel()
        super.onDestroy()
    }

    private fun startStreamingLoop() {
        val app = application as VibeApp
        streamJob?.cancel()
        streamJob = scope.launch {
            var backoffMs = 2_000L
            while (isActive) {
                val cfg = app.store.config.value
                if (!cfg.isConfigured || !cfg.liveMonitoring) {
                    app.store.setConnected(false)
                    stopSelf()
                    return@launch
                }

                try {
                    app.client.streamFeed(
                        cfg = cfg,
                        onConnected = {
                            backoffMs = 2_000L
                            app.store.setConnected(true)
                            updateLiveNotif(connected = true)
                        },
                        onFeed = { feed ->
                            app.store.saveFeed(feed)
                            app.notifier.processFeed(feed, app.store.config.value)
                            updateLiveNotif(connected = true)
                            WidgetUpdater.updateAll(applicationContext)

                            // Periodically refresh full dashboard snapshot for quotas & stats widgets
                            val now = System.currentTimeMillis()
                            if (now - lastDashboardFetchMs >= 30_000L) {
                                lastDashboardFetchMs = now
                                launch {
                                    app.client.fetchDashboard(cfg, cfg.dashboardRange).onSuccess { dash ->
                                        app.store.saveDashboard(dash)
                                        WidgetUpdater.updateAll(applicationContext)
                                    }
                                }
                            }
                        },
                    )
                } catch (e: AuthException) {
                    app.store.setConnected(false)
                    updateLiveNotif(connected = false)
                    backoffMs = 30_000L
                } catch (_: UntrustedPcException) {
                    // Another network, or the PC has a new certificate. Neither fixes itself soon.
                    app.store.setConnected(false)
                    updateLiveNotif(connected = false)
                    backoffMs = 30_000L
                } catch (_: Exception) {
                    app.store.setConnected(false)
                    updateLiveNotif(connected = false)
                }

                // Wait for backoff or immediate network recovery signal
                val waitJob = launch { delay(backoffMs) }
                val sigJob = launch { reconnectSignal.receive() }
                while (waitJob.isActive && sigJob.isActive) {
                    delay(200)
                }
                waitJob.cancel()
                sigJob.cancel()
                backoffMs = (backoffMs * 2).coerceAtMost(30_000L)
            }
        }
    }

    private fun updateLiveNotif(connected: Boolean) {
        val app = application as VibeApp
        val cfg = app.store.config.value
        val notif = app.notifier.buildLiveNotification(app.store.feed.value, connected, cfg.pcName)
        try {
            NotificationManagerCompat.from(this).notify(NotchNotifier.LIVE_NOTIFICATION_ID, notif)
        } catch (_: SecurityException) {
        }
    }

    companion object {
        const val ACTION_STOP = "dev.viberpc.android.ACTION_STOP_MONITOR"

        fun start(context: Context) {
            val intent = Intent(context, VibeMonitorService::class.java)
            ContextCompat.startForegroundService(context, intent)
        }

        fun stop(context: Context) {
            val intent = Intent(context, VibeMonitorService::class.java).apply {
                action = ACTION_STOP
            }
            context.startService(intent)
        }
    }
}
