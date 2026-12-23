//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"github.com/svanichkin/say/internal/mediasink"
	"github.com/svanichkin/say/internal/surface"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
)

// Options is what the window tells and asks: Shown (on the screen, or no
// more); Place and SetPlace: Say's window's place, one for both looks' (a
// window of GTK's knows where it stands only on X11: on Wayland it is kept as it was);
// Own: the program's own items (Quit), in the window's menu.
type Options struct {
	Shown    func(on bool)
	Place    func() (p model.Place, ok bool)
	SetPlace func(p model.Place)
	Side     func() int // the parts' column's width kept (model.Side)
	SetSide  func(int)
	Own      []model.Own
	Logo     []byte // Say's icon (a PNG), over the welcome's name
}

// win is Say's window: a header bar (the tabs, or who a call is with) over
// one of the screens: the menu (nav.go, page.go), a call
// (calling.go, talk.go), Say's first screen (join.go).
var win struct {
	m       *model.Menu
	o       Options
	main    widget
	header  *C.AdwHeaderBar
	title   widget // a call's: who it is with
	screens *C.GtkStack
	menu    widget // the program's own items
	again   func()
	dirty   bool // drawn again soon (the model changed)
	shown   bool
	giving  bool // controls are being given what they show: what they tell is not the user's
}

// Open makes Say's window for m (once), hidden.
func Open(m *model.Menu, o Options) {
	do(func() {
		win.m, win.o = m, o
		if win.main != nil {
			return
		}
		C.gtk_window_set_default_icon_name(str("say"))
		win.main = C.adw_application_window_new((*C.GtkApplication)(unsafe.Pointer(app)))
		C.gtk_window_set_title(window(), str("Say"))
		C.gtk_window_set_default_size(window(), 900, 640)
		sized(win.main, model.Narrowest, lowest)
		restyle()
		for _, p := range []string{"notify::dark", "notify::high-contrast"} {
			connect(unsafe.Pointer(C.adw_style_manager_get_default()), p, restyle)
		}
		connect(ptr(win.main), "notify::scale-factor", func() { restyle(); page.like = "\x00"; nav.of = ""; redraw() })
		// Narrow: one column. The width the window has, not its default
		// size: a phone's shell (Phosh, Plasma Mobile) shows it maximized,
		// its default size untouched. The breakpoint tells it crossed
		// OneColumn (widths are whole: under it is up to OneColumn-1); the
		// width is read once it is laid out.
		bp := C.adw_breakpoint_new(C.adw_breakpoint_condition_new_length(C.ADW_BREAKPOINT_CONDITION_MAX_WIDTH,
			C.double(model.OneColumn-1), C.ADW_LENGTH_UNIT_PX))
		narrowed := func() {
			do(func() {
				if nav.way != nil && nav.way.Narrow(int(C.gtk_widget_get_width(win.main))) {
					redraw()
				}
			})
		}
		connect(unsafe.Pointer(bp), "apply", narrowed)
		connect(unsafe.Pointer(bp), "unapply", narrowed)
		C.adw_application_window_add_breakpoint((*C.AdwApplicationWindow)(ptr(win.main)), bp)

		win.header = (*C.AdwHeaderBar)(unsafe.Pointer(C.adw_header_bar_new()))
		win.title = keep(C.adw_window_title_new(str("Say"), str("")))
		win.screens = (*C.GtkStack)(unsafe.Pointer(C.gtk_stack_new()))
		C.gtk_stack_set_transition_type(win.screens, C.GTK_STACK_TRANSITION_TYPE_CROSSFADE)
		C.gtk_stack_set_hhomogeneous(win.screens, 0) // as wide as the screen shown: a call's, hidden, kept the menu from a phone's width
		C.gtk_stack_set_vhomogeneous(win.screens, 0)
		for name, w := range map[string]widget{"menu": makeMenu(), "calling": makeCalling(), "talk": makeTalk(), "join": makeJoin()} {
			C.gtk_stack_add_named(win.screens, w, str(name))
		}
		view := C.adw_toolbar_view_new()
		C.adw_toolbar_view_add_top_bar((*C.AdwToolbarView)(ptr(view)), (widget)(unsafe.Pointer(win.header)))
		C.adw_toolbar_view_set_top_bar_style((*C.AdwToolbarView)(ptr(view)), C.ADW_TOOLBAR_RAISED_BORDER)
		C.adw_toolbar_view_set_content((*C.AdwToolbarView)(ptr(view)), (widget)(unsafe.Pointer(win.screens)))
		C.adw_application_window_set_content((*C.AdwApplicationWindow)(ptr(win.main)), view)
		makeOwnMenu()

		connect(ptr(win.main), "notify::suspended", func() { // minimized, or not in sight: our camera let go
			if grid.area != nil {
				grid.Emit(surface.Event{Kind: "hidden", X: int(C.gtk_window_is_suspended(window()))})
				return
			}
			win.m.SetVisible(win.shown && C.gtk_window_is_suspended(window()) == 0)
		})
		C.say_connect(C.gpointer(ptr(win.main)), str("close-request"), handler(func(_, _ *C.GValue) bool {
			if grid.area != nil {
				tellPlace()
				show(win.main, false)
				grid.Emit(surface.Event{Kind: "close"})
				return true
			}
			Window(false) // hidden, Say goes on waiting for calls
			return true
		}))
		makeRing()
		screen()
	})
}

func window() *C.GtkWindow { return (*C.GtkWindow)(ptr(win.main)) }

// makeOwnMenu is the program's own items under the header bar's button (not
// Open Say: it is open).
func makeOwnMenu() {
	menu := C.g_menu_new()
	for _, o := range win.o.Own {
		if o.Key == "open" || o.Do == nil {
			continue
		}
		do := o.Do
		C.say_action((*C.GApplication)(unsafe.Pointer(app)), str("own-"+o.Key), handler(plain(func() { go do() })))
		C.g_menu_append(menu, str(o.Text), str("app.own-"+o.Key))
	}
	b := C.gtk_menu_button_new()
	C.gtk_menu_button_set_icon_name((*C.GtkMenuButton)(ptr(b)), str("open-menu-symbolic"))
	C.gtk_menu_button_set_menu_model((*C.GtkMenuButton)(ptr(b)), (*C.GMenuModel)(unsafe.Pointer(menu)))
	win.menu = b
	C.adw_header_bar_pack_end(win.header, b)
	C.adw_header_bar_pack_end(win.header, nav.doing)
	nav.doingUp = true
}

// Window shows Say's window, in front, or hides it.
func Window(on bool) {
	do(func() {
		if win.main == nil {
			return
		}
		if on {
			hidden := C.gtk_widget_get_visible(win.main) == 0
			if hidden {
				takePlace()
			}
			startJoining()
			C.gtk_window_present(window())
			if hidden {
				toPlace()
			}
		} else {
			tellPlace()
			show(win.main, false)
		}
		shown(on)
	})
}

func shown(on bool) {
	if win.shown == on {
		return
	}
	win.shown = on
	win.m.SetVisible(on)
	if on {
		mediasink.SetVideo(video{}) // a call's frames come here while the window is shown
		win.m.Use()
	} else {
		mediasink.SetVideo(nil)
		showOwn(false, false) // our camera let go with the window
	}
	screen()
	if f := win.o.Shown; f != nil {
		go f(on)
	}
}

// lowest is the window's least height: a phone's screen with its keyboard
// up (GNOME's 360×294).
const lowest = 294

// takePlace gives the window, about to be shown, the size Say's is kept at.
func takePlace() {
	if win.o.Place == nil {
		return
	}
	p, ok := win.o.Place()
	if !ok {
		return
	}
	C.gtk_window_set_default_size(window(), C.int(max(model.Narrowest, p.W)), C.int(max(lowest, p.H)))
	if p.Max {
		C.gtk_window_maximize(window())
	} else {
		C.gtk_window_unmaximize(window())
	}
}

// toPlace moves the window, just shown, where Say's is kept.
func toPlace() {
	if win.o.Place == nil {
		return
	}
	if p, ok := win.o.Place(); ok && !p.Max {
		C.say_move(window(), C.int(p.X), C.int(p.Y))
	}
}

// tellPlace keeps its size now (filling the screen: the one it goes back to)
// and, where it can be known, where it stands.
func tellPlace() {
	if win.o.SetPlace == nil || (!win.shown && grid.area == nil) || C.gtk_window_is_fullscreen(window()) != 0 {
		return
	}
	p := model.Place{X: 100, Y: 80}
	if win.o.Place != nil {
		if was, ok := win.o.Place(); ok {
			p = was
		}
	}
	var w, h, x, y C.int
	C.gtk_window_get_default_size(window(), &w, &h)
	if p.Max = C.gtk_window_is_maximized(window()) != 0; !p.Max && C.say_where(window(), &x, &y) != 0 {
		p.X, p.Y = int(x), int(y)
	}
	if w > 0 && h > 0 {
		p.W, p.H = int(w), int(h)
		win.o.SetPlace(p)
	}
}

// Changed: the model is not what it was: drawn again (once, soon).
func Changed() {
	do(func() {
		if win.dirty || win.main == nil {
			return
		}
		win.dirty = true
		do(func() { win.dirty = false; redraw() })
	})
}

// screen shows the screen that is to be seen now: a call's, Say's first, or
// the menu.
func screen() {
	if grid.area != nil {
		return
	}
	if win.main == nil {
		return
	}
	calling := talk.ring != nil || talk.dial && !talk.on
	name := "menu"
	switch {
	case calling:
		name = "calling"
	case talk.on:
		name = "talk"
	case joining.on:
		name = "join"
	}
	menu := name == "menu"
	show(nav.plus, menu && nav.way != nil && nav.way.Plus())
	show(nav.doing, menu)
	if menu {
		C.adw_header_bar_set_title_widget(win.header, nav.switcher)
	} else {
		C.adw_header_bar_set_title_widget(win.header, win.title)
		setTitle(callName())
	}
	C.gtk_stack_set_visible_child_name(win.screens, str(name))
	if menu {
		redraw()
	} else {
		showOwn(false, false)
	}
	callTimers()
}

// setTitle names the window, and a call's header bar.
func setTitle(s string) {
	C.gtk_window_set_title(window(), str(s))
	C.adw_window_title_set_title((*C.AdwWindowTitle)(ptr(win.title)), str(s))
}

// redraw shows the menu's model as it is now.
func redraw() {
	if grid.area != nil {
		return
	}
	if _, on := model.JoinShown(); on != joining.on && joining.asked { // the first start's steps over: into the network, not the menu
		askJoining()
	}
	if win.main == nil || joining.on || talk.on || talk.dial || talk.ring != nil { // the call's screen is shown
		return
	}
	if w := int(C.gtk_widget_get_width(win.main)); w > 0 { // the width once laid out: the breakpoint tells only its crossing (begun wide, narrowed is then a narrowing)
		nav.way.Narrow(w)
	}
	s := nav.way.Now(win.shown)
	sl, way := slid(nav.shown, s)
	nav.shown = s
	sl.slide(way, func() {
		win.giving = true
		if !s.Wall {
			drawTabs(s.Columns[0])
			drawParts(s.Columns)
		}
		win.giving = false
		show(nav.plus, nav.way.Plus())
		drawPage(s)
		columns(s)
	})
	if s.Title != "" {
		setTitle(s.Title)
	} else {
		setTitle("Say")
	}
}

// Restore resumes the menu where the other look was left.
func Restore(state model.Navigation) {
	do(func() {
		if win.m != nil {
			if nav.way.Restore(state) && state.Editing {
				restoreEdit(state)
			}
		}
	})
}
