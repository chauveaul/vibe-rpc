package dev.viberpc.android.network

import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.MobileDashboard
import dev.viberpc.android.model.NotchFeed
import dev.viberpc.android.model.PingResponse
import dev.viberpc.android.model.VibeJson
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import java.io.IOException
import java.security.cert.CertificateException
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLException

/**
 * Direct PC-to-Android HTTPS & Server-Sent Events (SSE) client.
 * Every request goes straight to the user's configured PC over LAN, Tailscale,
 * or USB (`adb reverse`), encrypted, only to the PC whose certificate was
 * pinned at pairing (PinnedTls), and authenticated with the Bearer pairing token.
 */
class VibeClient {
    private val json = VibeJson

    /** The clients for one pairing. Another certificate gets new ones. */
    private class Clients(val fingerprint: String) {
        val http: OkHttpClient = OkHttpClient.Builder()
            .pinnedTo(fingerprint)
            .connectTimeout(6, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .writeTimeout(6, TimeUnit.SECONDS)
            .retryOnConnectionFailure(true)
            .build()

        // SSE stream keeps socket open indefinitely (PC sends keepalive every 25s)
        val stream: OkHttpClient = OkHttpClient.Builder()
            .pinnedTo(fingerprint)
            .connectTimeout(8, TimeUnit.SECONDS)
            .readTimeout(45, TimeUnit.SECONDS)
            .retryOnConnectionFailure(true)
            .build()
    }

    private var clients: Clients? = null

    @Synchronized
    private fun clientsFor(cfg: ConnectionConfig): Clients = clients?.takeIf { it.fingerprint == cfg.certFingerprint }
        ?: Clients(cfg.certFingerprint).also { clients = it }

    /** TLS failures in words that say what to do about them. */
    private fun Call.executeSecurely(): Response = try {
        execute()
    } catch (e: SSLException) {
        if (generateSequence<Throwable>(e) { it.cause }.take(8).any { it is CertificateException }) {
            throw UntrustedPcException(e)
        }
        throw IOException(NO_TLS_MESSAGE, e)
    }

    private fun buildRequest(cfg: ConnectionConfig, path: String, accept: String = "application/json"): Request = Request.Builder()
        .url("${cfg.baseUrl}$path")
        .header("Authorization", "Bearer ${cfg.token.trim()}")
        .header("Accept", accept)
        .build()

    suspend fun ping(cfg: ConnectionConfig): Result<PingResponse> = withContext(Dispatchers.IO) {
        if (!cfg.isConfigured) return@withContext Result.failure(IllegalStateException("PC not configured"))
        runCatching {
            clientsFor(cfg).http.newCall(buildRequest(cfg, "/api/mobile/ping")).executeSecurely().use { resp ->
                checkHttpSuccess(resp.code, resp.message)
                val body = resp.body?.string() ?: throw IOException("Empty response")
                json.decodeFromString<PingResponse>(body)
            }
        }
    }

    suspend fun fetchFeed(cfg: ConnectionConfig): Result<NotchFeed> = withContext(Dispatchers.IO) {
        if (!cfg.isConfigured) return@withContext Result.failure(IllegalStateException("PC not configured"))
        runCatching {
            clientsFor(cfg).http.newCall(buildRequest(cfg, "/api/mobile/feed")).executeSecurely().use { resp ->
                checkHttpSuccess(resp.code, resp.message)
                val body = resp.body?.string() ?: throw IOException("Empty response")
                json.decodeFromString<NotchFeed>(body)
            }
        }
    }

    suspend fun fetchDashboard(cfg: ConnectionConfig, range: String): Result<MobileDashboard> = withContext(Dispatchers.IO) {
        if (!cfg.isConfigured) return@withContext Result.failure(IllegalStateException("PC not configured"))
        runCatching {
            val cleanRange = if (range in setOf("7d", "30d", "90d", "1y", "all")) range else "30d"
            clientsFor(cfg).http.newCall(buildRequest(cfg, "/api/mobile/dashboard?range=$cleanRange")).executeSecurely().use { resp ->
                checkHttpSuccess(resp.code, resp.message)
                val body = resp.body?.string() ?: throw IOException("Empty response")
                json.decodeFromString<MobileDashboard>(body)
            }
        }
    }

    /**
     * Connects to `/api/mobile/stream` (SSE) and invokes [onFeed] whenever the
     * PC pushes an updated NotchFeed. Returns when the stream closes or errors.
     */
    suspend fun streamFeed(
        cfg: ConnectionConfig,
        onConnected: () -> Unit,
        onFeed: (NotchFeed) -> Unit,
    ) = withContext(Dispatchers.IO) {
        if (!cfg.isConfigured) throw IllegalStateException("PC not configured")
        val call = clientsFor(cfg).stream.newCall(buildRequest(cfg, "/api/mobile/stream", accept = "text/event-stream"))
        try {
            call.executeSecurely().use { resp ->
                checkHttpSuccess(resp.code, resp.message)
                onConnected()
                val source = resp.body?.source() ?: throw IOException("No stream body")
                val dataBuf = StringBuilder()
                while (isActive && !source.exhausted()) {
                    val line = source.readUtf8Line() ?: break
                    when {
                        // keepalive comment
                        line.startsWith(":") -> Unit

                        line.startsWith("data:") -> {
                            val payload = line.removePrefix("data:").trimStart()
                            if (dataBuf.isNotEmpty()) dataBuf.append('\n')
                            dataBuf.append(payload)
                        }

                        line.isEmpty() -> {
                            if (dataBuf.isNotEmpty()) {
                                val raw = dataBuf.toString()
                                dataBuf.setLength(0)
                                runCatching { json.decodeFromString<NotchFeed>(raw) }
                                    .onSuccess(onFeed)
                            }
                        }
                    }
                }
            }
        } finally {
            call.cancel()
        }
    }

    private fun checkHttpSuccess(code: Int, message: String) {
        when (code) {
            in 200..299 -> return
            401, 403 -> throw AuthException("Invalid pairing token (HTTP $code)")
            else -> throw IOException("PC returned HTTP $code $message")
        }
    }
}

class AuthException(message: String) : IOException(message)

/** Something else answered at the PC's address. The token was not sent to it. */
class UntrustedPcException(cause: Throwable) :
    IOException(
        "This isn't the PC you paired with, so nothing was sent. If you reset it, run `vibe-rpc mobile pair` and pair again.",
        cause,
    )

private const val NO_TLS_MESSAGE =
    "Couldn't set up an encrypted connection to the PC. If its vibe-rpc is older than this app, update it and pair again."
