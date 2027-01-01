package ui

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
)

func TestFrameLifetime(t *testing.T) {
	publish := func(n int) GridFrame {
		cv := newCanvas(40, 20)
		for i := range 2 {
			writePixelPane(cv, &codec.TextFrame{Cols: n + i}, hud.Rect{Row: 1, Col: 1 + 20*i, Cols: 20, Rows: 10}, i == 1, 0, look.Edge{}, look.Shine{}, false, 0, nil)
		}
		return RetainGrid(cv.g)
	}
	slow := publish(1)
	var latest GridFrame
	for i := 2; i <= 32; i++ {
		latest = publish(i)
	}
	for i, p := range slow.Grid.Panes {
		if PixelFrame(p.Frame) != nil || slow.Frames[p.Frame] == nil || slow.Frames[p.Frame].Cols != 1+i {
			t.Fatal("old frame expired during draw")
		}
		id := latest.Grid.Panes[i].Frame
		if latest.Frames[id] != PixelFrame(id) || latest.Frames[id].Cols != 32+i || latest.Frames[p.Frame] != nil {
			t.Fatal("stale frame in current grid")
		}
	}
	if len(slow.Frames) != 2 || len(latest.Frames) != 2 {
		t.Fatal("unexpected frame count")
	}
}

func TestGridFromState(t *testing.T) {
	old := pixelMode
	pixelMode = true
	defer func() { pixelMode = old }()
	startMenu(t)
	layout := readHomeLayout(homeModel())
	StopHome() // drawing a frozen layout must not consult the live menu
	layout.at, layout.from = time.Unix(42, 0), 14
	for _, cols := range []int{64, 100, 140} {
		now := layout.at.Add(homeAnimTime / 3)
		a, b := newCanvas(cols, 29), newCanvas(cols, 29)
		hits := layout.draw(a, now)
		if len(hits) == 0 || len(a.g.Panes) == 0 {
			t.Fatal("empty layout")
		}
		again := layout.draw(b, now)
		if !reflect.DeepEqual(a.g, b.g) || !slices.Equal(hits, again) {
			t.Fatalf("unstable grid at width %d", cols)
		}
		end := layout.draw(newCanvas(cols, 29), layout.at.Add(homeAnimTime))
		if delta := hits[0].c0 - end[0].c0; delta <= 0 || delta != layout.offset(now) {
			t.Fatalf("hit area shift %d", delta)
		}
	}
}

func TestGridMarks(t *testing.T) {
	old := pixelMode
	pixelMode = true
	defer func() { pixelMode = old }()
	for _, s := range []string{"AB", "界", "Ия", "e\u0301!"} {
		cv := newCanvas(80, 32)
		cv.shift = 2
		it := menus.Item{Text: s, Avatar: &api.Avatar{Initials: s}}
		writeHomeAvatar(cv, it, 5, 12, 80, homeNormal(), [3]int{1, 2, 3})
		cv.shift = 0
		writePixelBracket(cv, 6, 10, 20, [2]int{0, hud.TextWidth(s)})
		writeChatFrame(cv, nil, hud.Rect{Row: 20, Col: 8, Cols: 64, Rows: 10}, 7)
		cv.g.Caption(8, 5, s)
		writePixelPane(cv, nil, hud.Rect{Row: 9, Col: 6, Cols: 20, Rows: 8}, true, 0, look.Edge{}, look.Shine{}, false, 0, nil)
		a, b := cv.g.Avatars()[0], cv.g.Brackets()[0]
		chat, peer := cv.g.Panes[0], cv.g.Panes[1]
		if a.Initials != s || a.Row != 4 || a.Col != 13 || a.Cols != 3 || b.Row != 5 || b.Col != 9 || b.Cols != 20 || b.Spans[0] != [2]int{0, 2} ||
			!chat.Chat || chat.Row != 19 || chat.Col != 7 || chat.Cols != 64 || chat.Rows != 10 || chat.Divider != 7 ||
			peer.Caption != s || peer.Row != 8 || peer.Col != 5 || !peer.Remote {
			t.Fatalf("bad marks for %q: %+v %+v %+v %+v", s, a, b, chat, peer)
		}
	}
}

func TestClassicQRLayout(t *testing.T) {
	old, side, border, hudMode := pixelMode, termSide, termBorder, termHUD
	pixelMode, termSide, termBorder, termHUD = true, 4, 2, false
	defer func() { pixelMode, termSide, termBorder, termHUD = old, side, border, hudMode }()
	items := []menus.Item{
		{Key: "qr", Picture: true, Avatar: &api.Avatar{UID: menus.MenuQR, Tag: "test"}},
		{Key: "<", Back: true}, {Key: "x", Close: true},
	}
	for _, size := range [][2]int{{100, 40}, {53, 26}, {40, 18}, {80, 15}} {
		cols, rows := size[0], size[1]
		for _, selected := range []int{1, 2} {
			layout := homeLayout{stack: []homeColumn{{items: items, cur: selected}}}
			layout.fitMedia(cols, rows)
			cv := newCanvas(cols, rows)
			hits := layout.draw(cv, time.Now())
			if len(cv.g.Avatars()) != 1 || len(cv.g.Panes) != 1 {
				t.Fatalf("%v: missing QR or frame", size)
			}
			qr, frame := cv.g.Avatars()[0], cv.g.Panes[0]
			if qr.Cols < 13 || (cols == 100 && qr.Cols != 41) || qr.Ratio != 1 || qr.Round != 0 || (qr.Rows-1)*2 < qr.Cols {
				t.Fatalf("%v: QR too small or distorted: %+v", size, qr)
			}
			if frame.Row < termBorder || frame.Row+frame.Rows > rows-termBorder || frame.Col < termSide || frame.Col+frame.Cols > cols-termSide || frame.Divider != qr.Rows+1 {
				t.Fatalf("%v: clipped frame %+v", size, frame)
			}
			for _, idx := range []int{1, 2} {
				if !slices.ContainsFunc(hits, func(h homeClickArea) bool { return h.item == idx && h.row == qr.Row+qr.Rows+idx }) {
					t.Fatalf("%v: misplaced navigation %d", size, idx)
				}
			}
		}
	}
}

func TestClassicQRPreview(t *testing.T) {
	old, side, border, hudMode := pixelMode, termSide, termBorder, termHUD
	pixelMode, termSide, termBorder, termHUD = true, 4, 2, false
	defer func() { pixelMode, termSide, termBorder, termHUD = old, side, border, hudMode }()
	for _, size := range [][2]int{{120, 40}, {80, 26}, {64, 20}} {
		layout := homeLayout{stack: []homeColumn{{items: []menus.Item{{Text: "Показать QR-код", Opens: true}, {Text: "Скопировать код"}}}},
			next: &homeColumn{cur: 1, items: []menus.Item{
				{Key: "qr", Picture: true, Avatar: &api.Avatar{UID: menus.MenuQR, Tag: "test"}},
				{Key: "<", Back: true, Text: "<"}, {Key: "x", Close: true, Text: "x"},
			}}}
		layout.fitMedia(size[0], size[1])
		cv := newCanvas(size[0], size[1])
		hits := layout.draw(cv, time.Now())
		if len(cv.g.Avatars()) != 1 || len(cv.g.Panes) != 2 {
			t.Fatalf("%v missing preview", size)
		}
		qr, frame := cv.g.Avatars()[0], cv.g.Panes[1]
		if qr.Cols < 9 || qr.Ratio != 1 || qr.Row < termBorder || frame.Col+frame.Cols > size[0]-termSide || frame.Col <= cv.g.Panes[0].Col+cv.g.Panes[0].Cols || frame.Divider != qr.Rows+1 {
			t.Fatalf("%v: clipped preview %+v in %+v", size, qr, frame)
		}
		if !slices.ContainsFunc(hits, func(h homeClickArea) bool { return h.level == 1 && h.item == 0 && h.row == qr.Row+1 }) {
			t.Fatal("preview cannot be opened")
		}
		page := homeLayout{stack: []homeColumn{layout.stack[0], *layout.next}}
		page.fitMedia(size[0], size[1])
		opened := newCanvas(size[0], size[1])
		page.draw(opened, time.Now())
		active, pane := opened.g.Avatars()[0], opened.g.Panes[0]
		if active.Row != qr.Row || active.Cols != qr.Cols || active.Rows != qr.Rows ||
			pane.Row != frame.Row || pane.Cols != frame.Cols || pane.Rows != frame.Rows || pane.Divider != frame.Divider {
			t.Fatalf("%v: QR changed on entry: %+v -> %+v", size, frame, pane)
		}
	}
}

// Exercise the invitation list through the classic model, including the
// QR image lookup. A prebuilt right column would miss a suppressed Next.
func TestClassicFriendInvitePreview(t *testing.T) {
	startMenu(t)
	if err := api.Demo("200::1"); err != nil {
		t.Fatal(err)
	}
	if !menus.ChangeInvitation("", true) {
		t.Fatal("creating test invitation")
	}
	m := homeModel()
	if !m.Open([]string{"invite"}, true) {
		t.Fatal("opening invitation list")
	}
	old, side, border, hudMode := pixelMode, termSide, termBorder, termHUD
	pixelMode, termSide, termBorder, termHUD = true, 4, 2, false
	defer func() { pixelMode, termSide, termBorder, termHUD = old, side, border, hudMode }()
	list := readHomeLayout(m)
	if list.next == nil || inviteTag(list.next.items) == "" {
		t.Fatal("missing invitation preview")
	}
	tag := inviteTag(list.next.items)
	if len(menus.Photo(menus.MenuQR, tag)) == 0 {
		t.Fatal("missing preview image")
	}
	m.Enter()
	page := readHomeLayout(m)
	cur := page.stack[len(page.stack)-1]
	if inviteTag(cur.items) != tag || page.next != nil || cur.items[cur.cur].Key != "copy" {
		t.Fatal("expected the same QR above copy without a submenu")
	}
	for _, it := range cur.items {
		if it.Key == "disable" || it.Key == "show-qr" {
			t.Fatal(it.Key)
		}
	}
	draw := func(layout homeLayout, cols, rows int) cells.Avatar {
		t.Helper()
		cv := newCanvas(cols, rows)
		layout.fitMedia(cols, rows)
		layout.draw(cv, time.Now())
		if len(cv.g.Avatars()) != 1 {
			t.Fatalf("%dx%d: expected one QR", cols, rows)
		}
		qr := cv.g.Avatars()[0]
		var frame, actions bool
		for _, p := range cv.g.Panes {
			if p.Col+p.Cols/2 != qr.Col+qr.Cols/2 {
				continue
			}
			if p.Row == qr.Row && p.Rows == qr.Rows && p.Divider == 0 {
				if !qr.PaneQR || qr.Col != p.Col || qr.Cols != p.Cols {
					t.Fatalf("%dx%d: invitation QR must fill its frame: %+v in %+v", cols, rows, qr, p)
				}
				frame = true
			}
			if p.Row >= qr.Row+qr.Rows+inviteGap && p.Row+p.Rows <= rows-termBorder {
				actions = true
			}
		}
		if !frame || !actions || qr.Col+qr.Cols > cols-termSide || qr.Row < termBorder || qr.Cols < 9 {
			t.Fatalf("%dx%d: QR %+v, frames %+v", cols, rows, qr, cv.g.Panes)
		}
		return qr
	}
	for _, size := range [][2]int{{120, 40}, {100, 36}, {80, 26}, {64, 20}} {
		before := draw(list, size[0], size[1])
		after := draw(page, size[0], size[1])
		if before.Key != after.Key || before.Cols != after.Cols || before.Row != after.Row || before.Col <= after.Col {
			t.Fatalf("%v: inconsistent invitation preview", size)
		}
	}
	m.Back()
	if len(m.Columns()) != len(list.stack) {
		t.Fatal("Back should return directly to the list")
	}
}

func TestClassicDeviceFooter(t *testing.T) {
	old, hudMode := pixelMode, termHUD
	defer func() { pixelMode, termHUD = old, hudMode }()
	termHUD = false
	items := []menus.Item{
		{Text: "phone"}, {Text: "200::1"}, {State: menus.SwitchOff, Text: "Ghost"},
		{Act: menus.ActCopy, Bottom: true, Does: true},
		{Icon: "phone", Bottom: true, Does: true},
		{Icon: "video", Bottom: true, Does: true},
		{Back: true}, {Close: true},
	}
	for _, pixel := range []bool{true, false} {
		pixelMode = pixel
		layout := homeLayout{stack: []homeColumn{{items: items, cur: 4}}}
		cv := newCanvas(81, 30)
		hits := layout.draw(cv, time.Now())
		for i := 3; i <= 5; i++ {
			if homeText(items[i]) == "" || homeIconWidth(items[i]) != 0 || hits[i].c0 > 41 || hits[i].c1 < 41 {
				t.Fatalf("pixel=%t, action %d: %q hit %+v", pixel, i, homeText(items[i]), hits[i])
			}
		}
		if pixel && (len(cv.g.Panes) != 1 || cv.g.Panes[0].Divider != 4 || len(cv.g.Panes[0].Dashes) != 0) {
			t.Fatal(cv.g.Panes)
		}
	}
}
