package main

import (
	"fmt"
	"sync"
	"syscall"
)

type Config struct {
	Port int
	Tag  int
}

var (
	cfgOnce   sync.Once
	globalCfg *Config
	bootPtr   *Config
)

func init() {
	var localBoot Config
	localBoot.Port = 443
	localBoot.Tag = 9
	bootPtr = &localBoot
}

func getConfig() *Config {
	cfgOnce.Do(func() {
		globalCfg = &Config{Port: 8080, Tag: 7}
	})
	return globalCfg
}

func coldThrow(msg string) {
	panic(msg)
}

func main() {
	var rl syscall.Rlimit
	_ = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rl)
	sum := 0
	for i := 0; i < 50; i++ {
		c := getConfig()
		if c.Port <= 0 {
			coldThrow("bad port")
		}
		sum += c.Port + c.Tag
	}
	fmt.Println(sum, bootPtr.Port, bootPtr.Tag, rl.Cur > 0)
}
