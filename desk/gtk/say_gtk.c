//go:build ((linux && !android) || freebsd || netbsd) && cgo

#include "say_gtk.h"
#include "_cgo_export.h"
#include <gdk/x11/gdkx.h>
#include <math.h>
#include <string.h>

// A signal's handler is a Go function (by id): told the signal's first two
// arguments after the object; what it returns goes to a signal that asks.
static void marshal(GClosure *c, GValue *ret, guint n, const GValue *v, gpointer hint, gpointer data) {
	gboolean r = saySignal((uintptr_t)c->data, (GValue *)(n > 1 ? &v[1] : NULL), (GValue *)(n > 2 ? &v[2] : NULL));
	if (ret && G_VALUE_HOLDS_BOOLEAN(ret)) g_value_set_boolean(ret, r);
}

static void forget(gpointer data, GClosure *c) { sayForget((uintptr_t)data); }

static GClosure *closure(uintptr_t id) {
	GClosure *c = g_closure_new_simple(sizeof(GClosure), (gpointer)id);
	g_closure_set_marshal(c, marshal);
	g_closure_add_finalize_notifier(c, (gpointer)id, forget);
	return c;
}

void say_connect(gpointer object, const char *signal, uintptr_t id) {
	g_signal_connect_closure(object, signal, closure(id), FALSE);
}

static gboolean idle(gpointer data) {
	sayRun();
	return G_SOURCE_REMOVE;
}

void say_idle(void) { g_idle_add_full(G_PRIORITY_DEFAULT, idle, NULL, NULL); }

// say_opened_uri is the first of the files a GApplication's "open" gives
// (its GFile **, their count): a say: link's URI, to be freed.
char *say_opened_uri(const GValue *files, const GValue *n) {
	if (!files || !n || g_value_get_int(n) < 1) return NULL;
	GFile **f = g_value_get_pointer(files);
	return f && f[0] ? g_file_get_uri(f[0]) : NULL;
}

// say_open_remote gives the Say running (a, remote) the link uri to open.
gboolean say_open_remote(GApplication *a, const char *uri) {
	GFile *f = g_file_new_for_uri(uri);
	g_application_open(a, &f, 1, "");
	g_object_unref(f);
	return TRUE;
}

static gboolean timeout(gpointer data) {
	if (saySignal((uintptr_t)data, NULL, NULL)) return G_SOURCE_CONTINUE;
	sayForget((uintptr_t)data);
	return G_SOURCE_REMOVE;
}

void say_timeout(guint ms, uintptr_t id) { g_timeout_add(ms, timeout, (gpointer)id); }

// say_texture is a picture of Go's (RGBA, its alpha multiplied in).
GdkTexture *say_texture(const void *pixels, int w, int h) {
	GBytes *b = g_bytes_new(pixels, (gsize)w * h * 4);
	GdkTexture *t = gdk_memory_texture_new(w, h, GDK_MEMORY_R8G8B8A8_PREMULTIPLIED, b, (gsize)w * 4);
	g_bytes_unref(b);
	return t;
}

// White on the picture's colours: drawn as a mask, then laid over it.
static void whiten(unsigned char *rgba, int w, int h, cairo_surface_t *s) {
	cairo_surface_flush(s);
	const unsigned char *a = cairo_image_surface_get_data(s);
	int stride = cairo_image_surface_get_stride(s);
	for (int y = 0; y < h; y++)
		for (int x = 0; x < w; x++) {
			int c = a[y * stride + x];
			unsigned char *p = rgba + (y * w + x) * 4;
			for (int k = 0; k < 3; k++) p[k] = p[k] + (255 - p[k]) * c / 255;
		}
}

// say_letters writes text, size pixels high, in the picture's middle.
void say_letters(unsigned char *rgba, int w, int h, const char *text, int size) {
	cairo_surface_t *s = cairo_image_surface_create(CAIRO_FORMAT_A8, w, h);
	cairo_t *cr = cairo_create(s);
	PangoLayout *l = pango_cairo_create_layout(cr);
	char *font = NULL;
	g_object_get(gtk_settings_get_default(), "gtk-font-name", &font, NULL);
	PangoFontDescription *d = pango_font_description_from_string(font ? font : "Sans");
	pango_font_description_set_weight(d, PANGO_WEIGHT_SEMIBOLD);
	pango_font_description_set_absolute_size(d, size * PANGO_SCALE);
	pango_layout_set_font_description(l, d);
	pango_layout_set_text(l, text, -1);
	PangoRectangle ink, box;
	pango_layout_get_pixel_extents(l, &ink, &box);
	cairo_move_to(cr, (w - box.width) / 2.0 - box.x, (h - ink.height) / 2.0 - ink.y);
	pango_cairo_show_layout(cr, l);
	cairo_destroy(cr);
	whiten(rgba, w, h, s);
	cairo_surface_destroy(s);
	pango_font_description_free(d);
	g_object_unref(l);
	g_free(font);
}

// say_figure draws a person, size pixels high, in the picture's middle.
void say_figure(unsigned char *rgba, int w, int h, int size) {
	cairo_surface_t *s = cairo_image_surface_create(CAIRO_FORMAT_A8, w, h);
	cairo_t *cr = cairo_create(s);
	double k = size, x = w / 2.0, top = (h - k) / 2.0;
	cairo_arc(cr, x, top + k * 0.25, k * 0.25, 0, 2 * G_PI);
	cairo_fill(cr);
	double r = k * 0.4, y = top + k * 0.58;
	cairo_move_to(cr, x - r, top + k);
	cairo_arc(cr, x - r + k * 0.22, y + k * 0.22, k * 0.22, G_PI, 1.5 * G_PI);
	cairo_arc(cr, x + r - k * 0.22, y + k * 0.22, k * 0.22, 1.5 * G_PI, 2 * G_PI);
	cairo_line_to(cr, x + r, top + k);
	cairo_close_path(cr);
	cairo_fill(cr);
	cairo_destroy(cr);
	whiten(rgba, w, h, s);
	cairo_surface_destroy(s);
}

void say_css(const char *css) {
	static GtkCssProvider *p;
	if (!p) {
		p = gtk_css_provider_new();
		gtk_style_context_add_provider_for_display(gdk_display_get_default(), GTK_STYLE_PROVIDER(p), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	}
	gtk_css_provider_load_from_string(p, css);
}

void say_label_look(GtkWidget *label, int lines, float align) {
	GtkLabel *l = GTK_LABEL(label);
	gtk_label_set_xalign(l, align);
	if (lines == 1) {
		gtk_label_set_ellipsize(l, PANGO_ELLIPSIZE_END);
	} else if (lines == 0) {
		gtk_label_set_wrap(l, TRUE);
		gtk_label_set_wrap_mode(l, PANGO_WRAP_WORD_CHAR);
	}
}

void say_focus_leave(GtkWidget *w, uintptr_t id) {
	GtkEventController *c = gtk_event_controller_focus_new();
	say_connect(c, "leave", id);
	gtk_widget_add_controller(w, c);
}

void say_clicked(GtkWidget *w, uintptr_t id) {
	GtkGesture *g = gtk_gesture_click_new();
	say_connect(g, "released", id);
	gtk_widget_add_controller(w, GTK_EVENT_CONTROLLER(g));
}

static void chosen(GObject *d, GAsyncResult *r, gpointer id) {
	GFile *f = g_object_get_data(d, "folder") ? gtk_file_dialog_select_folder_finish(GTK_FILE_DIALOG(d), r, NULL)
	                                          : gtk_file_dialog_open_finish(GTK_FILE_DIALOG(d), r, NULL);
	char *path = f ? g_file_get_path(f) : NULL;
	sayChosen((uintptr_t)id, path);
	g_free(path);
	g_clear_object(&f);
	g_object_unref(d);
}

// say_choose is the system's chooser of a file (of pictures), or of a folder.
void say_choose(GtkWindow *parent, int folder, int images, uintptr_t id) {
	GtkFileDialog *d = gtk_file_dialog_new();
	if (folder) {
		g_object_set_data(G_OBJECT(d), "folder", d);
		gtk_file_dialog_select_folder(d, parent, NULL, chosen, (gpointer)id);
		return;
	}
	if (images) {
		GtkFileFilter *f = gtk_file_filter_new();
		gtk_file_filter_add_mime_type(f, "image/*"); // pixbuf's formats: deprecated (GTK 4.20)
		gtk_file_dialog_set_default_filter(d, f);
		g_object_unref(f);
	}
	gtk_file_dialog_open(d, parent, NULL, chosen, (gpointer)id);
}

// say_notify is the system's notification of a call coming in, its three
// answers on it (title NULL: taken away).
void say_notify(GApplication *app, const char *title, const char *body, const char *accept, const char *ghost, const char *decline) {
	if (!title) {
		g_application_withdraw_notification(app, "ring");
		return;
	}
	GNotification *n = g_notification_new(title);
	g_notification_set_body(n, body);
	g_notification_set_priority(n, G_NOTIFICATION_PRIORITY_URGENT);
	g_notification_add_button(n, accept, "app.accept");
	g_notification_add_button(n, ghost, "app.ghost");
	g_notification_add_button(n, decline, "app.decline");
	g_notification_set_default_action(n, "app.show");
	g_application_send_notification(app, "ring", n);
	g_object_unref(n);
}

void say_action(GApplication *app, const char *name, uintptr_t id) {
	GSimpleAction *a = g_simple_action_new(name, NULL);
	say_connect(a, "activate", id);
	g_action_map_add_action(G_ACTION_MAP(app), G_ACTION(a));
	g_object_unref(a);
}

// The window on an X11 desktop: its screen's corner, its shadow's width and
// its scale (FALSE: another's, Wayland tells no window where it stands).
G_GNUC_BEGIN_IGNORE_DEPRECATIONS
static gboolean on_x11(GtkWindow *w, GdkSurface **s, GdkRectangle *screen, double *sx, double *sy) {
	*s = gtk_native_get_surface(GTK_NATIVE(w));
	if (!*s || !GDK_IS_X11_SURFACE(*s)) return FALSE;
	GdkMonitor *m = gdk_display_get_monitor_at_surface(gdk_surface_get_display(*s), *s);
	if (!m) return FALSE;
	gdk_monitor_get_geometry(m, screen);
	gtk_native_get_surface_transform(GTK_NATIVE(w), sx, sy);
	return TRUE;
}

// say_where is where the window stands on its screen, in points.
int say_where(GtkWindow *w, int *x, int *y) {
	GdkSurface *s;
	GdkRectangle screen;
	double sx, sy;
	if (!on_x11(w, &s, &screen, &sx, &sy)) return 0;
	Display *d = gdk_x11_display_get_xdisplay(gdk_surface_get_display(s));
	int rx, ry, k = gdk_surface_get_scale_factor(s);
	Window child;
	if (!XTranslateCoordinates(d, gdk_x11_surface_get_xid(s), DefaultRootWindow(d), 0, 0, &rx, &ry, &child)) return 0;
	*x = rx / k + (int)sx - screen.x;
	*y = ry / k + (int)sy - screen.y;
	return 1;
}

// say_move puts it there.
void say_move(GtkWindow *w, int x, int y) {
	GdkSurface *s;
	GdkRectangle screen;
	double sx, sy;
	if (!on_x11(w, &s, &screen, &sx, &sy)) return;
	int k = gdk_surface_get_scale_factor(s);
	XMoveWindow(gdk_x11_display_get_xdisplay(gdk_surface_get_display(s)), gdk_x11_surface_get_xid(s),
		(x + screen.x - (int)sx) * k, (y + screen.y - (int)sy) * k);
}
G_GNUC_END_IGNORE_DEPRECATIONS

static void answered(GObject *d, GAsyncResult *r, gpointer id) {
	const char *got = adw_alert_dialog_choose_finish(ADW_ALERT_DIALOG(d), r);
	sayAnswered((uintptr_t)id, g_strcmp0(got, "yes") == 0);
}

// say_ask asks heading over w: yes (destructive) or no (the default, Esc);
// sayAnswered(id) tells which.
void say_ask(GtkWidget *w, const char *heading, const char *yes, const char *no, uintptr_t id) {
	AdwAlertDialog *d = ADW_ALERT_DIALOG(adw_alert_dialog_new(heading, NULL));
	adw_alert_dialog_add_responses(d, "no", no, "yes", yes, NULL);
	adw_alert_dialog_set_response_appearance(d, "yes", ADW_RESPONSE_DESTRUCTIVE);
	adw_alert_dialog_set_default_response(d, "no");
	adw_alert_dialog_set_close_response(d, "no");
	adw_alert_dialog_choose(d, w, NULL, answered, (gpointer)id);
}
