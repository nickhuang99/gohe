<!-- doc-class: historical -->
# GH（沟壑）研究报告：把《英雄无敌 III》战略地图的真实区域直接当 gohe 战斗模拟器的战术战场

- 任务行：`01a2c0ec-c160-7bfb-b52a-8901b1c45739`
- 日期：2026-12-29
- 基线：gohe `master` = `dc3fcd27cb79e037d64831fe6829f4396628f89b`（本 ground 克隆起点，见 `git rev-parse refs/heads/master refs/remotes/origin/master`）
- 证据目录：`/home/nick/.gopi/sessions/01a2c0ec-c160-7bfb-b52a-8901b1c45739/evidence/`
- 标注约定：**【已实测】**=本机真跑过并附命令/输出；**【源码】**=读 VCMI 1.8.0 源码/h3mtxt 源码确认；**【推断】**=未实测的判断。

---

## 0. 结论摘要（8 个问题各一行）

| # | 问题 | 结论 |
|---|---|---|
| 1 | 路线判断 | 先做 **Go battle-only 原型**（在 gohe 加「战略地图场地」模式 + `h3m` 解析只用 Go 标准库读二进制），直接上「真引擎联动」留到原型给出取景/障碍/布阵数据之后。最小第一步：`h3m → 19×33 取景框 → hexgrid.Field 障碍位图 → battle.New → 跑一局`。 |
| 2 | 取景算法 | **以英雄 anchor 为中心找 19×33（奇数宽）窗口，窗口内 blocked=对象 passability 位图 ∪ 水面**；遇到闭锁窗口可滑动窗口（全滑动搜索实测把 Adiado 37 英雄的一号帧可达格中位数从 48 提到 63，最大 591）。 |
| 3 | 坐标映射与六边形化 | 战略方格 (x,y) → hex 线性索引 `x + y*W`（odd-r，W 取奇数 19 或 21）；**每格 1 hex，双格生物占 2 相邻 hex**；`hexgrid.NewField(Geometry{19,33})` 已可直接建场（实测 19×33 一局正常打完）。 |
| 4 | 障碍与地形 | 阻挡 = **对象 template `passability` 6×8 位图的 0 位展开到地图坐标**（锚点=对象坐标=精灵右下格，row5 col7，`x-(7-col), y-(5-row)`）+ **水面 terrain 8** 不可通行 + 地图边界；地形只影响**战略移动力**（VCMI `terrains.json` moveCost），战术战斗内**不改速度**，只影响「原生地形加成」（+1 速度、+1 攻、+1 防，**未实现**）。 |
| 5 | 战术布阵 | 攻方在取景框左缘附近（x=1 列起）、守方在右缘（x=W-2 列起）；`tacticDistance = 1 + tactics技能值差值`（VCMI `BattleInfo.cpp:457`），`isInTacticRange` 判定 `1 ≤ x ≤ dist`（攻方）或 `W-1-dist ≤ x ≤ W-2`（守方）；**布阵格必须在该范围且可站立**（不能站障碍/不能越界）。 |
| 6 | 寻路统一 | 战略层（VCMI）是 **8 邻域 + 地形/道路代价（对角 ×√2）**，战术层是 **6 邻域 + 1 格/步 BFS** —— 邻接与代价单位不同，**不能直接同一套算法**，但**可统一成一条接口**：`Grid{Neighbors [][], Cost [][]int, Blocked []bool}` + `ShortestPath(grid, from, to, maxCost) (path, dist)`，两套邻接表只是 Grid 的构造参数。 |
| 7 | 与 gohe 接缝 | 需要改的文件：`internal/battlesim/hexgrid`（障碍/地形字段进 Field 或新 `terrain` 包）、`battle`（`Options.Obstacles`/`Options.Terrain`、`ReachableHexes` 传障碍、`New` 用自定义布阵）、`scenario`（`field_layout` 或 `map_frame` JSON 段）、`cli`（`--terrain-frame` 选帧）、新增 `internal/battlesim/h3m`（h3m 二进制解析，零依赖）。工作量：**h3m 解析 大（2-4 天）、取景+障碍注入 中（1-2 天）、布阵阶段 小（0.5 天）、统一寻路接口 中（1 天）**。 |
| 8 | 风险/不确定 | h3mtxt 解析的 hero 锚点有 **16/37（Adiado）被相邻对象位图判为 blocked**（同图 37 英雄中 8 个与其他对象同坐标）——**可能是位图约定边界或地图本身叠放**（未实测确认）；VCMI 的障碍**随机生成**与原版是否一致未实测；`MaxSize=4096` 使 65×65 被拒（已实测报错），更大图需分块；原版战术技能数值取 VCMI 配置而非反编译；地形对战术内的影响未在 gohe 中实测。 |

---

## 1. 路线判断：先做 Go battle-only 原型，还是直接上真地图？

**结论：先做 battle-only 原型（在 gohe 内部加「战略地图场地」模式），不做 VCMI 联动、不改 VCMI。**

理由（已实测 + 源码）：

1. gohe 已有参数化战场入口：`hexgrid.NewField(Geometry{Width, Height})`，奇数宽 `MinWidth=5`，`Height>=3`，`width*height<=MaxSize=4096`（`internal/battlesim/hexgrid/hexgrid.go:43-52`）。【源码】
2. 本机实测 19×33（627 格）战场可直接跑：
   ```
   {"sideA":[[0,10],[1,20]],"sideB":[[13,5],[14,7]],"width":19,"height":33,"max_rounds":20}
   ./bin/h3sim run --scenario /tmp/ghwork/s19.json --ascii
   == result: winner=B rounds=3 aliveA=0 aliveB=5 ==
   ```
   【已实测】证据：`evidence/run-19x33.txt`。
3. 偶数宽被拒——**取景框宽必须取奇数**（19 而不是 20）：
   ```
   ./bin/h3sim run --scenario /tmp/ghwork/aa.json --width 20 --height 34
   rc=1  h3sim run: battlefield: invalid battlefield size: width 20 must be odd and >= 5
   ```
   【已实测】
4. 大框受限：65×65 被 `MaxSize=4096` 拒：
   ```
   --width 65 --height 65 → battlefield: invalid battlefield size: 65x65 exceeds the 4096-hex limit (overflow)
   ```
   【已实测】
5. 真引擎联动需要 VCMI 修改/脚本（本次约束**不改 VCMI**），且 VCMI 战斗障碍是**随机生成**（`BattleInfo.cpp:220` 起），不读战略地图——要联动得改 VCMI 的 battlefield 生成。原型阶段用 gohe 自己的场景 JSON + 取景 JSON 就够验证「取景/障碍/布阵/寻路」四件事。

**最小可行第一步（MVP）**：写一个 Go 工具/包读 `.h3m`（SoD format 28）→ 取英雄坐标附近 19×33 窗口 → 生成 `blocked` 位图 + 地形数组 → 作为 `scenario` JSON 的扩展段喂给 `battle.New` → 打印 `console.RenderStyle`（障碍画 `#`）跑一局并输出 result。

---

## 2. 取景算法（真图实跑统计）

### 2.1 地图与解析工具【已实测】

- 真图（heroesportal 语料，均 SoD format 28，`gzip` 压缩的 h3m）：
  - `/home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m`：144×144，2 层，37 个 HERO 对象（class 34），9422 个对象，909 个对象模板，json 18.8 MB
  - `/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m`：36×36，2 层，2 个 HERO，566 个对象，98 个模板
- 转换命令：
  ```
  /home/nick/workspace/h3m-i18n/mapgen-research/h3mtxt-src/verify/h3mtxt \
     "/home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m" adiado.json
  ```
  输出 JSON 带 `//` 注释（**不能直接 `json.load`**，需先剥注释；本报告用的 `evidence/frame.py` 用状态机剥 `//` 注释后 `json.loads`）。【已实测：python json.load 报 `Expecting property name enclosed in double quotes: line 2 column 17`】
- 另外 11 张 evidence 地图（`/home/nick/workspace/h3m-i18n/mapgen-research/evidence/*.h3m`，36~144）也全部成功转换（`ev_*.json`）。【已实测】

### 2.2 阻挡位图的构造（核心）

对象模板的 `passability` 是 **6 行 × 8 列布尔矩阵**，`data[i]` 的 bit j（LSB=列 0）= 精灵行 i 列 j 是否可通行（1=可通行，0=不可通行）；对象的 `(x,y,z)` 坐标指向精灵**右下格**，即 row5 col7 位。【源码：h3mtxt `src/h3mtxt/Map/Utils/SpriteTilesBitmask.h:26-40`、`doc/h3m_specification.MD:364`、h3mtxt `examples/Minimap/src/Minimap.cpp:210-218` 用的也是 `x-(7-col), y-(5-row)`】

```
for o in objects:
  t = templates[o.template_idx]
  for row in 0..5:
    for col in 0..7:
      if t.passability[row] & (1<<col) == 0:      # 0 = blocked
        tx = o.x - (7-col); ty = o.y - (5-row)
        blocked[z][ty][tx] = True
# 另外：terrain_type == 8 (Water) 整格 blocked；地图边界外 blocked
```

【已实测】Adiado z=0：20736 格中 water 3187 格；对象位图展开后 blocked 合计 16321 格（含水面），其中对象阻挡 13134 格 —— 即该图 z0 **地表 63.3% 被对象阻挡 + 15.4% 水面 = 78.7% 不可通行**；Little z0（36×36 全草地）：1074/1296 = 82.9% blocked。

> 注意：Adiado 是雪地/崎岖山地图，装饰树/山非常密；而 11 张 `evidence` 图（多为稀疏图）的 19×33 取景框 blocked 比例只有 **~5%~30%**（见 2.4 表）。

### 2.3 取景窗口算法（伪代码）

```
输入: 地图 (ms=map_size, blocked[z][y][x], hero=(cx,cy,cz)), 目标框 W=19, H=33（W 必须为奇数）
1. 窗口尺寸必须满足 hexgrid.NewField 约束: W 奇数, H>=3, W*H<=4096
2. 初始窗口: x0 = clamp(cx - W/2, 0, ms-W), y0 = clamp(cy - H/2, 0, ms-H)
3. 窗口内从 hero 格做 4 邻域 BFS（避开 blocked；若 hero 自身格被别的对象位图覆盖，则把 hero 格强制清为可通行）
   reach = BFS 可达格数; free = 窗口内非 blocked 格数
4. 若 reach < threshold（例如 < free 的 25% 或 < 20 格）:
     滑动窗口（所有包含 hero 的 x0,y0 位置），取 reach 最大的窗口
5. 输出: frame{x0,y0,W,H}, blocked[z] 切片, terrain[z] 切片, hero 在窗口内坐标 (cx-x0, cy-y0)
```

**实测数字**（脚本 `evidence/framing_stats.py`，中心窗口算法，W=19 H=33）：

```
python3 evidence/framing_stats.py /tmp/ghwork/adiado.json 19 33
map=/tmp/ghwork/adiado.json size=144 heroes=37 frame=19x33
free_frac: median=0.246 min=0.139 max=0.882
reach:     median=48 min=1 max=522
closed frames (component < free): 35/37
zero-reach frames: 0/37
 hero(50,68,z0) frame@(41,52) total=627 blocked=491 free=136 free%=21.7% reach=67 closed=True
 hero(97,129,z0) frame@(88,111) total=627 blocked=481 free=146 free%=23.3% reach=42 closed=True
 hero(126,65,z0) frame@(117,49) total=627 blocked=477 free=150 free%=23.9% reach=106 closed=True
 ...
```

```
python3 evidence/framing_stats.py /tmp/ghwork/little.json 19 33
map=/tmp/ghwork/little.json size=36 heroes=2 frame=19x33
free_frac: median=0.450 min=0.150 max=0.750
reach:     median=232 min=1 max=462
closed frames (component < free): 2/2
```

**11 张 evidence 图同算法（19×33）汇总**【已实测，`evidence/stat_ev_*.txt`】：

| 地图 | 尺寸 | 英雄数 | free_frac 中位 | reach 中位 | closed 帧 |
|---|---|---|---|---|---|
| ev_cold | 108 | 3 | 0.947 | 594 | 0/3 |
| ev_h3mapper-sample | 72 | 2 | 0.837 | 524 | 0/2 |
| ev_m_1_7001 | 36 | 2 | 0.762 | 372 | 2/2 |
| ev_m_2_7002 | 72 | 3 | 0.943 | 591 | 0/3 |
| ev_m_3_7003 | 108 | 4 | 0.951 | 596 | 0/4 |
| ev_m_4_7004 | 144 | 2 | 0.949 | 595 | 0/2 |
| ev_m_5_7005 | 72 | 4 | 0.940 | 590 | 0/4 |
| ev_r42b | 72 | 2 | 0.850 | 502 | 2/2 |
| ev_r43 | 72 | 2 | 0.901 | 565 | 0/2 |
| ev_seed43 | 72 | 2 | 0.901 | 565 | 0/2 |
| ev_xl8 | 144 | 8 | 0.843 | 512 | 3/8 |

**全滑动搜索**（Adiado 37 英雄，每组枚举所有包含 hero 的 19×33 窗口并取 reach 最大）【已实测】：

```
best reach: median=63 min=1 max=591
best free:  median=159 min=70 max=591
```

结论：**中心窗口在密林图（Adiado）上过挤（中位 free 24.6%、reach 48），加「滑动窗口」能显著改善（reach 中位 63，最大 591）**；稀疏图上中心窗口已足够（free > 76%）。建议默认「中心窗口 + 滑动搜索兜底」。

### 2.4 取景框尺寸选择

- 约束来自 gohe 现状【已实测】：width 必须奇数且 ≥5，`width*height ≤ 4096`。
- 17×11 = 187（原版战术场）；19×33 = 627（约 3.35× 原版面积，满足任务行「20×34 大一圈」的意图，但 20 是偶数会被 gohe 拒，**用 19 或 21**）；21×33 = 693；19×43 = 817；最大可以到 63×65 = 4095。
- 一个 `hexgrid.Field` 建场上限 4096 格，`neighbors` 表按 `Size()` 线性预计算（`hexgrid.go:107-118`），19×33 毫秒级。【源码】
- 建议记住：**W 取奇数**（19×33 或 21×33）；英雄侧留「攻方」，对面「守方」。

---

## 3. 坐标映射与六边形化

### 3.1 方格 → hex（odd-r）

gohe 战场是 odd-r 偏移六边形：`hex = x + y*W`，`X = hex % W`，`Y = hex / W`，奇数 y 行向**右**缩进半格（`hexgrid.go:206-228`, `120-135`）。战略地图也是方格 (x,y)。

**映射方式**：直接把取景框内的战略方格 `(x-x0, y-y0)` 当作 hex 的 `(col,row)`：

```
hex = (x - x0) + (y - y0) * W      // W 为奇数（19 或 21）
```

- 地图方格是 4 邻域/8 邻域，而 odd-r hex 有 6 邻域方向（`TopLeft, TopRight, Right, BottomRight, BottomLeft, Left`，`hexgrid.go:186`）。**两者邻接不同**：方格 8 邻域的上下方向在 hex 里变成 TopLeft/TopRight（取决于行奇偶），这是「六边形化」的全部代价。
- **双格生物**：gohe 的 `Combatant.Hexes(pos)` 已有「双格占 pos 与 pos±1」的约定（`damage.go:315`，`hexgrid.go:378-400` `UnitHexes`），左右横向占 2 格 `pos` 与 `pos-1`（攻方）或 `pos+1`（守方）。放到战略取景框里同样成立：**一个双格生物占战略地图相邻两格 = 两个 hex**；摆放时两格都必须 `blocked==false`（`battle.New` 现有默认布阵不检查障碍，这是需要补的接缝）。
- 建议**不**把战略 8 邻域直接画到 hex 6 邻域上（否则出现「斜向一步变两步」的不一致）；更简单：**取景框就是 hex 场**，战略地图只提供「这一格是什么地形 / 是否被对象挡住 / 有没有事件对象」。战略层寻路仍用自己的 8 邻域（见 §6），战术层用 hex 6 邻域。

### 3.2 ASCII 快照（真图 Adiado，取景框 19×33）

取英雄 `(127,122,z0)`（Adiado 中 reach 最大的窗口之一），`x0=118,y0=106`：

```
# = blocked (对象 passability 位图 ∪ 水面)
. = free 且与英雄连通（BFS 可达）
o = free 但被阻断（不可达）
H = 英雄所在格
```
```
y=106 ######...##########
y=107 ####...#...########
y=108 ###..##........###.
y=109 #######.###.....#..
y=110 #######.#####.....#
y=111 #######............
y=112 ######....##.#..###
y=113 ###....####..#.####
y=114 ###..########..####
y=115 ###..#######..#####
y=116 ###.#######..######
y=117 #....##############
y=118 ..##.##############
y=119 #....##############
y=120 ##..###############
y=121 ##.################
y=122 ........#H....##.#.
y=123 ###................
y=124 #############.....#
y=125 oooo###############
y=126 ###################
y=127 oooo###############
y=128 ###o###############
y=129 oooo###############
y=130 ###################
y=131 oooooooo#oooooooo##
y=132 ################o##
y=133 ###oooooooooooooo##
y=134 ###################
y=135 ###oooooooooooooooo
y=136 #################o#
y=137 #################o#
y=138 #################o#
```
该帧统计：total=627，blocked=443（其中水面 18、对象 425），free=184，reach=121。帧内地形：草(2)=609 格、水(8)=18 格；帧内造成阻挡的对象类：`IMPASSABLE_TREES2(199) 44`、`IMPASSABLE_GRASSHILLS(208) 29`、`IMPASSABLE_MOUNTAIN(134) 26`、`IMPASSABLE_SWAMPFOLIAGE(211) 25`、`RESOURCE(79) 16`、`IMPASSABLE_SHRUB(150) 15`、`MONSTER(54) 10`、`CAMPFIRE(12) 10`、`IMPASSABLE_FLOWERS(120) 7`、`IMPASSABLE_LAKE(126) 6`、`IMPASSABLE_MANDRAKE(131) 6`、`IMPASSABLE_PINETREES(137) 4`。【已实测】

### 3.3 JSON 快照

完整 627 格 JSON（每格 `{x,y,blocked,terrain,river,road}`）已落盘：
`/home/nick/.gopi/sessions/01a2c0ec-c160-7bfb-b52a-8901b1c45739/evidence/frame-adiado-127-122-19x33.json`（68346 B）。结构：
```json
{"map":"Adiado.h3m","map_size":144,"level":0,
 "frame":{"x0":118,"y0":106,"width":19,"height":33},
 "anchor":{"x":127,"y":122},
 "cells":[[{"x":118,"y":106,"blocked":true,"terrain":2,"river":0,"road":0}, ...], ...]}
```

---

## 4. 障碍与地形

### 4.1 哪些对象算「阻挡」

**实测口径**：对象模板 `passability` 位图的 0 位（6×8 展开到地图）一律算阻挡——**这是 VCMI/h3mtxt 的通用口令，不是按对象类白名单**。Adiado z0 对象阻挡的对象类 top：`IMPASSABLE_MOUNTAIN 1319`、`IMPASSABLE_TREES2 921`、`MONSTER 744`、`RESOURCE 681`、`IMPASSABLE_SUBTERRANEANROCKS 556`、`IMPASSABLE_ROCK 531`、`CAMPFIRE 518`、`IMPASSABLE_MUSHROOMS 264`、`IMPASSABLE_GRASSHILLS 240`、`IMPASSABLE_SWAMPFOLIAGE 218`…【已实测，Adiado 全图对象类计数】

注意「可互动/可站立」与「阻挡」的区别：
- 怪物（MONSTER 54）在战略地图**是可进入/可攻击的**（占 1 格，位图 0 位标为 blocked，但站上去是触发战斗），资源（RESOURCE 79）、篝火（CAMPFIRE 12）同理。
- 在 GH 取景框里需要两套语义：**「阻挡类」= 完全不可通行（山/树/岩石/水）** vs **「可交互类」= 阻挡但可被站上去触发（怪物/资源/篝火/宝物）**。当前实测数据里对象只有一个 passability 位图，**可交互类由 `object_class` 区分**：
  - 「阻挡且可交互」：MONSTER(54)、RANDOM_MONSTER(71)、RESOURCE(79)、RANDOM_RESOURCE(76)、CAMPFIRE(12)、TREASURE_CHEST(101)、ARTIFACT…、MINE(53)、CREATURE_GENERATOR1(17)、EVENT(26)、QUEST_GUARD(215)、MAGIC_WELL 等
  - 「纯阻挡」：全部 `IMPASSABLE_*` 类、ROCK、MOUNTAIN、LAKE、CRATER、FLOWERS 等。
  - 选取时**纯阻挡**进 `blocked`，**可交互**建议按需（若取景框要当纯战场，可交互物也当阻挡或清空——见 §8 风险，需要设计决定）。

### 4.2 映射到战术层

gohe 现有的障碍表达：`hexgrid.BuildAccessibility(stackHexes, obstacles []Hex)` 把 `obstacles` 标成 `AccObstacle=3`（`hexgrid.go:546-559`），`Reachability` BFS 遇非 `AccAccessible` 即停（`hexgrid.go:598-640`）。但 **`battle.ReachableHexes` 目前传的是 `nil` 障碍**：

```go
func (b *Battle) ReachableHexes(s *Stack) ([]int, []hexgrid.Hex) {
    acc := b.Field.BuildAccessibility(b.HexesOccupied(s), nil)   // ← 障碍写死 nil
```

【源码 `battle.go:259-267`】——这是 GH 最重要的一根接缝：把 `nil` 换成 `b.Obstacles`（`[]hexgrid.Hex`，由取景框 blocked 位图转换）。

- 战术层「不可通行 hex」= `AccObstacle`；`console` 需要新 token（例如 `###` 已用于边列，障碍用 `"###"` 会撞，建议 `" # "` 或 `"^_^"` 3 字符 token）——这是 console 的接缝。
- 地形（§4.3）在战术层**不影响 `Reachability` 的每步代价**（gohe 的 BFS 是 1 格/步），若要地形惩罚进战术层需把 BFS 换成加权 Dijkstra（当前 `Reachability` 是 BFS，`hexgrid.go:617-637`）——建议第一阶段**不做**，因为原版战术场速度不受地形影响，只受「原生地形 +1」加成（§4.3）。

### 4.3 地形类型怎么影响移动力与地形惩罚

**VCMI 源码数值**（`config/terrains.json`，读 JSON 确认）【源码】：

| terrain_type | 名称 | 战略 moveCost | 原生战斗背景（battleFields） |
|---|---|---|---|
| 0 | dirt | 100 | dirt_birches / dirt_hills / dirt_pines |
| 1 | sand | 150 | sand_mesas |
| 2 | grass | 100 | grass_hills / grass_pines |
| 3 | snow | 150 | snow_mountains / snow_trees |
| 4 | swamp | 175 | swamp_trees |
| 5 | rough | 125 | rough |
| 6 | subterranean | 100 | subterranean |
| 7 | lava | 100 | lava |
| 8 | water | 100 | ship（不可通行） |
| 9 | rock | -1（不可通行） | rocklands |

道路（`config/roads.json`）：dirtRoad 75、gravelRoad 65、cobblestoneRoad 50（源/目标都有路时取源道路代价，`CPathfinder.cpp:725-727`）。

**战术战斗内**：VCMI 的 `BattleInfo.cpp:410-423` 给「站在原生地形上的本族生物」加 `STACKS_SPEED +1`、`PRIMARY_SKILL ATTACK +1`、`DEFENSE +1`（仅当战场背景没有 `BLOCK_NATIVE_TERRAIN_BONUS`）。gohe 目前的 `Battle` 没有 terrain 字段，`damage.Combatant` 没有原生地形加成——**GH 的第一版可以只记地形类型供后续用，不改伤害/速度**（不破坏 complex-demo 回归）。

**河流**：`river_type != 0` 的格在战略上是阻挡还是可穿越？VCMI 中河流不可通行（`getTileUnchecked` 的 passable 由 terrain 决定，river 是 tile 上的水体；原版 river 是障碍）。本报告**未实测** river 对 blocked 的贡献（当前 blocked 只用了 water terrain + 对象位图）——列做风险项；Adiado z0 river != 0 共 324 格（见 §8）。

【已实测】Adiado z0 地形分布：grass 5727、rough 3479、water 3187、swamp 2957、lava 2039、snow 1994、dirt 786、sand 567。

---

## 5. 战术（布阵）阶段

### 5.1 攻守方向与场地边缘

- 取景框是一块矩形（19 宽 × 33 高，或 21×33）；**攻方（attacker）放在西侧（x 小的一侧），守方（defender）放在东侧（x 大的一侧）**——与 gohe `scaledLayouts` 的约定一致：攻方锚列 `x=1`、守方锚列 `x=w-2`、中行 `(h-1)/2`（`hexgrid.go:732-790`）。【源码】
- 哪一侧是攻方？**英雄是攻方**（英雄主动走向目标时，hero 为 attacker；按行军中「谁发起战斗谁是攻方」）。守方是战场上的野怪/驻军——**MVP 可让取景框内最近的 MONSTER 对象当守方**，或由场景 JSON 显式指定（`sideB` 的位图/坐标）。
- 如果英雄坐标在窗口中央（§2 的中心窗口），攻方不应从中央出发——**建议把窗口整体平移到「英雄靠近左缘（x=1..3）、右侧 Y 方向留出纵深」**，即：
  ```
  x0 = clamp(cx - 1, 0, ms-W); y0 = clamp(cy - H/2, 0, ms-H)
  ```
  这样攻方起始列落在取景框左缘附近（hex x=1），与 `scaledLayouts` 的攻方锚列一致；而滑动搜索仍可在「无英雄约束」的维度上找通达性好的窗口。

### 5.2 「边缘 2 格宽任意布阵」在取景框里的定义

**VCMI 源码**（`BattleInfo.cpp:427-467`、`CBattleInfoCallback.cpp:1532-1545`、`config/skills.json:596-630`）【源码】：

- 技能 `tactics` 的 bonus：`BEFORE_BATTLE_REPOSITION` 与 `BEFORE_BATTLE_REPOSITION_BLOCK`：basic=2、advanced=4、expert=6（`skills.json:611-627`）。
- `tacticsSkillDiffAttacker = battleRepositionHex[ATTACKER] - battleRepositionHexBlock[DEFENDER]`；`tacticsSkillDiffDefender = battleRepositionHex[DEFENDER] - battleRepositionHexBlock[ATTACKER]`。
- `if layout.tacticsAllowed`: 若攻方差值 > 0 → `tacticsSide=ATTACKER, tacticDistance = 1 + tacticsSkillDiffAttacker`；否则若守方差值 > 0 → `tacticsSide=DEFENDER, tacticDistance = 1 + tacticsSkillDiffDefender`；否则 0。（双战术未实现，`BattleInfo.cpp:451-452` 有 warn。）
- `isInTacticRange(dest)`（`CBattleInfoCallback.cpp:1532-1545`）：
  ```
  ATTACKER: dest.x > 0 && dest.x <= dist
  DEFENDER: dest.x < BFIELD_WIDTH-1 && dest.x >= BFIELD_WIDTH - dist - 1
  ```
  换成取景框宽 `W`：攻方 `1 ≤ x ≤ dist`，守方 `W-1-dist ≤ x ≤ W-2`（边列 x=0 与 x=W-1 不可进入，`Available()` 排除）。

所以「边缘 2 格宽」= 无战术技能时 `tacticDistance = 0`（不能动）？——不对：`tacticDistance = 1 + diff`，无 tactics 技能则 diff=0 不进任何分支、`tacticDistance=0`。**原版无战术技能的英雄不能布阵**；`tacticDistance=1`（basic 技能 +2 的差值需对手无阻断）→ 实际 expert(6) 攻方 → dist=7 列宽可动。这比任务的「边缘 2 格宽」大得多。**结论：布阵宽度 = `tacticDistance` 列（含边缘列到 dist 列），不是固定 2 格**；「2 格」只是任务描述里的近似。给出公式，默认 `tacticsAllowed=true`（`gameConfig.json:658`），gohe 的 hero JSON 里有 `tactics` 技能字段（complex-demo heroA 有 `tactics: advanced`）。【已实测 complex-demo.json 含 "tactics": "advanced"】

### 5.3 两格生物与单格生物的放置规则

- 单格生物占 1 hex：起始格必须 `available && !blocked && !被占`。
- 双格生物（`Creature.DoubleWide`）占 2 相邻 hex：`UnitHexes(pos, doubleWide, side)` = 攻方 `{pos, pos-1}`、守方 `{pos, pos+1}`（`hexgrid.go:378-400`）。**两格都必须 `available` 且 `!blocked` 且不与其他栈重叠**；攻方放在取景框左缘时 `pos` 的 x 必须 ≥2（否则 `pos-1` 落到边列 x=0，`Available()` 为 false）。
- 布阵区任一格不能与障碍重叠：**先用取景框的 `blocked` 位图过滤掉不可站立的格**，再在这个子集上按 VCMI 的 `DefaultPositions`/`scaledLayouts` 取前 N 个槽位；若槽位被障碍占，顺延到下一个可用格（需定义顺延策略，MVP 可从简：该槽位丢弃，由 `PlaceStacks` 在战术范围内找最近空位）。【推断——待实现验证】
- 「为什么取景框比 17×11 大是合理的」：布阵宽度由 `tacticDistance` 决定（最大 7 列），17×11 的宽已够；取景框做大主要是**纵深**（33 行 = 3×11）——给真实障碍（森林/山）留出能改变「哪条路能走」的空间，与 17×11 的抽象空地一致；行数大不影响布阵宽度公式（只影响每方 7 个槽的纵向间距，`scaledLayouts` 用外行 0/h-1 与中行）。

---

## 6. 寻路统一

### 6.1 两套现状

| 维度 | 战略地图（VCMI `lib/pathfinder/CPathfinder.cpp`） | 战术六边形（gohe `hexgrid.Reachability`） |
|---|---|---|
| 邻接 | **8 邻域**（`dirs` 数组：±1,+0, ±0,+1, ±1,±1；`CPathfinder.cpp:602-609`） | **6 邻域**（`HexagonalDirections`；`hexgrid.go:186`） |
| 步代价 | 地形 `moveCost`（dirt/grass 100、sand/snow 150、swamp 175、rough 125……）、道路 75/65/50、对角 ×√2（`CPathfinder.cpp:701-708`） | 每步 1（BFS 层数，`hexgrid.go:598-640`）；飞行 = 距离（`hexgrid.go:610-615`） |
| 输出 | 路径节点 + 剩余移动力（回合规划，可跨回合） | `dist []int` + `pred []Hex`，再用 `AvailableHexes(dist, speed)` 截断 |
| 障碍 | tile passable + 对象 visitable/blockVisit（`getNeighbours` 只看 terrain passable；对象可访问性在 `calculateNeighbourTiles` 过滤） | `accessibility` 数组（`AccObstacle`, `AliveStack`, `SideColumn`, `Gate`） |

**【已实测源码结论】邻接和代价都不同，不能直接共用一套 BFS。**

### 6.2 可复用的统一接口

建议在 gohe 新加一个不依赖图的通用接口（或放在 `hexgrid` 旁边的新包 `internal/battlesim/path`），两套算法各自实现它：

```go
// Grid 是任意格子图（战略方格 或 战术 hex），调用方提供：
type Grid interface {
    Size() int
    Neighbors(id int, out []int) []int     // 邻接（8 邻域 或 6 邻域，由实现决定）
    StepCost(from, to int) int             // 步代价（战术=1，战略=地形/道路/对角折算）
    Blocked(id int) bool                   // 是否不可进入（障碍/水面/边列）
}

// ShortestPath 是通用 Dijkstra（战术层用 BFS 等价：StepCost==1）
func ShortestPath(g Grid, from int, maxCost int) (dist []int, pred []int)
```

- **统一的只有接口与调用方语义（可达集 + 前驱），算法可以换**：战术层可保留 `hexgrid.Reachability` 的 BFS（更快、与 VCMI hex 行为一致），战略层用 Dijkstra（`StepCost` 不同）。若一开始就统一为 Dijkstra，则 17×11 的战术结果与现在字节级一致吗？代价都是 1 时 Dijkstra 等价 BFS（但 tie-break 可能不同）——**建议不改 `Reachability` 的现有 BFS**，另建 `ShortestPath` 供战略层与后续「地形惩罚版」用，避免回归风险。
- 现有 `hexgrid.Reachability` 的 `dist`/`pred` 返回签名与 `ShortestPath` 一致，可直接把 `Grid` 适配器包在 `Field` 外面（`Neighbors` 用 `Field.NeighbouringTiles` + `HexAccessible`）。
- 代价单位：战略层 moveCost 以 100=1 格为基准（dirt 100）；战术层步长 1 格 = 1 步；统一接口用 int 代价，调用方决定单位；`AvailableHexes(dist, speed)` 保留。
- 飞行：战略 FOG/飞行可复用 `Field.Distance`（hex 距离），方格图上则用 Chebyshev/Manhattan 距离——也不共用算法，只共用接口。

---

## 7. 与 gohe 现有代码的接缝与工作量

### 7.1 文件/函数清单

| 文件 | 现状（行号） | GH 需要做什么 | 工作量 |
|---|---|---|---|
| `internal/battlesim/hexgrid/hexgrid.go` | `NewField(Geometry)`（103）、`BuildAccessibility(stackHexes, obstacles)`（546）、`Reachability`（598） | **已支持任意奇数 W×H**（`scaledLayouts` 自动生成布阵槽位）；需新加**「取景框 blocked 位图 → []Hex 障碍」的转换**（或直接在调用方做），`MaxSize=4096` 保持不变 | 小 |
| `internal/battlesim/battle/battle.go` | `Options`（27-44）、`New`（122）用 `field.DefaultPositions`、`ReachableHexes` 传 `nil` 障碍（260） | ① `Options` 加 `Obstacles []hexgrid.Hex`（或 `FieldLayout` 带 blocked）；② `ReachableHexes` 用 `b.Obstacles`；③ `New` 布阵按「障碍过滤 + tactics 范围」；④ `Battle` 存障碍供 console/log 用 | 中 |
| `internal/battlesim/scenario/scenario.go` | `Spec`（23-52）有 `width/height/cell_width`；`Options()` 建 Field（85-88） | 加 `map_frame`/`terrain_frame` JSON 段：`{blocked:[...], terrain:[...]}` 或 `{h3m_frame:{x0,y0,w,h,...}}`；加 `obstacles` 字段 | 中 |
| `internal/battlesim/console/console.go` | `tok*` 常量（53-59）、`RenderStyle`（69） | 加障碍 token（如 `" # "`），`RenderStyle` 接受障碍集（从 `Battle` 读） | 小 |
| `internal/battlesim/cli/cli.go` | `--width/--height/--cell-width`（60-64） | 加 `--terrain-frame`（或 `--h3m-frame`）读 JSON 帧文件，或 `--h3m <path> --hero x,y` 走新包 | 小-中 |
| 新增 `internal/battlesim/h3m/` | 无 | 零依赖 Go 解析 `.h3m` SoD format 28：gzip/头/地图尺寸/terrain/objects_templates（passability 位图）/objects（坐标+template_idx+class）/heroes | **大（2-4 天）** |

### 7.2 现有回归基线（不改行为）

- `go test ./internal/battlesim/... -count=1` 7 包全绿【已实测】。
- **注意**：briefing 写的「complex-demo 仍 winner=A rounds=1 aliveA=10 aliveB=0」与实测不符——`complex-demo.json` 实测：
  ```
  ./bin/h3sim run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii
  == result: winner=A rounds=6 aliveA=228 aliveB=0 ==
  ```
  而 `{"sideA":[[13,10]],"sideB":[[1,100]]}`（`scenario_test.go:21` 的 Archangel vs Halberdier 最小场景）实测 `winner=A rounds=1 aliveA=10 aliveB=0`。**两个不同场景**；简报里的数字属于后者。本报告不改 gohe 代码，两条都实测留档（`evidence/complex-demo-before.txt`、§7.2 命令）。

### 7.3 为什么不用 VCMI 的 h3m 解析

`h3mtxt` 是 C++ 二进制（`/home/nick/workspace/h3m-i18n/mapgen-research/h3mtxt-src/verify/h3mtxt`），gohe 要求**零依赖 Go 标准库**且不链接外部二进制。Go 标准库自带 `compress/gzip`，h3m 的 SoD 格式是 `format=28` + 若干定长/字符串字段，可以纯 Go 读；h3mtxt 的 `doc/h3m_specification.MD` 与 `H3MReader/readMap.cpp` 可作规格参考（clean-room 只读规格，不复制代码）。工作量主要在 objects 变长部分（按 `template_idx` 解析每个对象的 properties，`readObject.cpp`）。

---

## 8. 首批 roadmap 子任务（3-6 条，可执行）

按依赖顺序（顺序即提交顺序）：

1. **[R1] `hexgrid` 障碍接入 + `battle.Options.Obstacles`**
   - 内容：`battle.Options` 加 `Obstacles []hexgrid.Hex`；`ReachableHexes` 用它（替换 `nil`）；`New` 在布阵时过滤障碍格；`console` 渲染障碍 token；新增最小回归测试（17×11 默认场插 1 障碍，某栈可达格数减少且 complex-demo 逐字节不变）。
   - 验收：`go test ./internal/battlesim/...` 全绿；`complex-demo` 输出与基线 `evidence/complex-demo-before.txt` 逐字节 `cmp` 相同；新测试用 `--width 19 --height 33` + 障碍跑通。
   - 工作量：小-中。

2. **[R2] 取景框 JSON → scenario 输入**
   - 内容：`scenario.Spec` 加 `frame` 段（`width,height,x0,y0,blocked[]`；`blocked` 可为 hex 索引列表或按行字符串）；`cli` 加 `--frame file.json`；`hexgrid.NewField(19,33)` 建场、障碍注入 `Options.Obstacles`。
   - 验收：用 `evidence/frame-adiado-127-122-19x33.json` 转成 scenario 帧，`./bin/h3sim run --scenario ... --ascii` 输出 19 列 × 33 行且障碍 token 与帧 JSON 一致（脚本比对 0 mismatch）。
   - 工作量：中。

3. **[R3] 纯 Go `.h3m` 解析包（SoD 28）**
   - 内容：`internal/battlesim/h3m`：`Open(path) (*Map, error)`（gzip 自动解）；`Map{Size, Levels, Tiles[z][y][x]Tile, Templates, Objects, Heroes}`；`passability` 6×8 位图与对象类；写单元测试用 `Adiado.h3m`/`Little Labyrinth.h3m` 断言 `Size=144/36`、英雄数 37/2、heroes 坐标 `(50,68,0)` 等。
   - 验收：`go test ./internal/battlesim/h3m/` 通过；解析出的 9422 对象数、909 模板数与 h3mtxt JSON 实测一致（见 §2.1）。
   - 工作量：大（2-4 天）。

4. **[R4] 取景算法 + 布阵阶段（tactics）**
   - 内容：`h3m` → 取景 19×33（中心窗口 + 滑动搜索兜底）；攻方=英雄侧 x=1 锚列；`tacticDistance = 1 + tactics技能值差值`（读 hero JSON 的 `tactics` 技能，basic=2/adv=4/expert=6 的 VCMI 表）；布阵区 = `1 ≤ x ≤ dist`（攻方）；双格生物 2 格都须 free；`PlaceStacks` 遇障碍顺延。
   - 验收：对 Adiado 37 英雄跑取景统计输出（同 §2.3 数值：中位 free 0.246 / reach 48 / 全滑动 reach 中位 63）；布阵 API 返回 7 槽全部在范围内且不与障碍重叠（单元测试）。
   - 工作量：中。

5. **[R5] 统一寻路接口 `path.ShortestPath(Grid)`**
   - 内容：新包 `internal/battlesim/path`：`Grid` 接口 + Dijkstra（`StepCost`）；适配器 `hexgrid.Field`（6 邻域、代价 1）与战略方格（8 邻域、地形/道路 moveCost、对角 ×√2）；不替换既有 `Reachability`。
   - 验收：单测 Dijkstra 与 `hexgrid.Reachability` 在 17×11、19×33 上 dist 数组逐元素一致（StepCost=1 时）；战略方格测试用 VCMI 数值（dirt 100、sand 150、swamp 175、road 75、对角 ×√2）。
   - 工作量：中。

6. **[R6] 战略-战术打一场的最小端到端 demo（docs + 测试数据）**
   - 内容：`scripts/gh-demo`（或 Go 测试）读 `Little Labyrinth.h3m` → 取英雄附近 19×33 → 用英雄携带的 7 支兵（`properties.creatures[] type/quantity` 的 creature id 映射到 gohe creatures.json）当 sideA、最近 MONSTER 对象当 sideB → 跑一局 → 输出 ASCII + result。
   - 验收：一个可复现命令产出 `winner=... rounds=...` 与 19×33 ASCII（障碍显示 `#`），并在 devdoc 记下实测输出。
   - 工作量：中。

**顺序理由**：R1/R2 不改 h3m 解析就能做（用取景 JSON 代替真图）；R3 是独立大件；R4 依赖 R2+R3；R5 与 R1 独立；R6 收口。

---

## 9. 风险与不确定处（已实测 / 未实测 / 推断）

| # | 事项 | 状态 | 说明 |
|---|---|---|---|
| 1 | h3m JSON 带 `//` 注释 | 已实测 | `json.load` 直接报 `Expecting property name enclosed in double quotes: line 2 column 17`；必须先剥注释（`evidence/frame.py` 已做） |
| 2 | 取景宽必须奇数 | 已实测 | `--width 20` 报 `width 20 must be odd and >= 5` |
| 3 | 场地上限 4096 格 | 已实测 | 65×65 报 `exceeds the 4096-hex limit (overflow)` |
| 4 | hero 锚点被相邻对象位图判 blocked | **已实测（现象）/未确认（原因）** | Adiado 37 英雄中 16 个、Little 2 个中 1 个的坐标格被别的对象（如 `avlswtr7.def` 树）的 passability 0 位覆盖；adidao 中 8 个英雄与另一个对象完全同坐标。可能是地图本身叠放或位图约定有偏（我们按 h3mtxt Minimap.cpp 的 `x-(7-col),y-(5-row)` 约定）。**实跑前必须把 hero 自身格强制清为可通行**（`framing_stats.py` 已这样做）；原因未定，别再按「hero 格一定可通行」做假设。 |
| 5 | 阻挡判定是否含河流 | 未实测 | 目前 blocked 只有 water terrain(8)+对象位图+边界；Adiado z0 有 324 格 `river_type != 0`，VCMI 是否把河当阻挡未查。 |
| 6 | 可交互对象当阻挡还是清空 | **推断（设计决定）** | 怪物/资源/篝火/城堡入口在战略上可站但位图 0 位是 blocked。若把可交互类也当障碍，战场会缺掉「守方位置」；建议 R4 里按 `object_class` 区分「纯阻挡」与「可站可交互」，但值与取舍需 nick/设计确认。 |
| 7 | VCMI 原版战斗障碍是随机生成 | 源码 | `BattleInfo.cpp:220-320`：`tilesToBlock = r.rand(5,12)`，与战略地图无关；所以 GH 的「真实障碍」是**新语义**，没有 VCMI oracle 可对齐，只能以「取景框=战略地图」的自定规则为准。 |
| 8 | 地形对战术内速度的影响 | 源码 | VCMI 战术内只有「原生地形 +1 速度/+1 攻/+1 防」（`BattleInfo.cpp:410-423`），没有 terrain moveCost；战略 terrain moveCost 只在战略寻路用。gohe 目前没有原生地形加成。 |
| 9 | 布阵宽度不是固定 2 格 | 源码 | `tacticDistance = 1 + tactics技能值差值`（basic 2/adv 4/expert 6 → dist 3/5/7），`isInTacticRange` 用 `dist`；无 tactics 技能 → `tacticDistance=0`（不能布阵）。任务描述的「边缘 2 格宽」是近似。 |
| 10 | 寻路不能直接统一算法 | 源码 + 推断 | 战略 8 邻域 + 地形/道路/对角×√2（`CPathfinder.cpp:602-609,701-708,725-740`）；战术 6 邻域 + 步=1（`hexgrid.go:186,598-640`）。统一接口（§6.2）可行，统一算法不行。 |
| 11 | complex-demo 数字与 briefing 不一致 | 已实测 | briefing 写 `rounds=1 aliveA=10 aliveB=0`；`complex-demo.json` 实测 `winner=A rounds=6 aliveA=228 aliveB=0`，该数字属于最小场景 `{"sideA":[[13,10]],"sideB":[[1,100]]}`（`scenario_test.go:21`）。 |
| 12 | 默认布阵不检查障碍 | 源码 | `battle.New` 直接 `field.DefaultPositions(...)` 赋位置（`battle.go:149-166`），不查 `blocked`；R1/R4 必须补。 |
| 13 | 大图（>4096 格） | 源码 | `hexgrid.MaxSize=4096`；更大取景框需要分块或新索引，是后续里程碑。 |

---

## 10. 复现命令清单（本报告全部数字的来源）

```bash
# 1) 转真图 h3m → JSON（h3mtxt，带 // 注释）
/home/nick/workspace/h3m-i18n/mapgen-research/h3mtxt-src/verify/h3mtxt \
   "/home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m" /tmp/ghwork/adiado.json
/home/nick/workspace/h3m-i18n/mapgen-research/h3mtxt-src/verify/h3mtxt \
   "/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m" /tmp/ghwork/little.json

# 2) 取景统计（中心窗口 19×33）
python3 /home/nick/.gopi/sessions/01a2c0ec-c160-7bfb-b52a-8901b1c45739/evidence/framing_stats.py /tmp/ghwork/adiado.json 19 33

# 3) gohe 回归 + 自定义尺寸
cd /home/nick/workspace/01a2c0ec-c160-7bfb-b52a-8901b1c45739
make build && go test ./internal/battlesim/... -count=1
./bin/h3sim run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii | grep "== result"
./bin/h3sim run --scenario /tmp/ghwork/s19.json --ascii | tail -1
./bin/h3sim run --scenario /tmp/ghwork/aa.json --width 20 --height 34   # 预期 rc=1 奇数宽报错
```

证据文件（`/home/nick/.gopi/sessions/01a2c0ec-c160-7bfb-b52a-8901b1c45739/evidence/`）：
`frame.py`（h3mtxt JSON 剥注释 + 位图展开 + BFS）、`framing_stats.py`、`stat_adiado_19x33.txt`、`stat_little_19x33.txt`、`stat_ev_*.txt`（11 张 evidence 图）、`frame-adiado-127-122-19x33.json`（627 格 JSON 快照）、`run-19x33.txt`、`complex-demo-before.txt`、`run-19x33` 场景 `/tmp/ghwork/s19.json`。
