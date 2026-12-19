package leaderboard

import "testing"

func TestOtherRanksKindsTogetherWithOneCrown(t *testing.T) {
	h := newHarness(t)
	for i, kind := range []string{"pencil", "other"} {
		id, token := h.player()
		ms := 200 + float64(i)*10
		body := trial(kind, kind, []float64{ms, ms + 1, ms + 2}, 0)
		body["device_label"] = []string{"Apple Pencil", "Adaptive device"}[i]
		for _, code := range []int{201, 200} {
			rec, out := h.submit(token, body)
			if rec.Code != code || out["rank"] != float64(i+1) || out["reaction_crown_earned"] != (i == 0) || out["reaction_crown_source"] != "other" {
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
		if len(rows) != 2 || rows[0]["source"] != "other" || rows[0]["device_label"] != "Apple Pencil" {
			t.Fatalf("%v", rows)
		}
	}
	if rows, _ := h.recent("?source=other"); len(rows) != 2 {
		t.Fatal(rows)
	}
	for _, src := range crownSources {
		if src == "other" {
			continue
		}
		if rows := h.board("?source=" + src); len(rows) != 0 {
			t.Fatal(rows)
		}
	}
}

func TestMouseCrownIsIndependentAndPrivate(t *testing.T) {
	h := newHarness(t)
	_, a := h.player()
	_, b := h.player()
	h.submit(b, trial("keys", "keyboard", []float64{200, 203, 206}, 0))
	h.submit(a, trial("ball", "mouse", []float64{180, 183, 186}, 0))
	_, lost := h.submit(a, trial("slower", "keyboard", []float64{250, 252, 253}, 0))
	if lost["reaction_crown_earned"] != false {
		t.Fatal(lost)
	}
	_, win := h.submit(a, trial("faster", "keyboard", []float64{170, 172, 173}, 0))
	if win["reaction_crown_earned"] != true {
		t.Fatal(win)
	}
	_, own := h.do("GET", "/v1/board?source=mouse", "", a, "")
	awards := own["reaction_crowns"].(map[string]any)
	if len(awards) != 2 || awards["mouse"] == nil || awards["keyboard"] == nil {
		t.Fatal(own)
	}
	_, public := h.do("GET", "/v1/board?source=all", "", "", "")
	if public["reaction_crowns"] != nil {
		t.Fatal(public)
	}
}

func TestFootControllerLabelsRespectSubmittedBoard(t *testing.T) {
	for _, tc := range []struct{ source, label, want string }{
		{"other", "VARMILO FHG03", "Varmilo FHG03 Foot Controller"},
		{"other", "VARMILO FFG04", "Varmilo FFG04 Foot Controller"},
		{"other", "VARMILO FIG04", "Varmilo FIG04 Foot Controller"},
		{"other", "Varmilo FIG04 Foot Controller", "Varmilo FIG04 Foot Controller"},
		{"keyboard", "VARMILO FIG04", "VARMILO FIG04"},
		{"mouse", "VARMILO FHG03", "VARMILO FHG03"},
		{"other", "VARMILO FIG04X", "VARMILO FIG04X"},
	} {
		t.Run(tc.source+tc.label, func(t *testing.T) {
			h := newHarness(t)
			_, token := h.player()
			body := trial("foot", tc.source, []float64{200, 202, 203}, 0)
			body["device_label"] = tc.label
			rec, out := h.submit(token, body)
			if rec.Code != 201 || out["reaction_crown_source"] != tc.source {
				t.Fatalf("%d %v", rec.Code, out)
			}
			for _, board := range []string{tc.source, "all"} {
				rows := h.board("?source=" + board)
				if len(rows) != 1 || rows[0]["source"] != tc.source || rows[0]["device_label"] != tc.want {
					t.Fatalf("%s: %v", board, rows)
				}
			}
		})
	}
}

func TestDonnerLegacyLabelOnOther(t *testing.T) {
	h := newHarness(t)
	id, token := h.player()
	body := trial("donner", "other", []float64{200, 210, 220}, 0)
	body["device_label"] = "DONNER N25 · MIDI"
	rec, out := h.submit(token, body)
	if rec.Code != 201 || out["reaction_crown_source"] != "other" {
		t.Fatal(rec.Code, out)
	}
	for _, src := range []string{"other", "all"} {
		board := h.board("?source=" + src)
		q := "?source=" + src
		if src == "all" {
			q = ""
		}
		recent, _ := h.recent(q)
		for _, rows := range [][]map[string]any{board, recent} {
			if len(rows) != 1 || rows[0]["device_label"] != "Donner N-25 Mini MIDI Keyboard" || rows[0]["source"] != "other" {
				t.Fatal(rows)
			}
		}
	}
	var stored string
	if err := h.db.DB().QueryRow("SELECT device_label FROM submissions WHERE player_id=?", id).Scan(&stored); err != nil || stored != "DONNER N25 · MIDI" {
		t.Fatal(stored, err)
	}
	for _, label := range []string{"Apple Pencil", "Varmilo FHG03 Foot Controller", "DONNER N25X · MIDI", "Donner N-25 Mini MIDI Keyboard", "Other · MIDI"} {
		if displayDeviceLabel("other", label) != label {
			t.Fatal(label)
		}
	}
	if displayDeviceLabel("keyboard", "DONNER N25 · MIDI") != "DONNER N25 · MIDI" {
		t.Fatal("changed keyboard")
	}
}
