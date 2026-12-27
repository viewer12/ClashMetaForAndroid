package com.github.kr328.clash.agent.runtime

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class CoreProtocolSupportTest {
    @Test
    fun matchesExactUpgradedCoreNotTheAppLabel() {
        assertEquals(CoreProtocolSupport.Snell(6, false), CoreProtocolSupport.snell("local_0455d0d_261127"))
        assertEquals(CoreProtocolSupport.Snell(6, false), CoreProtocolSupport.snell("release_branch_0455d0d_261127"))
        assertEquals(CoreProtocolSupport.Snell(5), CoreProtocolSupport.snell("Alpha_e26714a_260809"))
    }

    @Test
    fun makesNoSupportClaimForUnknownCore() {
        assertNull(CoreProtocolSupport.snell("Alpha_abcdef0_261127"))
        assertNull(CoreProtocolSupport.snell("2.11.32-ai.4"))
        assertNull(CoreProtocolSupport.snell("invalid_0455d0d"))
    }
}
