package org.bitcoinmainnet.wallet

/**
 * Bounded structural parser for Bitcoin transaction serialization.
 *
 * This is not script/signature validation. Bitcoin Core remains authoritative,
 * but malformed/truncated/non-canonical byte streams are rejected before RPC.
 */
internal object BitcoinCoreTransactionFormat {
    fun requireWellFormed(raw: ByteArray) {
        val cursor = Cursor(raw)
        cursor.read(4) // nVersion
        var hasWitness = false
        if (cursor.remaining() >= 2 && cursor.peek() == 0) {
            cursor.read(1) // marker
            val flag = cursor.readByte()
            require(flag == 1) { "Unsupported Bitcoin transaction witness flag" }
            hasWitness = true
        }

        val inputCount = cursor.readCompactSize()
        require(inputCount in 1..MAX_ITEMS) { "Bitcoin transaction input count is invalid" }
        repeat(inputCount.toInt()) {
            cursor.read(36) // previous outpoint
            val scriptLength = cursor.readCompactSize()
            require(scriptLength <= MAX_SCRIPT_BYTES) { "Bitcoin input script is too large" }
            cursor.read(scriptLength.toInt())
            cursor.read(4) // nSequence
        }

        val outputCount = cursor.readCompactSize()
        require(outputCount in 1..MAX_ITEMS) { "Bitcoin transaction output count is invalid" }
        repeat(outputCount.toInt()) {
            cursor.read(8) // value
            val scriptLength = cursor.readCompactSize()
            require(scriptLength <= MAX_SCRIPT_BYTES) { "Bitcoin output script is too large" }
            cursor.read(scriptLength.toInt())
        }

        if (hasWitness) {
            var hasWitnessData = false
            repeat(inputCount.toInt()) {
                val itemCount = cursor.readCompactSize()
                require(itemCount <= MAX_ITEMS) { "Bitcoin witness item count is invalid" }
                if (itemCount > 0) hasWitnessData = true
                repeat(itemCount.toInt()) {
                    val itemLength = cursor.readCompactSize()
                    require(itemLength <= MAX_SCRIPT_BYTES) { "Bitcoin witness item is too large" }
                    cursor.read(itemLength.toInt())
                }
            }
            // BIP144 forbids the marker/flag serialization when every input
            // has an empty witness stack ("superfluous witness record").
            require(hasWitnessData) { "Bitcoin transaction has a superfluous witness record" }
        }

        cursor.read(4) // nLockTime
        require(cursor.remaining() == 0) { "Bitcoin transaction has trailing bytes" }
    }

    private class Cursor(private val bytes: ByteArray) {
        private var offset = 0
        fun remaining(): Int = bytes.size - offset
        fun peek(): Int {
            require(remaining() > 0) { "Bitcoin transaction is truncated" }
            return bytes[offset].toInt() and 0xff
        }
        fun readByte(): Int = read(1)[0].toInt() and 0xff
        fun read(count: Int): ByteArray {
            require(count >= 0 && count <= remaining()) { "Bitcoin transaction is truncated" }
            val result = bytes.copyOfRange(offset, offset + count)
            offset += count
            return result
        }
        fun readCompactSize(): Long {
            val first = readByte()
            return when (first) {
                in 0..252 -> first.toLong()
                253 -> readUnsigned(2).also { require(it >= 253) { "Non-canonical CompactSize" } }
                254 -> readUnsigned(4).also { require(it > 0xffff) { "Non-canonical CompactSize" } }
                else -> readUnsigned(8).also { require(it > 0xffffffffL) { "Non-canonical CompactSize" } }
            }.also { require(it >= 0) { "CompactSize exceeds supported range" } }
        }
        private fun readUnsigned(size: Int): Long {
            val data = read(size)
            var value = 0L
            for (i in data.indices.reversed()) value = (value shl 8) or (data[i].toLong() and 0xff)
            return value
        }
    }

    private const val MAX_ITEMS = 100_000L
    private const val MAX_SCRIPT_BYTES = 4_000_000L
}
