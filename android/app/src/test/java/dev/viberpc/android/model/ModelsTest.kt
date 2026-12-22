package dev.viberpc.android.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ModelsTest {

    // Shaped like internal/server/notchfeed.go output, including fields the
    // app doesn't model (edge, theme, hostAppPid) and Go's null slices.
    private val feedJson = """
        {
          "version": "2.11.2",
          "enabled": true,
          "daemonUp": true,
          "paused": false,
          "edge": "top",
          "offset": 0.5,
          "theme": "mono",
          "status": "working",
          "statusLabel": "Working",
          "active": true,
          "appName": "Claude Code",
          "details": "Editing Models.kt",
          "state": "vibe-rpc",
          "source": "claude",
          "model": "opus",
          "project": "vibe-rpc",
          "sessionStart": 1765600000000,
          "antigravity": false,
          "claude": true,
          "today": {"hours": "3h 12m", "activeMs": 11520000, "prompts": 42, "tokens": "1.2M",
                    "cost": "${'$'}4.20", "streak": 9, "goalPct": 0.64, "dualHours": "0h"},
          "running": [
            {"source": "claude", "project": "vibe-rpc", "status": "working", "statusText": "Working",
             "elapsed": "12m"}
          ],
          "usage": {
            "claude": {"source": "statusline", "session": {"pct": 0.42, "resetsAt": 1765610000000},
                       "updatedAt": 1765600000000},
            "antigravity": {"source": "", "windowActiveMs": 0, "windowHours": "0h", "pct": 0}
          },
          "attention": [
            {"id": "a1", "source": "claude", "project": "vibe-rpc", "kind": "permission",
             "text": "Run go test ./...", "since": 1765600001000, "hostApp": "/Applications/Ghostty.app",
             "hostAppPid": 4242}
          ],
          "finished": null,
          "limitResets": [
            {"id": "claude-5h:1765600000", "source": "claude", "window": "5h", "resetAt": 1765600000000,
             "prevPct": 87}
          ]
        }
    """.trimIndent()

    @Test
    fun decodesNotchFeed() {
        val feed = VibeJson.decodeFromString<NotchFeed>(feedJson)

        assertEquals("2.11.2", feed.version)
        assertTrue(feed.daemonUp)
        assertTrue(feed.active)
        assertEquals("claude", feed.source)
        assertEquals(42, feed.today.prompts)
        assertEquals(0.64, feed.today.goalPct, 1e-9)
        assertEquals("", feed.today.goalLabel) // omitempty in Go

        assertEquals(1, feed.running.size)
        assertEquals("12m", feed.running.first().elapsed)
        assertEquals("", feed.running.first().doing)

        val session = feed.usage.claude.session
        assertNotNull(session)
        assertEquals(0.42, session!!.pct, 1e-9)
        assertNull(feed.usage.claude.week)
        assertNull(feed.usage.antigravity.session)

        assertEquals("permission", feed.attention.single().kind)
        assertEquals("/Applications/Ghostty.app", feed.attention.single().hostApp)
        assertTrue(feed.finished.isEmpty()) // null -> default
        assertEquals(87, feed.limitResets.single().prevPct)
        assertEquals("", feed.limitResets.single().pool)
    }

    @Test
    fun emptyObjectFallsBackToDefaults() {
        val feed = VibeJson.decodeFromString<NotchFeed>("{}")
        assertEquals("idle", feed.status)
        assertEquals("Idle", feed.statusLabel)
        assertFalse(feed.active)
        assertTrue(feed.running.isEmpty())
        assertEquals("$0.00", feed.today.cost)
    }

    @Test
    fun nullScalarsFallBackToDefaults() {
        val feed = VibeJson.decodeFromString<NotchFeed>(
            """{"status": null, "running": null, "today": {"prompts": null}}""",
        )
        assertEquals("idle", feed.status)
        assertTrue(feed.running.isEmpty())
        assertEquals(0, feed.today.prompts)
    }

    @Test
    fun decodesMobileDashboard() {
        val dash = VibeJson.decodeFromString<MobileDashboard>(
            """
            {
              "version": "2.11.2",
              "host": "studio",
              "range": "7d",
              "rangeTitle": "Last 7 days",
              "live": {"daemonUp": true, "status": "idle", "statusLabel": "Idle", "elapsed": ""},
              "heatmap": {"activeDays": 3, "totalHours": "5h", "months": [{"col": 0, "name": "Dec"}],
                          "weeks": [[0, 1, 2, 3, 4, 0, 0]]},
              "quotas": {"claudeBars": [{"label": "Claude 5h", "value": "42%", "reset": "in 2h", "pct": 42,
                                         "level": ""}],
                         "agyBars": null, "budgetLevel": "warn"},
              "languages": [{"name": "Kotlin", "edits": 12, "pct": 60, "color": "#A97BFF"}],
              "somethingNew": {"nested": [1, 2, 3]}
            }
            """.trimIndent(),
        )
        assertEquals("studio", dash.host)
        assertEquals("Last 7 days", dash.rangeTitle)
        assertTrue(dash.live.daemonUp)
        assertEquals(listOf(0, 1, 2, 3, 4, 0, 0), dash.heatmap.weeks.single())
        assertEquals("Dec", dash.heatmap.months.single().name)
        assertEquals(42, dash.quotas.claudeBars.single().pct)
        assertTrue(dash.quotas.agyBars.isEmpty())
        assertEquals("warn", dash.quotas.budgetLevel)
        assertEquals("#A97BFF", dash.languages.single().color)
    }

    @Test
    fun formatDurationShort() {
        assertEquals("", formatDurationShort(0))
        assertEquals("", formatDurationShort(-5))
        assertEquals("0s", formatDurationShort(999))
        assertEquals("45s", formatDurationShort(45_000))
        assertEquals("2m 14s", formatDurationShort(134_000))
        assertEquals("1h 3m", formatDurationShort(3_780_000))
    }

    @Test
    fun agentDisplayName() {
        assertEquals("Claude Code", agentDisplayName("claude"))
        assertEquals("Claude Code", agentDisplayName("Claude"))
        assertEquals("OpenCode", agentDisplayName("opencode"))
        assertEquals("Antigravity", agentDisplayName("antigravity"))
        assertEquals("aider", agentDisplayName("aider"))
        assertEquals("Agent", agentDisplayName(""))
    }

    @Test
    fun connectionConfigBaseUrl() {
        assertEquals("https://192.168.1.42:47476", ConnectionConfig(host = "192.168.1.42").baseUrl)
        assertEquals("https://studio.local:8080", ConnectionConfig(host = " https://studio.local/ ", port = 8080).baseUrl)
    }

    @Test
    fun connectionConfigIsConfigured() {
        assertFalse(ConnectionConfig().isConfigured)
        assertFalse(ConnectionConfig(host = "10.0.0.2").isConfigured)
        assertFalse(ConnectionConfig(host = "10.0.0.2", token = "t", port = 0).isConfigured)
        assertFalse(ConnectionConfig(host = "10.0.0.2", token = "t").isConfigured)
        assertTrue(ConnectionConfig(host = "10.0.0.2", token = "t", certFingerprint = "ab".repeat(32)).isConfigured)
    }
}
