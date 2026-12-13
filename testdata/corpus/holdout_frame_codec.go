// Holdout #1: Binary length-prefixed framing protocol with CRC32 checksum.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
)

func writeFrame(w io.Writer, kind uint16, payload []byte) error {
	var hdr [10]byte
	binary.BigEndian.PutUint16(hdr[0:2], kind)
	binary.BigEndian.PutUint32(hdr[2:6], uint32(len(payload)))
	binary.BigEndian.PutUint32(hdr[6:10], crc32.ChecksumIEEE(payload))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func readFrame(r io.Reader) (uint16, []byte, bool) {
	var hdr [10]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, false
	}
	kind := binary.BigEndian.Uint16(hdr[0:2])
	n := binary.BigEndian.Uint32(hdr[2:6])
	wantCRC := binary.BigEndian.Uint32(hdr[6:10])
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return 0, nil, false
	}
	if crc32.ChecksumIEEE(buf) != wantCRC {
		return 0, nil, false
	}
	return kind, buf, true
}

func main() {
	var wire bytes.Buffer
	msgs := []string{"hello-frame", "zero-gc-wire", "crc32-verified"}
	for i, m := range msgs {
		if err := writeFrame(&wire, uint16(i+1), []byte(m)); err != nil {
			fmt.Println("write err:", err.Error())
			return
		}
	}
	for i := 0; i < len(msgs); i++ {
		k, p, ok := readFrame(&wire)
		fmt.Println("frame:", k, ok, string(p))
	}
}
