package dev.viberpc.android.network

import okhttp3.ConnectionSpec
import okhttp3.OkHttpClient
import java.security.MessageDigest
import java.security.cert.Certificate
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.SSLContext
import javax.net.ssl.X509TrustManager

/** The server's certificate isn't the one this phone paired with. */
class PinMismatchException : CertificateException("The certificate doesn't match the pairing")

/**
 * Trusts exactly one certificate: the self-signed one whose SHA-256
 * fingerprint came with the pairing link (internal/mobiletls on the PC). No
 * certificate authority, expiry date or host name is involved. The TLS
 * handshake itself proves that the server holds that certificate's key, and it
 * finishes before the bearer token is sent.
 */
//noinspection CustomX509TrustManager
class PinnedTrustManager(private val fingerprint: String) : X509TrustManager {
    override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) {
        if (!matches(chain?.firstOrNull())) throw PinMismatchException()
    }

    /** The app is never a TLS server. */
    override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?): Unit =
        throw CertificateException("Client certificates aren't used")

    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()

    fun matches(cert: Certificate?): Boolean = fingerprint.isNotEmpty() && cert != null && sha256Hex(cert.encoded) == fingerprint
}

/**
 * Only HTTPS, only to the PC with [fingerprint]. Each fingerprint needs its own
 * SSLContext: a resumed TLS session skips the trust manager, so sessions must
 * not be shared between pairings.
 */
fun OkHttpClient.Builder.pinnedTo(fingerprint: String): OkHttpClient.Builder {
    val trust = PinnedTrustManager(fingerprint)
    val tls = SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), null) }
    return sslSocketFactory(tls.socketFactory, trust)
        // The PC's address changes and isn't in the certificate, so check the
        // pin here instead of the name. This also covers resumed sessions.
        .hostnameVerifier(HostnameVerifier { _, session -> trust.matches(session.peerCertificates.firstOrNull()) })
        // Leaves out ConnectionSpec.CLEARTEXT: an http:// URL fails.
        .connectionSpecs(listOf(ConnectionSpec.MODERN_TLS))
        .followRedirects(false)
        .followSslRedirects(false)
}

private fun sha256Hex(bytes: ByteArray): String =
    MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
