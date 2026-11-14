package translation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBashkirCyrillicGeneration(t *testing.T) {
	t.Setenv("AI_API_KEY", "test-key")
	first := "Хәйерле иртә"
	second := "Хәйерле иртә!"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(request.Messages[0].Content, "Хәйерле иртә") || !strings.Contains(request.Messages[0].Content, "Never use Latin transliteration") {
			t.Error("missing Bashkir script instruction")
		}
		content, _ := json.Marshal(map[string]string{"first": first, "second": second})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}}}})
	}))
	defer server.Close()
	t.Setenv("AI_API_URL", server.URL)
	c := &Client{}
	out, err := c.Generate(context.Background(), "Доброе утро", "ru", "ba")
	if err != nil || out.First != "Хәйерле иртә" {
		t.Fatal(out, err)
	}
	first = "Xäyerle irtä"
	if _, err = c.Generate(context.Background(), "Доброе утро", "ru", "ba"); err == nil {
		t.Fatal("Latin transliteration accepted")
	}
}
func TestScriptRespectsOtherLanguages(t *testing.T) {
	for _, sample := range []struct {
		text, lang string
		invalid    bool
	}{{"Ә Ө Ү Ғ Ҡ Ң Ҙ Ҫ Һ", "ba", false}, {"Хәйерле irtä", "ba", true}, {"Good morning", "en", false}, {"2026!", "ba", false}} {
		if err := validateScript(sample.text, sample.lang); (err != nil) != sample.invalid {
			t.Errorf("%q (%s): %v", sample.text, sample.lang, err)
		}
	}
}
