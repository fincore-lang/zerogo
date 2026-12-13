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

func main() {
	sumStd := 0
	sumUser := 0
	for i := 0; i < 100; i++ {
		sr := strings.NewReader("zero-heap bufio\n")
		br := bufio.NewReader(sr)
		b, err := br.ReadByte()
		if err != nil {
			panic("read failed")
		}
		sumStd += int(b) + br.Size()

		pkt := newPacket(i)
		pkt.Buf[0] = byte(i & 0x7f)
		pkt.Buf[63] = byte((i + 7) & 0x7f)
		sumUser += int(pkt.Buf[0]) + int(pkt.Buf[63]) + pkt.Tag
	}
	fmt.Println(sumStd, sumUser)
}
