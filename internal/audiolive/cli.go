// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package audiolive

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ebitengine/oto/v3"

	"github.com/danicat/chibiten/audio/csb"
)

type keyKind int

const (
	keyChar keyKind = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keyEsc
)

type keyEvent struct {
	kind keyKind
	ch   byte
}

// parseKeyEvents decodes raw terminal input bytes into logical key events,
// cleanly consuming multi-byte ANSI CSI/SS3 escape sequences (arrow keys, etc.)
// so bytes like '[' or 'A'/'B'/'C'/'D' inside escape sequences never trigger shortcuts.
func parseKeyEvents(data []byte) []keyEvent {
	var out []keyEvent
	for i := 0; i < len(data); {
		b := data[i]
		if b != 0x1B {
			out = append(out, keyEvent{kind: keyChar, ch: b})
			i++
			continue
		}
		// Standalone ESC
		if i+1 >= len(data) {
			out = append(out, keyEvent{kind: keyEsc})
			i++
			continue
		}
		next := data[i+1]
		if next == '[' || next == 'O' {
			// Consume optional CSI parameter bytes (0x20..0x3F) until final byte (0x40..0x7E).
			j := i + 2
			for j < len(data) && data[j] >= 0x20 && data[j] <= 0x3F {
				j++
			}
			if j < len(data) {
				final := data[j]
				switch final {
				case 'A':
					out = append(out, keyEvent{kind: keyUp})
				case 'B':
					out = append(out, keyEvent{kind: keyDown})
				case 'C':
					out = append(out, keyEvent{kind: keyRight})
				case 'D':
					out = append(out, keyEvent{kind: keyLeft})
				}
				i = j + 1
				continue
			}
			// Incomplete sequence at end of chunk: ignore safely.
			break
		}
		// Unknown Alt/ESC sequence: skip both bytes safely.
		i += 2
	}
	return out
}

// RunLiveCLI launches the realtime multi-track .cmml live-coding player in the terminal.
// It watches path for saves (instant patch hot-swap, bar-quantized pattern swap), streams
// real YM2612 + SN76489 audio via oto/v3, and provides a flicker-free live mixer UI.
func RunLiveCLI(path string, stdout, stderr io.Writer) error {
	ctrl := NewController(DefaultSampleRate)
	if err := ctrl.LoadFile(path); err != nil {
		return err
	}

	otoCtx, readyCh, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   DefaultSampleRate,
		ChannelCount: 2,
		Format:       oto.FormatSignedInt16LE,
		BufferSize:   60 * time.Millisecond,
	})
	if err != nil {
		return fmt.Errorf("audiolive: open audio device: %w", err)
	}
	<-readyCh
	if err := otoCtx.Err(); err != nil {
		return fmt.Errorf("audiolive: audio device error: %w", err)
	}

	player := otoCtx.NewPlayer(ctrl.StreamS16LE())
	player.Play()
	defer player.Pause()

	restoreTerm, isTTY := enableRawTerminal(int(os.Stdin.Fd()))
	if isTTY {
		// Enter alternate screen buffer and hide cursor for flicker-free rendering.
		_, _ = fmt.Fprint(stdout, "\x1b[?1049h\x1b[?25l")
	}
	defer func() {
		if isTTY {
			_, _ = fmt.Fprint(stdout, "\x1b[?25h\x1b[?1049l")
		}
		restoreTerm()
	}()

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	keyCh := make(chan keyEvent, 32)
	doneCh := make(chan struct{})
	defer close(doneCh)

	if isTTY {
		go func() {
			var buf [32]byte
			for {
				n, err := os.Stdin.Read(buf[:])
				if err != nil || n == 0 {
					return
				}
				for _, ev := range parseKeyEvents(buf[:n]) {
					select {
					case keyCh <- ev:
					case <-doneCh:
						return
					}
				}
			}
		}()
	}

	absPath, _ := filepath.Abs(path)
	lastMod := fileStamp(absPath)

	watchTicker := time.NewTicker(120 * time.Millisecond)
	defer watchTicker.Stop()
	hudTicker := time.NewTicker(80 * time.Millisecond)
	defer hudTicker.Stop()

	renderHUD(stdout, ctrl.Snapshot(), isTTY)

	for {
		select {
		case <-sigCh:
			return nil

		case <-watchTicker.C:
			stamp := fileStamp(absPath)
			if stamp != lastMod {
				lastMod = stamp
				ctrl.ReloadFile()
			}

		case <-hudTicker.C:
			renderHUD(stdout, ctrl.Snapshot(), isTTY)

		case ev := <-keyCh:
			if handleKeyEvent(ev, ctrl, absPath, stderr) {
				return nil
			}
			renderHUD(stdout, ctrl.Snapshot(), isTTY)
		}
	}
}

func handleKeyEvent(ev keyEvent, ctrl *Controller, absPath string, stderr io.Writer) (quit bool) {
	switch ev.kind {
	case keyUp:
		ctrl.AdjustBPM(+5)
		return false
	case keyDown:
		ctrl.AdjustBPM(-5)
		return false
	case keyRight:
		ctrl.StepSection(+1)
		return false
	case keyLeft:
		ctrl.StepSection(-1)
		return false
	case keyEsc:
		return false
	}

	switch ev.ch {
	case 'q', 'Q', 3: // q or Ctrl-C
		return true
	case ' ':
		ctrl.TogglePause()
	case '+', ']':
		ctrl.AdjustBPM(+5)
	case '-', '[':
		ctrl.AdjustBPM(-5)
	case '=':
		ctrl.ResetBPM()
	case 'l', 'L':
		ctrl.ToggleCurrentSectionLoop()
	case 'r', 'R':
		ctrl.RestartSection()
	case 'u', 'U':
		ctrl.UnmuteAll()
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		ctrl.ToggleMute(ev.ch - '1')
	case '0':
		ctrl.ToggleMute(9)
	case '!':
		ctrl.ToggleSolo(0)
	case '@':
		ctrl.ToggleSolo(1)
	case '#':
		ctrl.ToggleSolo(2)
	case '$':
		ctrl.ToggleSolo(3)
	case '%':
		ctrl.ToggleSolo(4)
	case '^':
		ctrl.ToggleSolo(5)
	case '&':
		ctrl.ToggleSolo(6)
	case '*':
		ctrl.ToggleSolo(7)
	case '(':
		ctrl.ToggleSolo(8)
	case ')':
		ctrl.ToggleSolo(9)
	case 'a', 'A':
		ctrl.TriggerSFX(0)
	case 's', 'S':
		ctrl.TriggerSFX(1)
	case 'd', 'D':
		ctrl.TriggerSFX(2)
	case 'f', 'F':
		ctrl.TriggerSFX(3)
	case 'b', 'B':
		base := strings.TrimSuffix(absPath, filepath.Ext(absPath))
		if err := ctrl.BakeCurrent(base+".csb", "", ""); err != nil {
			ctrl.SetStatus(fmt.Sprintf("bake error: %v", err))
			_, _ = fmt.Fprintf(stderr, "bake error: %v\n", err)
		}
	case 'w', 'W':
		base := strings.TrimSuffix(absPath, filepath.Ext(absPath))
		outPath := base + ".wav"
		if res := ctrl.Compiled(); res != nil {
			ctrl.SetStatus("rendering " + filepath.Base(outPath) + "...")
			go func() {
				rep, err := RenderCompiledToWAV(res, outPath, 1, "")
				if err != nil {
					ctrl.SetStatus(fmt.Sprintf("wav error: %v", err))
					return
				}
				ctrl.SetStatus(fmt.Sprintf("saved %s (%.1fs, peak %.1f dBFS)", filepath.Base(outPath), rep.DurationSec, rep.PeakDBFS))
			}()
		}
	}
	return false
}

func fileStamp(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", fi.ModTime().UnixNano(), fi.Size())
}

// ANSI color helpers (used only when stdout is a TTY).
const (
	ansiReset   = "\x1b[0m"
	ansiBold    = "\x1b[1m"
	ansiDim     = "\x1b[2m"
	ansiRed     = "\x1b[31m"
	ansiGreen   = "\x1b[32m"
	ansiYellow  = "\x1b[33m"
	ansiCyan    = "\x1b[36m"
	ansiClrLine = "\x1b[K"
)

func renderHUD(w io.Writer, snap Snapshot, isTTY bool) {
	var b bytes.Buffer
	eol := "\n"
	c := func(code, text string) string {
		if !isTTY {
			return text
		}
		return code + text + ansiReset
	}
	if isTTY {
		b.WriteString("\x1b[H")
		eol = ansiClrLine + "\n"
	}

	p := snap.Player
	stateBadge := c(ansiBold+ansiGreen, " PLAYING ")
	if p.Paused {
		stateBadge = c(ansiBold+ansiYellow, " PAUSED  ")
	} else if p.PendingSwap {
		stateBadge = c(ansiBold+ansiCyan, " SWAP@BAR")
	}

	// 1. Header bar
	fmt.Fprintf(&b, "%s  %s  %s%s",
		c(ansiBold, "CHIBITEN LIVE"),
		stateBadge,
		c(ansiDim, filepath.Base(snap.FilePath)),
		eol)
	fmt.Fprintf(&b, "%s%s", c(ansiDim, strings.Repeat("─", 66)), eol)

	// 2. Transport: Song, Bar/Beat dots, Tempo, Size
	beatDots := renderBeatDots(p.Beat, p.BeatsPerBar, isTTY)
	bpmStr := fmt.Sprintf("%d BPM", p.BPM)
	if p.BPM != p.BaseBPM && p.BaseBPM > 0 {
		bpmStr = fmt.Sprintf("%d BPM %s", p.BPM, c(ansiDim, fmt.Sprintf("(base %d)", p.BaseBPM)))
	}
	songPad := p.SongName
	if len(songPad) < 20 {
		songPad += strings.Repeat(" ", 20-len(songPad))
	}
	fmt.Fprintf(&b, "  Song   : %s  Tempo: %s%s", c(ansiBold, songPad), c(ansiBold, bpmStr), eol)
	fmt.Fprintf(&b, "  Bar    : %02d / %02d   %s    Bank : %d B .csb%s", p.Bar, p.TotalBars, beatDots, p.BankBytes, eol)

	// 3. Section strip
	if len(snap.Sections) > 0 {
		var secLine strings.Builder
		for _, sec := range snap.Sections {
			isCur := sec == p.SectionName
			isLoop := sec == p.LoopSection
			label := sec
			if isLoop {
				label += " (LOOP)"
			}
			if isCur {
				secLine.WriteString(c(ansiBold+ansiCyan, "["+label+"]"))
			} else if isLoop {
				secLine.WriteString(c(ansiYellow, " "+label+" "))
			} else {
				secLine.WriteString(c(ansiDim, " "+label+" "))
			}
			secLine.WriteString("  ")
		}
		fmt.Fprintf(&b, "  Section: %s%s", secLine.String(), eol)
	}

	// 4. Stereo master meter
	fmt.Fprintf(&b, "  Output : L %s   R %s%s",
		meterBar(snap.PeakLevelL, isTTY),
		meterBar(snap.PeakLevelR, isTTY),
		eol)

	// 5. Two-column channel mixer (FM 1..6 left, PSG 1..3 + Noise right)
	fmt.Fprintf(&b, "%s%s", c(ansiDim, strings.Repeat("─", 66)), eol)
	fmt.Fprintf(&b, "  %s                  %s%s",
		c(ansiBold, "YM2612 FM"),
		c(ansiBold, "SN76489 PSG"),
		eol)
	fmNames := [6]string{"1 FM1", "2 FM2", "3 FM3", "4 FM4", "5 FM5", "6 FM6"}
	psgNames := [4]string{"7 PSG1", "8 PSG2", "9 PSG3", "0 Noise"}
	for row := 0; row < 6; row++ {
		left := formatChanCell(fmNames[row], row, p, isTTY)
		right := ""
		if row < 4 {
			right = formatChanCell(psgNames[row], 6+row, p, isTTY)
		} else if row == 4 {
			dacLabel := c(ansiDim, "off")
			if p.DACActive {
				dacLabel = c(ansiCyan, fmt.Sprintf("%d Hz", p.DACRateHz))
			}
			right = fmt.Sprintf("DAC (FM6): %s", dacLabel)
		}
		fmt.Fprintf(&b, "  %s      %s%s", left, right, eol)
	}

	// 6. SFX pads (if song defines any)
	if len(snap.SFXNames) > 0 {
		fmt.Fprintf(&b, "%s%s", c(ansiDim, strings.Repeat("─", 66)), eol)
		keys := []string{"a", "s", "d", "f"}
		var fx strings.Builder
		for i, name := range snap.SFXNames {
			if i >= len(keys) {
				break
			}
			fmt.Fprintf(&fx, "%s %-10s  ", c(ansiBold+ansiYellow, "["+keys[i]+"]"), name)
		}
		fmt.Fprintf(&b, "  SFX    : %s%s", fx.String(), eol)
	}

	// 7. Clear, readable control legend
	fmt.Fprintf(&b, "%s%s", c(ansiDim, strings.Repeat("─", 66)), eol)
	fmt.Fprintf(&b, "  %s Tempo (+/-5, '=' reset)    %s Prev/Next section%s",
		c(ansiBold, "Up/Down"), c(ansiBold, "Left/Right"), eol)
	fmt.Fprintf(&b, "  %s Mute  %s Solo  %s Unmute all   %s Loop section%s",
		c(ansiBold, "1..0"), c(ansiBold, "Shift+1..0"), c(ansiBold, "u"), c(ansiBold, "l"), eol)
	fmt.Fprintf(&b, "  %s Pause   %s Restart bar   %s Bake .csb   %s Save .wav   %s Quit%s",
		c(ansiBold, "Space"), c(ansiBold, "r"), c(ansiBold, "b"), c(ansiBold, "w"), c(ansiBold, "q"), eol)

	// 8. Live edit status / error banner
	fmt.Fprintf(&b, "%s%s", c(ansiDim, strings.Repeat("─", 66)), eol)
	if snap.LastError != "" {
		fmt.Fprintf(&b, "  %s %s%s", c(ansiBold+ansiRed, "EDIT ERROR (still playing last valid):"), snap.LastError, eol)
	} else {
		fmt.Fprintf(&b, "  %s %s%s", c(ansiDim, "Status:"), snap.LastStatus, eol)
	}

	if isTTY {
		b.WriteString("\x1b[J")
	}
	_, _ = w.Write(b.Bytes())
}

func renderBeatDots(beat, beatsPerBar int, isTTY bool) string {
	if beatsPerBar <= 0 {
		beatsPerBar = 4
	}
	var sb strings.Builder
	for i := 1; i <= beatsPerBar; i++ {
		if i == beat {
			if isTTY {
				sb.WriteString(ansiBold + ansiGreen + "●" + ansiReset)
			} else {
				sb.WriteString("●")
			}
		} else {
			if isTTY {
				sb.WriteString(ansiDim + "○" + ansiReset)
			} else {
				sb.WriteString("○")
			}
		}
		if i < beatsPerBar {
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}

func formatChanCell(label string, ch int, p csb.PlayerStatus, isTTY bool) string {
	bit := uint16(1) << ch
	used := (p.UsedMask & bit) != 0
	active := (p.ActiveMask & bit) != 0
	muted := (p.MutedMask & bit) != 0
	solo := (p.SoloMask & bit) != 0
	otherSolo := p.SoloMask != 0 && !solo

	var tag, bar, color string

	switch {
	case solo:
		tag = "SOLO"
		color = ansiBold + ansiYellow
		if active {
			bar = "██████"
		} else {
			bar = "━━····"
		}
	case muted || otherSolo:
		tag = "MUTE"
		color = ansiRed
		bar = "xxxxxx"
	case !used && !active:
		tag = " -- "
		color = ansiDim
		bar = "      "
	case active:
		tag = " ON "
		color = ansiCyan
		bar = "█████·"
	default:
		tag = " ON "
		color = ansiDim
		bar = "····· "
	}

	if !isTTY {
		return fmt.Sprintf("%-7s [%s] %s", label, tag, bar)
	}
	return fmt.Sprintf("%-7s %s[%s] %s%s", label, color, tag, bar, ansiReset)
}

func meterBar(level float32, isTTY bool) string {
	const width = 12
	filled := int(level * float32(width+1))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	if !isTTY {
		return "[" + bar + "]"
	}
	color := ansiGreen
	if level > 0.85 {
		color = ansiRed
	} else if level > 0.65 {
		color = ansiYellow
	}
	return "[" + color + bar + ansiReset + "]"
}
