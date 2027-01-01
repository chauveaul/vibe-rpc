package dev.viberpc.android.network

import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.NotchFeed
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.security.KeyStore
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import javax.net.ServerSocketFactory
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import kotlin.concurrent.thread

/** VibeClient against real sockets: who it talks to, and what they get to see. */
class VibeClientTlsTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private val servers = mutableListOf<Server>()
    private val client = VibeClient()

    @After
    fun stop() = servers.forEach { it.socket.close() }

    @Test
    fun talksToThePairedPc() = runBlocking {
        val pc = Identity("pc")
        val server = serve(pc.serverSockets)
        val cfg = server.config(pc.fingerprint)

        assertEquals("pc", client.ping(cfg).getOrThrow().host)
        val feeds = mutableListOf<NotchFeed>()
        client.streamFeed(cfg, onConnected = {}, onFeed = { feeds += it })
        assertEquals(listOf("working"), feeds.map { it.status })
        assertTrue(server.received.all { "Authorization: Bearer $TOKEN" in it })
    }

    @Test
    fun refusesAnotherCertificateWithoutSendingTheToken() = runBlocking {
        val pc = Identity("pc")
        val impostor = serve(Identity("impostor").serverSockets)
        val cfg = impostor.config(pc.fingerprint)

        val calls = listOf(client.ping(cfg), client.fetchFeed(cfg), client.fetchDashboard(cfg, "30d"))
        for (result in calls) {
            assertTrue("$result", result.exceptionOrNull() is UntrustedPcException)
        }
        try {
            client.streamFeed(cfg, onConnected = { fail("connected to an impostor") }, onFeed = {})
            fail("streamed from an impostor")
        } catch (_: UntrustedPcException) {
        }
        assertEquals("the impostor got a request", emptyList<String>(), impostor.received)
    }

    /** A PC that was trusted a moment ago is refused once the pairing changes. */
    @Test
    fun aNewPairingDropsTheOldPin() = runBlocking {
        val pc = Identity("pc")
        val server = serve(pc.serverSockets)
        client.ping(server.config(pc.fingerprint)).getOrThrow()

        val result = client.ping(server.config(Identity("other").fingerprint))
        assertTrue("$result", result.exceptionOrNull() is UntrustedPcException)
        assertEquals(1, server.received.size)
    }

    /** No fallback: an older vibe-rpc, or anyone, answering in plain HTTP gets nothing readable. */
    @Test
    fun neverFallsBackToPlainHttp() = runBlocking {
        val server = serve(ServerSocketFactory.getDefault())
        val result = client.ping(server.config("ab".repeat(32)))
        assertTrue("$result", result.isFailure)
        assertTrue(server.received.none { TOKEN in it || "HTTP" in it })
    }

    @Test
    fun doesNotConnectWithoutAFingerprint() = runBlocking {
        val server = serve(Identity("pc").serverSockets)
        assertTrue(client.ping(server.config("")).isFailure)
        assertEquals(emptyList<String>(), server.received)
    }

    private fun serve(sockets: ServerSocketFactory) = Server(sockets).also { servers += it }

    /** Answers each request once and keeps what it could read of them. */
    private class Server(sockets: ServerSocketFactory) {
        val received = CopyOnWriteArrayList<String>()
        val socket: ServerSocket = sockets.createServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))

        init {
            thread(isDaemon = true) {
                while (!socket.isClosed) {
                    val conn = runCatching { socket.accept() }.getOrNull() ?: break
                    // A refused handshake fails here, before anything is received.
                    runCatching {
                        conn.use {
                            it.soTimeout = 2_000
                            val lines = it.getInputStream().bufferedReader(Charsets.ISO_8859_1).lineSequence()
                            val request = lines.takeWhile { line -> line.isNotEmpty() }.joinToString("\n")
                            received += request
                            val body = if ("/stream" in request) {
                                "event: feed\ndata: {\"status\":\"working\"}\n\n"
                            } else {
                                "{\"ok\":true,\"host\":\"pc\"}"
                            }
                            it.getOutputStream().write("HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n$body".toByteArray())
                        }
                    }
                }
            }
        }

        fun config(fingerprint: String) =
            ConnectionConfig(host = "127.0.0.1", port = socket.localPort, token = TOKEN, certFingerprint = fingerprint)
    }

    /** A self-signed P-256 certificate like internal/mobiletls makes, from the JDK's keytool. */
    private inner class Identity(name: String) {
        private val store = KeyStore.getInstance("PKCS12").apply {
            val file = File(tmp.newFolder(name + System.nanoTime()), "id.p12")
            val keytool = ProcessBuilder(
                File(System.getProperty("java.home"), "bin/keytool").path,
                "-genkeypair", "-keystore", file.path, "-storetype", "PKCS12", "-storepass", PASSWORD,
                "-alias", "id", "-keyalg", "EC", "-groupname", "secp256r1", "-dname", "CN=$name", "-validity", "2",
            ).redirectErrorStream(true).redirectOutput(File(file.path + ".log")).start()
            check(keytool.waitFor(30, TimeUnit.SECONDS) && keytool.exitValue() == 0) { File(file.path + ".log").readText() }
            file.inputStream().use { load(it, PASSWORD.toCharArray()) }
        }

        val fingerprint: String = MessageDigest.getInstance("SHA-256")
            .digest(store.getCertificate("id").encoded)
            .joinToString("") { "%02x".format(it) }

        val serverSockets: ServerSocketFactory
            get() {
                val keys = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
                keys.init(store, PASSWORD.toCharArray())
                return SSLContext.getInstance("TLS").apply { init(keys.keyManagers, null, null) }.serverSocketFactory
            }
    }

    private companion object {
        const val TOKEN = "secret-pairing-token"
        const val PASSWORD = "changeit"
    }
}
