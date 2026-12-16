package main

const hello = "héllo, 世界\xff!"

type word string

var names = [...]string{"zero", "one", 4: "four"}

func join(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}

func index(s, t string) int {
	for i := 0; i+len(t) <= len(s); i++ {
		if s[i:i+len(t)] == t {
			return i
		}
	}
	return -1
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for ; n > 0; n /= 10 {
		i--
		buf[i] = byte('0' + n%10)
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func kind(s string) int {
	switch s {
	case "a", "b":
		return 1
	case "":
		return 2
	case names[1]:
		return 3
	}
	return 4
}

func main() {
	println(hello, len(hello))
	for i, r := range hello {
		print(i, ":", r, " ")
	}
	println()
	s := hello
	println(s[1], s[len(s)-1], s[2:5], s[:1]+s[3:6])
	println(join(names[:], "/"), len(names), names[2] == "")
	println(index(s, "llo"), index(s, "界"), index(s, "nope"))
	println(itoa(0), itoa(-12345), itoa(9223372036854775807))
	println("a" < "b", "ab" < "a", "a" <= "a", s > "h", s >= hello, s != hello, "" < "a")
	println(kind("b"), kind(""), kind("one"), kind("xx"))
	b := []byte(s)
	b[0] = 'H'
	println(s[:1], string(b[:1]), string(b) == s)
	r := []rune(s)
	r[1] = 'e'
	println(len(r), string(r), string(r[7]), string(rune(65)), string(rune(-1)))
	var w word = "typed"
	w += word(s[:1])
	println(string(w), len(w))
	count := 0
	for range s {
		count++
	}
	for i := range "xyz" {
		count += i
	}
	println(count)
	var empty string
	println(empty == "", len(empty+empty), "["+empty+"]")
	t := struct {
		a string
		b int
	}{"k", 1}
	u := t
	u.a = "k" + empty
	println(t == u)
}
