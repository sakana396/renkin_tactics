package core_test

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// ng09Digest は、章ごとに固定 seed の自動の試し遊びを行い、手順と盤面をまとめた値を返す。
func ng09Digest(t *testing.T, cat *defs.Catalog, chapter string) string {
	t.Helper()
	sum := sha256.New()
	for seed := uint64(1); seed <= 3; seed++ {
		c, err := core.NewCampaignAt(cat, core.Withdraw, chapter)
		if err != nil {
			t.Fatal(err)
		}
		s, ids, err := autoCampaignBattle(c, seed, 6)
		if err != nil {
			t.Fatal(err)
		}
		r := autoPlay(s.Battle, ids, autoPlan{}, 30)
		fmt.Fprintf(sum, "%d %v %d %d %v %v\n", seed, r.Result, r.Turns, r.Kills, r.Fallen, r.Deaths)
		for _, u := range s.Battle.Units() {
			fmt.Fprintf(sum, "%s %v %d %v %v %d\n", u.Name, u.Pos, u.HP, u.Alive, u.Collapsed, u.AI)
		}
		for _, h := range s.Battle.History() {
			fmt.Fprintf(sum, "%d %d %d %d %d %v\n", h.Turn, h.Kind, h.Unit, h.Action, h.Target, h.To)
		}
	}
	return fmt.Sprintf("%x", sum.Sum(nil))[:16]
}

// TC-DES-NG-28-18 の期待値は、#237 の変更の前（f743aa5）で同じ試験を流した値。
// 新作の 1〜3 章は #236 で定義を直すので、ここには旧作だけを固定する（新作は #237 の実装時に前後を比べた）。
var ng09Golden = map[string]string{
	"ch01": "23b79e4762da7ced",
	"ch02": "c229ea778d687fb9",
	"ch03": "f487873b9d446310",
	"ch04": "9f9012052696e053",
	"ch05": "fc0a2a43ac9490fe",
	"ch06": "103ef67769f2d26d",
	"ch07": "7eaf62f28ebdcb5a",
	"ch08": "287173fbf9bf0956",
	"ch09": "5e174e57a0354594",
}

func TestAutoplayUnchangedNG09(t *testing.T) {
	t.Run("TC-DES-NG-28-18 / TC-DES-NG-29-02 仕掛けのない章の試し遊びは変わらない", func(t *testing.T) {
		for name, fsys := range map[string]func() (*defs.Catalog, error){
			"base":    func() (*defs.Catalog, error) { return defload.Load(data.Base()) },
			"alchemy": func() (*defs.Catalog, error) { return defload.Load(data.Alchemy()) },
		} {
			cat, err := fsys()
			if err != nil {
				t.Fatal(err)
			}
			for _, ch := range cat.Chapters() {
				got := ng09Digest(t, cat, ch.ID)
				t.Logf("digest %s/%s %s", name, ch.ID, got)
				if name == "base" && got != ng09Golden[ch.ID] {
					t.Errorf("%s: %s（%s のはず）", ch.ID, got, ng09Golden[ch.ID])
				}
			}
		}
	})
}
