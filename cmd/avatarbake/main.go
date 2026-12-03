// Command avatarbake regenerates internal/server/static/board-avatars.json, the website's
// board-avatar headshots, from the fighter art the app ships. Run it whenever the kit pin,
// the pirate-hat art, the kit's cosmetics (Outfit 2, helmets), the roster or the colour catalog
// changes:
//
//	go run ./cmd/avatarbake -kit <fighter-engine-kit checkout> -fgc <controller-tester-fgc checkout> \
//	    [-cosmetics <kit checkout>/PuppetPresentation/Resources/PuppetPresentation/cosmetics]
//
// -cosmetics lets Outfit 2 and the helmets come from a newer kit export than the bodies, so
// the Outfit 1 art stays exactly what the app ships while the outfit art lands.
//
// Both sources are private repositories; only the baked headshot paths land here.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/LoweKeyFlexin/share-ct/internal/avatarart"
)

func main() {
	kit := flag.String("kit", "", "fighter-engine-kit checkout (the revision fgc's Package.resolved pins)")
	fgc := flag.String("fgc", "", "controller-tester-fgc checkout")
	out := flag.String("out", "internal/server/static/board-avatars.json", "output file")
	cosmetics := flag.String("cosmetics", "", "the kit's exported cosmetics folder (default: <kit>/PuppetPresentation/Resources/PuppetPresentation/cosmetics)")
	refGear := flag.String("refgear", "", "fgc ReferenceGear folder (default: <fgc>/Sources/CTDrillsDiagnostic/ReferenceGear when present)")
	flag.Parse()
	if *kit == "" || *fgc == "" {
		flag.Usage()
		os.Exit(2)
	}
	if *cosmetics == "" {
		*cosmetics = filepath.Join(*kit, "PuppetPresentation/Resources/PuppetPresentation/cosmetics")
	}
	if *refGear == "" {
		candidate := filepath.Join(*fgc, "Sources/CTDrillsDiagnostic/ReferenceGear")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			*refGear = candidate
		}
	}
	data, err := avatarart.BakeJSON(avatarart.Inputs{
		KitResources:  filepath.Join(*kit, "PuppetPresentation/Resources/PuppetPresentation"),
		GearDir:       filepath.Join(*fgc, "Sources/CTDrillsDiagnostic/Gear/pirate-hat"),
		Roster:        filepath.Join(*fgc, "CTCore/FighterRoster.swift"),
		Colours:       filepath.Join(*fgc, "CTCore/DrillsColourCatalog.swift"),
		Cosmetics:     *cosmetics,
		ReferenceGear: *refGear,
		CastPoses:     filepath.Join(*fgc, "Sources/CTDrillsDiagnostic/CastPoses"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "avatarbake:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "avatarbake:", err)
		os.Exit(1)
	}
	var o avatarart.Output
	_ = json.Unmarshal(data, &o)
	fmt.Printf("wrote %s: %d bytes, %d fighters\n", *out, len(data), len(o.Fighters))
}
