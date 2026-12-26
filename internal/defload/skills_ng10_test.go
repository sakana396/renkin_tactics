package defload_test

import (
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

func TestNG10SkillDefinitions(t *testing.T) {
	t.Run("TC-DES-NG-31-01 新作の定義値", func(t *testing.T) {
		cat, err := defload.Load(data.Alchemy())
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []defs.SkillDef{
			{ID: "long_throw", Name: "遠投", Effect: "long_throw", Range: 1},
			{ID: "teamwork", Name: "連携", Effect: "teamwork", Power: 2, Guard: 2},
			{ID: "reach_out", Name: "届け上手", Effect: "reach_out", Range: 2},
			{ID: "hit_and_run", Name: "一撃離脱", Effect: "hit_and_run"},
		} {
			if got, ok := cat.Skill(want.ID); !ok || got != want {
				t.Errorf("%q: %+v、期待値 %+v", want.ID, got, want)
			}
		}
	})
	t.Run("TC-DES-NG-29-03 存在しないキャラスキル", func(t *testing.T) {
		m := baseFS(t)
		f := m["characters.toml"]
		f.Data = []byte(strings.Replace(string(f.Data), "skill = \"inspire\"", "skill = \"missing_ng10\"", 1))
		if _, err := defload.Load(m); err == nil || !strings.Contains(err.Error(), "missing_ng10") {
			t.Fatalf("参照の誤り: %v", err)
		}
	})
	for _, tc := range []struct{ effect, field, values string }{
		{"long_throw", "range", ""}, {"long_throw", "range", "range = 0"},
		{"reach_out", "range", "range = -1"}, {"reach_out", "値の型", "range = 1.5"},
		{"reach_out", "guard", "range = 2\nguard = 0"},
		{"teamwork", "power", "guard = 2"}, {"teamwork", "guard", "power = 2"},
		{"teamwork", "power", "power = -2\nguard = 2"},
		{"teamwork", "guard", "power = 2\nguard = 0"},
		{"teamwork", "range", "power = 2\nguard = 2\nrange = 0"},
		{"hit_and_run", "hit", "hit = 0"}, {"hit_and_run", "avoid", "avoid = 0"},
		{"hit_and_run", "chance", "chance = 0"}, {"hit_and_run", "multiplier", "multiplier = 0"},
		{"pavise", "power", "chance = 30\npower = 0"},
		{"unknown", "effect", ""},
	} {
		t.Run("TC-DES-NG-31-02 "+tc.effect+" "+tc.field+" "+tc.values, func(t *testing.T) {
			m := baseFS(t)
			appendTo("skills.toml", "\n[[skills]]\nid = \"ng10\"\nname = \"試験\"\neffect = \""+tc.effect+"\"\n"+tc.values+"\n")(t, m)
			if _, err := defload.Load(m); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("定義の誤り: %v", err)
			}
		})
	}
}
