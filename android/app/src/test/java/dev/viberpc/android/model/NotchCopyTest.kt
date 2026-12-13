package dev.viberpc.android.model

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.util.Locale

/** The expected strings are VibeNotch's banner copy, word for word. */
class NotchCopyTest {

    @Test
    fun finishedMatchesNotchBanner() {
        assertEquals(
            Banner("Claude Code finished", "vibe-rpc · ready for your next prompt", "2m 14s"),
            NotchCopy.finished("claude", "vibe-rpc", 134_000),
        )
        assertEquals(
            Banner("Codex finished", "Ready for your next prompt", "done"),
            NotchCopy.finished("codex", "", 0),
        )
    }

    @Test
    fun turnLength() {
        assertEquals("done", NotchCopy.turnLength(0))
        assertEquals("done", NotchCopy.turnLength(999))
        assertEquals("45s", NotchCopy.turnLength(45_000))
        assertEquals("2m 14s", NotchCopy.turnLength(134_000))
        assertEquals("1h 3m", NotchCopy.turnLength(3_780_000))
    }

    @Test
    fun attentionMatchesNotchRow() {
        val permission = NotchAttention(
            id = "a1", source = "claude", project = "vibe-rpc", kind = "permission",
            text = "Run go test ./internal/server/",
        )
        assertEquals(
            Banner("Run go test ./internal/server/", "Claude Code · vibe-rpc", "Permission"),
            NotchCopy.attention(permission),
        )
        val question = NotchAttention(id = "a2", source = "codex", kind = "question")
        assertEquals(Banner("Needs your attention", "Codex", "Question"), NotchCopy.attention(question))
    }

    private val noon = ZonedDateTime.of(2026, 12, 9, 12, 0, 0, 0, ZoneOffset.UTC) // a Wednesday
    private val nowMs = noon.toInstant().toEpochMilli()

    private fun reset(item: NotchLimitReset) = NotchCopy.limitReset(item, nowMs, ZoneOffset.UTC, Locale.US)

    @Test
    fun limitResetJustNow() {
        assertEquals(
            Banner("Claude 5h limit reset", "5-hour window · ready to use", "0%"),
            reset(NotchLimitReset(source = "claude", window = "5h", resetAt = nowMs - 30_000)),
        )
        assertEquals(
            Banner("Antigravity weekly limit reset", "3P weekly · ready to use", "0%"),
            reset(NotchLimitReset(source = "antigravity", pool = "3p", window = "7d", resetAt = 0)),
        )
    }

    @Test
    fun limitResetEarlierShowsTheTime() {
        val earlierToday = noon.minusHours(3).toInstant().toEpochMilli()
        assertEquals(
            "Gemini pool · reset 09:00",
            reset(NotchLimitReset(source = "antigravity", pool = "gemini", window = "5h", resetAt = earlierToday)).subtitle,
        )
        val yesterday = noon.minusDays(1).toInstant().toEpochMilli()
        assertEquals(
            "Weekly window · reset Tue 12:00",
            reset(NotchLimitReset(source = "claude", window = "7d", resetAt = yesterday)).subtitle,
        )
    }

    @Test
    fun liveStatus() {
        assertEquals("Waiting for studio…", NotchCopy.liveTitle(null, connected = false, pcName = "studio"))
        assertEquals("Connected to PC", NotchCopy.liveTitle(null, connected = true, pcName = ""))

        val working = NotchFeed(active = true, statusLabel = "Working", project = "vibe-rpc", details = "Editing", model = "opus")
        assertEquals("Working · vibe-rpc", NotchCopy.liveTitle(working, true, "studio"))
        assertEquals("Editing · opus", NotchCopy.liveSubtitle(working, true))

        val idle = NotchFeed(running = listOf(NotchSession()), today = NotchToday(hours = "2h", prompts = 7))
        assertEquals("Idle · 2h today", NotchCopy.liveTitle(idle, true, "studio"))
        assertEquals("1 open session · 7 prompts today", NotchCopy.liveSubtitle(idle, true))
    }
}
