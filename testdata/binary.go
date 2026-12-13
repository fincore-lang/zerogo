package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type packet struct {
	Magic uint32
	_     uint16
	Flags uint8
	Tag   [3]byte
	Val   complex64
}

func main() {
	// 1. Fixed-width struct Encode / Decode / Size (with blank padding & array & complex64)
	in := packet{
		Magic: 0xdeadbeef,
		Flags: 0x5a,
		Tag:   [3]byte{1, 2, 3},
		Val:   complex(-3.25, 4.5),
	}
	sz := binary.Size(in)
	buf := make([]byte, sz)
	n, err := binary.Encode(buf, binary.BigEndian, in)
	fmt.Println("encode:", sz, n, err == nil)

	var out packet
	dn, derr := binary.Decode(buf, binary.BigEndian, &out)
	fmt.Println("decode:", dn, derr == nil, out.Magic, out.Flags, out.Tag[0], out.Tag[1], out.Tag[2], out.Val)

	// 2. Short buffer error
	_, serr := binary.Encode(buf[:4], binary.BigEndian, in)
	fmt.Println("short:", serr != nil)

	// 3. Append + Read/Write on bytes.Buffer with slices, complex128, and both byte orders
	sl := []uint16{1, 2, 65535}
	app, aerr := binary.Append(make([]byte, 0, 8), binary.BigEndian, sl)
	fmt.Printf("append: %d %v %x\n", len(app), aerr == nil, app)

	var bb bytes.Buffer
	z128 := complex(1.25, -2.5)
	fmt.Println("write:", binary.Write(&bb, binary.LittleEndian, z128) == nil, bb.Len())
	var got128 complex128
	fmt.Println("read:", binary.Read(&bb, binary.LittleEndian, &got128) == nil, got128)

	// 4. Varint / Uvarint round-trip
	vb := binary.AppendUvarint(nil, 300)
	vb = binary.AppendVarint(vb, -65)
	uv, un := binary.Uvarint(vb)
	sv, sn := binary.Varint(vb[un:])
	fmt.Println("varint:", uv, un, sv, sn)

	// 5. Array size cache via sync.Map + reflect
	fmt.Println("arrsize:", binary.Size([2]complex64{}), binary.Size([3]uint16{}))
}
