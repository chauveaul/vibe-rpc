package dev.viberpc.android.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PairingLinkTest {
    private val fp = "0123456789abcdef".repeat(4)

    // TestMobilePairingURI in internal/server/mobile_test.go checks that the
    // PC prints exactly this link. Change both.
    private val link = "viberpc://pair?auth=abc123&fp=$fp&host=192.168.1.42&name=My+Mac&port=47476&v=2"

    @Test
    fun readsWhatThePcPrints() {
        val want = PairingLink.Valid("192.168.1.42", 47476, "abc123", fp, "My Mac")
        assertEquals(want, PairingLink.parse(link))
        assertEquals("copied with a line break", want, PairingLink.parse("  " + link.replace("&host", "\n&host") + "\n"))
    }

    @Test
    fun refusesLinksWithoutEncryption() {
        assertEquals(
            PairingLink.Unencrypted,
            PairingLink.parse("viberpc://pair?host=192.168.1.42&name=My+Mac&port=47476&token=abc123"),
        )
        // An unusable fingerprint must not turn into a pairing without one.
        for (bad in listOf("", "abc", "z".repeat(64), fp + "00")) {
            assertEquals(PairingLink.Invalid, PairingLink.parse(link.replace(fp, bad)))
        }
    }

    @Test
    fun refusesAnythingElse() {
        val bad = listOf(
            "",
            "hello",
            "https://pair?host=a&auth=b&fp=$fp&port=1",
            "viberpc://other?host=a&auth=b&fp=$fp&port=1",
            link.replace("auth=abc123", "auth="),
            link.replace("host=192.168.1.42", "host="),
            link.replace("47476", "99999"),
            link.replace("My+Mac", "%zz"),
        )
        for (raw in bad) assertEquals(raw, PairingLink.Invalid, PairingLink.parse(raw))
    }

    @Test
    fun acceptsFingerprintsAsOtherToolsPrintThem() {
        assertEquals(fp, normalizeFingerprint(" " + fp.uppercase().chunked(2).joinToString(":") + "\n"))
        assertNull(normalizeFingerprint(fp.dropLast(1)))
    }

    @Test
    fun aPairingFromBeforeEncryptionHasToBeRedone() {
        // The config as versions before TLS stored it.
        val old = VibeJson.decodeFromString<ConnectionConfig>("""{"host":"192.168.1.42","port":47476,"token":"abc123"}""")
        assertFalse(old.isConfigured)
        assertTrue(old.needsNewPairing)

        val new = old.copy(certFingerprint = fp)
        assertTrue(new.isConfigured)
        assertFalse(new.needsNewPairing)
        assertEquals("https://192.168.1.42:47476", new.baseUrl)
        assertEquals("https://192.168.1.42:47476", new.copy(host = "http://192.168.1.42/").baseUrl)

        val empty = ConnectionConfig()
        assertFalse(empty.isConfigured || empty.needsNewPairing)
    }
}
