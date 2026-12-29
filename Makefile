# gohe — 英雄无敌 III 无头战斗模拟器 (Go, 零依赖)
# 用法：
#   make            # 编译 -> bin/h3sim
#   make test       # go test ./...
#   make vet        # go vet ./...
#   make run        # 跑 complex-demo 场景（ascii 战场图）
#   make demo       # 同 run，另出 --trace --log --out
#   make clean      # 删 bin/ 与临时输出

BIN      ?= bin/h3sim
SCENARIO ?= internal/battlesim/scenario/testdata/complex-demo.json
OUT      ?= /tmp/h3sim-demo

.PHONY: all build test vet run demo clean help

all: build

build:
	CGO_ENABLED=0 go build -o $(BIN) ./cmd/h3sim
	@echo "built $(BIN)"

test:
	go test ./internal/battlesim/...

vet:
	go vet ./internal/battlesim/... ./cmd/h3sim

run: build
	$(BIN) version
	$(BIN) run --scenario $(SCENARIO) --ascii

demo: build
	mkdir -p $(OUT)
	$(BIN) run --scenario $(SCENARIO) --ascii --trace \
	  --log $(OUT)/go-trace.jsonl --out $(OUT)/go-result.json
	@echo "outputs in $(OUT)"

clean:
	rm -rf bin $(OUT)

help:
	@echo "gohe Makefile targets: all build test vet run demo clean"
	@echo "  overrides: BIN=$(BIN) SCENARIO=$(SCENARIO) OUT=$(OUT)"
