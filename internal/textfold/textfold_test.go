package textfold

import "testing"

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"Żurek":                         "zurek",
		"BUŁKA":                         "bulka",
		"Zażółć gęślą jaźń":             "zazolc gesla jazn",
		"ŁOSOŚ  z   koprem ":            "losos z koprem",
		"c\u0301wikła":                  "cwikla", // accent as a separate character
		"Crème brûlée, smørrebrød, Öl!": "creme brulee, smorrebrod, ol!",
		"":                              "",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	title := Fold("Żurek z białą kiełbasą 100% domowy")
	for query, want := range map[string]bool{
		"zurek": true, "ŻUREK": true, "Żurek": true, "ure": true, "kielbasa": true,
		"kiełbasa": true, "biala zurek": true, "": true, "  ": true, "100%": true,
		"%": true, "_": false, "bulka": false, "zurek bulka": false,
	} {
		if got := Match(title, query); got != want {
			t.Errorf("Match(%q) = %v, want %v", query, got, want)
		}
	}
}
