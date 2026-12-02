package dev.viberpc.android.widget

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import dev.viberpc.android.VibeApp
import java.util.concurrent.TimeUnit

/**
 * Periodic and on-demand background sync for all 4 home-screen widgets directly
 * from the user's PC, even if the foreground SSE service is stopped.
 */
class WidgetRefreshWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val app = applicationContext as VibeApp
        val cfg = app.store.config.value
        if (!cfg.isConfigured) {
            WidgetUpdater.updateAll(applicationContext)
            return Result.success()
        }

        app.client.fetchFeed(cfg).onSuccess { feed ->
            app.store.saveFeed(feed)
            app.notifier.processFeed(feed, cfg)
        }
        app.client.fetchDashboard(cfg, cfg.dashboardRange).onSuccess { dash ->
            app.store.saveDashboard(dash)
        }
        WidgetUpdater.updateAll(applicationContext)
        return Result.success()
    }

    companion object {
        private const val PERIODIC_WORK_NAME = "vibe_rpc_widget_periodic"
        private const val IMMEDIATE_WORK_NAME = "vibe_rpc_widget_now"

        fun schedulePeriodic(context: Context) {
            val req = PeriodicWorkRequestBuilder<WidgetRefreshWorker>(15, TimeUnit.MINUTES)
                .setConstraints(
                    Constraints.Builder()
                        .setRequiredNetworkType(NetworkType.CONNECTED)
                        .build(),
                )
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                PERIODIC_WORK_NAME,
                ExistingPeriodicWorkPolicy.KEEP,
                req,
            )
        }

        fun enqueueNow(context: Context) {
            val req = OneTimeWorkRequestBuilder<WidgetRefreshWorker>().build()
            WorkManager.getInstance(context).enqueueUniqueWork(
                IMMEDIATE_WORK_NAME,
                ExistingWorkPolicy.REPLACE,
                req,
            )
        }
    }
}
