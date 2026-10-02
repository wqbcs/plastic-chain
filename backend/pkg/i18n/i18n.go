package i18n

import (
	"fmt"
	"strings"
	"sync"

	"golang.org/x/text/language"
)

// Bundle holds translation messages for supported locales.
type Bundle struct {
	locales map[string]map[string]string
	mu      sync.RWMutex
}

// supportedLanguages lists the supported locale codes.
var supportedLanguages = []string{"en", "zh", "es", "de", "fr"}

// defaultMessages contains hardcoded fallback translations.
var defaultMessages = map[string]map[string]string{
	"en": {
		"dpp.status_pending": "Pending Production",
		"dpp.status_producing": "In Production",
		"dpp.status_done": "Production Complete",
		"dpp.status_shipped": "Shipped",
		"dpp.material_type_plastics": "Recycled Plastics",
		"dpp.material_type_papers": "Recycled Papers",
		"dpp.material_type_metals": "Recycled Metals",
		"dpp.material_type_textiles": "Recycled Textiles",
	},
	"zh": {
		"dpp.status_pending": "生产待审核",
		"dpp.status_producing": "生产中",
		"dpp.status_done": "生产完成",
		"dpp.status_shipped": "已发货",
		"dpp.material_type_plastics": "再生塑料",
		"dpp.material_type_papers": "再生纸品",
		"dpp.material_type_metals": "再生金属",
		"dpp.material_type_textiles": "再生纺织",
	},
	"es": {
		"dpp.status_pending": "Pendiente de Producción",
		"dpp.status_producing": "En Producción",
		"dpp.status_done": "Producción Completada",
		"dpp.status_shipped": "Enviado",
		"dpp.material_type_plastics": "Plásticos Reciclados",
		"dpp.material_type_papers": "Papeles Reciclados",
		"dpp.material_type_metals": "Metales Reciclados",
		"dpp.material_type_textiles": "Textiles Reciclados",
	},
	"de": {
		"dpp.status_pending": "Wartend auf Produktion",
		"dpp.status_producing": "In Produktion",
		"dpp.status_done": "Produktion Abgeschlossen",
		"dpp.status_shipped": "Versendet",
		"dpp.material_type_plastics": "Recycelte Kunststoffe",
		"dpp.material_type_papers": "Recycelte Papiere",
		"dpp.material_type_metals": "Recycelte Metalle",
		"dpp.material_type_textiles": "Recycelte Textilien",
	},
	"fr": {
		"dpp.status_pending": "En Attente de Production",
		"dpp.status_producing": "En Production",
		"dpp.status_done": "Production Terminée",
		"dpp.status_shipped": "Expédié",
		"dpp.material_type_plastics": "Plastiques Recyclés",
		"dpp.material_type_papers": "Papiers Recyclés",
		"dpp.material_type_metals": "Métaux Recyclés",
		"dpp.material_type_textiles": "Textiles Recyclés",
	},
}

// NewBundle creates a new i18n bundle with default translations loaded.
func NewBundle() (*Bundle, error) {
	b := &Bundle{
		locales: make(map[string]map[string]string),
	}
	for lang, msgs := range defaultMessages {
		b.locales[lang] = make(map[string]string, len(msgs))
		for k, v := range msgs {
			b.locales[lang][k] = v
		}
	}
	return b, nil
}

// Localize returns the translation for the given language tag and message key.
func (b *Bundle) Localize(tag language.Tag, key string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()

	lang := b.findBestMatch(tag)
	if msgs, ok := b.locales[lang]; ok {
		if val, ok := msgs[key]; ok {
			return val
		}
	}
	// Fallback to English
	if lang != "en" {
		if msgs, ok := b.locales["en"]; ok {
			if val, ok := msgs[key]; ok {
				return val
			}
		}
	}
	return key
}

// findBestMatch returns the best matching locale key for the given tag.
func (b *Bundle) findBestMatch(tag language.Tag) string {
	base, _ := tag.Base()
	baseStr := base.String()

	// Try exact match first
	if _, ok := b.locales[baseStr]; ok {
		return baseStr
	}

	// Try common variants
	switch baseStr {
	case "zh":
		if _, ok := b.locales["zh"]; ok {
			return "zh"
		}
	case "es":
		if _, ok := b.locales["es"]; ok {
			return "es"
		}
	case "de":
		if _, ok := b.locales["de"]; ok {
			return "de"
		}
	case "fr":
		if _, ok := b.locales["fr"]; ok {
			return "fr"
		}
	}

	// Default to English
	return "en"
}

// GetMessagesForLang returns the message map for the given language code.
func (b *Bundle) GetMessagesForLang(code string) (map[string]string, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	msgs, ok := b.locales[code]
	if !ok {
		return nil, false
	}
	// Return a copy to prevent external modification
	result := make(map[string]string, len(msgs))
	for k, v := range msgs {
		result[k] = v
	}
	return result, true
}

// ReloadFromFile reloads translations from files (no-op for bundled translations).
func (b *Bundle) ReloadFromFile() error {
	return nil
}

// MatchAcceptLanguage parses an Accept-Language header and returns the best match.
func MatchAcceptLanguage(header string) language.Tag {
	if header == "" {
		return language.English
	}

	supported := map[string]language.Tag{
		"en": language.English,
		"zh": language.Chinese,
		"es": language.Spanish,
		"de": language.German,
		"fr": language.French,
	}

	parts := strings.Split(header, ",")
	var bestMatch language.Tag
	var bestQuality float32 = -1

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		pieces := strings.Split(part, ";")
		tagStr := strings.TrimSpace(pieces[0])
		// Validate: only accept known 2-letter language codes
		if len(tagStr) < 2 || len(tagStr) > 5 {
			continue
		}
		base := strings.ToLower(tagStr[:2])
		if _, ok := supported[base]; !ok {
			continue
		}

		tag, err := language.Parse(tagStr)
		if err != nil {
			continue
		}

		quality := float32(1.0)
		for i := 1; i < len(pieces); i++ {
			if strings.HasPrefix(pieces[i], "q=") {
				fmt.Sscanf(pieces[i], "q=%f", &quality)
				break
			}
		}

		if quality > bestQuality {
			bestQuality = quality
			bestMatch = tag
		}
	}

	if bestMatch == (language.Tag{}) {
		return language.English
	}
	return bestMatch
}

// FindQueryLang extracts language from query parameter.
func FindQueryLang(param string) (language.Tag, bool) {
	if param == "" {
		return language.English, false
	}

	supported := map[string]language.Tag{
		"en": language.English,
		"zh": language.Chinese,
		"es": language.Spanish,
		"de": language.German,
		"fr": language.French,
	}

	tag, ok := supported[strings.ToLower(param)]
	if !ok {
		return language.English, false
	}
	return tag, true
}

// ResolveLang determines the best language from query and accept header.
func ResolveLang(query, accept string) language.Tag {
	if query != "" {
		if tag, ok := FindQueryLang(query); ok {
			return tag
		}
	}
	return MatchAcceptLanguage(accept)
}

// ResolveLangFromQuery is an alias for ResolveLang.
func ResolveLangFromQuery(query, accept string) language.Tag {
	return ResolveLang(query, accept)
}

// ListSupported returns the list of supported language codes.
func ListSupported() []string {
	return supportedLanguages
}
