package text

import (
	"strings"
	"testing"
	"time"

	"github.com/mowshon/moviego/v2/clip"
)

const sampleASS = `[Script Info]
Title: Demo
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize
Style: Default,Arial,20

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:03.50,Default,,0,0,0,,Hello {\i1}world{\i0}
Comment: 0,0:00:03.50,0:00:04.00,Default,,0,0,0,,ignored
Dialogue: 0,0:00:04.00,0:00:06.00,Default,,0,0,0,,Line one\NLine two, with a comma
`

func TestParseASS(t *testing.T) {
	cues, err := ParseASS(strings.NewReader(sampleASS))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2 (the Comment line is skipped)", len(cues))
	}

	if cues[0].Start != clip.Time(time.Second) || cues[0].End != clip.Time(3500*time.Millisecond) {
		t.Errorf("cue0 interval = [%v,%v], want [1s,3.5s]", cues[0].Start, cues[0].End)
	}
	if cues[0].Text != "Hello world" {
		t.Errorf("cue0 text = %q, want override tags stripped to %q", cues[0].Text, "Hello world")
	}

	// \N becomes a newline; the comma inside the text survives the column split.
	if cues[1].Text != "Line one\nLine two, with a comma" {
		t.Errorf("cue1 text = %q, want the \\N newline and trailing comma kept", cues[1].Text)
	}
}

func TestParseASSMalformedFormatNoPanic(t *testing.T) {
	// A Format missing Start/End/Text, or a Dialogue line with too few fields,
	// is malformed: skip it rather than indexing out of range.
	cases := []struct {
		name string
		in   string
	}{
		{"text only", "[Events]\nFormat: Text\nDialogue: hello\n"},
		{"missing end", "[Events]\nFormat: Layer, Start, Style, Text\nDialogue: 0,0:00:01.00,Default,hello\n"},
		{"missing start", "[Events]\nFormat: Layer, End, Style, Text\nDialogue: 0,0:00:01.00,Default,hello\n"},
		{"typo column", "[Events]\nFormat: Layer, Start, Strt, Style, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,hello\n"},
		{"too few fields", "[Events]\nFormat: Layer, Start, End, Style, Text\nDialogue: 0,0:00:01.00\n"},
		{"dialogue before format", "[Events]\nDialogue: 0,0:00:01.00,0:00:02.00,Default,hello\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cues, err := ParseASS(strings.NewReader(c.in))
			if err != nil {
				t.Fatal(err)
			}
			if len(cues) != 0 {
				t.Fatalf("got %d cues, want 0 for malformed input", len(cues))
			}
		})
	}
}

func TestParseASSMalformedFormatSkippedThenValid(t *testing.T) {
	in := "[Events]\n" +
		"Format: Text\nDialogue: hello\n" +
		"Format: Layer, Start, End, Style, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:02.00,Default,ok\n"
	cues, err := ParseASS(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 1 {
		t.Fatalf("got %d cues, want 1 (the malformed pair is skipped)", len(cues))
	}
	if cues[0].Start != sec(1) || cues[0].End != sec(2) || cues[0].Text != "ok" {
		t.Errorf("cue = %+v, want [1s,2s] %q", cues[0], "ok")
	}
}

func TestParseASSColumnOrderHonored(t *testing.T) {
	in := "[Events]\nFormat: Text, End, Start\nDialogue: hi,0:00:02.00,0:00:01.00\n"
	cues, err := ParseASS(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 1 || cues[0].Start != sec(1) || cues[0].End != sec(2) || cues[0].Text != "hi" {
		t.Fatalf("cues = %+v, want one [1s,2s] %q cue", cues, "hi")
	}
}

func TestParseDialogueSkipsMissingColumns(t *testing.T) {
	if _, ok := parseDialogue("hello", -1, 1, 0, 1); ok {
		t.Error("parseDialogue with a missing Start column must skip")
	}
	if _, ok := parseDialogue("hello", 0, -1, 0, 1); ok {
		t.Error("parseDialogue with a missing End column must skip")
	}
	if _, ok := parseDialogue("hello", 0, 1, -1, 2); ok {
		t.Error("parseDialogue with a missing Text column must skip")
	}
}

func TestParseASSTime(t *testing.T) {
	got, ok := parseASSTime("1:02:03.04")
	if !ok {
		t.Fatal("parseASSTime failed")
	}
	want := clip.Time(time.Hour + 2*time.Minute + 3*time.Second + 40*time.Millisecond)
	if got != want {
		t.Errorf("parseASSTime = %v, want %v", got, want)
	}
	if _, ok := parseASSTime("not:a:time"); ok {
		t.Error("expected malformed timestamp to fail")
	}
}
