package cli

import (
	"testing"

	"romerramos/trimia/internal/trimia"
)

func TestCutsFlagSelectsStyleAndDetailedFlagsOverrideIt(t *testing.T) {
	cmd := newRootCommand()
	if err := cmd.ParseFlags([]string{"--cuts", "relaxed", "--min-piece", "1.5"}); err != nil {
		t.Fatal(err)
	}

	cuts, err := resolveCuts(cmd.Flags(), "relaxed")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := trimia.CutStyleSettings("relaxed")
	want.MinPiece = 1.5
	if cuts != want {
		t.Fatalf("cuts = %+v, want %+v", cuts, want)
	}

	if _, err := resolveCuts(cmd.Flags(), "wild"); err == nil {
		t.Fatal("resolveCuts(wild) = nil error, want error")
	}
}
