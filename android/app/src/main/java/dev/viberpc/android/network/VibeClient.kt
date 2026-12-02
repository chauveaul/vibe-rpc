package dev.viberpc.android.network

import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.MobileDashboard
import dev.viberpc.android.model.NotchFeed
import dev.viberpc.android.model.PingResponse
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.IOException
import java.util.concurrent.TimeUnit

/**
 * Direct PC-to-Android HTTP & Server-Sent Events (SSE) client.
 * Every request goes straight to the user's configured PC over LAN, Tailscale,
 * or USB (`adb reverse`), authenticated with the Bearer pairing token.
 */
class VibeClient {
    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    private val httpClient = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(10, TimeUnit.SECONDS)
        .writeTimeout(6, TimeUnit.SECONDS)
        .retryOnConnectionFailure(true)
        .build()

    // SSE stream keeps socket open indefinitely (PC sends keepalive every 25s)
    private val streamClient = OkHttpClient.Builder()
        .connectTimeout(8, TimeUnit.SECONDS)
        .readTimeout(45, TimeUnit.SECONDS)
        .retryOnConnectionFailure(true)
        .build()

    private fun buildRequest(cfg: ConnectionConfig, path: String, accept: String = "application/json"): Request {
        return Request.Builder()
            .url("${cfg.baseUrl}$path")
            .header("Authorization", "Bearer ${cfg.token.trim()}")
            .header("Accept", accept)
            .build()
    }

    suspend fun ping(cfg: ConnectionConfig): Result<PingResponse> = withContext(Dispatchers.IO) {
        if (!cfg.isConfigured) return@withContext Result.failure(IllegalStateException("PC not configured"))
        runCatching {
            httpClient.newCall(buildRequest(cfg, "/api/mobile/ping")).execute().use { resp ->
                checkHttpSuccess(resp.code, resp.message)
                val body = resp.body?.string() ?: throw IOException("Empty response")
                json.decodeFromString<PingResponse>(body)
            }
        }
    }

    suspend fun fetchFeed(cfg: ConnectionConfig): Result<NotchFeed> = withContext(Dispatchers.IO) {
        if (!cfg.isConfigured) return@withContext Result.failure(IllegalStateException("PC not configured"))
        runCatching {
            httpClient.newCall(buildRequest(cfg, "/api/mobile/feed")).execute().use { resp ->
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
            httpClient.newCall(buildRequest(cfg, "/api/mobile/dashboard?range=$cleanRange")).execute().use { resp ->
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
        val call = streamClient.newCall(buildRequest(cfg, "/api/mobile/stream", accept = "text/event-stream"))
        try {
            call.execute().use { resp ->
                checkHttpSuccess(resp.code, resp.message)
                onConnected()
                val source = resp.body?.source() ?: throw IOException("No stream body")
                val dataBuf = StringBuilder()
                while (isActive && !source.exhausted()) {
                    val line = source.readUtf8Line() ?: break
                    when {
                        line.startsWith(":") -> Unit // keepalive comment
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
