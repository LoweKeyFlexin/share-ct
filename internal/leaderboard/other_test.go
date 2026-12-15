package leaderboard

import "testing"

func TestOtherRanksKindsTogetherWithoutCrown(t *testing.T) {
	h := newHarness(t)
	for i, kind := range []string{"pencil", "mouse", "other"} {
		id, token := h.player()
		ms := 200 + float64(i)*10
		body := trial(kind, kind, []float64{ms, ms + 1, ms + 2}, 0)
		body["device_label"] = []string{"Apple Pencil", "Trackball", "Adaptive device"}[i]
		for _, code := range []int{201, 200} {
			rec, out := h.submit(token, body)
			if rec.Code != code || out["rank"] != float64(i+1) || out["reaction_crown_earned"] != false {
				t.Fatalf("%s %d %v", kind, rec.Code, out)
			}
		}
		var saved string
		if err := h.db.DB().QueryRow("SELECT coalesce(input_kind,source) FROM submissions WHERE player_id=?", id).Scan(&saved); err != nil || saved != kind {
			t.Fatalf("kind %q %v", saved, err)
		}
		rec, out := h.do("GET", "/v1/board?source=all", "", token, "")
		if rec.Code != 200 || out["reaction_crown"] != nil {
			t.Fatalf("crown %v", out)
		}
	}
	for _, src := range []string{"other", "all"} {
		rows := h.board("?source=" + src)
		if len(rows) != 3 || rows[0]["source"] != "other" || rows[0]["device_label"] != "Apple Pencil" {
			t.Fatalf("%v", rows)
		}
	}
	if rows, _ := h.recent("?source=other"); len(rows) != 3 {
		t.Fatal(rows)
	}
	for _, src := range crownSources {
		if rows := h.board("?source=" + src); len(rows) != 0 {
			t.Fatal(rows)
		}
	}
}
