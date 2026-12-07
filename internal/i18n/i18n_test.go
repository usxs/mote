package i18n

import (
	"encoding/json"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"zh":              "zh-CN",
		"zh-CN":           "zh-CN",
		"zh-TW":           "zh-CN",
		"zh-HK":           "zh-CN",
		"en":              "en",
		"en-US":           "en",
		"fr-FR":           "en",
		"":                "en",
		"  zh_CN.UTF-8  ": "zh-CN",
	}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDetectAcceptLanguage(t *testing.T) {
	cases := map[string]string{
		"zh-CN,zh;q=0.9,en;q=0.8":    "zh-CN",
		"en-US,en;q=0.9,zh-CN;q=0.7": "en",
		"zh-TW,zh;q=0.9":             "zh-CN",
		"fr-FR,fr;q=0.9":             "en",
		"*":                          "",
		"":                           "",
	}
	for header, want := range cases {
		if got := DetectAcceptLanguage(header); got != want {
			t.Fatalf("DetectAcceptLanguage(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestEnglishDictionaryIsValid(t *testing.T) {
	var dict map[string]string
	if err := json.Unmarshal(English(), &dict); err != nil {
		t.Fatalf("English dictionary is not valid JSON: %v", err)
	}
	if len(dict) < 1000 {
		t.Fatalf("English dictionary has only %d entries", len(dict))
	}
	for _, key := range []string{"检测", "友链", "版本与更新", "通知模板"} {
		if dict[key] == "" {
			t.Fatalf("English dictionary is missing %q", key)
		}
	}
}
