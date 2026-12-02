package dev.viberpc.android.service

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import dev.viberpc.android.data.VibeStore

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val cfg = VibeStore(context).config.value
        if (cfg.isConfigured && cfg.liveMonitoring) {
            runCatching { VibeMonitorService.start(context) }
        }
    }
}
