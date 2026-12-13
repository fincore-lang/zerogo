package main

import (
	"bufio"
	"fmt"
	"strings"
)

type Packet struct {
	Buf []byte
	Tag int
}

func newPacketSize(n int, tag int) *Packet {
	p := new(Packet)
	p.Buf = make([]byte, n)
	p.Tag = tag
	return p
}

func newPacket(tag int) *Packet {
	return newPacketSize(64, tag)
}

func makeEscapingReader(s string) *bufio.Reader {
	return bufio.NewReader(strings.NewReader(s))
}

func main() {
	r1 := makeEscapingReader("alpha")
	r2 := makeEscapingReader("beta")
	b1, _ := r1.ReadByte()
	b2, _ := r2.ReadByte()

	var kept *Packet
	for i := 0; i < 8; i++ {
		p := newPacket(i + 10)
		p.Buf[0] = byte(i + 1)
		if i == 0 {
			kept = p
		}
	}
	fmt.Println(string(b1), string(b2), kept.Tag, kept.Buf[0])
}
