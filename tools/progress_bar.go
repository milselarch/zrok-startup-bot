package tools

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	progressBarWidth  = 30
	progressBarFilled = "#"
	progressBarEmpty  = "-"
)

// progressBar draws a single-line, in-place progress bar while a batch of work
// runs. If the writer is not a terminal (log file, journald, pipe), it falls
// back to one plain line per step so the output stays readable.
type progressBar struct {
	out      io.Writer
	label    string
	total    int
	done     int
	width    int
	animate  bool
	lastSize int // length of the previously drawn animated line
	prevDone int // last step printed in non-animated mode
}

func NewProgressBar(out io.Writer, total int, label string) *progressBar {
	return &progressBar{
		out:      out,
		label:    label,
		total:    total,
		width:    progressBarWidth,
		animate:  isTerminal(out),
		prevDone: -1,
	}
}

// isTerminal reports whether w is a character device (i.e. a real terminal),
// so carriage-return redrawing never ends up inside log files.
func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func (bar *progressBar) SetLabel(label string) {
	bar.label = label
	bar.draw()
}

// Step records one completed unit of work and redraws the bar.
func (bar *progressBar) Step() {
	if bar.done < bar.total {
		bar.done++
	}
	bar.draw()
}

// Finish draws the final state and terminates the animated line.
func (bar *progressBar) Finish() {
	bar.draw()
	if bar.animate {
		fmt.Fprintln(bar.out)
	}
}

func (bar *progressBar) percent() int {
	if bar.total <= 0 {
		return 100
	}
	return bar.done * 100 / bar.total
}

func (bar *progressBar) draw() {
	filled := bar.width
	if bar.total > 0 {
		filled = bar.done * bar.width / bar.total
	}
	line := fmt.Sprintf(
		"[%s%s] %3d%% (%d/%d)",
		strings.Repeat(progressBarFilled, filled),
		strings.Repeat(progressBarEmpty, bar.width-filled),
		bar.percent(), bar.done, bar.total,
	)
	if bar.label != "" {
		line += " " + bar.label
	}

	if !bar.animate {
		if bar.done == bar.prevDone {
			return
		}
		bar.prevDone = bar.done
		fmt.Fprintln(bar.out, line)
		return
	}

	// Pad with spaces to erase leftovers from a previously longer line.
	pad := bar.lastSize - len(line)
	if pad < 0 {
		pad = 0
	}
	fmt.Fprintf(bar.out, "\r%s%s", line, strings.Repeat(" ", pad))
	bar.lastSize = len(line)
}
