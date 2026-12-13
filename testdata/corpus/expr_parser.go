// Corpus #3: Recursive-descent arithmetic expression parser & evaluator.
package main

import (
	"fmt"
)

type parser struct {
	src string
	pos int
}

func (p *parser) skipWS() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *parser) parseExpr() (int, bool) {
	v, ok := p.parseTerm()
	if !ok {
		return 0, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return v, true
		}
		op := p.src[p.pos]
		if op != '+' && op != '-' {
			return v, true
		}
		p.pos++
		rhs, ok2 := p.parseTerm()
		if !ok2 {
			return 0, false
		}
		if op == '+' {
			v += rhs
		} else {
			v -= rhs
		}
	}
}

func (p *parser) parseTerm() (int, bool) {
	v, ok := p.parseFactor()
	if !ok {
		return 0, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return v, true
		}
		op := p.src[p.pos]
		if op != '*' && op != '/' {
			return v, true
		}
		p.pos++
		rhs, ok2 := p.parseFactor()
		if !ok2 || (op == '/' && rhs == 0) {
			return 0, false
		}
		if op == '*' {
			v *= rhs
		} else {
			v /= rhs
		}
	}
}

func (p *parser) parseFactor() (int, bool) {
	p.skipWS()
	if p.pos >= len(p.src) {
		return 0, false
	}
	if p.src[p.pos] == '-' {
		p.pos++
		v, ok := p.parseFactor()
		return -v, ok
	}
	if p.src[p.pos] == '(' {
		p.pos++
		v, ok := p.parseExpr()
		if !ok {
			return 0, false
		}
		p.skipWS()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, false
		}
		p.pos++
		return v, true
	}
	if p.src[p.pos] < '0' || p.src[p.pos] > '9' {
		return 0, false
	}
	n := 0
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		n = n*10 + int(p.src[p.pos]-'0')
		p.pos++
	}
	return n, true
}

func eval(s string) (int, bool) {
	p := parser{src: s}
	v, ok := p.parseExpr()
	p.skipWS()
	if !ok || p.pos != len(p.src) {
		return 0, false
	}
	return v, true
}

func main() {
	exprs := []string{
		"1 + 2 * 3",
		"(1 + 2) * (10 - 3) + -4",
		"100 / (5 * 2) + 7 * 6",
		"10 / 0",
		"(3 + 4",
	}
	for _, e := range exprs {
		v, ok := eval(e)
		fmt.Println(e, "=>", v, ok)
	}
}
