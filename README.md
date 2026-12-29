# gohe — 英雄无敌 III 战斗模拟器（Go，零依赖）

`gohe`（Gopi + Hero，早期代号 GH / h3sim）是《英雄无敌 III》无头战斗模拟器的 Go 实现：
黑盒移植 VCMI 1.7.5 的 Quick Battle（`BattleAI` + `DamageCalculator`）算法，纯 Go 标准库、
零外部依赖、不需要游戏本体。

## 构建与运行

    make            # 编译 -> bin/h3sim  (等价 CGO_ENABLED=0 go build -o bin/h3sim ./cmd/h3sim)
    make test       # go test ./internal/battlesim/...
    make vet        # go vet
    make run        # 跑 complex-demo 场景（ascii 战场图）
    make demo       # 同 run，另出 --trace --log --out 到 /tmp/h3sim-demo
    make clean

或手动：

    CGO_ENABLED=0 go build -o bin/h3sim ./cmd/h3sim
    ./bin/h3sim version
    ./bin/h3sim run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii
    ./bin/h3sim run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii --trace --log /tmp/events.jsonl --out /tmp/result.json

## 测试

    go test ./internal/battlesim/...

7 个包（battle / cli / console / damage / hexgrid / log / scenario）全部 stdlib。

障碍（GH R1）：`battle.Options.Obstacles []hexgrid.Hex`（hex 线性索引）——障碍格在
`ReachableHexes` 中不可到达、`battle.New` 布阵避开障碍（`hexgrid.PlaceStacks`）、
console 用 ` # ` token 渲染（边列仍是 `###`）。不传障碍时行为与输出不变。

## 目录

| 路径 | 内容 |
|---|---|
| `cmd/h3sim/main.go` | 进程入口（`os.Exit(cli.Run(...))`） |
| `internal/battlesim/hexgrid` | 17x11 odd-r 六边形战场（可参数化 `--width/--height`）、邻居/距离/站位/可达性 |
| `internal/battlesim/damage` | 兵种目录 `creatures.json`（sha256 校验）、伤害公式、英雄 4 维/8 技能/宝物 |
| `internal/battlesim/battle` | 回合循环、AI 选目标、反击、远程、等待/防御 |
| `internal/battlesim/log` | 每回合快照 JSONL |
| `internal/battlesim/console` | ASCII 战场图 |
| `internal/battlesim/scenario` | 场景 JSON 加载 + `testdata/complex-demo.json` |
| `internal/battlesim/cli` | 参数解析与子命令 |
| `devdoc/h3sim-go-design.md` | 设计规划书（412 行，含里程碑与验收） |
| `devdoc/battlesim-demo.md` | 与 VCMI 无头 quickbattle 的逐回合对比（275 行） |
| `scripts/battlesim-demo-repro.sh` | 可复现驱动脚本（Go 跑一遍 + VCMI harness 对比） |

## 与 VCMI 的关系

黑盒参考：VCMI 1.7.5（GPLv2）的 `libBattleAI` / `DamageCalculator` 只读源码确认算法；
本仓库代码为 clean-room Go 重写，不链接、不复制 VCMI 代码。同种子 424242 的
`complex-demo.json` 场景：Go winner=A rounds=6，VCMI winner=A rounds=5（胜负一致，
逐回合血量/残兵有 20~40% 差，细节见 `devdoc/battlesim-demo.md`）。

## 来源

2026-12-29 从 `nickhuang99/gopi` 的 `cmd/h3sim`、`internal/battlesim`、
`devdoc/battlesim-demo.md`、`devdoc/h3sim-go-design.md`、`scripts/battlesim-demo-repro.sh`
整体迁出（操作员指示：模拟器不该放在 gopi 框架仓里）。

## Built with gopi

`gohe` was built by gopi workers — each task filed as a ledger row, run in its
own isolated checkout, and merged back. The ledger, isolated work grounds and
distilled memory are what let the simulation, its design notes and its
reproducible comparison harness be developed and maintained together.

- [gopi](https://github.com/nickhuang99/gopi) — single-binary, ledger-driven
  agent harness (中文说明见该仓 README).
