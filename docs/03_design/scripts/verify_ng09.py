"""DES-NG09 v0.2 の算術例と操作の可否の表を独立に検算する。"""


def attack_speed(speed, weight, strength):
    return max(0, speed - max(0, weight - strength))


def hit_rate(skill, weapon_hit, triangle, avoid):
    return min(100, max(0, skill * 2 + weapon_hit + 15 * triangle - avoid))


def misses(display_hit):
    return sum(1 for first in range(100) for second in range(100)
               if first + second >= 2 * display_hit)


scout_speed = attack_speed(10, 4, 3)
spearman_speed = attack_speed(5, 5, 5)
bandit_speed = attack_speed(3, 4, 5)
assert (scout_speed, spearman_speed, bandit_speed) == (9, 5, 3)
assert 3 + 5 - 3 - 1 == 4

plain_lance_hit = hit_rate(5, 80, 1, scout_speed * 2)
forest_lance_hit = hit_rate(5, 80, 1, scout_speed * 2 + 20)
forest_sword_hit = hit_rate(2, 90, 0, scout_speed * 2 + 20)
assert (plain_lance_hit, forest_lance_hit, forest_sword_hit) == (87, 67, 56)
assert (misses(plain_lance_hit), misses(forest_lance_hit),
        misses(forest_sword_hit)) == (325, 2145, 3828)

plain_lance_damage = max(0, 5 + 7 + 1 - 2)
forest_lance_damage = max(0, 5 + 7 + 1 - (2 + 1))
forest_sword_damage = max(0, 5 + 5 - (2 + 1))
assert (plain_lance_damage, forest_lance_damage,
        forest_sword_damage) == (11, 10, 7)
assert ((16 - 1) // plain_lance_damage + 1,
        (16 - 1) // forest_lance_damage + 1,
        (16 - 1) // forest_sword_damage + 1) == (2, 2, 3)



def can_operate(cls, kind, dx, dy):
    """E-174 の操作の位置の規則。dx, dy は仕掛けのマスからの差。扉は判断 1 の推奨 A（隣から）。"""
    dist = abs(dx) + abs(dy)
    if kind == "broken_device":
        return cls == "alchemist" and dist == 0
    if kind == "door":
        return cls in ("alchemist", "scout") and dist == 1
    if cls == "scout":
        return dist <= 1
    return cls == "alchemist" and dist == 0


cells = [(0, 0), (1, 0), (0, 1), (2, 0), (1, 1)]
for kind in ("broken_device", "sealed_device", "chest"):
    ok = {c: [can_operate(k, kind, *c) for k in ("alchemist", "scout", "heavy")]
          for c in cells}
    if kind == "broken_device":
        assert ok[(0, 0)] == [True, False, False] and not any(ok[(1, 0)])
    else:
        assert ok[(0, 0)] == [True, True, False]
        assert ok[(1, 0)] == [False, True, False] and not any(ok[(2, 0)])
        assert not any(ok[(1, 1)])
assert [can_operate(k, "door", 1, 0) for k in ("alchemist", "scout", "heavy")] == [True, True, False]
assert not can_operate("alchemist", "door", 0, 0)

print("DES-NG09 v0.2: 攻速・命中・回避・ダメージ・致死回数と操作の可否の検算成功")
