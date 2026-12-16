FINC ?= $(shell if [ -x /home/rossen/dev/fincore-lang/fincore/bin/finc ]; then echo /home/rossen/dev/fincore-lang/fincore/bin/finc; elif [ -x /home/rossen/dev/fincore-lang/finc/bin/finc ]; then echo /home/rossen/dev/fincore-lang/finc/bin/finc; else echo finc; fi)

.PHONY: all build test high clean demo

all: build

build:
	python3 scripts/pack_std.py
	mkdir -p bin
	$(FINC) build -o bin/zerogo .

test:
	python3 scripts/pack_std.py
	$(FINC) test -v ./golex
	$(FINC) test -v ./goast
	$(FINC) test -v ./gotype
	$(FINC) test -v ./golower
	$(FINC) test -v ./gostd
	$(FINC) test -v ./gohigh

# Needs the go command.
high: build
	python3 scripts/check_print.py
	python3 scripts/check_high.py
	python3 scripts/fuzz_high.py --count 60 --seed 5000

demo: build
	./bin/zerogo build -g -o /tmp/zerogo_hello examples/hello.go
	/tmp/zerogo_hello
	./bin/zerogo build -g -o /tmp/zerogo_fib examples/fib.go
	/tmp/zerogo_fib
	./bin/zerogo build -g -o /tmp/zerogo_qsort examples/quicksort.go
	/tmp/zerogo_qsort
	./bin/zerogo audit examples/quicksort.go

clean:
	rm -rf bin
