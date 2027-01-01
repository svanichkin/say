package menus

import (
	"context"
	"github.com/svanichkin/saycore/contacts"
	"strings"
	"testing"
)

func TestPreviewGeneration(t *testing.T) {
	d := contacts.Device{Host: "200::1"}
	a := new(homeApp)
	ctx, cancel := context.WithCancel(t.Context())
	old := &serviceResult{target: d, cancel: cancel}
	a.service = old
	a.editAddress("200::2")
	if ctx.Err() == nil {
		t.Fatal("edit left discovery running")
	}
	a.service = &serviceResult{target: d, cancel: func() {}}
	if a.applyPreview(old, "late") {
		t.Fatal("accepted old answer for same endpoint")
	}
	if !a.applyPreview(a.service, "Example\nvoice") {
		t.Fatal("ignored current answer")
	}
	if got := a.serviceItems(d); len(got) != 2 || got[0].Text != "Example" || got[0].Do != nil {
		t.Fatal(got)
	}
	if got := a.serviceItems(contacts.Device{Host: "200::2"}); len(got) > 0 {
		t.Fatal(got)
	}
}
func TestPreviewCancellation(t *testing.T) {
	BeginPreview("A")
	task, _ := previews.Load("A")
	CancelPreview("A")
	if task.(*previewTask).ctx.Err() == nil || ServicePreview("A", "200::1") != "" {
		t.Fatal("queued preview survived cancellation")
	}
	if got := previewLine("a\nb\u202ec"); got != "a bc" {
		t.Fatal(got)
	}
	if len([]rune(previewLine(strings.Repeat("я", 100)))) != 65 {
		t.Fatal("long name")
	}
}
