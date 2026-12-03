package avatarart

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// castIdle reads just frame zero of the app's neutral idle presentation.
func castIdle(dir, body, skeletonHash string, fallback clip) (clip, error) {
	family := strings.TrimSuffix(body, "-o2")
	if dir == "" || family == referenceBodyID {
		return fallback, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, family+".ctpose"))
	if os.IsNotExist(err) {
		return fallback, nil
	}
	if err != nil {
		return clip{}, err
	}
	var header struct {
		Skeleton      string
		Presentations []string
		Bones         []string
		Variants      [][]string
		Orders        [][][]string
		Tracks        map[string]struct{ Offset, Count int }
	}
	if len(data) < 4 {
		return clip{}, fmt.Errorf("%s: truncated pose pack", family)
	}
	size := int(binary.LittleEndian.Uint32(data))
	if size > len(data)-4 {
		return clip{}, fmt.Errorf("%s: truncated pose header", family)
	}
	if err := json.Unmarshal(data[4:4+size], &header); err != nil {
		return clip{}, fmt.Errorf("%s: pose header: %w", family, err)
	}
	track, ok := header.Tracks["neutral.idle"]
	if indexOf(header.Presentations, body) < 0 || !ok {
		return fallback, nil
	}
	const boneBytes = 17
	payload := data[4+size:]
	stride := 1 + boneBytes*len(header.Bones)
	if header.Skeleton != skeletonHash || len(header.Bones) == 0 || len(header.Bones) != len(header.Variants) ||
		track.Offset < 0 || track.Offset > len(payload) || track.Count < 1 || track.Count > (len(payload)-track.Offset)/stride {
		return clip{}, fmt.Errorf("%s: incompatible neutral idle", family)
	}
	row := payload[track.Offset:][:stride]
	var idle clip
	for index, name := range header.Bones {
		b := row[1+index*boneBytes:][:boneBytes]
		var values [4]float64
		for i := range values {
			values[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:])))
			if math.IsNaN(values[i]) || math.IsInf(values[i], 0) {
				return clip{}, fmt.Errorf("%s: non-finite pose for bone %s", family, name)
			}
		}
		k := keyframe{X: &values[0], Y: &values[1], Rotation: &values[2], LengthScale: &values[3]}
		if variant := int(b[16]); variant < len(header.Variants[index]) {
			k.Variant = &header.Variants[index][variant]
		}
		idle.Tracks = append(idle.Tracks, boneTrack{Bone: name, Keyframes: []keyframe{k}})
	}
	if order := int(row[0]); order > 0 && order <= len(header.Orders) {
		var key groupOrderKey
		for _, group := range header.Orders[order-1] {
			raw, err := json.Marshal(group)
			if err != nil {
				return clip{}, err
			}
			key.GroupOrder = append(key.GroupOrder, raw)
		}
		idle.GroupOrderKeys = append(idle.GroupOrderKeys, key)
	}
	return idle, nil
}
