// Corpus #4: Loopback TCP key-value service with concurrent client & sync.Mutex.
package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
)

type Store struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *Store) Set(k, v string) {
	s.mu.Lock()
	s.m[k] = v
	s.mu.Unlock()
}

func (s *Store) Get(k string) (string, bool) {
	s.mu.Lock()
	v, ok := s.m[k]
	s.mu.Unlock()
	return v, ok
}

func serveConn(c net.Conn, st *Store) {
	defer c.Close()
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) == 0 {
			continue
		}
		if parts[0] == "SET" && len(parts) == 3 {
			st.Set(parts[1], parts[2])
			_, _ = c.Write([]byte("OK\n"))
		} else if parts[0] == "GET" && len(parts) == 2 {
			if v, ok := st.Get(parts[1]); ok {
				_, _ = c.Write([]byte("VAL " + v + "\n"))
			} else {
				_, _ = c.Write([]byte("MISS\n"))
			}
		} else if parts[0] == "QUIT" {
			return
		}
	}
}

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("listen err:", err.Error())
		return
	}
	defer ln.Close()

	st := &Store{m: make(map[string]string)}
	done := make(chan struct{})
	go func() {
		c, aerr := ln.Accept()
		if aerr == nil {
			serveConn(c, st)
		}
		close(done)
	}()

	cli, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		fmt.Println("dial err:", err.Error())
		return
	}
	defer cli.Close()

	r := bufio.NewReader(cli)
	cmds := []string{"SET lang zerogo\n", "SET mode m_to_n\n", "GET lang\n", "GET missing\n", "QUIT\n"}
	for _, cmd := range cmds {
		_, _ = cli.Write([]byte(cmd))
		if cmd != "QUIT\n" {
			line, _ := r.ReadString('\n')
			fmt.Print("resp: ", line)
		}
	}
	<-done
}
