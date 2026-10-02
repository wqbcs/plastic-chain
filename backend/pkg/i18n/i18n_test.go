package i18n

import (
	"testing"

	"golang.org/x/text/language"
)

func TestNewBundle(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}
	if len(b.locales) == 0 {
		t.Fatal("NewBundle() loaded 0 locales")
	}
	// Verify all expected languages are loaded.
	expected := []string{"en", "zh", "es", "de", "fr"}
	for _, lang := range expected {
		if _, ok := b.locales[lang]; !ok {
			t.Errorf("locale %s not found", lang)
		}
	}
}

func TestLocalize(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	tests := []struct {
		tag language.Tag
		key string
		w   string
	}{
		{language.English, "dpp.status_done", "Production Complete"},
		{language.Chinese, "dpp.status_done", "生产完成"},
		{language.Spanish, "dpp.status_done", "Producción Completada"},
		{language.German, "dpp.status_done", "Produktion Abgeschlossen"},
		{language.French, "dpp.status_done", "Production Terminée"},
		// Missing key should return the key itself.
		{language.English, "dpp.nonexistent", "dpp.nonexistent"},
		// Unknown language falls back to English.
		{language.Japanese, "dpp.status_done", "Production Complete"},
	}

	for _, tt := range tests {
		got := b.Localize(tt.tag, tt.key)
		if got != tt.w {
			t.Errorf("Localize(%s, %s) = %q, want %q", tt.tag, tt.key, got, tt.w)
		}
	}
}

func TestMatchAcceptLanguage(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   language.Tag
	}{
		{"empty header", "", language.English},
		{"en", "en", language.English},
		{"zh-CN", "zh-CN,zh;q=0.9,en;q=0.8", language.Chinese},
		{"zh-HK falls back to zh", "zh-HK,zh-TW;q=0.8", language.Chinese},
		{"es", "es-ES;q=0.9,es;q=0.8", language.Spanish},
		{"de-DE", "de-DE,de;q=0.9", language.German},
		{"fr-FR", "fr-FR,fr;q=0.9", language.French},
		{"ja falls back to en", "ja-JP,jp;q=0.9", language.English},
		{"mixed priority", "en;q=0.5,de;q=0.9,fr;q=0.8", language.German},
		{"invalid header", "not-a-valid-header", language.English},
		{"zero q value", "ja;q=0,de;q=0.9", language.German},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MatchAcceptLanguage(tt.header)
			// Compare base languages.
			gotBase, _ := got.Base()
			wantBase, _ := tt.want.Base()
			if gotBase != wantBase {
				t.Errorf("MatchAcceptLanguage(%q) base = %v, want %v", tt.header, gotBase, wantBase)
			}
		})
	}
}

func TestFindQueryLang(t *testing.T) {
	tests := []struct {
		param     string
		wantTag   language.Tag
		wantFound bool
	}{
		{"", language.English, false},
		{"en", language.English, true},
		{"zh", language.Chinese, true},
		{"es", language.Spanish, true},
		{"de", language.German, true},
		{"fr", language.French, true},
		{"ja", language.English, false}, // unsupported, falls back
		{"invalid", language.English, false},
	}

	for _, tt := range tests {
		gotTag, gotFound := FindQueryLang(tt.param)
		if gotFound != tt.wantFound {
			t.Errorf("FindQueryLang(%q) found = %v, want %v", tt.param, gotFound, tt.wantFound)
		}
		gotBase, _ := gotTag.Base()
		wantBase, _ := tt.wantTag.Base()
		if gotBase != wantBase {
			t.Errorf("FindQueryLang(%q) tag base = %v, want %v", tt.param, gotBase, wantBase)
		}
	}
}

func TestResolveLang(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		accept string
		want   language.Tag
	}{
		{"query takes priority", "zh", "en", language.Chinese},
		{"accept-language fallback", "lang=", "zh-CN", language.Chinese},
		{"both empty → default", "", "", language.English},
		{"query invalid → accept", "lang=xx", "de", language.German},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveLang(tt.query, tt.accept)
			gotBase, _ := got.Base()
			wantBase, _ := tt.want.Base()
			if gotBase != wantBase {
				t.Errorf("ResolveLang(%q, %q) = %v, want %v", tt.query, tt.accept, gotBase, wantBase)
			}
		})
	}
}

func TestListSupported(t *testing.T) {
	supported := ListSupported()
	expected := []string{"en", "zh", "es", "de", "fr"}
	if len(supported) != len(expected) {
		t.Errorf("ListSupported() count = %d, want %d", len(supported), len(expected))
	}
	for i, exp := range expected {
		if supported[i] != exp {
			t.Errorf("ListSupported()[%d] = %q, want %q", i, supported[i], exp)
		}
	}
}

func TestLocalizeMaterialType(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	materials := []struct {
		code string
		en   string
		zh   string
	}{
		{"plastics", "Recycled Plastics", "再生塑料"},
		{"papers", "Recycled Papers", "再生纸品"},
		{"metals", "Recycled Metals", "再生金属"},
		{"textiles", "Recycled Textiles", "再生纺织"},
	}

	for _, m := range materials {
		if got := b.Localize(language.English, "dpp.material_type_"+m.code); got != m.en {
			t.Errorf("material %s en = %q, want %q", m.code, got, m.en)
		}
		if got := b.Localize(language.Chinese, "dpp.material_type_"+m.code); got != m.zh {
			t.Errorf("material %s zh = %q, want %q", m.code, got, m.zh)
		}
	}
}

func TestLocalizeStatus(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	statuses := []struct {
		code string
		en   string
		zh   string
	}{
		{"pending", "Pending Production", "生产待审核"},
		{"producing", "In Production", "生产中"},
		{"done", "Production Complete", "生产完成"},
		{"shipped", "Shipped", "已发货"},
	}

	for _, s := range statuses {
		if got := b.Localize(language.English, "dpp.status_"+s.code); got != s.en {
			t.Errorf("status %s en = %q, want %q", s.code, got, s.en)
		}
		if got := b.Localize(language.Chinese, "dpp.status_"+s.code); got != s.zh {
			t.Errorf("status %s zh = %q, want %q", s.code, got, s.zh)
		}
	}
}

func TestResolveLangFromQuery(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		accept string
		want   language.Tag
	}{
		{"query takes priority", "zh", "en", language.Chinese},
		{"query empty, accept has value", "", "de", language.German},
		{"both empty → default", "", "", language.English},
		{"query invalid → accept", "xx", "fr", language.French},
		// ResolveLangFromQuery must be equivalent to ResolveLang.
		{"equivalence with ResolveLang", "es", "zh-CN", language.Spanish},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveLangFromQuery(tt.query, tt.accept)
			gotBase, _ := got.Base()
			wantBase, _ := tt.want.Base()
			if gotBase != wantBase {
				t.Errorf("ResolveLangFromQuery(%q, %q) = %v, want %v", tt.query, tt.accept, gotBase, wantBase)
			}
			// Verify it returns the same result as ResolveLang.
			gotResolve := ResolveLang(tt.query, tt.accept)
			gotResolveBase, _ := gotResolve.Base()
			if gotBase != gotResolveBase {
				t.Errorf("ResolveLangFromQuery and ResolveLang differ: %v vs %v", got, gotResolve)
			}
		})
	}
}

func TestGetMessagesForLang(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	// Valid tag should return messages and true.
	msgs, ok := b.GetMessagesForLang("en")
	if !ok {
		t.Fatal("GetMessagesForLang(\"en\") ok = false, want true")
	}
	if msgs == nil {
		t.Fatal("GetMessagesForLang(\"en\") messages is nil")
	}
	if _, exists := msgs["dpp.status_done"]; !exists {
		t.Error("GetMessagesForLang(\"en\") missing key \"dpp.status_done\"")
	}

	// Another valid tag.
	_, ok = b.GetMessagesForLang("zh")
	if !ok {
		t.Error("GetMessagesForLang(\"zh\") ok = false, want true")
	}

	// Invalid/unsupported tag should return false.
	_, ok = b.GetMessagesForLang("ja")
	if ok {
		t.Error("GetMessagesForLang(\"ja\") ok = true, want false")
	}

	// Empty tag should return false.
	_, ok = b.GetMessagesForLang("")
	if ok {
		t.Error("GetMessagesForLang(\"\") ok = true, want false")
	}
}

func TestReloadFromFile(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	// Reload should succeed without error.
	if err := b.ReloadFromFile(); err != nil {
		t.Fatalf("ReloadFromFile() error: %v", err)
	}

	// After reload, the bundle should still contain all expected locales.
	expected := []string{"en", "zh", "es", "de", "fr"}
	for _, lang := range expected {
		msgs, ok := b.GetMessagesForLang(lang)
		if !ok {
			t.Errorf("ReloadFromFile(): locale %s missing after reload", lang)
			continue
		}
		if msgs == nil {
			t.Errorf("ReloadFromFile(): locale %s messages is nil after reload", lang)
		}
	}
}

func TestFindBestMatch(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	tests := []struct {
		name string
		tag  language.Tag
		want string // expected key returned by findBestMatch
	}{
		{"exact match en", language.English, "en"},
		{"exact match zh", language.Chinese, "zh"},
		{"exact match es", language.Spanish, "es"},
		{"exact match de", language.German, "de"},
		{"exact match fr", language.French, "fr"},
		// Variant tags fall back to base language.
		{"zh-HK falls back to zh", language.Make("zh-HK"), "zh"},
		{"zh-TW falls back to zh", language.Make("zh-TW"), "zh"},
		{"es-ES falls back to es", language.Make("es-ES"), "es"},
		{"de-DE falls back to de", language.Make("de-DE"), "de"},
		{"fr-FR falls back to fr", language.Make("fr-FR"), "fr"},
		// Unsupported language falls back to en.
		{"ja unsupported falls back to en", language.Japanese, "en"},
		{"ar unsupported falls back to en", language.Make("ar"), "en"},
		{"und unsupported falls back to en", language.Und, "en"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := b.findBestMatch(tt.tag)
			if got != tt.want {
				t.Errorf("findBestMatch(%v) = %q, want %q", tt.tag, got, tt.want)
			}
		})
	}
}

// Benchmark the cost of language matching per request.
func BenchmarkLocalize(b *testing.B) {
	bundle, err := NewBundle()
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bundle.Localize(language.Chinese, "dpp.status_done")
	}
}

// TestFindBestMatchEdgeCases covers remaining branches in findBestMatch.
func TestFindBestMatchEdgeCases(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	tests := []struct {
		name string
		tag  language.Tag
		want string
	}{
		// Test that variant tags properly fall through to base language.
		{"pt-BR falls back to pt (then en)", language.Make("pt-BR"), "en"},
		{"it-IT falls back to it (then en)", language.Make("it-IT"), "en"},
		// Test empty/neutral tag.
		{"neutral tag", language.Make(""), "en"},
		// Test that existing locales match exactly.
		{"en-US exact match", language.Make("en-US"), "en"},
		{"zh-CN exact match", language.Make("zh-CN"), "zh"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := b.findBestMatch(tt.tag)
			if got != tt.want {
				t.Errorf("findBestMatch(%v) = %q, want %q", tt.tag, got, tt.want)
			}
		})
	}
}

// TestLocalizeFallbackPath ensures Localize covers the fallback chain.
func TestLocalizeFallbackPath(t *testing.T) {
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("NewBundle() error: %v", err)
	}

	// Test key not found in any locale - should return key itself.
	got := b.Localize(language.Chinese, "nonexistent_key_xyz")
	if got != "nonexistent_key_xyz" {
		t.Errorf("Localize missing key = %q, want key itself", got)
	}

	// Test unknown language - should fallback to English.
	got = b.Localize(language.Make("xx"), "dpp.status_done")
	if got != "Production Complete" {
		t.Errorf("Localize unknown lang = %q, want English fallback", got)
	}
}
