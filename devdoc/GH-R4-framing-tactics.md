<!-- doc-class: current -->
# GH R4 — 取景算法（19×33 中心 + 滑动搜索兜底）+ 战术布阵（tacticDistance / 攻守布阵区 / 障碍顺延）

- 任务行：`01a2c186-cc9e-788d-a788-ebaf67216780`
- 基线：`fbbefed`（R3 pure-Go h3m parser）
- 上游研究：`devdoc/GH-strategy-map-battlefield-study.md`（§2.3 取景数字、§5 战术布阵）
- 实现：`internal/battlesim/h3m/frame.go`（取景）、`internal/battlesim/h3m/tactics.go`（布阵）、
  `internal/battlesim/cli/frame.go`（`h3sim frame` 子命令）
- 测试：`internal/battlesim/h3m/frame_tactics_test.go`、`internal/battlesim/cli/cli_test.go`
- 证据：`/home/nick/.gopi/sessions/01a2c186-cc9e-788d-a788-ebaf67216780/evidence/`

## 1. 取景算法（h3m/frame.go）

给定英雄 (cx, cy, z) 和目标框 W×H（默认 19×33，W 必须奇数以满足 hexgrid.NewField）：

1. **blocked 掩码** `ComputeBlocked(m)`：三级并集
   - 对象模板 `Template.Passability` 6×8 位图的 0 位展开到地图坐标；
     对象坐标 = 精灵右下格（row5 col7），`tx = obj.X-(7-col)`，`ty = obj.Y-(5-row)`；
     锚点出界的地图对象整条跳过（与 §2.3 的 frame.py 口径一致；Little Labyrinth 有 21 个此类条目）。
   - 水面 terrain 8（`TerrainWater`）整格 blocked。
   - 地图边界：`Blocked.At` 对越界 (x,y,z) 返回 true，BFS 不离开窗口。
2. **中心窗口** `CenterFrame(m, b, cx, cy, z, W, H)`：
   `X0 = clamp(cx-W/2, 0, Size-W)`，`Y0 = clamp(cy-H/2, 0, Size-H)`；
   英雄自身格强制可站立（§9 风险 4：Adiado 16/37 英雄锚点被邻对象位图覆盖）。
3. **连通性** `Frame.Reach()`：从英雄格 4 邻域 BFS（避开 blocked），返回可达格数；
   `Frame.Free()` = 窗口内非 blocked 格数；`Closed() = Reach < Free`。
4. **滑动兜底** `SlidingBest(m, b, cx, cy, z, W, H)`：枚举**所有包含英雄**的 W×H 窗口
   （x0 ∈ [max(0,cx-W+1), min(cx,Size-W)]，y0 同理），取 Reach 最大者，并列取先遇到者。
   `FrameFor`：中心窗口未闭锁 → 用它；闭锁 → 用滑动最优。
5. 输出 `Frame{X0,Y0,W,H,Z,CX,CY,Cells}`；`Rows()` 渲染 `#`/`.`/`H`；
   `ScenarioFrameDocument()` 生成 scenario frame JSON（blocked 为 33 条 19 字符行字符串，直喂 R2 的 `--frame`）。

## 2. 战术布阵（h3m/tactics.go）

- **tacticDistance = 1 + 本方 tactics 技能值 − 对方 tactics 阻断值**（差值 > 0 才能布阵，否则 0）：
  - 技能值表 basic=2 / advanced=4 / expert=6（VCMI `config/skills.json:540-577`，
    `BEFORE_BATTLE_REPOSITION` / `BEFORE_BATTLE_REPOSITION_BLOCK`，本机实测文件
    `/home/nick/workspace/vcmi-install/share/vcmi/config/skills.json`）。
  - `tacticDistance = 1 + diff` 出处 VCMI `lib/battle/BattleInfo.cpp:457`（`tacticsSkillDiffAttacker`）；
    `TacticDistance(ownLevel, otherLevel)`，`TacticSide(att, def)` 先判攻方再判守方（`BattleInfo.cpp:451-460`）。
  - 数值：无 0；basic 对无技能 → 3；advanced → 5；expert → 7。
- **布阵区**（VCMI `lib/CBattleInfoCallback.cpp:1532` `isInTacticRange`，换算到取景窗宽 W）：
  - 攻方 `1 ≤ x ≤ dist`
  - 守方 `W-1-dist ≤ x ≤ W-2`（19 宽 expert → 守方 11..17）
  - 边列 x=0、x=W-1 永不在范围内。`TacticRange(side, W, dist)` / `InTacticRange`。
- **布阵 `Deploy(f *Frame, side, dist, slots []Slot) ([]hexgrid.Hex, error)`**：
  - 默认槽位 = `hexgrid.NewField(W,H)` 上该侧 loose 布局前 N 槽（攻方锚列 x=1、守方 x=W-2、中行 (H-1)/2）。
  - 槽位合格判据：`Available`（非边列）+ 非障碍 + 未被先占栈占用 + 在布阵区内；
    双格生物（`Slot.DoubleWide`）用 `hexgrid.UnitHexes(pos,true,side)` = 攻方 {pos,pos-1} / 守方 {pos,pos+1}，
    **两格都须满足**上述判据（所以攻方双格最低 x=2，守方双格最高 x=W-3）。
  - 遇障碍/出范围 → 在布阵区内按 hex 距离最近（离默认槽最近、并列取扫描序）顺延；
    区内无格可放 → `ErrNoDeploymentCell`；框非合法战场 → `ErrBadFrame`。

## 3. Adiado 37 英雄取景统计（与 §2.3 对比）

命令（`make build` 后）：

    ./bin/h3sim frame /home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m --stats --size 19x33

输出（证据 `evidence/adiado_stats.txt`）：

```
map="Adiado" size=144 heroes=37 frame=19x33
free_frac: median=0.246 min=0.139 max=0.882
reach:     median=48 min=1 max=522
closed frames (component < free): 35/37
sliding best reach: median=63 min=1 max=591
sliding best free:  median=159 min=70 max=591
```

| 指标 | §2.3（h3mtxt JSON + Python） | 本实现（纯 Go h3m 解析） | 差异 |
|---|---|---|---|
| 中心 free_frac 中位 | 0.246 | 0.246 | 0 |
| 中心 free_frac min/max | 0.139 / 0.882 | 0.139 / 0.882 | 0 |
| 中心 reach 中位 | 48 | 48 | 0 |
| 中心 reach min/max | 1 / 522 | 1 / 522 | 0 |
| closed 中心帧 | 35/37 | 35/37 | 0 |
| 全滑动 best reach 中位 | 63 | 63 | 0 |
| 全滑动 best reach max | 591 | 591 | 0 |
| 全滑动 best free 中位 | 159 | 159 | 0 |
| 全滑动 best free min/max | 70 / 591 | 70 / 591 | 0 |

Adiado 全部指标逐项一致。单帧交叉核对：hero(127,122,z0) frame@(118,106) total=627 blocked=443 free=184 reach=121，
与 §3.2 ASCII 快照数字一致（测试 `TestAdiadoKnownFrame` 断言）。

**Little Labyrinth 对比**：
本实现 `free_frac median=0.450 min=0.150 max=0.750`、`reach median=232 min=1 max=462`，
与 §2.3 的 `stat_little_19x33.txt` 逐项一致；单帧交叉核对 hero(28,30,z1) frame@(17,3)
free=470 blocked=157 reach=462 也与该文件一致。§2.3 **没有记录 Little 的 sliding 数字**
（sliding_window.py 只跑了 Adiado），本实现输出 sliding best reach median=254 max=506
（best free median=310），属新增数据不是差异。证据 `evidence/little_stats.txt`。

**实现过程中实测的两处差异与处理**：
1. 初版 Go 实现按「逐个位图格丢弃越界格」展开对象，与 Python `frame.py` 的 blocked 掩码
   产生了 26 个格差异（Little Labyrinth z1 中心帧 free 444 vs 470）。对照发现 Python 端
   在对象层先判 `0<=z<levels and 0<=y<ms and 0<=x<ms`，**锚点出界的对象整条跳过**
   （Little 有 21 个 x=36 的对象，36 已越出 36 格地图）。Go 改为同样的对象层跳过，
   修正后 Little（470/462）与 Adiado 全部数字与 §2.3 逐项一致。
2. `complex-demo` 基线验证：`--ascii --trace` 输出里 `attackable targets` 列表的顺序来自
   Go map 遍历，**fbbefed 基线二进制本身每次运行顺序就不固定**（实测 6 次中 1 次另一顺序）。
   对输出做「attackable targets 列表按名字排序」归一化后，fbbefed 基线二进制与本实现输出
   逐字节一致；不归一化时 raw diff 只有该列表顺序这一处（2 个顺序）。
   证据 `evidence/complex-normalized-diff.txt`。

## 4. 布阵单测（7 槽全在范围内且不与障碍重叠）

`frame_tactics_test.go`：
- `TestDeploySevenSlotsInRangeAndObstacleFree`：4 组合（攻/守 × basic/expert），
  布阵区锚列隔行设障碍 + 区中散点障碍，7 槽（含 3 个双格）全部落于布阵区列范围、
  非边列、非障碍、互不重叠，双格的两格都满足。
- `TestDeploySlidesPastObstacle`：默认槽被障碍占 → 顺延到区内其它可站格。
- `TestDeployDoubleWideNeedsBothCells`：攻方双格槽从 x=1 顺延到 x=2（第二格 x=0 是边列不可用），
  守方双格槽从 x=17 顺延到 x=16（第二格 x=18 是边列）。
- `TestDeployErrors`：dist=0 / 区全堵 → `ErrNoDeploymentCell`；偶宽 / nil 框 → `ErrBadFrame`。
- `TestTacticsBonusAndDistance` / `TestTacticRangeAttackerDefender`：技能值 2/4/6、
  dist 1+diff、攻方 1..dist、守方 W-1-dist..W-2 边界。

## 5. CLI：`h3sim frame`

```
./bin/h3sim frame <map.h3m> --stats [--size 19x33] [--json]
./bin/h3sim frame <map.h3m> --hero x,y,z [--size 19x33] [--deploy] [--json]
```

- `--stats`：全部 HERO(class 34) 对象的中心/滑动统计（median/min/max）与每英雄明细（JSON 时含 heroes_list）。
- `--hero`：输出该英雄 19×33 窗口的 free/blocked/reach/closed 与 `#`/`.`/`H` 掩码；
  `--deploy` 追加 `tactics=N`、攻方 7 槽 hex 与守方列范围。
- 真实地图路径由测试 skip-if-missing：`/home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m`、
  `/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m`。

## 6. 验证命令与结果

    make build && go test ./... -count=1   # 8 包 ok, 0 FAIL
    go vet ./...                           # 空输出
    ./bin/h3sim run --scenario internal/battlesim/scenario/testdata/complex-demo.json --ascii --trace
                                           # 与 fbbefed 基线归一化后逐字节 SAME（见 §3 差异 2）

## 7. 未做 / 边界（明确记录）

- 可交互对象（怪物/资源/篝火等）未按 `object_class` 区分：与 §2.2 口径一致，
  模板 passability 0 位一律 blocked。若将来要把怪物当守方位置，需要新 API（研究 §9 风险 6）。
- 河流未计入 blocked（研究 §9 风险 5，仍为未实测项）。
- 布阵只生成位置数组，尚未接入 `battle.New` 的 `PlaceStacks`——R4 的交付是纯 h3m 包的
  取景/布阵 API + CLI；接入 battle 可在后续任务中做（不改变现有 R1/R2 行为）。
- 地形对战术内速度的影响未做（研究 §4.3：战术内只有原生地形 +1，需另立任务）。
