package dictionary

import "strings"

// languageRegistry maps an ISO 639-1 (mostly) code to the English display
// name Wiktionary itself uses for that language's section headers. It is
// intentionally static — dictionary lookups must stay bounded and offline
// validatable, so codes are checked against this table rather than fetched
// from a live "list of all Wiktionary languages" endpoint (which has
// thousands of entries, most never requested in practice).
//
// DICTIONARY_LANGUAGES (see service.go) narrows this down to the set the
// deployment actually wants to serve; this table is the maximum it can
// select from.
var languageRegistry = map[string]string{
	"en": "English", "fa": "Persian", "ar": "Arabic", "fr": "French", "de": "German",
	"es": "Spanish", "it": "Italian", "pt": "Portuguese", "ru": "Russian", "zh": "Chinese",
	"ja": "Japanese", "ko": "Korean", "tr": "Turkish", "nl": "Dutch", "hi": "Hindi",
	"ur": "Urdu", "sv": "Swedish", "pl": "Polish", "he": "Hebrew", "id": "Indonesian",
	"vi": "Vietnamese", "th": "Thai", "el": "Greek", "cs": "Czech", "ro": "Romanian",
	"hu": "Hungarian", "fi": "Finnish", "da": "Danish", "no": "Norwegian", "uk": "Ukrainian",
	"bg": "Bulgarian", "sr": "Serbian", "hr": "Croatian", "sk": "Slovak", "lt": "Lithuanian",
	"lv": "Latvian", "et": "Estonian", "ka": "Georgian", "hy": "Armenian", "az": "Azerbaijani",
	"kk": "Kazakh", "uz": "Uzbek", "mn": "Mongolian", "bn": "Bengali", "ta": "Tamil",
	"te": "Telugu", "ml": "Malayalam", "kn": "Kannada", "mr": "Marathi", "gu": "Gujarati",
	"pa": "Punjabi", "si": "Sinhalese", "my": "Burmese", "km": "Khmer", "lo": "Lao",
	"ne": "Nepali", "ps": "Pashto", "ku": "Kurdish", "sw": "Swahili", "am": "Amharic",
	"yo": "Yoruba", "ig": "Igbo", "ha": "Hausa", "zu": "Zulu", "af": "Afrikaans",
	"sq": "Albanian", "mk": "Macedonian", "eu": "Basque", "ca": "Catalan", "gl": "Galician",
	"is": "Icelandic", "ga": "Irish", "cy": "Welsh", "mt": "Maltese", "lb": "Luxembourgish",
	"fo": "Faroese", "gd": "Scottish Gaelic", "tl": "Tagalog",
}

// defaultLanguages is DICTIONARY_LANGUAGES' default value: a curated subset
// of languageRegistry covering the languages this service is expected to
// actually serve out of the box. Deployments widen or narrow this with the
// env var; "all" selects every code in languageRegistry.
const defaultLanguages = "en,fa,ar,fr,de,es,it,pt,ru,zh,ja,ko,tr,nl,hi,ur,tl"

func languageDisplayName(code string) (string, bool) {
	name, ok := languageRegistry[strings.ToLower(strings.TrimSpace(code))]
	return name, ok
}

// parseLanguageSet turns DICTIONARY_LANGUAGES' raw value into the set of
// codes this deployment accepts, intersected with languageRegistry so an
// unrecognized or misspelled code in the env var is silently dropped rather
// than accepted as an opaque, unvalidatable string.
func parseLanguageSet(raw string) map[string]string {
	out := make(map[string]string)
	if strings.EqualFold(strings.TrimSpace(raw), "all") {
		for code, name := range languageRegistry {
			out[code] = name
		}
		return out
	}
	for _, part := range strings.Split(raw, ",") {
		code := strings.ToLower(strings.TrimSpace(part))
		if code == "" {
			continue
		}
		if name, ok := languageRegistry[code]; ok {
			out[code] = name
		}
	}
	return out
}
