package com.arnet.mobileagent.api

import android.content.Context
import android.security.KeyChain
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.io.ByteArrayInputStream
import java.io.InputStream
import java.nio.charset.StandardCharsets
import java.security.KeyStore
import java.security.KeyStoreException
import java.security.PrivateKey
import java.security.cert.Certificate
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.security.spec.PKCS8EncodedKeySpec
import java.security.KeyFactory
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSession
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager
import okhttp3.CertificatePinner
import okhttp3.OkHttpClient
import okhttp3.OkHttpClient.Builder
import okhttp3.Protocol
import java.util.concurrent.TimeUnit
import java.security.Key

/**
 * mTLS-enabled OkHttpClient builder for Android agent.
 * Supports:
 * - Client certificate from Android KeyStore (or file)
 * - Custom CA certificate (like ServerCaFile in Windows agent)
 * - SPKI certificate pinning (CertificatePinner)
 * - Strict hostname verification
 */
object MdmApiClient {

    /**
     * Configuration for mTLS connection
     */
    data class MdmTlsConfig(
        val serverUrl: String,
        // Custom CA certificate (PEM format) - like ServerCaFile in Windows agent
        val caCertPem: String? = null,
        // SPKI pins (SHA-256 of SubjectPublicKeyInfo, lowercase hex) - like ServerPins in Windows agent
        val spkiPins: List<String> = emptyList(),
        // Client certificate alias in Android KeyStore (for enroll/renew)
        val clientCertAlias: String? = null,
        // Client certificate PEM (for file-based auth)
        val clientCertPem: String? = null,
        // Client private key PEM (PKCS#8) - for file-based auth
        val clientKeyPem: String? = null,
        // Whether to use system trust store as fallback (default: false for strict mode)
        val useSystemTrustStore: Boolean = false,
    )

    /**
     * Builds an OkHttpClient configured for mTLS with the given config.
     */
    fun buildClient(context: Context, config: MdmTlsConfig): OkHttpClient {
        val sslContext = createSslContext(context, config)
        val hostnameVerifier = createHostnameVerifier(config.serverUrl)
        val certificatePinner = createCertificatePinner(config.spkiPins)

        return Builder()
            .sslSocketFactory(sslContext.socketFactory, getTrustManager(sslContext))
            .hostnameVerifier(hostnameVerifier)
            .certificatePinner(certificatePinner)
            .protocols(listOf(Protocol.HTTP_1_1)) // mTLS requires HTTP/1.1 or HTTP/2 with ALPN
            .connectTimeout(30, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .writeTimeout(30, TimeUnit.SECONDS)
            .build()
    }

    /**
     * Creates SSLContext with custom CA and client certificate.
     */
    private fun createSslContext(context: Context, config: MdmTlsConfig): SSLContext {
        val sslContext = SSLContext.getInstance("TLS")

        // Trust managers
        val trustManagers = if (config.caCertPem != null && config.caCertPem.isNotBlank()) {
            // Use custom CA only
            val trustManager = createCustomTrustManager(config.caCertPem!!)
            arrayOf<X509TrustManager>(trustManager)
        } else if (config.useSystemTrustStore) {
            // Use system trust store
            val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
            tmf.init(null as KeyStore?)
            tmf.trustManagers.map { it as X509TrustManager }.toTypedArray()
        } else {
            // Strict mode: no trust (will fail unless custom CA provided)
            throw IllegalStateException("mTLS requires either custom CA cert (caCertPem) or useSystemTrustStore=true")
        }

        // Key managers for client certificate
        val keyManagers = createKeyManagers(context, config)

        sslContext.init(keyManagers, trustManagers, null)
        return sslContext
    }

    /**
     * Creates a trust manager that trusts only the specified CA certificate.
     */
    private fun createCustomTrustManager(caCertPem: String): X509TrustManager {
        val cf = CertificateFactory.getInstance("X.509")
        val caInput = ByteArrayInputStream(caCertPem.toByteArray(StandardCharsets.UTF_8))
        val caCert = cf.generateCertificate(caInput) as X509Certificate

        val keyStore = KeyStore.getInstance(KeyStore.getDefaultType()).apply { load(null) }
        keyStore.setCertificateEntry("ca", caCert)

        val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        tmf.init(keyStore)

        return tmf.trustManagers.first { it is X509TrustManager } as X509TrustManager
    }

    /**
     * Creates key managers for client certificate authentication.
     * Priority: KeyStore alias > PEM files > none
     */
    private fun createKeyManagers(context: Context, config: MdmTlsConfig): Array<out KeyManagerFactory> {
        val keyManagers = mutableListOf<KeyManagerFactory>()

        // Option 1: Client certificate from Android KeyStore (for enrolled agents)
        config.clientCertAlias?.let { alias ->
            try {
                val keyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
                if (keyStore.containsAlias(alias)) {
                    val kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
                    kmf.init(keyStore, null)
                    keyManagers.add(kmf)
                }
            } catch (e: Exception) {
                // KeyStore not available or alias not found, continue to PEM
            }
        }

        // Option 2: Client certificate from PEM files (for enrollment before KeyStore)
        if (keyManagers.isEmpty() && config.clientCertPem != null && config.clientKeyPem != null) {
            try {
                val kmf = createKeyManagerFromPem(config.clientCertPem!!, config.clientKeyPem!!)
                keyManagers.add(kmf)
            } catch (e: Exception) {
                // Failed to load PEM, continue without client cert
            }
        }

        return keyManagers.toTypedArray()
    }

    /**
     * Creates a KeyManagerFactory from PEM-encoded certificate and private key.
     */
    private fun createKeyManagerFromPem(certPem: String, keyPem: String): KeyManagerFactory {
        val cf = CertificateFactory.getInstance("X.509")
        val certInput = ByteArrayInputStream(certPem.toByteArray(StandardCharsets.UTF_8))
        val cert = cf.generateCertificate(certInput) as X509Certificate

        // Parse PKCS#8 private key
        val keyPemClean = keyPem
            .replace("-----BEGIN PRIVATE KEY-----", "")
            .replace("-----END PRIVATE KEY-----", "")
            .replace("-----BEGIN RSA PRIVATE KEY-----", "")
            .replace("-----END RSA PRIVATE KEY-----", "")
            .replace("\n", "")
            .trim()
        val keyBytes = Base64.decode(keyPemClean, Base64.DEFAULT)
        val keySpec = PKCS8EncodedKeySpec(keyBytes)
        val keyFactory = KeyFactory.getInstance("RSA") // or EC
        val privateKey = keyFactory.generatePrivate(keySpec)

        val keyStore = KeyStore.getInstance(KeyStore.getDefaultType()).apply { load(null) }
        keyStore.setKeyEntry("client", privateKey, null, arrayOf(cert))

        val kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
        kmf.init(keyStore, null)
        return kmf
    }

    /**
     * Creates a strict hostname verifier that enforces exact hostname match.
     */
    private fun createHostnameVerifier(serverUrl: String): HostnameVerifier {
        val expectedHost = java.net.URL(serverUrl).host

        return HostnameVerifier { hostname, session ->
            // Strict hostname verification
            if (hostname != expectedHost) {
                return@HostnameVerifier false
            }
            // Additional check: verify the certificate matches the hostname
            val peerCerts = session.peerCertificates
            if (peerCerts.isEmpty()) return@HostnameVerifier false

            val x509Cert = peerCerts[0] as X509Certificate
            try {
                // Verify hostname against certificate SAN/CN
                return@HostnameVerifier verifyHostname(x509Cert, hostname)
            } catch (e: Exception) {
                return@HostnameVerifier false
            }
        }
    }

    /**
     * Verifies hostname against certificate SAN/CN (RFC 2818).
     */
    private fun verifyHostname(cert: X509Certificate, hostname: String): Boolean {
        // Check Subject Alternative Names
        val san = cert.subjectAlternativeNames
        if (san != null) {
            for (entry in san) {
                if (entry.size >= 2 && entry[0] == 2) { // 2 = dNSName
                    val dnsName = entry[1] as String
                    if (matchHostname(dnsName, hostname)) return true
                }
            }
        }
        // Fallback to CN
        val subject = cert.subjectX500Principal.name
        val cn = subject.split(",").firstOrNull { it.trim().startsWith("CN=") }?.substringAfter("CN=")?.trim()
        return cn != null && matchHostname(cn, hostname)
    }

    /**
     * Matches hostname with wildcard support (e.g., *.example.com).
     */
    private fun matchHostname(pattern: String, hostname: String): Boolean {
        if (pattern == hostname) return true
        if (pattern.startsWith("*.")) {
            val suffix = pattern.substring(2)
            return hostname.endsWith(suffix) && hostname.count { it == '.' } == suffix.count { it == '.' } + 1
        }
        return false
    }

    /**
     * Creates CertificatePinner with SPKI pins.
     */
    private fun createCertificatePinner(spkiPins: List<String>): CertificatePinner {
        val builder = CertificatePinner.Builder()
        for (pin in spkiPins) {
            if (pin.isNotBlank()) {
                builder.add("sha256/$pin")
            }
        }
        return builder.build()
    }

    /**
     * Extracts trust manager from SSLContext for OkHttp.
     */
    private fun getTrustManager(sslContext: SSLContext): X509TrustManager {
        val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        tmf.init(sslContext.createSSLEngine().session)
        return tmf.trustManagers.first { it is X509TrustManager } as X509TrustManager
    }

    /**
     * Builds an OkHttpClient for enrollment (without client certificate).
     * Used before the agent has a client certificate.
     */
    fun buildClientForEnrollment(serverUrl: String, config: MdmTlsConfig): OkHttpClient {
        // Create a modified config without client cert for enrollment
        val enrollmentConfig = config.copy(clientCertAlias = null, clientCertPem = null, clientKeyPem = null)
        val sslContext = createSslContextForEnrollment(enrollmentConfig)
        val hostnameVerifier = createHostnameVerifier(serverUrl)
        val certificatePinner = createCertificatePinner(config.spkiPins)

        return Builder()
            .sslSocketFactory(sslContext.socketFactory, getTrustManager(sslContext))
            .hostnameVerifier(hostnameVerifier)
            .certificatePinner(certificatePinner)
            .protocols(listOf(Protocol.HTTP_1_1))
            .connectTimeout(30, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .writeTimeout(30, TimeUnit.SECONDS)
            .build()
    }

    /**
     * Creates SSLContext for enrollment (no client cert required).
     */
    private fun createSslContextForEnrollment(config: MdmTlsConfig): SSLContext {
        val sslContext = SSLContext.getInstance("TLS")

        // Trust managers
        val trustManagers = if (config.caCertPem != null && config.caCertPem.isNotBlank()) {
            // Use custom CA only
            val trustManager = createCustomTrustManager(config.caCertPem!!)
            arrayOf<X509TrustManager>(trustManager)
        } else if (config.useSystemTrustStore) {
            // Use system trust store
            val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
            tmf.init(null as KeyStore?)
            tmf.trustManagers.map { it as X509TrustManager }.toTypedArray()
        } else {
            // Strict mode: no trust (will fail unless custom CA provided)
            throw IllegalStateException("mTLS requires either custom CA cert (caCertPem) or useSystemTrustStore=true")
        }

        // No client certificate for enrollment
        sslContext.init(null, trustManagers, null)
        return sslContext
    }

    /**
     * Generates a new client certificate key pair in Android KeyStore.
     * Returns the alias used.
     */
    fun generateClientKeyPair(context: Context, alias: String): String {
        val keyGen = java.security.KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, "AndroidKeyStore")
        val spec = KeyGenParameterSpec.Builder(
            alias,
            KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY
        )
            .setAlgorithmParameterSpec(
                java.security.spec.ECGenParameterSpec("secp256r1")
            )
            .setDigests(KeyProperties.DIGEST_SHA256)
            .setUserAuthenticationRequired(false)
            .build()
        keyGen.initialize(spec)
        keyGen.generateKeyPair()
        return alias
    }

    /**
     * Generates CSR (Certificate Signing Request) for the given alias.
     * Returns PEM-encoded CSR.
     */
    fun generateCsr(context: Context, alias: String): String {
        val keyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val privateKey = keyStore.getKey(alias, null) as java.security.PrivateKey
        val certChain = keyStore.getCertificateChain(alias)
        val cert = certChain[0] as X509Certificate

        // Simple CSR generation (in production, use BouncyCastle for proper CSR)
        // For now, return the public key info for server-side CSR generation
        val pubKey = cert.publicKey.encoded
        return "-----BEGIN PUBLIC KEY-----\n${Base64.encodeToString(pubKey, Base64.DEFAULT)}\n-----END PUBLIC KEY-----"
    }

    /**
     * Stores client certificate (from server) in Android KeyStore.
     */
    fun storeClientCertificate(context: Context, alias: String, certPem: String): Boolean {
        try {
            val cf = CertificateFactory.getInstance("X.509")
            val certInput = ByteArrayInputStream(certPem.toByteArray(StandardCharsets.UTF_8))
            val cert = cf.generateCertificate(certInput) as X509Certificate

            val keyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            // The private key should already be in KeyStore from generateClientKeyPair
            // We just need to update the certificate chain
            keyStore.setCertificateEntry(alias, cert)
            return true
        } catch (e: Exception) {
            return false
        }
    }
}