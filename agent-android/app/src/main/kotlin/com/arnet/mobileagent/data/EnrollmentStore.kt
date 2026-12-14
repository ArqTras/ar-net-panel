package com.arnet.mobileagent.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.longPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.arnet.mobileagent.api.MdmApiClient
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

private val Context.dataStore: DataStore<Preferences> by preferencesDataStore(name = "enrollment")

/**
 * mTLS configuration stored alongside enrollment data.
 */
@Serializable
data class MdmTlsConfig(
    // Custom CA certificate (PEM format) - like ServerCaFile in Windows agent
    val caCertPem: String? = null,
    // SPKI pins (SHA-256 of SubjectPublicKeyInfo, lowercase hex) - like ServerPins in Windows agent
    val spkiPins: List<String> = emptyList(),
    // Client certificate alias in Android KeyStore
    val clientCertAlias: String? = null,
    // Whether to use system trust store as fallback (default: false for strict mode)
    val useSystemTrustStore: Boolean = false,
)

data class EnrollmentState(
    val serverBaseUrl: String = "",
    val deviceId: String = "",
    val tenantId: String = "",
    val deviceRowId: String = "",
    val enrolled: Boolean = false,
    val heartbeatRunning: Boolean = false,
    val lastHeartbeatAt: Long = 0L,
    val lastHeartbeatError: String = "",
    val lastPendingCount: Int = 0,
    val tlsConfig: MdmTlsConfig = MdmTlsConfig(),
)

class EnrollmentStore(private val context: Context) {
    private val json = Json { ignoreUnknownKeys = true }

    val state: Flow<EnrollmentState> = context.dataStore.data.map { prefs ->
        val tlsJson = prefs[Keys.TLS_CONFIG].orEmpty()
        val tlsConfig = if (tlsJson.isNotBlank()) {
            try {
                json.decodeFromString<MdmTlsConfig>(tlsJson)
            } catch (e: Exception) {
                MdmTlsConfig()
            }
        } else {
            MdmTlsConfig()
        }

        EnrollmentState(
            serverBaseUrl = prefs[Keys.SERVER_URL].orEmpty(),
            deviceId = prefs[Keys.DEVICE_ID].orEmpty(),
            tenantId = prefs[Keys.TENANT_ID].orEmpty(),
            deviceRowId = prefs[Keys.DEVICE_ROW_ID].orEmpty(),
            enrolled = prefs[Keys.ENROLLED] ?: false,
            heartbeatRunning = prefs[Keys.HEARTBEAT_RUNNING] ?: false,
            lastHeartbeatAt = prefs[Keys.LAST_HEARTBEAT_AT] ?: 0L,
            lastHeartbeatError = prefs[Keys.LAST_HEARTBEAT_ERROR].orEmpty(),
            lastPendingCount = prefs[Keys.LAST_PENDING_COUNT] ?: 0,
            tlsConfig = tlsConfig,
        )
    }

    suspend fun setServerUrl(url: String) {
        context.dataStore.edit { it[Keys.SERVER_URL] = url.trim() }
    }

    suspend fun saveEnrollment(
        serverUrl: String,
        deviceId: String,
        tenantId: String,
        deviceRowId: String,
        tlsConfig: MdmTlsConfig = MdmTlsConfig()
    ) {
        context.dataStore.edit {
            it[Keys.SERVER_URL] = serverUrl.trim()
            it[Keys.DEVICE_ID] = deviceId
            it[Keys.TENANT_ID] = tenantId
            it[Keys.DEVICE_ROW_ID] = deviceRowId
            it[Keys.ENROLLED] = true
            it[Keys.LAST_HEARTBEAT_ERROR] = ""
            it[Keys.TLS_CONFIG] = json.encodeToString(tlsConfig)
        }
    }

    suspend fun setTlsConfig(tlsConfig: MdmTlsConfig) {
        context.dataStore.edit { it[Keys.TLS_CONFIG] = json.encodeToString(tlsConfig) }
    }

    suspend fun updateCaCert(caCertPem: String) {
        context.dataStore.edit {
            val current = json.decodeFromString<MdmTlsConfig>(
                it[Keys.TLS_CONFIG].orEmpty()
            )
            it[Keys.TLS_CONFIG] = json.encodeToString(current.copy(caCertPem = caCertPem))
        }
    }

    suspend fun updateSpkiPins(spkiPins: List<String>) {
        context.dataStore.edit {
            val current = json.decodeFromString<MdmTlsConfig>(
                it[Keys.TLS_CONFIG].orEmpty()
            )
            it[Keys.TLS_CONFIG] = json.encodeToString(current.copy(spkiPins = spkiPins))
        }
    }

    suspend fun setClientCertAlias(alias: String) {
        context.dataStore.edit {
            val current = json.decodeFromString<MdmTlsConfig>(
                it[Keys.TLS_CONFIG].orEmpty()
            )
            it[Keys.TLS_CONFIG] = json.encodeToString(current.copy(clientCertAlias = alias))
        }
    }

    suspend fun setHeartbeatRunning(running: Boolean) {
        context.dataStore.edit { it[Keys.HEARTBEAT_RUNNING] = running }
    }

    suspend fun recordHeartbeat(success: Boolean, pendingCount: Int, error: String = "") {
        context.dataStore.edit {
            if (success) {
                it[Keys.LAST_HEARTBEAT_AT] = System.currentTimeMillis()
                it[Keys.LAST_PENDING_COUNT] = pendingCount
                it[Keys.LAST_HEARTBEAT_ERROR] = ""
            } else {
                it[Keys.LAST_HEARTBEAT_ERROR] = error
            }
        }
    }

    suspend fun clearEnrollment() {
        context.dataStore.edit { it.clear() }
    }

    suspend fun ensureDeviceId(generator: () -> String): String {
        val prefs = context.dataStore.data.first()
        val existing = prefs[Keys.DEVICE_ID].orEmpty()
        if (existing.isNotBlank()) {
            return existing
        }
        val newId = generator()
        context.dataStore.edit { it[Keys.DEVICE_ID] = newId }
        return newId
    }

    /**
     * Builds an mTLS-enabled OkHttpClient using the stored TLS config.
     */
    fun buildMdmApiClient(): okhttp3.OkHttpClient {
        val state = this.state.first()
        return MdmApiClient.buildClient(context, state.tlsConfig)
    }

    private object Keys {
        val SERVER_URL = stringPreferencesKey("server_url")
        val DEVICE_ID = stringPreferencesKey("device_id")
        val TENANT_ID = stringPreferencesKey("tenant_id")
        val DEVICE_ROW_ID = stringPreferencesKey("device_row_id")
        val ENROLLED = booleanPreferencesKey("enrolled")
        val HEARTBEAT_RUNNING = booleanPreferencesKey("heartbeat_running")
        val LAST_HEARTBEAT_AT = longPreferencesKey("last_heartbeat_at")
        val LAST_HEARTBEAT_ERROR = stringPreferencesKey("last_heartbeat_error")
        val LAST_PENDING_COUNT = intPreferencesKey("last_pending_count")
        val TLS_CONFIG = stringPreferencesKey("tls_config")
    }
}