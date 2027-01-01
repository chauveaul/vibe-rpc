package dev.viberpc.android.model

import java.net.URI
import java.net.URLDecoder

/** What a `viberpc://pair?…` link, printed by `vibe-rpc mobile pair`, turned out to be. */
sealed interface PairingLink {
    data class Valid(
        val host: String,
        val port: Int,
        val token: String,
        val certFingerprint: String,
        val pcName: String,
    ) : PairingLink

    /** From a vibe-rpc that only speaks plain HTTP, which this app doesn't. */
    data object Unencrypted : PairingLink

    data object Invalid : PairingLink

    companion object {
        /** Mirrors MobilePairingURI in internal/server/mobile.go. */
        fun parse(raw: String): PairingLink {
            // A link copied from a terminal can carry its line breaks.
            val uri = runCatching { URI(raw.filterNot { it.isWhitespace() }) }.getOrNull() ?: return Invalid
            if (uri.scheme != "viberpc" || uri.host != "pair") return Invalid
            val query = runCatching {
                uri.rawQuery.orEmpty().split('&').associate { pair ->
                    val key = pair.substringBefore('=')
                    key to URLDecoder.decode(pair.substringAfter('=', ""), "UTF-8").trim()
                }
            }.getOrNull() ?: return Invalid

            val host = query["host"].orEmpty()
            if (host.isBlank()) return Invalid
            if ("fp" !in query && !query["token"].isNullOrBlank()) return Unencrypted

            val token = query["auth"].orEmpty()
            val port = query["port"]?.toIntOrNull() ?: return Invalid
            val fingerprint = normalizeFingerprint(query["fp"].orEmpty()) ?: return Invalid
            if (token.isBlank() || port !in 1..65535) return Invalid
            return Valid(host, port, token, fingerprint, query["name"].orEmpty())
        }
    }
}

private val FINGERPRINT = Regex("[0-9a-f]{64}")

/**
 * A SHA-256 certificate fingerprint as 64 lowercase hex digits, or null if
 * [raw] isn't one. Accepts the colons and capitals other tools print.
 */
fun normalizeFingerprint(raw: String): String? =
    raw.filterNot { it == ':' || it.isWhitespace() }.lowercase().takeIf { FINGERPRINT.matches(it) }
