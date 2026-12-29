<!-- doc-class: normative -->

# battlesim demo：Go 零依赖模拟器 vs VCMI 1.7.5 无头 quickbattle 逐回合对比

本文是 `internal/battlesim` + `cmd/h3sim` 与 VCMI 无头 quickbattle 在同一条复杂场景上的
实跑对照。每条数字均标注来源：**实测**（本机跑过的命令与输出，证据文件在
`/home/nick/.gopi/sessions/01a2bb7a-ff5a-741b-992c-18419f137171/fix/evidence/`）或
**推断**（读源码/配置文件得出，未直接验证）。

## 1. 场景（complex-demo.json）

提交在仓库内：`internal/battlesim/scenario/testdata/complex-demo.json`（证据副本
`fix/evidence/scenario.json`，字节相同）。每队 5 栈（2 远程 + 3 近程），每栈 55..320 个
单位，双方各一个 10 级+ 英雄：4 维基础能力、8 项次要技能（basic/advanced/expert）、
5 件宝物。

```json
{
  "sideA": [[35, 60], [3, 90], [1, 300], [6, 220], [11, 120]],
  "sideB": [[9, 55], [137, 80], [0, 320], [7, 200], [67, 110]],
  "heroA": {
    "attack": 10, "defense": 9, "spellpower": 7, "knowledge": 6,
    "skills": {"offence": "expert", "archery": "expert", "armorer": "advanced", "leadership": "expert",
               "luck": "expert", "tactics": "advanced", "pathfinding": "expert", "earthMagic": "advanced"},
    "artifacts": [{"name": "swordOfJudgement", "slot": "RIGHT_HAND"},
                  {"name": "shieldOfTheDamned", "slot": "LEFT_HAND"},
                  {"name": "helmOfHeavenlyEnlightenment", "slot": "HEAD"},
                  {"name": "armorOfWonder", "slot": "TORSO"},
                  {"name": "sandalsOfTheSaint", "slot": "FEET"}]
  },
  "heroB": {
    "attack": 9, "defense": 10, "spellpower": 6, "knowledge": 6,
    "skills": {"offence": "advanced", "archery": "expert", "armorer": "expert", "leadership": "expert",
               "luck": "advanced", "tactics": "advanced", "logistics": "expert", "earthMagic": "expert"},
    "artifacts": [{"name": "titansGladius", "slot": "RIGHT_HAND"},
                  {"name": "sentinelsShield", "slot": "LEFT_HAND"},
                  {"name": "thunderHelmet", "slot": "HEAD"},
                  {"name": "titansCuirass", "slot": "TORSO"},
                  {"name": "necklaceOfSwiftness", "slot": "NECK"}]
  },
  "formationA": "loose", "formationB": "loose", "max_rounds": 60, "trace": true
}
```

兵种（creature id 在 `internal/battlesim/damage/creatures.json`）：

| 方 | 栈 | id | 数量 | 角色 | 备注机制（模型已实现） |
|---|---|---|---|---|---|
| A | 0 | 35 Arch Mage | 60 | 远程 | 无近战惩罚 |
| A | 1 | 3 Marksman | 90 | 远程 | 远程二连射 |
| A | 2 | 1 Halberdier | 300 | 近程 | charge_immunity |
| A | 3 | 6 Swordsman | 220 | 近程 | — |
| A | 4 | 11 Champion | 120 | 近程 | 双格 + jousting 5 |
| B | 0 | 9 Zealot | 55 | 远程 | 无近战惩罚 |
| B | 1 | 137 Sharpshooter | 80 | 远程 | 无距离惩罚 |
| B | 2 | 0 Pikeman | 320 | 近程 | charge_immunity |
| B | 3 | 7 Crusader | 200 | 近程 | 近战/远程二连击 |
| B | 4 | 67 Dread Knight | 110 | 近程 | 双格 |

## 2. Hero JSON 完整字段表

Go 结构：`internal/battlesim/damage/creature.go`（`type Hero`、`ValidateHero`、
`HeroPrimaryTotals`、`ApplyHeroBonuses`、`ArtifactCatalog`）。

| JSON 字段 | 类型 | 取值 | 引擎是否使用 | 说明 |
|---|---|---|---|---|
| `attack` | int | ≥0 | **使用** | 加到所有己方栈的主属性攻击（`BonusBag.PrimaryAttack`） |
| `defense` | int | ≥0 | **使用** | 加到所有己方栈的主属性防御 |
| `spellpower` | int | ≥0 | 仅记录 | 不施法，无消耗点（`spellpower` 不进入 BonusBag） |
| `knowledge` | int | ≥0 | 仅记录 | 同上 |
| `skills.<name>` | string | `basic`/`advanced`/`expert`（`none` 表示无此技能；校验列表为 `none`+三级） | **3 项使用**：`offence`、`archery`、`armorer` | 其余 25 项仅记录（无效果） |
| `skills` 槽数 | object | 最多 8 项，28 个合法技能名 | 校验 | `ValidateHero` 拒绝第 9 项与未知技能名 |
| `artifacts[].name` | string | VCMI artifacts.json 的 key（如 `swordOfJudgement`） | **目录内**的主属性 + 速度生效；目录外仅记录 | `ArtifactCatalog`（内嵌，VCMI 1.7.5 的 PRIMARY_SKILL 与 STACKS_SPEED 子集） |
| `artifacts[].slot` | string | VCMI ArtifactPosition 名（`RIGHT_HAND`、`LEFT_HAND`、`HEAD`、`TORSO`、`FEET`、`NECK`…）或留空 | `BACKPACK*` 前缀 = 未装备（不生效） | 槽位本身不影响加成，只有 `BACKPACK` 前缀被排除 |
| `luck` | int | 任意 | 仅记录 | 无幸运掷骰 |
| `morale` | int | 任意 | 仅记录 | 无士气掷骰 |
| `offence`/`archery`/`armorer`（顶层旧式） | string | 同上 | 兼容旧写法，解码进 `skills` | 见 `Hero.UnmarshalJSON` |

三项生效的次要技能百分比（`SkillPct`，取自 VCMI `config/skills.json`）：

| 技能 | basic | advanced | expert | 作用 |
|---|---|---|---|---|
| `offence` | 10% | 20% | 30% | 近战伤害加成（`PctDamageBoostMelee`） |
| `archery` | 10% | 25% | 50% | 远程伤害加成（`PctDamageBoostRanged`） |
| `armorer` | 5% | 10% | 15% | 全伤害减免（`GeneralDamageReductionAll`） |

28 个合法次要技能名（`SecondarySkills`，顺序同 VCMI `skills.json`）：
`pathfinding, archery, logistics, scouting, diplomacy, navigation, leadership, wisdom,
mysticism, luck, ballistics, eagleEye, necromancy, estates, fireMagic, airMagic,
waterMagic, earthMagic, scholar, tactics, artillery, learning, offence, armorer,
intelligence, sorcery, resistance, firstAid`。

### 2.1 本场景两个英雄的净加成（实测，`scenario.TestComplexDemoScenarioRuns` 钉住）

- Hero A：attack 10 + 宝物 `swordOfJudgement` 5 + `helmOfHeavenlyEnlightenment` 6 +
  `armorOfWonder` 1 + `sandalsOfTheSaint` 2 = **24**；defense 9 + 5 + `shieldOfTheDamned` 6
  + 6 + 1 + 2 = **29**；速度宝物 0。技能：offence expert 30 / archery expert 50 /
  armorer advanced 10。`spellpower 7`、`knowledge 6` 以及 leadership/luck/tactics/
  pathfinding/earthMagic 五项技能：**仅记录**。
- Hero B：attack 9 + `titansGladius` 12 + `sentinelsShield` −3 = **18**；defense
  10 + `titansGladius` −3 + `sentinelsShield` 12 = **19**；`thunderHelmet` 的 knowledge
  10 / spellpower −2 与 `titansCuirass` 的 spellpower 10 / knowledge −2 相互抵消（spellpower
  8、knowledge 14，但都不进 BonusBag，只是记录）；`necklaceOfSwiftness` 速度 +1。技能：
  offence advanced 20 / archery expert 50 / armorer expert 15。其余五项技能仅记录（VCMI
  侧同样由引擎处理，见 §2.2）。

### 2.2 VCMI 侧对同一 hero 块的处理

VCMI 无头 trace 版 harness（本地补丁 `harness/vcmi-1.7.5-quickbattle.trace.cpp` 的
`parseCompactSide`）读同一份 compact 场景 JSON：`attack/defense/spellpower/knowledge`
→ `pushPrimSkill`，`skills` → `setSecSkillLevel`（basic/advanced/expert → 1/2/3），
`artifacts` → `putArtifact(slot, createArtifact(name))`。因此 VCMI 会把 4 维与 8 项技能
都挂到英雄对象上，由引擎自己的 bonus 系统结算——但这意味着 VCMI 侧会使用
`leadership`/`luck`/`tactics` 等 Go 端不建模的技能。

## 3. 逐回合对照（同一场景、同种子 `--seed 424242`）

证据：Go `fix/evidence/go_scen2_trace.jsonl`（`--trace`，每回合 snapshot）；
VCMI `fix/evidence/vcmi_trace_err.txt`（`VCMI_QB_TRACE=1`，每回合 `SNAP` 行）。
对齐方式：第 0 行 = 开局；第 N 行 = 第 N 回合结束（Go phase=`round` / VCMI 第 N+1 回合
phase=`start` 或终局 `end`）。

终局：**Go winner=A rounds=6 aliveA=228 aliveB=0**；**VCMI winner=A rounds=5 aliveA=253
aliveB=0**。

| 回合后 | Go 存活（A / B） | Go 总血量（A / B） | Go 存活栈数 | VCMI 存活（A / B） | VCMI 总血量（A / B） | VCMI 存活栈数 |
|---|---|---|---|---|---|---|
| 0 | 790 / 765 | 25400 / 26250 | 10 | 790 / 765 | 25400 / 26250 | 10 |
| 1 | 633 / 583 | 20846 / 16503 | 10 | 747 / 398 | 22563 / 20263 | 9 |
| 2 | 455 / 464 | 17276 / 12342 | 8 | 537 / 146 | 18354 / 10383 | 6 |
| 3 | 291 / 154 | 15394 / 6553 | 5 | 283 / 64 | 15439 / 7599 | 3 |
| 4 | 246 / 94 | 13627 / 3220 | 4 | 267 / 30 | 13785 / 3564 | 3 |
| 5 | 230 / 75 | 13057 / 846 | 4 | 253 / 0 | 12666 / 0 | 2 |
| 6 | 228 / 0 | 13015 / 0 | 2 | — | — | — |

> 对齐口径：VCMI 的 `SNAP` 在每回合**开始**打印（round N+1 start = 第 N 回合结束后的状态），
> 终局另有一条 `round 5 end`（第 5 回合结束，B 已灭）。Go 侧的 snapshot 是每回合**结束**后。
> 表中第 N 行即取 Go `round N` 快照与 VCMI `round N+1 start`（N=5 取 VCMI `round 5 end`）。

位置摘要（开局）：

- **Go**：A `1, 35, 86, 137, 171`；B `15, 49, 100, 151, 185`（来自 `hexgrid` 的
  `layouts.default.attacker/defenderUnitsLoose[4]`）。
- **VCMI**：A `1, 35, 86, 137, 172`；B `15, 49, 100, 151, 184`——末位的双格单位
  （Champion / Dread Knight）被 `getAvailableHex`→`getClosestTile` 挪了 1 格（185 的
  第二格 186 落在 x=16 边列）。见 §6.2 已知简化。
- 第 1 回合后：Go A `1, 35, 140, 158, 178`；B `15, 49, 112, 162, 175`。
  VCMI A `1, 35, 56, 55, 94`；B `15, 49, 151, 91`（Pikeman 已灭）。双方从第 1 回合就分道。
- 第 5 回合后：Go 在场 A3 Swordsman(152@106)、A4 Champion(78@58)、B2 Pikeman(73@107)、
  B4 Dread Knight(2@122)；VCMI 在场 A3 Swordsman(193@7)、A4 Champion(60@11)，B 全灭。

**从第 1 回合开始分歧**，原因依次为（实测/推断）：

1. **VCMI 每次攻击逐击实掷 RNG**（`BattleInfo.cpp getActualDamage` 平均至多 10 次掷骰），
   Go 用确定的 `(min+max)/2` 平均数。叠加到数百个单位时，第 1 回合的伤亡数就不同
   （VCMI B 方第 1 回合少 367 个单位 vs Go 少 182）。
2. **VCMI 用真 CBattleAI**（`CBattleAI` 1-ply + 估价细节、战斗内目标切换、远程优先序
   与 Go 的 1-ply greedy `ChooseAction` 不同）。第 1 回合 VCMI 的 Swordsman 贴到 55
   hex（靠前压上），Go 的 Swordsman 在 158；位置不同源于行动选择不同。
3. **英雄技能差异**：VCMI 侧 8 项技能全部由引擎结算（leadership/luck 影响掷骰与士气，
   tactics 影响开局，earthMagic 等）；Go 只结算 offence/archery/armorer 三项。

## 4. 对比数字：259 格 oracle 口径（可复算）

复算命令（零副作用，约 30 秒）：

```bash
H3SIM=/home/nick/workspace/01a2bb7a-ff5a-741b-992c-18419f137171/bin_h3sim
cd /home/nick/.gopi/sessions/01a2bb7a-ff5a-741b-992c-18419f137171
python3 harness/compare_go_oracle.py --oracle oracle-results.json --h3sim "$H3SIM" \
  --pyrepo py_poc --out fix/evidence/go-oracle-results.json
```

或走仓库脚本 `scripts/battlesim-demo-repro.sh`（第 4 步内联同一统计）。口径：
`oracle-results.json` 的 259 个场景格（7 类：fixed_dmg 56 / flags 45 / hero 36 /
multi 30 / qty 40 / terrain 24 / tier 28），VCMI 列取 `vcmi_single`（同一 seed）。

| 指标 | Go==VCMI 一致数 | 一致率 | 差异率 |
|---|---|---|---|
| winner | 245 / 259 | **94.59%** | 5.41%（14 格） |
| rounds 精确 | 153 / 259 | **59.07%** | 40.93%（106 格） |
| rounds ±1 | 229 / 259 | 88.42% | 11.58% |
| rounds ±2 | 251 / 259 | 96.91% | 3.09% |
| aliveA 精确 | 216 / 259 | 83.40% | 16.60% |
| aliveB 精确 | 184 / 259 | 71.04% | 28.96% |
| alive（A 且 B 都精确） | 155 / 259 | **59.85%** | 40.15%（104 格） |
| joint（winner+rounds+alive 全等） | 114 / 259 | **44.02%** | 55.98%（145 格） |
| Go vs Python 端口（4 字段全等） | 259 / 259 | **100%** | 0% |

补充口径（`oracle-results.json` summaries 自带，实测）：VCMI 多 seed 支持集下
winner 一致 250/259（96.53%）、四元组一致 148/259（57.14%）；VCMI 对同一 seed 重复跑
就有不稳定的格（40 格 repeat probe：同 seed 不稳定 7 格）；本机实测同 seed 三次跑 demo
场景得到 aliveA = 253 / 246 / 253——**VCMI 的逐回合数本身不是确定值**，所以 rounds/alive
精确一致率的上界不是 100%。

## 5. 截图（PNG，已上云）

第 1 回合（开局）与第 5 回合，Go console/ascii 与 VCMI 战场状态各一张：

| 图 | 链接 |
|---|---|
| Go 第 1 回合（battle start，ascii 战场 + 栈列表） | https://www.staroceans.com/host/2026-12-28/battlesim-demo-go_round1.png |
| Go 第 5 回合（after round 5，ascii 战场 + 栈列表） | https://www.staroceans.com/host/2026-12-28/battlesim-demo-go_round5.png |
| VCMI 第 1 回合（round 1 start，`SNAP` 快照渲染） | https://www.staroceans.com/host/2026-12-28/battlesim-demo-vcmi_round1.png |
| VCMI 第 5 回合（round 5 start，`SNAP` 快照渲染） | https://www.staroceans.com/host/2026-12-28/battlesim-demo-vcmi_round5.png |

VCMI 是无头引擎（没有 GUI 画面），它的"战场状态"图是把 `VCMI_QB_TRACE=1` 的 `SNAP` 行
（每栈 side/slot/creature/qty/hp/max_hp/first_hp/pos + 每方总兵力/总血量）用
`gopi tool text2img` 渲染成 PNG；Go 侧是把 `h3sim run --ascii` 的对应回合 ASCII 图渲染
成 PNG。渲染源文本在 `fix/evidence/png/*_source.txt`。

## 6. 已知简化 vs 真 bug

### 6.1 本轮修复的真 bug（1 个）

- **`evaluateAttack` 的反击估计用了受伤后的 clone 栈**（`internal/battlesim/battle/battle.go`）。
  VCMI `AttackPossibility.cpp` 在结算攻击前用原栈估计反击伤害，Go（和 Python 端口）原先用
  已扣血的 `dState` 估反击，导致近战估价偏差、偶发不同选目标。已修，回归测试
  `battle.TestEvaluateAttackRetaliationUsesUndamagedTarget`（golden：cavalier 2 单位
  hp101 vs wight 9 单位 hp145，估价 11.0617）。修前 Go vs Python 258/259，修后 259/259。

### 6.2 已知简化（有意不建模，不是 bug）

- **伤害掷骰**：Go 用确定平均 `(min+max)/2`；VCMI 逐击实掷（这是第 1 回合起最大的分歧源，
  也是 VCMI 同 seed 可重跑不一致的原因）。
- **士气和幸运掷骰**：Go 无 `luck`/`morale` 掷骰；英雄块的 `luck`/`morale` 字段仅记录。
- **战斗内施法**：VCMI 侧 quickbattle harness 以 `enableSpellsUsage=false` 关掉 AI 施法
  （与 Python 端口对齐）；Go 只接受 `spellsA/spellsB` 的开局 7 种法术（haste/slow/bless/
  curse/shield/airShield/slayer）。
- **英雄 4 维中的 spellpower/knowledge**：仅记录（无施法即无作用）。
- **28 项次要技能中 25 项**：仅记录（VCMI 侧引擎会生效，故 hero 类 36 格中一致率偏低）。
- **宝物**：只应用 `ArtifactCatalog` 内的主属性（attack/defense/spellpower/knowledge 的
  加/减值）与 STACKS_SPEED；宝物的其他 bonus（MORALE/LUCK/法术等）不应用；目录外宝物
  仅记录。
- **AI**：Go 是 1-ply greedy（`ChooseAction`，镜像 `BattleEvaluator`），VCMI quickbattle
  用真 `CBattleAI`（多一层内部估价/缓存/随机化），因此选目标与走位从第 1 回合就分叉。
- **VCMI 双格单位默认站位修正（`getAvailableHex`/`getClosestTile`）**：VCMI
  `BattleInfo::generateNewStack` 对每个栈做 `getAvailableHex`，双格单位的占位若压到边列
  （如 defender 5 栈末位 185 的 footprint 185+186 越 x=16）会被挪到最近可站格（184）。
  Go/Python 直接按布局表落位。**本轮实测发现**（`posprobe` 系列：5 栈 defender 双格 →
  VCMI 184，Go 185；6 栈 → VCMI 172 对应 Go 171）。曾在 Go 里实现 `Field.Placement` 并
  复现了 VCMI 开局站位，但它使 Go↔Python 参考实现一致率从 259/259 降到 232/259，故按
  "Go 是 Python 端口的零依赖复刻，差异回归口子留在这里"的约定**未保留代码**，仅记录为
  已知简化。对本 demo 场景：5 栈布局下 VCMI 的 A4=172、B4=184 与 Go 的 171/185 差 1 格，
  已在 §3 的站位表注明。
- **生物特技**：`creatures.json` 里有的（二连击、jousting、双格、无近战/距离惩罚、
  charge_immunity 等）已实现；没有的（龙息、吸血、火盾、施法类等）不建模。

### 6.3 差异是否大到失去意义？

**结论：对"谁赢 + 大概打几回合"有意义；对"每回合逐栈完全一致"无意义。**

- 259 格里 winner 一致 245/259 = 94.59%，支持集口径 250/259 = 96.53%；本 demo 场景双方
  都给出 winner=A。
- 回合数精确只 59.07%，但 ±1 有 88.42%、±2 有 96.91%；本 demo 场景 Go 6 回合 vs VCMI
  5 回合（差 1）。
- 逐回合中间状态（存活数/血量/位置）从第 1 回合起就不同，且 VCMI 同 seed 重复跑本身
  就不稳（253 vs 246），所以不承诺逐回合数值对等。
- 剩下的差异落在已知简化清单里（RNG、真 CBattleAI、未建模的 25 项技能与宝物次级 bonus），
  未发现除 §6.1 外的其它真 bug。

## 7. 可复现

仓库内脚本 `scripts/battlesim-demo-repro.sh`：

```bash
VCMI_QB_BIN=/home/nick/.gopi/sessions/01a2bb7a-ff5a-741b-992c-18419f137171/harness/quickbattle_trace \
VCMI_QB_CWD=/tmp/vcmi_qb/build/bin \
ORACLE_JSON=/home/nick/.gopi/sessions/01a2bb7a-ff5a-741b-992c-18419f137171/oracle-results.json \
  bash scripts/battlesim-demo-repro.sh /home/nick/.gopi/sessions/01a2bb7a-ff5a-741b-992c-18419f137171/fix/evidence/repro-run
```

第 2 步（Go 侧）也要求 `--trace` 输出 `snapshot` 事件（`log.TypeSnapshot`，字段
`phase/snap_alive_a/snap_alive_b/total_hp_a/total_hp_b/stacks[]`）；`--ascii` 的起始与
每回合渲染为 PNG 源文本。
