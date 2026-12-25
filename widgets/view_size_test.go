package widgets

import (
	"fmt"
	"testing"
	"time"

	ui "github.com/gizak/termui"
)

func TestSplitLineWithoutUsableWidth(t *testing.T) {
	for _, width := range []int{0, -3} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			got := make(chan string, 1)
			go func() {
				defer func() {
					if r := recover(); r != nil {
						got <- fmt.Sprint("panic: ", r)
					}
				}()
				got <- fmt.Sprint(len(splitLine("abc", width)), " lines")
			}()
			select {
			case s := <-got:
				if s != "3 lines" {
					t.Errorf("got %s, want 3 lines", s)
				}
			case <-time.After(200 * time.Millisecond):
				t.Error("splitLine does not return")
			}
		})
	}
}

type plainText string

func (s plainText) Toggle(bool) string { return string(s) }

// Keys and resize events can still arrive after the input has ended.
func TestTextViewAfterEndOfInput(t *testing.T) {
	lines := make(chan ToggleText)
	drawn := make(chan int, 100)
	v := newTextView("Logs", lines, 80, 24, func(bs ...ui.Bufferer) {
		drawn <- len(bs[0].Buffer().CellMap)
	})
	lines <- plainText("hello")
	select {
	case <-drawn:
	case <-time.After(2 * time.Second):
		t.Fatal("new line is not drawn")
	}
	close(lines)
	<-v.done

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		v.Toggle()
		v.Toggle()
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("Toggle blocks after the end of input")
	}
}
