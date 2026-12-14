//go:build ((linux && !android) || freebsd || netbsd) && cgo
#include "say_gtk.h"
#include "_cgo_export.h"

static void draw_grid(GtkDrawingArea *area,cairo_t *cr,int width,int height,gpointer data) {
    cairo_set_source_rgb(cr,0,0,0);
    cairo_paint(cr);
    cairo_surface_t *img=g_object_get_data(G_OBJECT(area),"pixels");
    if (!img) return;
    int w=width/8*8, h=height/16*16;
    if (!w || !h) return;
    cairo_translate(cr,(width-w)/2,(height-h)/2);
    cairo_scale(cr,(double)w/cairo_image_surface_get_width(img),(double)h/cairo_image_surface_get_height(img));
    cairo_set_source_surface(cr,img,0,0);
    cairo_paint(cr);
}
cairo_surface_t *say_grid_buffer(GtkWidget *area, int w, int h) {
    cairo_surface_t *img=g_object_get_data(G_OBJECT(area),"pixels");
    if (!img || cairo_image_surface_get_width(img)!=w || cairo_image_surface_get_height(img)!=h) {
        img=cairo_image_surface_create(CAIRO_FORMAT_ARGB32,w,h);
        if (cairo_surface_status(img)!=CAIRO_STATUS_SUCCESS) { cairo_surface_destroy(img); return NULL; }
        g_object_set_data_full(G_OBJECT(area),"pixels",img,(GDestroyNotify)cairo_surface_destroy);
    }
    cairo_surface_flush(img);
    return img;
}
// The glints' beat: the widget's frame clock, Go asked (sayGridTick) only
// when its last answer's time is due; its 0 stops the beat.
typedef struct { int id; gint64 due; } beat_t;
static gboolean beat_grid(GtkWidget *area,GdkFrameClock *clock,gpointer data) {
    beat_t *b=data;
    gint64 now=gdk_frame_clock_get_frame_time(clock);
    if (now<b->due) return G_SOURCE_CONTINUE;
    int ms=sayGridTick(b->id);
    if (ms<=0) { g_object_set_data(G_OBJECT(area),"beat",NULL); return G_SOURCE_REMOVE; }
    b->due=now+(gint64)ms*1000;
    return G_SOURCE_CONTINUE;
}
void say_grid_beat(GtkWidget *area, int id) {
    if (g_object_get_data(G_OBJECT(area),"beat")) return;
    beat_t *b=g_new0(beat_t,1);
    b->id=id;
    g_object_set_data(G_OBJECT(area),"beat",b);
    gtk_widget_add_tick_callback(area,beat_grid,b,g_free);
}
static void pasted(GObject *cb,GAsyncResult *result,gpointer token) {
    char *s=gdk_clipboard_read_text_finish(GDK_CLIPBOARD(cb),result,NULL);
    if(s) { sayGridPaste(GPOINTER_TO_INT(token),s); g_free(s); }
}
static gboolean drop_files(GtkDropTarget *target,const GValue *value,double x,double y,gpointer token) {
    GdkFileList *files=g_value_get_boxed(value);
    if(!files) return FALSE;
    for(GSList *p=gdk_file_list_get_files(files);p;p=p->next) {
        char *s=g_file_get_path(p->data);
        if(s) { sayGridPaste(GPOINTER_TO_INT(token),s); g_free(s); }
    }
    return TRUE;
}
static gboolean key_grid(GtkEventControllerKey *ctl,guint key,guint code,GdkModifierType mods,gpointer token) {
    int id=GPOINTER_TO_INT(token);
    if(mods&GDK_CONTROL_MASK) {
        switch(gdk_keyval_to_lower(key)) {
        case GDK_KEY_v:
            gdk_clipboard_read_text_async(gtk_widget_get_clipboard(gtk_event_controller_get_widget(GTK_EVENT_CONTROLLER(ctl))),NULL,pasted,token);
            return TRUE;
        case GDK_KEY_c: case GDK_KEY_q: sayGridInput(id,4,0,0);return TRUE;
        case GDK_KEY_plus: case GDK_KEY_equal: case GDK_KEY_KP_Add: sayGridInput(id,5,1,0);return TRUE;
        case GDK_KEY_minus: case GDK_KEY_KP_Subtract: sayGridInput(id,5,-1,0);return TRUE;
        default:return FALSE;
        }
    }
    gunichar ch=gdk_keyval_to_unicode(key);
    switch(key) {
    case GDK_KEY_Up: ch=0xf700;break;
    case GDK_KEY_Down: ch=0xf701;break;
    case GDK_KEY_Left: ch=0xf702;break;
    case GDK_KEY_Right: ch=0xf703;break;
    case GDK_KEY_Escape: ch=27;break;
    case GDK_KEY_Return: case GDK_KEY_KP_Enter: ch=13;break;
    case GDK_KEY_BackSpace: ch=127;break;
    }
    if(!ch) return FALSE;
    sayGridInput(id,1,ch,0);
    return TRUE;
}
static void clicked_grid(GtkGestureClick *g,int n,double x,double y,gpointer token) {
    gtk_widget_grab_focus(gtk_event_controller_get_widget(GTK_EVENT_CONTROLLER(g)));
    sayGridInput(GPOINTER_TO_INT(token),2,x,y);
}
static void hover_grid(GtkEventControllerMotion *ctl,double x,double y,gpointer token) {
    sayGridInput(GPOINTER_TO_INT(token),3,x,y);
}
static void leave_grid(GtkEventControllerMotion *ctl,gpointer token) {
    sayGridInput(GPOINTER_TO_INT(token),3,-1,-1);
}
GtkWidget *say_grid_new(int id) {
    gpointer token=GINT_TO_POINTER(id);
    GtkWidget *area=gtk_drawing_area_new();
    gtk_widget_set_focusable(area,TRUE);
    gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(area),draw_grid,NULL,NULL);
    GtkEventController *keys=gtk_event_controller_key_new();
    g_signal_connect(keys,"key-pressed",G_CALLBACK(key_grid),token);
    gtk_widget_add_controller(area,keys);
    GtkGesture *click=gtk_gesture_click_new();
    g_signal_connect(click,"pressed",G_CALLBACK(clicked_grid),token);
    gtk_widget_add_controller(area,GTK_EVENT_CONTROLLER(click));
    GtkEventController *motion=gtk_event_controller_motion_new();
    g_signal_connect(motion,"motion",G_CALLBACK(hover_grid),token);
    g_signal_connect(motion,"leave",G_CALLBACK(leave_grid),token);
    gtk_widget_add_controller(area,motion);
    GtkDropTarget *drop=gtk_drop_target_new(GDK_TYPE_FILE_LIST,GDK_ACTION_COPY);
    g_signal_connect(drop,"drop",G_CALLBACK(drop_files),token);
    gtk_widget_add_controller(area,GTK_EVENT_CONTROLLER(drop));
    return area;
}

static gboolean render_grid(GtkGLArea *area, GdkGLContext *context, gpointer token) {
    sayGridRender(GPOINTER_TO_INT(token));
    return TRUE;
}

GtkGLArea *say_gl_overlay(GtkWidget *stack, int id) {
    GtkWidget *w = gtk_gl_area_new();
    GtkGLArea *area = GTK_GL_AREA(w);
    gtk_gl_area_set_required_version(area,3,2);
    gtk_gl_area_set_auto_render(area,FALSE);
    gtk_widget_set_can_target(w,FALSE);
    gtk_widget_set_focusable(w,FALSE);
    g_signal_connect(area,"render",G_CALLBACK(render_grid),GINT_TO_POINTER(id));
    gtk_overlay_add_overlay(GTK_OVERLAY(stack),w);
    gtk_widget_realize(w);
    return area;
}
