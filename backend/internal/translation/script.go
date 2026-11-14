package translation

import (
	"errors"
	"strings"
	"unicode"
)

func scriptInstruction(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "ba":
		return " Write Bashkir in its standard Cyrillic alphabet, including Ә ә, Ө ө, Ү ү, Ғ ғ, Ҡ ҡ, Ң ң, Ҙ ҙ, Ҫ ҫ, Һ һ where appropriate. Example: Хәйерле иртә. Never use Latin transliteration or phonetic transcription."
	case "ru":
		return " Write Russian in its standard Cyrillic alphabet, never in Latin transliteration."
	default:
		return ""
	}
}

// Refuse a transliterated Bashkir suggestion before it can be saved as a draft.
func validateScript(text, language string) error {
	if strings.ToLower(strings.TrimSpace(language)) != "ba" {
		return nil
	}
	for _, r := range text {
		if unicode.IsLetter(r) && !unicode.In(r, unicode.Cyrillic) {
			return errors.New("ИИ вернул башкирский текст не на кириллице. Повторите генерацию или укажите перевод кириллицей")
		}
	}
	return nil
}
