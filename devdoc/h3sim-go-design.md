<!-- doc-class: normative -->

# h3sim — 零依赖 Go 战斗模拟器设计规划书与最小骨架

状态：首版骨架已落地（`internal/battlesim/...` + `cmd/h3sim`），范围为
「最小可运行骨架」，不是完整规则集。本文的每条数字与结论都标注来源：**实测**
（本仓库内跑过的命令与输出）或**推断**（由源码/文档推导，未在本机直接验证）。

## 1. 目标与非目标

### 1.1 目标

1. 在 gopi 仓库内提供**零依赖**（stdlib only、无 CGO、`go.mod` 不加任何
   `require`）的 Heroes III Quick-Battle 无头模拟器：包 `internal/battlesim`
   （hexgrid / damage / battle / console / log / scenario / cli）与可执行
   `cmd/h3sim`。
2. 模块与 Python POC `tools/vcmi_quickbattle`（h3mtxt-fork 仓，commit
   `00ebd14f`，memory #44821）**一一对应**，端口语义逐函数对齐，可做 A/B 差分。
3. 提供 17x11 odd-r 六边形战场的 **ASCII Console 渲染**（栈、行动栈、移动范围、
   攻击范围），用于无图形环境的观察与快照回归。
4. 提供**结构化 JSONL 事件日志**（逐击 damage_min/damage_max/damage、
   defender_left/hp_left、killed，以及 11 攻 + 11 防的逐因子分解）。
5. 输入与 `tools/vcmi_quickbattle/cli.py` **兼容的 headless 场景 JSON**
   （`sideA`/`sideB`/`heroA`/`heroB`/`spellsA`/`spellsB`/`formationA`/
   `formationB`/`max_rounds`，并接受 snake_case 别名），输出事件流 + 最终结果
   （`winner`/`rounds`/`aliveA`/`aliveB`/`stacksA`/`stacksB`）。

### 1.2 非目标（本行明确不做）

- 完整规则集：战争机器/城墙攻城/障碍物布局/龙息与双格横扫/二连击额外目标/
  士气与幸运掷骰/战斗内施法/英雄属性表/生物特技（吸血、火盾、失明等）/
  战场增援——与 `battle.py` 的「NOT modelled」清单一致，Go 端同样不建模。
- 与 VCMI 引擎的逐格逐击完全一致：Python POC 与 VCMI Oracle 的差异归因见
  `01a2b9ff`（Oracle 任务行）；本行只给 Go↔Python 的严格对齐（§8 实测 7 场景
  全一致）。
- 替换或改动 gopi 既有工具/包：不碰 `cmd/agent`、`internal/tools` 等。
- 数据来源再抽取：`creatures.json` 直接取自 Python POC 并原样嵌入，不重新
  抽取维基/VCMI 配置。

## 2. 架构

```
cmd/h3sim/main.go            进程入口（os.Exit(cli.Run(...))）
internal/battlesim/
  hexgrid/hexgrid.go         17x11 odd-r 六边形几何（VCMI BattleHex 移植）
  damage/damage.go           伤害公式：11 攻因子（加法）+ 11 防因子（乘法）
  damage/creature.go         生物表（embed creatures.json）+ hero/spell bonus
  damage/creatures.json      141 生物（与 Python POC 字节一致，sha256 见 .sha256）
  battle/battle.go           回合循环 / 行动选择 / 伤害结算 / 反击
  log/log.go                 JSONL 事件写者与事件 schema
  console/console.go         17x11 ASCII 战场渲染
  scenario/scenario.go       场景 JSON 解析 → Options → 运行 → 结果文档
  cli/cli.go                 `h3sim run --scenario X.json [--ascii] [--log ...] [--out ...]`
```

依赖方向严格单向、无环：`hexgrid` ← `damage` ← `battle` ← {`console`,
`scenario`, `log`} ← `cli`；`cmd/h3sim` 只 import `cli`。全部 stdlib
（`encoding/json`、`embed`、`flag`、`math`、`os`、`strings`、`sync`、`io`）。

## 3. 模块划分与 Python 端口一一对应表

| Go 包 / 函数 | Python 端口（`tools/vcmi_quickbattle/`） | 说明 |
|---|---|---|
| `hexgrid.Width/Height/Size` | `hexgrid.BFIELD_WIDTH/HEIGHT/SIZE` (17/11/187) | 战场尺寸 |
| `hexgrid.Hex.X/Y/Valid/Available` | `get_x/get_y/is_valid/is_available` | 坐标与可用性 |
| `hexgrid.MoveInDirection` | `move_in_direction` / `clone_in_direction` | odd-r 六方向，`mustBeValid=false` 复现裸 `nx+ny*17` |
| `hexgrid.Distance` | `get_distance` | 立方坐标等价距离 |
| `hexgrid.NeighbouringTiles` / `AllNeighbouringTiles` | `get_neighbouring_tiles` / `get_all_neighbouring_tiles` | 邻接（可用 / 全部） |
| `hexgrid.OccupiedHex/UnitHexes/SurroundingHexes` | 同名函数 | 双宽单位占格 |
| `hexgrid.IsHexInFront/IsToReverse` | `is_hex_in_front` / `is_to_reverse` | 背后攻击判定 |
| `hexgrid.BuildAccessibility/HexAccessible/Reachability/AvailableHexes` | `build_accessibility/accessible/reachability/available_hexes` | BFS + 飞行距离 |
| `hexgrid.MeleeAttackHexes/IsMeleeAttackPossible` | `melee_attack_hexes` / `is_melee_attack_possible` | 近战可攻击判定 |
| `hexgrid.DefaultPositions` | `default_positions` | layouts.default 站位（loose/tight） |
| `damage.Config/DefaultConfig` | `DamageConfig/DEFAULT_CONFIG` | 0.05/4.0/0.025/0.70（注意 §10 的版本注记） |
| `damage.BonusBag` | `BonusBag` | 读 DamageCalculator 的 bonus 子集 |
| `damage.Combatant`（Count/FirstHPLeft/Damage/Attack/Defense/Speed/TotalAttacks/…） | `Combatant` | 栈状态与 CHealth 语义 |
| `damage.AttackInfo` + `.Reverse` | `AttackInfo` + `reverse` | 攻击上下文 |
| `damage.GetBaseDamageSingle/GetBaseDamageBlessCurse/GetBaseDamageStack` | 同名 | 基础伤害与 bless/curse |
| `damage.GetActorAttack*` / `GetTargetDefense*` | 同名 | 攻防修正（削减、slayer） |
| `damage.GetAttackSkillFactor … GetAttackRevengeFactor`（11 个） | 同名 11 个 | 顺序即契约（加法） |
| `damage.GetDefenseSkillFactor … GetDefenseMindFactor`（11 个） | 同名 11 个 | 顺序即契约（乘法） |
| `damage.GetAttackFactors/GetDefenseFactors` | 同名 | 返回有序因子列表 |
| `damage.GetDamageCap/GetCasualties/CalculateDmgRange/AverageDamage` | 同名 | 损失上限、击杀数、区间 |
| `damage.BattleHasDistancePenalty` | 同名 | 射程 >10 半伤 / 近战半伤 |
| `damage.Creature` / `Table.ByNameOrID` / `CreatureBonuses` | `creatures.json` / `by_name_or_id` / `creature_bonuses` | 生物表与 flags→bonus |
| `damage.ApplyHeroBonuses/ApplySpells` | 同名 | heroA/heroB、spellsA/spellsB |
| `battle.New/Battle.Run` | `Battle.__init__` / `Battle.run` | 回合循环 |
| `battle.Battle.TurnOrder` | `turn_order` | CMP_stack 先攻排序 |
| `battle.Battle.ReachableHexes/MeleeFrom/CanShoot/CanShootTarget/Adjacency` | 同名 | 行动合法性 |
| `battle.Battle.CalculateDamageReduce/HPFunction` | 同名 | AttackPossibility 评估 |
| `battle.Battle.evaluateAttack/ChooseAction/Act` | `evaluate_attack` / `choose_action` / `act` | 1-ply 贪心 |
| `battle.Battle.ResolveAttack` | `resolve_attack` | 双击/反击/射击结算 |
| `battle.Battle.StackSummary` | `stack_summary` | 结果栈摘要 |
| `scenario.ParseSpec/Run` | `cli.py main`（JSON in） | 场景 JSON → 结果 |
| `log.Writer/Event` | `cli.py` 输出的 `events[]`（此处改为 JSONL 行） | 结构化事件流 |
| `console.Render` | 无对应（Go 端新增） | 17x11 ASCII 战场图 |
| `cli.Run` (`cmd/h3sim`) | `cli.py` | CLI 入口与参数 |

**Go 端新增（Python 无对应）**：`console`（渲染）、JSONL 流式写者（Python 是
一次性 `json.dumps` 整个 `events[]`）、`--ascii`/`--log`/`--out` 旗标、
`scenario` 的 snake_case 别名与严格输入校验。

**Python 有而 Go 暂未提供**：`diff_vs_battlesim.py` / `diff_vs_vcmi.py`
（属于 `01a2b9ff`/对比脚本范畴，不是模拟器本体）；`estimate_damage`/
`estimate_retaliation`（AI 估计辅助，Go 未用；`BattleHasDistancePenalty` 已移植）。

## 4. 场景 JSON schema

与 `tools/vcmi_quickbattle/cli.py` 的输入一致（snake_case 别名亦接受）：

```json
{
  "sideA": [["13", 10]],
  "sideB": [["1", 100]],
  "heroA": {"attack": 0, "defense": 0, "offence": "basic", "archery": "advanced", "armorer": "expert"},
  "heroB": {},
  "spellsA": {"bless": "basic"},
  "spellsB": {"haste": "advanced"},
  "formationA": "loose",
  "formationB": "tight",
  "max_rounds": 100
}
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `sideA` / `sideB`（别名 `side_a`/`side_b`） | `[[creature, qty], ...]` | 是 | 每方 1..7 栈；`creature` 为数字 id、数字字符串或名字（大小写/空格/下划线不敏感）；`qty > 0` |
| `heroA` / `heroB` | object | 否 | `attack`/`defense` 加性到所有栈；`offence`/`archery`/`armorer` 取 `basic|advanced|expert` |
| `spellsA` / `spellsB` | object | 否 | `haste|slow|bless|curse|shield|airShield|slayer` → `basic|advanced|expert` |
| `formationA` / `formationB` | string | 否 | `loose`（默认）或 `tight` |
| `max_rounds` | int | 否 | 默认 100 |

校验失败时 `h3sim run` 退出码 1 并在 stderr 指明字段（如 `sideB: ...`）。

## 5. 事件日志 schema（JSONL）

每行一个 JSON 对象，`seq` 从 0 递增。字段按事件类型出现：

| type | 字段 | 含义 |
|---|---|---|
| `round_start` | `seq, round, type` | 回合开始 |
| `turn` | `unit, side, slot, action(target/from/to/distance/target)` | 某栈行动宣告 |
| `move` | `unit, side, slot, from, to, distance` | 移动 |
| `wait` / `defend` | `unit, side, slot` | 等待 / 防御（+20% 防御） |
| `melee` / `shot` | `attacker, attacker_side, defender, defender_side, strike, damage_min, damage_max, damage, defender_left, defender_hp_left, killed, factors` | 一次打击（含逐因子分解） |
| `retaliation` | 同上（`attacker` 是防守方） | 反击 |
| `round_end` | `seq, round, type` | 回合结束 |
| `result` | `winner, rounds, aliveA, aliveB, stacksA, stacksB` | 终局 |

`factors`：
```json
{"attack_total": 2.25, "defense_total": 1.0, "base_min": 500, "base_max": 500,
 "attack": [{"name": "skill", "value": 1.25}, ... 11 项],
 "defense": [{"name": "skill", "value": 0}, ... 11 项]}
```
`damage_min/damage_max` 是区间，`damage` 是**实际扣血**（被剩余 HP 截断），
`killed` = 打击前 count − 打击后 count。`factors` 的 `attack`/`defense` 数组
按契约顺序（顺序即 VCMI DamageCalculator.cpp 的因子顺序）。

## 6. Console 战场渲染规范

- 网格：默认 17 列 × 11 行（尺寸与格宽已参数化，见 §12），odd-r（奇数 y 行缩进
  1 格），每格 3 字符 token + 1 字符间隔；行首 `y=%2d `，列头 `x0..x16`。
- token：
  - `###` 边列（x=0/w-1，不可通行）；
  - ` # ` 障碍格（`battle.Options.Obstacles []hexgrid.Hex`，hex 线性索引；
    障碍格不可到达、不布阵、console 优先于 `+`/`x` 高亮；不传障碍时输出逐字节不变）；
  - ` . ` 空战场格；
  - `A0 ` / `B0 ` 栈（方字母 + 槽位数字）；
  - `A0*`（或 `B0*`）当前行动栈；
  - ` + ` 当前栈可移动到达的格（BFS/飞行 + 速度上限）；
  - ` x ` 当前栈可发起近战的位置（可移动 + 邻接敌方）；
  - 敌方栈所占格仍显示栈 token，图例里列出可攻击目标。
- 图例行（网格之后）：
  - `active: side A slot 0 Archangel x10 at hex 86 (speed 18)`；
  - `move range: N hex(es) | melee positions: M | attackable targets: K [target(...)]`；
  - 每栈一行：`A0 Archangel qty=10 hp=2500/250 hex=86 <- active`。
- `--ascii` 触发时机：`== battle start ==` 与每回合 `== after round N ==`；
  结束时追加 `== result: ... ==`。

## 7. 数值与数据来源策略

- **生物数值**（141 行）：来自 Python POC 的 `creatures.json`（原样复制，sha256
  `3a9a35236d45016b43ace701b6bac8170ba89e47f9f91420ea9903edb29839a9`，与来源
  文件实测一致）。其来源（记忆 #44821 实测记载）：数值取自离线 H3 维基镜像，
  flags 逐字取自 VCMI `config/creatures/*.json`，两者 1:1 交叉验证只差 3 个
  flying。本仓**不**重新抽取，也不联网。
- **嵌入方式**：`//go:embed creatures.json`（103,819 B），另嵌 `creatures.json.sha256`
  供 `damage.EmbeddedCreaturesDigest()` 读回；可用环境变量
  `GOSIM_CREATURES=<path>` 覆盖（用于对比实验）。
- **公式常数**：`0.05/4.0/0.025/0.70`、射程 10 —— 与 Python `damage.py` 一致。
  **已知注记（来自记忆 #44880/#44851，待 `01a2b9ff` Oracle 结论确认）**：VCMI
  1.8.0 的 `attackPointDamageFactor` 上限为 3.0（`config/gameConfig.json:636`），
  Python POC 用的是 1.7 的 4.0。Go 端为**与 Python 对齐**保留 4.0；切换是
  `damage.Config.AttackCap` 一个字段的事，不在本行改数值（见 §10 里程碑 M2）。
- **不编造**：所有「实测」标注的数字均来自本会话在本机执行的真实命令（§8/§9）。

## 8. 与 VCMI Oracle / headless vcmiclient 的标定接口

标定分三层，各自独立、可重跑：

1. **Go ↔ Python POC（本行已实测一致）**：同一场景 JSON 分别喂给
   `./h3sim run --scenario X.json` 与 `python3 -m tools.vcmi_quickbattle.cli X.json`，
   比对 `winner/rounds/aliveA/aliveB` 与各栈 `pos`。实测 7 场景（含 hero/spells/
   混编/仇恨）4 项 + 位置全一致（§9 表）。
2. **Python ↔ VCMI headless harness**（`01a2b9ff` 负责）：VCMI headless
   `quickbattle` 二进制（须在 `/tmp/vcmi_qb/build/bin` 下跑并带
   `LD_LIBRARY_PATH=/tmp/vcmi_qb/build/bin`，记忆 #44962 实测）产出的
   `{winner,rounds,aliveA,aliveB}` 作为真值；差异分三类（RNG 掷骰 / AI 深度 /
   未实现机制）。Go 端输出字段与 Python CLI 同形，因此可直接复用同一比对脚本。
3. **VCMI 源码 oracle（二期，方案 B）**：只编 `DamageCalculator.cpp` + mock
   `CBattleInfoCallback`，对 `damage.CalculateDmgRange` 的逐因子结果做单点标定
   （不做完整 BattleAI）。这是在 memory #44821 中评估过的重路径（链接 libvcmi
   206 MB / GPLv2 传染风险），本行不启动。

接口契约（Go 侧供标定读取的唯一入口）：
- 结果 JSON 顶层键 = `winner, rounds, aliveA, aliveB, stacksA, stacksB`；
- 事件日志的 `melee/shot/retaliation` 事件带 `damage_min/damage_max/factors`，
  可与 VCMI 的逐击记录逐项 diff；
- `go test ./internal/battlesim/...` 的黄金值（§9）在 Oracle 结论出来后若与
  VCMI 冲突，**改期望值须在同一提交里注明来源 commit/行号**。

## 9. 验收判据与实测证据

| 判据 | 状态 | 实测 |
|---|---|---|
| `CGO_ENABLED=0 go build ./...` 通过 | 通过 | exit 0（本会话） |
| `internal/battlesim/...` 全包测试通过 | 通过 | `scripts/test-budget.sh ./internal/battlesim/...` exit=0，7 包全 pass（battle/cli/console/damage/hexgrid/log/scenario） |
| hexgrid 17x11 odd-r：坐标/邻居/距离/站位/可达性 | 通过 | `internal/battlesim/hexgrid/hexgrid_test.go` |
| 伤害逐因子：黄金值 10 Archangel vs 100 Halberdier = 1125（skill 1.25 × base 500）；10 Archer 远射 Pikeman（距 14）= 10..15；5 Archangel 近战 = 562 | 通过 | `damage_test.go` `TestGoldenArchangelHalberdier`、`TestGoldensFromPythonPOC`（数值与 Python `battle.py` 逐击输出实测一致：第 1 射 10/15、第 2 射 21/31） |
| battle 回合循环：10 Archer vs 40 Pikeman → B/5 轮/0/30 | 通过 | `battle_test.go` `TestArcherVsPikemanMultiRound` |
| 日志 JSON lines：每行合法 JSON + seq + 事件序列 | 通过 | `log_test.go` / `battle_test.go` |
| 场景 JSON 输入/输出：结果键与 Python 同形 | 通过 | `scenario_test.go` / `cli_test.go` |
| 实跑 10 Archangel vs 100 Halberdier：Console 图 + JSONL | 通过 | §9.1、§9.2 |
| Go↔Python 对齐 7 场景 | 通过 | §9.3（winner/rounds/alive/pos 全一致） |
| doc-class 首行注释 | 通过 | 本文件第 1 行 |

### 9.1 10 Archangel vs 100 Halberdier — Console 战场图（battle start）

```
     x0  x1  x2  x3  x4  x5  x6  x7  x8  x9  x10 x11 x12 x13 x14 x15 x16
y= 0 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y= 1  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y= 2 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y= 3  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y= 4 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   x   x  ###
y= 5  ### A0*  +   +   +   +   +   +   +   +   +   +   +   +   x  B0  ###
y= 6 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   x   x  ###
y= 7  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y= 8 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y= 9  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
y=10 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###
active: side A slot 0 Archangel x10 at hex 86 (speed 18)
move range: 154 hex(es) | melee positions: 5 | attackable targets: 1 [Halberdier(slot 0, qty 100, hex 100)]
  A0 Archangel      qty=10   hp=2500/250 hex=86  <- active
  B0 Halberdier     qty=100  hp=1000/10 hex=100
```

（完整 `--ascii` 输出还含 `== after round 1 ==` 与 `== result ==` 两节；上面的
快照由 `console_test.go` 逐字节锁定。）

### 9.2 JSONL 日志（同一场景，节选前 3 行 + result）

```
{"seq":0,"round":1,"type":"round_start"}
{"seq":1,"round":1,"type":"turn","unit":"Archangel","side":0,"slot":0,"action":"melee","from":86,"to":99,"distance":13,"target":"Halberdier"}
{"seq":2,"round":1,"type":"melee","attacker":"Archangel","attacker_side":0,"defender":"Halberdier","defender_side":1,"strike":1,"damage_min":1125,"damage_max":1125,"damage":1000,"defender_left":0,"defender_hp_left":0,"killed":100,"factors":{"attack_total":2.25,"defense_total":1,"base_min":500,"base_max":500,"attack":[{"name":"skill","value":1.25},{"name":"offense_archery","value":0}, ...]}}
{"seq":3,"round":1,"type":"round_end"}
{"seq":4,"round":1,"type":"result","winner":"A","rounds":1,"aliveA":10,"aliveB":0,"stacksA":[{"id":13,"name":"Archangel","qty":10,"hp":2500,"pos":99}],"stacksB":[{"id":1,"name":"Halberdier","qty":0,"hp":0,"pos":100}]}
```

（seq=2 的 `attack` 数组共 11 项、`defense` 数组共 11 项，此处省略 10 个零值项；
完整原文见本会话证据目录
`/home/nick/.gopi/sessions/01a2ba00-254d-7f17-8396-8a3b04eb2437/evidence/aa.jsonl`。）

### 9.3 Go ↔ Python POC 对齐实测

| 场景 | Python (winner/rounds/aliveA/aliveB) | Go (winner/rounds/aliveA/aliveB) | 各栈 pos 一致 |
|---|---|---|---|
| 10 Archangel vs 100 Halberdier | A/1/10/0 | A/1/10/0 | 是 |
| 10 Archer vs 40 Pikeman | B/5/0/30 | B/5/0/30 | 是 |
| 20 Titan vs 20 Black Dragon | B/7/0/1 | B/7/0/1 | 是 |
| 100 Halberdier vs 10 Archangel | B/1/0/10 | B/1/0/10 | 是 |
| hero+spells 混编（5 AA+20 Archer vs 100 Halb+30 Pike） | A/2/25/0 | A/2/25/0 | 是 |
| 10 Titan+30 Archer vs 8 BD+200 Halb | A/4/7/0 | A/4/7/0 | 是 |
| 30 Centaur vs 40 Halberdier | B/3/0/30 | B/3/0/30 | 是 |

对齐脚本：`/home/nick/.gopi/sessions/01a2ba00-254d-7f17-8396-8a3b04eb2437/evidence/parity.py`
（在 h3mtxt-fork 的 balsim workspace 下跑 Python CLI，本机二进制 `/tmp/h3sim`
跑 Go）。

### 9.4 本会话证据文件（均在 sessions 目录，不入 git）

- `/home/nick/.gopi/sessions/01a2ba00-254d-7f17-8396-8a3b04eb2437/evidence/aa_console.txt`
  — `h3sim run --scenario aa.json --ascii --log aa.jsonl` 完整输出（60 行，含
  battle start / after round 1 / result 三节）。
- `/home/nick/.gopi/sessions/01a2ba00-254d-7f17-8396-8a3b04eb2437/evidence/aa.jsonl`
  — 同一场景的 JSONL 事件流（5 行：round_start / turn / melee / round_end / result）。
- `/home/nick/.gopi/sessions/01a2ba00-254d-7f17-8396-8a3b04eb2437/evidence/parity.py`
  与 `parity.out` — Go↔Python 7 场景对齐脚本与输出（`all match: True`）。
- `/home/nick/.gopi/sessions/01a2ba00-254d-7f17-8396-8a3b04eb2437/evidence/test_verbose.txt`
  — `go test ./internal/battlesim/... -count=1 -v` 全量输出（39 个 `--- PASS`）。

## 10. 里程碑

| 里程碑 | 内容 | 状态 / 验收 |
|---|---|---|
| **M1（本行）** | 设计规划书 + 最小骨架：hexgrid/damage/battle/log/console/scenario/cli + `cmd/h3sim` + 测试 + 10 AA vs 100 Halb 实跑与 Go↔Python 7 场景对齐 | 已交付；验收见 §9 |
| M2 | 用 `01a2b9ff` 的 Oracle 报告做数值标定：确认 `ATTACK_FACTOR_CAP` 3.0 vs 4.0、VCMI 1.8 的 `gameConfig.json` 值、差异归因（RNG/AI/未实现）；按结论 `damage.Config` 默认值改为可配 | 待 M2；判据：Go↔Python 与 Python↔VCMI 两份比对报告都落在同一份 config 取值上，改值必带 VCMI 行号出处 |
| M3 | 补 Python 已有而 Go 未移植的：`estimate_damage`/`estimate_retaliation`、`diff_vs_battlesim.py` 等价物 | 判据：对应 Python 测试的黄金值在 Go 测试里逐条通过 |
| M4 | 规则扩展（按需）：障碍物/城墙、双格攻击（两格目标）、额外攻击 `effectRange` 语义、法术的 `level_spell_immunity`/`mind_immunity` 完整判定 | 判据：每项带 VCMI 行号与最小复现测试 |
| M5 | `--film` 往返/逐帧渲染（把 JSONL 回放成 Console 帧） | 判据：给定 JSONL，回放输出与实时 `--ascii` 逐字节一致 |

## 11. 与现有系统的边界（Rule 14/35/1/13）

- 新包只用 stdlib，不加依赖；不新建脚本/守护进程/定时任务（Rule 35）。
- 所有可调数值（Config 4 个系数、射程 10、最大回合默认 100、每方 7 栈上限）
  以命名常量或结构体字段给出（Rule 1/13）；不新增环境变量以外的配置面
  （唯一的环境通道 `GOSIM_CREATURES` 用于替换生物表，属测试/实验用途）。
- 不修改 `go.mod`；`creatures.json` 是 <256 KiB 的文本数据资源（Rule 39 允许：
  非二进制签名、103,819 B），且由 `//go:embed` 随二进制分发。

## 12. 参数化与战略-战术融合扩展

本节记录战场尺寸与关键常数的参数化（战役地图/战略层将来若能扩大战术场，
同一套几何就是融合的入口；见 memory #44966 与 nick 2026-12-28 设想）。
原则是：**默认 17x11 与 VCMI Oracle 字节级一致，自定义尺寸走同一条校验路径，
非法尺寸显式报错、绝不静默回退**（Rule 15）。

### 12.1 参数化的面

| 参数 | 通道 | 默认 | 校验 |
|---|---|---|---|
| 战场宽 `width` | 场景 JSON `width`（别名 `battlefield_width`）+ CLI `--width` | 17（`hexgrid.Width`） | 奇数且 ≥ `MinWidth`=5，且 `width*height` ≤ `MaxSize`=4096（溢出拒绝） |
| 战场高 `height` | 场景 JSON `height`（别名 `battlefield_height`）+ CLI `--height` | 11（`hexgrid.Height`） | ≥ `MinHeight`=3，且不溢出 |
| 格宽 `cell_width` | 场景 JSON `cell_width`（别名 `cellwidth`）+ CLI `--cell-width` | 4（`console.CellWidth`） | 4..16（`console.MinCellWidth`..`MaxCellWidth`），越界报错 |
| 伤害系数 | `damage.Config`（4 个字段 + `Field`） | `damage.DefaultConfig` | 既有 |
| 最大回合 | 场景 JSON `max_rounds` / `battle.Options.MaxRounds` | 100 | 既有 |

CLI 的三个旗标在解析场景 JSON 之前**覆写进场景文档**（`cli.applyOverrides`），
再交给 `scenario.Run`；因此 CLI 与 JSON 共用**同一条** `hexgrid.NewField`
校验路径，不存在第二条规则。

### 12.2 几何对象 `hexgrid.Field`

- `hexgrid.NewField(Geometry{Width, Height})` 返回 `*Field`（`Geometry{}` 即
  17x11 默认；0 字段取默认，负值拒绝）。`Field` 携带 `Width()/Height()/Size()/
  X/Y/Valid/Available/XYToHex/MoveInDirection/Distance/MutualPosition/
  NeighbouringTiles/AllNeighbouringTiles/UnitHexes/SurroundingHexes/
  IsHexInFront/IsToReverse/BaseAccessibility/BuildAccessibility/HexAccessible/
  Reachability/AvailableHexes/MeleeAttackHexes/IsMeleeAttackPossible/
  DefaultPositions` 等成员方法。
- 包级函数（`hexgrid.Distance`、`Reachability`、`DefaultPositions` …）保留原
  签名不变，内部绑定 `hexgrid.DefaultField`（17x11）——**这就是默认字节级兼容的
  机制**：现有调用点一行不改，行为与参数化前逐字节相同。
- 校验不变式（都是 VCMI 几何本身要求的，不是审美）：宽必须**奇数**（边列
  x=0 与 x=w-1，`Available()` 排除两列）；`MinWidth=5`、`MinHeight=3`；
  `MaxSize=4096` 防止线性索引溢出与派生表膨胀。错误统一包裹
  `hexgrid.ErrInvalidField`（可用 `errors.Is` 判定）。
- 派生表随 `Field` 构建：邻接表 `neigh` 按尺寸预计算；非 17x11 的默认站位由
  `scaledLayouts` 生成（攻方锚列 x=1、守方锚列 x=w-2、中行 (h-1)/2、外侧行
  0/h-1，loose 展开到侧翼列、tight 紧贴锚列）——这是几何约定，**不是 VCMI
  Oracle 数值**，不与 Oracle 比对。高 3..4 时内行与外行重合，栈起始格可能重用；
  `NewField` 接受该尺寸，战斗代码不假设起始格互异。

### 12.3 下游传递

- `battle.Options.Field` / `battle.Battle.Field`、`damage.Config.Field`、
  `damage.Combatant.Field`、`damage.AttackInfo.Field`；nil 一律回退
  `hexgrid.DefaultField`（既有测试/调用不变）。
- `battle.ReachableHexes` 返回 `([]int, []hexgrid.Hex)`（原 `[hexgrid.Size]int`
  随尺寸可变）。
- `console.RenderStyle(b, active, Style{CellWidth})` 按 `b.Field` 的宽高渲染；
  `console.Render` 等价 `RenderStyle(…, Style{})`（默认 4）。格宽是 token 后
  的空格 gutter：宽 w 时每行长度增加 `(w-4)*(fw-1) + 1`（奇行缩进 1）。
- `scenario.Spec` 新增 `width`/`height`/`cell_width`（含 snake_case 别名），
  `scenario.Options()` 先 `hexgrid.NewField` 再校验 `cell_width`，错误信息以
  `battlefield: …` / `cell_width …` 指明原因。`cli` 新增 `--width`/`--height`/
  `--cell-width`。

### 12.4 实测证据（本机 2026-12-28）

- `go build ./...` 通过；`go test ./internal/battlesim/... -count=1` 7 包全绿。
- **默认 17x11 字节级回归**：参数化前后两版二进制对同一场景（10 Archangel vs
  100 Halberdier、10 Archer vs 40 Pikeman、20 Titan vs 20 Black Dragon）的
  `--ascii` 输出、结果 JSON、JSONL 事件流逐字节 `cmp` 全 SAME
  （6/6：aa-ascii/aa-json/aa.jsonl/ar-ascii/ar.jsonl/tb.jsonl）。
- **9x7 自定义尺寸**：`h3sim run --scenario x.json --width 9 --height 7 --ascii`
  输出 9 列 × 7 行 odd-r 网格，A0 在 hex 28（=1+3*9）、B0 在 hex 34，一回合胜
  （`winner=A rounds=1 aliveA=10 aliveB=0`）；`--cell-width 5` 时 gutter 变宽。
- **非法尺寸显式报错**（退出码 1/2，stderr 带原因，无静默回退）：
  - `--width 10` → `battlefield: invalid battlefield size: width 10 must be odd and >= 5`
  - `--width 3` → `… width 3 must be odd and >= 5`
  - `--width -1` → `… width -1 must be odd and >= 5`
  - `--width 9999` → `… 9999x11 exceeds the 4096-hex limit (overflow)`
  - `--height 2` → `… height 2 must be >= 3`
  - `cell_width: 2` → `cell_width 2 must be in 4..16`
- 新增回归/自定义尺寸测试：`hexgrid.TestFieldValidation`、`TestField9x7Geometry`、
  `TestFieldDefaultAgreesWithPackageFunctions`、`console.TestRender9x7Field`、
  `TestRenderCellWidthWidensGutter`、`battle.TestBattleOn9x7Field`、
  `TestBattle9x7MultiRound`、`TestDefaultFieldIs17x11`、
  `scenario.TestScenarioFieldSize`、`cli.TestRunCLICustomFieldFlags`。

### 12.5 战略-战术融合的扩展口子

- 战略层想用同一套六边形几何：直接 `hexgrid.NewField(Geometry{W, H})`（上限
  `MaxSize` 之内、奇数宽），把 `battle.Options.Field` 指向它即可；BFS 与邻接表
  预计算按尺寸线性，4096 格以内是毫秒级。超过 `MaxSize` 需要的是更大尺寸的
  稀疏/分块索引，那是后续里程碑，不是当前实现的隐藏路径。
- 兵团/多单位、三方/五方、半即时制等（nick 2026-12-28 设想）目前**未实现**，
  本节只确保几何/常数已经参数化，不改变原游戏的战术语义——按原游戏做战术，
  再把战术场扩大到地图，同一系统才融合。
- 不改 Python POC（`tools/vcmi_quickbattle`）；不改 `go.mod`（零依赖）；不新增
  脚本/守护进程/定时任务（Rule 35）。
