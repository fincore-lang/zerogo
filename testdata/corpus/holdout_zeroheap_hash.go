// Holdout #3: Strict --no-heap streaming FNV-1a checksum & hex encoder using caller-owned regions.
package main

func makeChunk(n int) []byte {
	return make([]byte, n)
}

func fnv1a(b []byte) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(b); i++ {
		h ^= uint64(b[i])
		h *= 1099511628211
	}
	return h
}

func hexByte(v byte) (byte, byte) {
	const digits = "0123456789abcdef"
	return digits[v>>4], digits[v&0xF]
}

func main() {
	var total uint64
	for round := 0; round < 32; round++ {
		buf := makeChunk(256)
		for i := 0; i < len(buf); i++ {
			buf[i] = byte((round*31 + i*17) & 0xFF)
		}
		h := fnv1a(buf)
		hi, lo := hexByte(byte(h & 0xFF))
		total ^= h + uint64(hi) + uint64(lo)
	}
	println("holdout_zeroheap_hash:", total)
}
