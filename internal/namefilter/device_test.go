package namefilter

import "testing"

func TestDisplayDevice(t *testing.T) {
	for _, name := range []string{
		"Touch",
		"Keyboard",
		"DUALSHOCK 4 Wireless Controller",
		"XInput STANDARD GAMEPAD",
		"Steam Deck Controller",
		"N64 Controller",
		"Backbone One",
		"Varmilo HA10 (Keyboard Mode)",
		"Retro-Bit SFII / Sega Genesis 6-Button",
		"Corsair Novablade PRO Wireless Hall Effect Leverless Controller",
		"Apple Pencil",
		"Xbox Bluetooth Gamepad",
		"ZEROPLUS P4 Wired Gamepad V1.7",
		"Victrix Pro FS-12 for PS5",
		"Valve Software Steam Controller Mouse",
		"Ploopy Adept Trackball",
		"Keychron Keychron BM24",
		"DualSense Wireless Controller",
		"Donner N-25 Mini MIDI Keyboard",
		"Backbone One PlayStation® Edition",
		"GameSir-G8",
		"Xbox / XInput Controller",
		"Varmilo FFG04 Foot Controller",
		"Rectangle Corner Firmware (PS4/PS5)",
		"MX Master 3S",
		"Microsoft X-Box 360 pad",
		"Microsoft Microsoft® Comfort Mouse 4500",
		"HORI Real Arcade Pro.4",
		"Generic USB Gamepad",
		"Pro Controller",
		"Generic Controller - DS4 Mode",
		"DualShock 4 Controller",
		"8BitDo Lite 2",
		"DONNER N25X · MIDI",
		"Aaron’s Controller",
		"ワイヤレスコントローラー",
		"",
	} {
		if got := DisplayDevice(name); got != name {
			t.Errorf("%q became %q", name, got)
		}
	}
	for _, name := range []string{
		"https://evil.example/x",
		"visit evil.com now",
		"WWW.evil",
		"evil.gg/join",
		"go to evil．com",
		"<b>hi</b>",
		"a\nb",
		"a\u202eb",
		"win $100!",
		"😀",
		"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
	} {
		if got := DisplayDevice(name); got != "Controller" {
			t.Errorf("%q is shown as %q", name, got)
		}
	}
}
