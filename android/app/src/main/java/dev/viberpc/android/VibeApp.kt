package dev.viberpc.android

import android.app.Application
import dev.viberpc.android.data.VibeStore
import dev.viberpc.android.network.VibeClient
import dev.viberpc.android.service.NotchNotifier
import dev.viberpc.android.widget.WidgetRefreshWorker

class VibeApp : Application() {
    lateinit var store: VibeStore
        private set
    lateinit var client: VibeClient
        private set
    lateinit var notifier: NotchNotifier
        private set

    override fun onCreate() {
        super.onCreate()
        store = VibeStore(this)
        client = VibeClient()
        notifier = NotchNotifier(this, store)
        notifier.ensureChannels()
        WidgetRefreshWorker.schedulePeriodic(this)
    }
}
