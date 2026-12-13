package dev.viberpc.android.model

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.double
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * The notch feed's contract: the golden feeds Go writes from server.NotchFeed
 * (testdata/notchfeed at the repo root, see
 * internal/server/notchfeed_golden_test.go). /api/mobile/feed and the
 * /api/mobile/stream events carry the same JSON. The test task points
 * `vibe.notchfeed.dir` at the directory (app/build.gradle.kts).
 */
class NotchFeedFixtureTest {

    private val dir = File(
        requireNotNull(System.getProperty("vibe.notchfeed.dir")) { "vibe.notchfeed.dir isn't set" },
    )

    private fun text(name: String) = File(dir, name).readText()

    /** Decoded the way VibeClient decodes a feed. */
    private fun feed(name: String) = VibeJson.decodeFromString<NotchFeed>(text(name))

    /** Keys the app doesn't model (edge, theme…), read raw. */
    private fun raw(name: String): JsonObject = Json.parseToJsonElement(text(name)).jsonObject

    @Test
    fun everyFixtureDecodes() {
        val names = dir.list { _, n -> n.endsWith(".json") }.orEmpty().toSet()
        assertTrue(names.toString(), names.containsAll(listOf("minimal.json", "full.json", "legacy.json")))
        for (name in names) {
            // Strict, too: no key the app models comes in with the wrong type.
            Json { ignoreUnknownKeys = true }.decodeFromString<NotchFeed>(text(name))
            feed(name)
        }
    }

    @Test
    fun minimal() {
        val f = feed("minimal.json")
        assertTrue(f.enabled)
        assertFalse(f.daemonUp)
        assertFalse(f.active)
        assertEquals("idle", f.status)
        assertEquals(0L, f.pausedUntil)
        assertEquals(0L, f.sessionStart)
        assertEquals("0h", f.today.hours)
        assertEquals("", f.today.goalLabel)
        assertEquals("setup", f.usage.claude.source)
        assertNull(f.usage.claude.session)
        assertEquals("0h", f.usage.antigravity.windowHours)
        assertTrue(f.running.isEmpty() && f.attention.isEmpty() && f.finished.isEmpty() && f.limitResets.isEmpty())
        val r = raw("minimal.json")
        assertEquals("top", r["edge"]!!.jsonPrimitive.content)
        assertEquals("auto", r["theme"]!!.jsonPrimitive.content)
    }

    @Test
    fun full() {
        val f = feed("full.json")
        assertEquals("2.11.2", f.version)
        assertTrue(f.enabled && f.daemonUp && f.active && f.antigravity && f.claude)
        assertTrue(f.paused)
        assertEquals(1_780_326_900_000L, f.pausedUntil)
        assertEquals("working", f.status)
        assertEquals("Editing main.go", f.statusLabel)
        assertEquals("Claude Code", f.appName)
        assertEquals("Editing main.go", f.details)
        assertEquals("demo-app · Opus 4.5", f.state)
        assertEquals("claude", f.source)
        assertEquals("Opus 4.5", f.model)
        assertEquals("demo-app", f.project)
        assertEquals(1_780_321_680_000L, f.sessionStart)

        assertEquals(
            NotchToday(
                hours = "3.2h", activeMs = 11_520_000, prompts = 42, tokens = "1.2M", cost = "$4.20", streak = 9,
                goalLabel = "3.2h / 4h · 80%", goalPct = 0.8, dualHours = "0.5h",
            ),
            f.today,
        )
        assertEquals(
            listOf(
                NotchSession("claude", "demo-app", "working", "Working", "Editing main.go", "42m", true),
                NotchSession("antigravity", "sample-api", "thinking", "Thinking", "", "7m", false),
            ),
            f.running,
        )

        assertEquals(
            ClaudeUsage(
                source = "statusline",
                session = UsageWindow(0.42, 1_780_331_400_000),
                week = UsageWindow(0.91, 1_780_583_400_000),
                updatedAt = 1_780_324_140_000,
            ),
            f.usage.claude,
        )
        assertEquals(
            AgyUsage(
                source = "statusline", pool = "gemini",
                session = UsageWindow(0.15, 1_780_335_000_000),
                week = UsageWindow(0.33, 1_780_756_200_000),
                updatedAt = 1_780_324_080_000, windowActiveMs = 5_400_000, windowHours = "1.5h", pct = 0.3,
            ),
            f.usage.antigravity,
        )

        assertEquals(
            listOf(
                NotchAttention(
                    "sess-a1:1780324170000", "claude", "demo-app", "permission", "Run go test ./...",
                    1_780_324_170_000, "/Applications/Terminal.app",
                ),
                NotchAttention(
                    "sess-b2:1780324110000", "antigravity", "sample-api", "question",
                    "Which database should I use?", 1_780_324_110_000, "",
                ),
            ),
            f.attention,
        )
        assertEquals("Run go test ./...", NotchCopy.attention(f.attention[0]).title)
        assertEquals("Question", NotchCopy.attention(f.attention[1]).badge)

        assertEquals(
            listOf(
                NotchFinished(
                    "sess-c3:1780324195000", "codex", "demo-app", 1_780_324_195_000, 95_000,
                    "/Applications/Terminal.app",
                ),
            ),
            f.finished,
        )
        assertEquals("Codex finished", NotchCopy.finished(f.finished.single()).title)

        assertEquals(
            listOf(
                NotchLimitReset("claude-5h:1780323600", "claude", "", "5h", 1_780_323_600_000, 87),
                NotchLimitReset("agy-gemini-7d:1780320600", "antigravity", "gemini", "7d", 1_780_320_600_000, 64),
            ),
            f.limitResets,
        )

        val r = raw("full.json")
        assertEquals("left", r["edge"]!!.jsonPrimitive.content)
        assertEquals(0.25, r["offset"]!!.jsonPrimitive.double, 1e-9)
        assertEquals("mono", r["theme"]!!.jsonPrimitive.content)
    }

    /** A v2.2.0 daemon: no edge, offset, theme, finished or limitResets. */
    @Test
    fun legacy() {
        val r = raw("legacy.json")
        for (key in listOf("edge", "offset", "theme", "finished", "limitResets")) {
            assertFalse(key, key in r)
        }
        val f = feed("legacy.json")
        assertEquals("2.2.0", f.version)
        assertEquals("working", f.status)
        assertTrue(f.active)
        assertEquals(1_780_321_680_000L, f.sessionStart)
        assertEquals(42, f.today.prompts)
        assertEquals("", f.today.goalLabel)
        assertEquals(0.42, f.usage.claude.session!!.pct, 1e-9)
        assertEquals("setup", f.usage.antigravity.source)
        assertNull(f.usage.antigravity.session)
        assertEquals(listOf("sess-a1:1780324170000"), f.attention.map { it.id })
        assertTrue(f.finished.isEmpty())
        assertTrue(f.limitResets.isEmpty())
    }
}
