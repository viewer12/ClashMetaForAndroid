package com.github.kr328.clash.agent.runtime

/** Protocol capabilities verified against the exact core revision returned by JNI, not the APK label. */
object CoreProtocolSupport {
    data class Snell(val maxVersion: Int, val v6UserKey: Boolean? = null)

    private val coreRevisionSuffix = Regex("_([0-9a-f]{7}|[0-9a-f]{40})_[0-9]{6}$")

    fun snell(coreVersion: String): Snell? =
        when (coreRevisionSuffix.find(coreVersion.trim())?.groupValues?.get(1)?.take(7)) {
            "0455d0d" -> Snell(maxVersion = 6, v6UserKey = false) // Mihomo v1.19.34
            "e26714a" -> Snell(maxVersion = 5) // Previous fork pin
            else -> null
        }
}
