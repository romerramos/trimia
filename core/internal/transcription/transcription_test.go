package transcription

import "testing"

func TestIsFillerWord(t *testing.T) {
	fillers := []string{"um", "Uh,", "ummm", "mhmm", "mm-mm", "uh-huh", "eh", "Ehhh...", "em", "emmm", "mmm", "hmm", "ah", "[UM]", "[uh]"}
	for _, word := range fillers {
		if !IsFillerWord(word) {
			t.Errorf("IsFillerWord(%q) = false, want true", word)
		}
	}

	words := []string{"este", "sea", "hola", "me", "mes", "hay", "a", "the", "summer"}
	for _, word := range words {
		if IsFillerWord(word) {
			t.Errorf("IsFillerWord(%q) = true, want false", word)
		}
	}
}
