package audio

import (
	"math"
	"testing"
)

func TestProgrammeGatingAndPeakCeiling(t *testing.T) {
	quiet := Analysis{Blocks: map[int]int{-380: 47}, Peak: 0.03}
	loud := Analysis{Blocks: map[int]int{-180: 47}, Peak: 0.5}
	var album Analysis
	album.Merge(quiet)
	album.Merge(loud)
	if album.Gain() != 4 || quiet.Gain() != 24 || loud.Gain() != 4 {
		t.Fatalf("album %.2f, quiet %.2f, loud %.2f", album.Gain(), quiet.Gain(), loud.Gain())
	}
	// An energetic transient limits how far a quieter programme can be raised.
	album.Peak = 1
	if album.Gain() != -1 {
		t.Fatalf("true peak ceiling not respected: %.2f", album.Gain())
	}
	if (Analysis{}).Gain() != 0 {
		t.Fatal("silence must use unity gain")
	}
	// Unequal lengths are weighted by windows of audio, not by track count.
	var unequal Analysis
	unequal.Merge(Analysis{Blocks: map[int]int{-200: 900}})
	unequal.Merge(Analysis{Blocks: map[int]int{-160: 100}})
	level, _ := unequal.Integrated()
	expected := 10 * math.Log10((900*math.Pow(10, -2)+100*math.Pow(10, -1.6))/1000)
	if math.Abs(level-expected) > 0.001 {
		t.Fatalf("integrated %.3f, expected %.3f", level, expected)
	}
}
