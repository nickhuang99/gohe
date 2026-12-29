<!-- doc-class: historical -->
<!-- doc-class: current -->
# GH demo 实测 — 真地图 → 19×33 取景 → 一局战斗 → ASCII + result（GH R6 收口）

- 任务行：`01a2c18b-4ef2-7ee6-8e55-1ac629fed735`
- 基线（本 ground 的切点）：`5c0f6ad`（master = origin/master 同一 commit）
- 上游：`devdoc/GH-strategy-map-battlefield-study.md` §6 R6、`devdoc/GH-R4-framing-tactics.md`（取景/布阵 api）
- 实现：`internal/battlesim/ghdemo/ghdemo.go`（端到端准备/跑/渲染）、
  `internal/battlesim/cli/gh_demo.go`（`h3sim gh-demo` 子命令）、`scripts/gh-demo`（一口令驱动）
- 测试：`internal/battlesim/ghdemo/gh_demo_test.go`、`internal/battlesim/cli/gh_demo_test.go`、
  测试地图 `internal/battlesim/ghdemo/testdata/little-labyrinth.h3m`（8,437 B，真 36×36 SoD 地图）与
  `internal/battlesim/ghdemo/testdata/adiado.h3m`（110,934 B，真 144×144 SoD 地图）
- 证据：`/home/nick/.gopi/sessions/01a2c18b-4ef2-7ee6-8e55-1ac629fed735/`

## 1. 一条命令（可复现）

```bash
cd /home/nick/workspace/01a2c18b-4ef2-7ee6-8e55-1ac629fed735
make build
bash scripts/gh-demo
```

`scripts/gh-demo` 默认使用仓内提交的真地图 `internal/battlesim/ghdemo/testdata/little-labyrinth.h3m`
（Little Labyrinth.h3m，原文件 `/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m`），
所以克隆到任何机器都能直接跑，不依赖机器上的外部地图。

可选参数（跑 Adiado 的 7 兵英雄）：

```bash
bash scripts/gh-demo internal/battlesim/ghdemo/testdata/adiado.h3m 8 31 0
# 或直接调二进制：
./bin/h3sim gh-demo --map internal/battlesim/ghdemo/testdata/adiado.h3m --hero 8,31,0
```

`h3sim gh-demo` 输出 6 行头部 + 33 行 19 列 ASCII（`#`=障碍，`H`=英雄格，`.`=可通行）+ 1 行 `result:`。
`result:` 行就是验收要的 `winner=... rounds=... aliveA=... aliveB=...`。

## 2. 命令链（做了什么）

1. **读真 .h3m**：`h3m.Open(mapPath)`（R3 纯 Go 解析器，SoD format 28）。
2. **选英雄**：`FindHero` 取地图序第一个「带兵且同层有 MONSTER」的 HERO 对象；
   也可 `--hero x,y,z` 显式指定。
3. **sideA** = 英雄 `properties.creatures[]` 中 `Type>=0 && Quantity>0` 的栈（creature id 直接是
   `internal/battlesim/damage/creatures.json` 的 id）。留空槽（Type=-1）掉。
4. **sideB** = 同层（z 相同）`o.Monster != nil && o.Monster.Quantity > 0` 的对象里，
   与英雄曼哈顿距离最小者（并列取对象索引小者）；其 creature id = `o.Subclass`。
5. **取景**：`h3m.ComputeBlocked(m)` + `h3m.CenterFrame(m, blocked, hero.X, hero.Y, hero.Z, 19, 33)`
   （R4 的中心窗口，英雄格强制可站立）。
6. **跑一局**：把帧（`Frame.ScenarioFrameDocument()`：33 条 19 字符行字符串）与 sideA/sideB
   拼成 scenario JSON → `scenario.Run(data, log.NewWriter(nil), nil)`（零依赖、无 RNG、确定性）。
   `max_rounds=60`，布阵 loose。
7. **渲染**：ASCII = `Frame.Rows()`（取景掩码 `#`/`H`/`.`）；result 行来自 `scenario.Output`。

## 3. 实测输出 — Little Labyrinth（命令 `bash scripts/gh-demo`）

地图 `Little Labyrinth.h3m`（36×36，levels=2，objects=566，heroes=2）；
英雄 `(28,30,z1)` type=82 owner=0 tactics=2；取景 `x0=17 y0=3 19x33 free=470 blocked=157 reach=462`；
sideA `[78:80 78:80 79:100 78:80 78:80]`（7 槽里的 5 个有兵槽，其余 Type=-1 为空）；
sideB `monster obj#547 (31,20,z1) creature=79 qty=50 dist=13 def=AVWminx0.def`（Minotaur King 50）。

```
map: ��������� �������� (36x36, levels=2, objects=566, heroes=2)
hero: (28,30,z1) type=82 owner=0 tactics=2
frame: x0=17 y0=3 19x33 free=470 blocked=157 reach=462
sideA: [78:80 78:80 79:100 78:80 78:80]
sideB: monster obj#547 (31,20,z1) creature=79 qty=50 dist=13 def=AVWminx0.def
..##....###########
#.......#########..
..#.....###.####...
...........#.###...
##......#..####....
........#...##.....
#.....##...........
......#..........##
...............#..#
#..............#...
...........#.#.....
..#................
..................#
............#....##
....#.......#....##
...........#.......
...................
.....#..##..#.##...
.............###...
.........#.........
...................
..###..............
.............####..
.........########.#
........###########
.#.....######.#....
.........#.....##..
..........#H##.####
.....####...##..##.
....######...#.....
....#######....###.
......#####.....##.
......###..........
result: winner=A rounds=2 aliveA=409 aliveB=0
```

（`map:` 行里地图名的 8+8 个字节是原 h3m 的 cp1251 西里尔文名字，按字节原样打印，未转码。）

两次运行逐字节相同（`cmp` 退出 0，md5 `66388a4dfda31637a32fed5344d3936e`）：

```bash
bash scripts/gh-demo > /tmp/r6-little1.txt && bash scripts/gh-demo > /tmp/r6-little2.txt
cmp /tmp/r6-little1.txt /tmp/r6-little2.txt && echo SAME   # SAME
md5sum /tmp/r6-little1.txt   # 66388a4dfda31637a32fed5344d3936e
```

## 4. 实测输出 — Adiado 7 兵英雄（命令 `bash scripts/gh-demo <adiado> 8 31 0`）

地图 `Adiado.h3m`（144×144，levels=2，objects=9422，heroes=37）；
英雄 `(8,31,z0)` type=140 owner=7 tactics=0，**7 支兵全是满槽**：
sideA `[34:8 28:48 38:4 40:2 36:9 31:36 132:1]`（mage 8 / gremlin 48 / naga 4 / giant 2 /
genie 9 / obsidianGargoyle 36 / azureDragon 1）；取景 `x0=0 y0=15 19x33 free=130 blocked=497 reach=80`；
sideB `monster obj#2984 (6,34,z0) creature=140 qty=44 dist=5 def=AVWboar.def`（Boar 44，对象 class 54 的
MONSTER，Subclass 140）。

```
map: Adiado (144x144, levels=2, objects=9422, heroes=37)
hero: (8,31,z0) type=140 owner=7 tactics=0
frame: x0=0 y0=15 19x33 free=130 blocked=497 reach=80
sideA: [34:8 28:48 38:4 40:2 36:9 31:36 132:1]
sideB: monster obj#2984 (6,34,z0) creature=140 qty=44 dist=5 def=AVWboar.def
#####......########
#####..##.#########
#####.###.#########
####..###..########
###......#.########
#####............##
#########...#......
##########....#####
############.######
############.######
###########..######
##########......#..
#########..########
#########.#########
#########.#########
########....#######
########H.......###
##############...##
################...
##################.
#####..############
##.....############
######.############
######.############
#####...###########
######..###########
######..###..#...##
######..###.####...
######..###.#######
######..###.#####..
######......#####.#
###########.#####..
###########..#####.
result: winner=A rounds=7 aliveA=89 aliveB=0
```

工具已把 Adiado.h3m 一并提交到 `internal/battlesim/ghdemo/testdata/adiado.h3m`，
所以这条命令在克隆里也能直接复现；`TestGHDemoAdiadoHero` 钉住上面的全部数字。
两次运行 `cmp` SAME（md5 `6467654cd1052d1e05d77de493ab7c31`）。

## 5. 回归测试（输出可重复性）

`internal/battlesim/ghdemo/gh_demo_test.go`：

| 测试 | 钉住什么 |
|---|---|
| `TestGHDemoLittleLabyrinth` | 33 行 × 19 列、含 `#`、英雄格 `lines[27][11]=='H'`、hero/frame/sideA/sideB/result 全串 |
| `TestGHDemoDeterministic` | 同图同英雄连跑 4 次 `Render()` 逐字节相同 |
| `TestGHDemoAdiadoHero` | Adiado 英雄 (8,31,z0) 7 兵 sideA、取景、`winner=A rounds=7 aliveA=89 aliveB=0`，两次运行相同 |
| `TestGHDemoSideBIsNearestMonster` | sideB 判据（同层、Quantity>0、曼哈顿距离最小、并列取索引小） |
| `TestGHDemoSideACreatureIDsResolve` | sideA 栈数 1..7 且 creature id 能被战表解析（跑通即证） |
| `TestGHDemoRejectsUnknownHero` | 不存在的英雄坐标报错 |

`internal/battlesim/cli/gh_demo_test.go`：`h3sim gh-demo` CLI 输出 == `ghdemo.Play().Render()`；
位置参数 `map x y z` 形式同输出；缺地图 rc=1、缺参数 rc=2、坏 hero rc=2。

验证命令与结果：

```bash
go test ./... -count=1      # 10 个包全部 ok（含 ghdemo、cli）
go vet ./...                 # 无输出，rc=0
```

## 6. complex-demo 基线对照（R6 未改既有行为）

```bash
git stash -q && CGO_ENABLED=0 go build -o /tmp/h3sim-base ./cmd/h3sim && git stash pop -q
/tmp/h3sim-base run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii --trace > /tmp/c-base.txt 2>&1
./bin/h3sim    run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii --trace > /tmp/c-new.txt 2>&1
cmp /tmp/c-base.txt /tmp/c-new.txt && echo SAME
# SAME；md5 e514a0abd60f6b8d2b07cbdb5f5e8985（236 行）
```

## 7. 边界 / 已知限制

- sideB 的 creature id 取 `Object.Subclass`（h3m MONSTER 对象的兵种 id），未按 `AbsodID` 特判；
  对本包两张地图实测（Little obj#547→79 Minotaur King，Adiado obj#2984→140 Boar，obj#1448→119 Sprite）
  与 `def` 一致。
- 取景用 R4 的**中心窗口**（`CenterFrame`），不套滑动兜底（`FrameFor`）；与 R4 §3 的 Little 数值自洽
  （free=470 blocked=157 reach=462）。
- 英雄的攻防/技能/神器不进 scenario 的 heroA（本 demo 只做「兵 → 一局」，不加成），
  与 scenario 默认 hero 相同。
- 地图名按 h3m 原始 cp1251 字节打印（ASCII 兜底为 `?` 的终端会看到乱码字节），未转 UTF-8。
- `aliveA`/`aliveB` 是 `scenario.Output` 的存活**总兵数**（非栈数），与 complex-demo 口径一致。
