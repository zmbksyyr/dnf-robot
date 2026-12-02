# 组队战斗

Robot 根据实际房间、玩家和怪物状态自主接敌，沿现有 UDP / relay 队伍协议发送动作、位置和结果。保留真实协议和必要状态同步，不以完整复刻客户端数值系统作为战斗前提。

## 简单 HP / MP 规则

- 初始上限使用现有登录资源或 USERINFO 基础属性；装备、称号和被动资料不完整时仍可初始化。收到的当前值继续参与后续扣减。
- 技能按已学等级的基础 MP 表扣费；缺表时消耗最大 MP 的 2%，至少 1 点。没有当前 MP 时不虚构可支付的资源；MP 不足时使用可负担技能或普通攻击。
- 普通怪物近战采用共享范围和节奏：200 ms 前摇、单怪 1500 ms 间隔、Robot 750 ms 受击间隔；每次损耗最大 HP 的 2%—4%。发送真实 HIT / HP_DAMAGE，350 ms 后恢复姿态。
- 存活且房间活动有效时，每秒恢复最大 HP 的 1%、最大 MP 的 2%，至少 1 点，恢复不超过上限。HP 为 0 不自动复活；加载、离开副本或活动过期时暂停，不累计延迟期间的回复。
- 技能扣费、受击损耗在发送成功后提交，可靠重传不重复扣减。回复使用单次定时推进，发送失败保留待同步状态。切房保留已消耗资源。

这些是 Robot 自己的简单规则；不继续补齐客户端装备折扣、精确回复或完整伤害与受击公式。

## 定位与验收入口

| 内容 | 主要入口 |
|---|---|
| 房间与目标 | `party_dungeon_world.go`、`party_dungeon_motion.go` |
| 接敌与跟随 | `party_dungeon_navigation.go`、`party_dungeon_follow.go` |
| 技能与协议 | `party_dungeon_skill.go`、`party_dungeon_skill_wire.go` |
| 普通攻击 | `party_dungeon_attack.go`、`party_dungeon_projectile.go`、职业实现 |
| 受击、付款与回复 | `party_dungeon_received_hit.go`、`party_dungeon_resource.go` |

回归检查见资源、受击和技能测试。实际验收仍须观察客户端动作与位移衔接、HP/MP 变化、真实攻击结果；坐标变化或发出动作包不能单独证明自然接敌或击杀。Linux 原服务端是 native 兼容性的对照基准。
