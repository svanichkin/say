// What Go cannot call of GTK itself: casts, variadic functions, signals.
#ifndef SAY_GTK_H
#define SAY_GTK_H
#include <adwaita.h>
#include <stdint.h>

void say_connect(gpointer object, const char *signal, uintptr_t id);
void say_idle(void);
char *say_opened_uri(const GValue *files, const GValue *n);
gboolean say_open_remote(GApplication *a, const char *uri);
void say_timeout(guint ms, uintptr_t id);
GdkTexture *say_texture(const void *pixels, int w, int h);
void say_letters(unsigned char *rgba, int w, int h, const char *text, int size);
void say_figure(unsigned char *rgba, int w, int h, int size);
void say_css(const char *css);
void say_label_look(GtkWidget *label, int lines, float align);
void say_focus_leave(GtkWidget *w, uintptr_t id);
void say_clicked(GtkWidget *w, uintptr_t id);
void say_choose(GtkWindow *parent, int folder, int images, uintptr_t id);
void say_notify(GApplication *app, const char *title, const char *body, const char *accept, const char *ghost, const char *decline);
void say_action(GApplication *app, const char *name, uintptr_t id);

int say_where(GtkWindow *w, int *x, int *y);
void say_move(GtkWindow *w, int x, int y);

static inline GtkWidget *say_child(GtkWidget *w) { return gtk_widget_get_first_child(w); }
static inline GtkWidget *say_gl_widget(GtkGLArea *area) {return GTK_WIDGET(area);}
GtkGLArea *say_gl_overlay(GtkWidget *stack, int id);
GtkWidget *say_grid_new(int id);
cairo_surface_t *say_grid_buffer(GtkWidget *area, int w, int h);
void say_grid_beat(GtkWidget *area, int id);
void say_ask(GtkWidget *w, const char *heading, const char *yes, const char *no, uintptr_t id);
#endif
