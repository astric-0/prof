package window

import "testing"

func TestParseHotkey(t *testing.T) {
	tests := []struct {
		in        string
		wantMods  uint32
		wantVK    uint32
		wantCanon string
		wantErr   bool
	}{
		{"", 0, 0, "", false},
		{"none", 0, 0, "", false},
		{"Shift+Alt+P", modShift | modAlt, 'P', "Shift+Alt+P", false},
		{"alt + shift + p", modShift | modAlt, 'P', "Shift+Alt+P", false},
		{"Ctrl+Alt+F9", modControl | modAlt, 0x78, "Ctrl+Alt+F9", false},
		{"Win+Alt+Space", modWin | modAlt, 0x20, "Alt+Win+Space", false},
		{"P", 0, 0, "", true},
		{"Ctrl+Shift", 0, 0, "", true},
		{"Ctrl+A+B", 0, 0, "", true},
		{"Ctrl+UnknownKey", 0, 0, "", true},
	}

	for _, tc := range tests {
		mods, vk, canon, err := ParseHotkey(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseHotkey(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if tc.wantErr {
			continue
		}
		if mods != tc.wantMods || vk != tc.wantVK || canon != tc.wantCanon {
			t.Errorf("ParseHotkey(%q) = (%#x, %#x, %q), want (%#x, %#x, %q)",
				tc.in, mods, vk, canon, tc.wantMods, tc.wantVK, tc.wantCanon)
		}
	}
}
