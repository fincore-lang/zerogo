package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unique"
)

type netDetail struct {
	isV6 bool
	zone string
}

func main() {
	// 1. unique.Make + net/netip (IPv4, IPv6, IPv6 with zone, AddrPort, Prefix)
	h1 := unique.Make("hello")
	h2 := unique.Make("hello")
	h3 := unique.Make("world")
	d1 := unique.Make(netDetail{isV6: true, zone: "eth0"})
	d2 := unique.Make(netDetail{isV6: true, zone: "eth0"})
	d3 := unique.Make(netDetail{isV6: true, zone: "lo"})
	fmt.Println("unique:", h1 == h2, h1 == h3, h1.Value(), d1 == d2, d1 == d3, d1.Value().zone)

	a4 := netip.MustParseAddr("192.0.2.1")
	a6 := netip.MustParseAddr("2001:db8::1")
	a6z1 := netip.MustParseAddr("fe80::1%eth0")
	a6z2 := netip.MustParseAddr("fe80::1%eth0")
	ap := netip.MustParseAddrPort("[2001:db8::1]:8443")
	pfx := netip.MustParsePrefix("192.0.2.0/24")
	fmt.Println("netip:", a4.String(), a4.Is4(), a6.String(), a6.Is6(), a6z1.String(), a6z1 == a6z2, ap.Port(), pfx.Contains(a4))

	// 2. crypto/rand + FIPS-140 AES-GCM with random nonce (upstream gcm_nonces.go + drbg + sysrand)
	var rb [16]byte
	rn, err := rand.Read(rb[:])
	if err != nil {
		fmt.Println("rand err:", err)
		return
	}
	nonZero := false
	for _, b := range rb {
		if b != 0 {
			nonZero = true
			break
		}
	}
	txt := rand.Text()
	blk, err := aes.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		fmt.Println("aes err:", err)
		return
	}
	gcm, err := cipher.NewGCMWithRandomNonce(blk)
	if err != nil {
		fmt.Println("gcm err:", err)
		return
	}
	pt := []byte("upstream-go-stdlib-zero-patches")
	ct := gcm.Seal(nil, nil, pt, []byte("aad"))
	dec, err := gcm.Open(nil, nil, ct, []byte("aad"))
	if err != nil {
		fmt.Println("open err:", err)
		return
	}
	fmt.Println("rand:", rn, nonZero, len(txt), string(dec) == string(pt))

	// 3. Upstream os + path/filepath (MkdirTemp, WriteFile, ReadFile, ReadDir, Stat, WalkDir, Setenv/LookupEnv)
	tmp, err := os.MkdirTemp("", "zgo-reg-*")
	if err != nil {
		fmt.Println("mkdirtemp err:", err)
		return
	}
	defer os.RemoveAll(tmp)

	sub := filepath.Join(tmp, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		fmt.Println("mkdir err:", err)
		return
	}
	f1 := filepath.Join(tmp, "a.txt")
	f2 := filepath.Join(sub, "b.txt")
	if err := os.WriteFile(f1, []byte("alpha"), 0o644); err != nil {
		fmt.Println("write1 err:", err)
		return
	}
	if err := os.WriteFile(f2, []byte("beta"), 0o644); err != nil {
		fmt.Println("write2 err:", err)
		return
	}
	got1, err := os.ReadFile(f1)
	if err != nil {
		fmt.Println("read1 err:", err)
		return
	}
	st, err := os.Stat(f1)
	if err != nil {
		fmt.Println("stat err:", err)
		return
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		fmt.Println("readdir err:", err)
		return
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	var walked []string
	err = filepath.WalkDir(tmp, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, rerr := filepath.Rel(tmp, p)
		if rerr != nil {
			return rerr
		}
		if rel != "." {
			walked = append(walked, rel)
		}
		return nil
	})
	if err != nil {
		fmt.Println("walkdir err:", err)
		return
	}
	slices.Sort(names)
	slices.Sort(walked)
	_ = os.Setenv("ZGO_REG_KEY", "ok123")
	ev, eok := os.LookupEnv("ZGO_REG_KEY")
	wd, werr := os.Getwd()
	fmt.Println("os:", string(got1), st.Size(), st.IsDir(), strings.Join(names, ","), strings.Join(walked, ","), ev, eok, werr == nil && len(wd) > 0, os.Getpid() > 0)

	// 4. Upstream net (TCP + UDP + IP/CIDR/HostPort)
	host, port, err := net.SplitHostPort(net.JoinHostPort("2001:db8::1", "443"))
	if err != nil {
		fmt.Println("hostport err:", err)
		return
	}
	ip, ipnet, err := net.ParseCIDR("10.20.30.40/24")
	if err != nil {
		fmt.Println("cidr err:", err)
		return
	}

	// TCP loopback
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("tcp listen err:", err)
		return
	}
	defer ln.Close()
	tcpDone := make(chan string, 1)
	go func() {
		sc, aerr := ln.Accept()
		if aerr != nil {
			tcpDone <- "err:" + aerr.Error()
			return
		}
		defer sc.Close()
		var b [32]byte
		n, _ := sc.Read(b[:])
		_, _ = sc.Write([]byte("tcp:" + string(b[:n])))
		tcpDone <- "ok"
	}()
	cc, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		fmt.Println("tcp dial err:", err)
		return
	}
	_, _ = cc.Write([]byte("hi"))
	var tbuf [32]byte
	tn, _ := cc.Read(tbuf[:])
	_ = cc.Close()
	tStatus := <-tcpDone

	// UDP loopback
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("udp listen err:", err)
		return
	}
	defer pc.Close()
	uc, err := net.Dial("udp", pc.LocalAddr().String())
	if err != nil {
		fmt.Println("udp dial err:", err)
		return
	}
	defer uc.Close()
	_, _ = uc.Write([]byte("udp-ping"))
	var ubuf [32]byte
	un, _, err := pc.ReadFrom(ubuf[:])
	if err != nil {
		fmt.Println("udp read err:", err)
		return
	}
	fmt.Println("net:", host, port, ip.String(), ipnet.String(), string(tbuf[:tn]), tStatus, string(ubuf[:un]))
}
