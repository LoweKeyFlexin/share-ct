package avatarart

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCastIdleUsesFirstAuthoredFrameForMatchingPresentation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	header := []byte(`{"skeleton":"test-rig","presentations":["puppet-test","puppet-test-o2"],"bones":["head"],"variants":[["side"]],"orders":[[["core"]]],"tracks":{"neutral.idle":{"offset":2,"count":2}}}`)
	data := binary.LittleEndian.AppendUint32(nil, uint32(len(header)))
	data = append(data, header...)
	data = append(data, 17, 17, 1) // two bytes before the track, then its order selector
	for _, value := range []float32{2.5, -5, 21, .75} {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(value))
	}
	data = append(data, 0) // side head
	data = append(data, make([]byte, 18)...)
	path := filepath.Join(dir, "puppet-test.ctpose")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, body := range []string{"puppet-test", "puppet-test-o2"} {
		idle, err := castIdle(dir, body, "test-rig", clip{})
		if err != nil {
			t.Fatal(err)
		}
		if len(idle.Tracks) != 1 || idle.Tracks[0].Bone != "head" {
			t.Fatalf("%s: unexpected tracks: %+v", body, idle.Tracks)
		}
		k := idle.Tracks[0].Keyframes[0]
		if *k.X != 2.5 || *k.Y != -5 || *k.Rotation != 21 || *k.LengthScale != .75 || *k.Variant != "side" {
			t.Fatalf("%s: unexpected idle keyframe: %+v", body, k)
		}
		if len(idle.GroupOrderKeys) != 1 || string(idle.GroupOrderKeys[0].GroupOrder[0]) != `["core"]` {
			t.Fatalf("%s: unexpected idle draw order: %+v", body, idle.GroupOrderKeys)
		}
	}

	fallback := clip{EngineFrameCount: 32}
	if idle, err := castIdle(dir, "puppet-missing", "test-rig", fallback); err != nil || idle.EngineFrameCount != 32 {
		t.Fatalf("missing pose pack: idle=%+v err=%v", idle, err)
	}
	if _, err := castIdle(dir, "puppet-test", "wrong-rig", fallback); err == nil {
		t.Fatal("accepted a pose authored for a different rig")
	}
	if err := os.WriteFile(path, data[:len(data)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := castIdle(dir, "puppet-test", "test-rig", fallback); err == nil {
		t.Fatal("accepted a truncated neutral idle track")
	}
}
