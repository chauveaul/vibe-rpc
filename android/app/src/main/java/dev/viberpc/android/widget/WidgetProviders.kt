package dev.viberpc.android.widget

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.os.Bundle

abstract class BaseVibeWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        WidgetUpdater.updateAll(context)
        WidgetRefreshWorker.enqueueNow(context)
    }

    override fun onAppWidgetOptionsChanged(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetId: Int,
        newOptions: Bundle,
    ) {
        super.onAppWidgetOptionsChanged(context, appWidgetManager, appWidgetId, newOptions)
        WidgetUpdater.updateAll(context)
    }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        if (intent.action == WidgetUpdater.ACTION_REFRESH) {
            WidgetRefreshWorker.enqueueNow(context)
        }
    }
}

class LiveStatusWidgetProvider : BaseVibeWidgetProvider()
class QuotasWidgetProvider : BaseVibeWidgetProvider()
class TodayStatsWidgetProvider : BaseVibeWidgetProvider()
class RunningSessionsWidgetProvider : BaseVibeWidgetProvider()
class HeatmapWidgetProvider : BaseVibeWidgetProvider()
