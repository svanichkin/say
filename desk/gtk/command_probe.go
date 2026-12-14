//go:build sayintegration && ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"

// Exercise the controllers attached to the actual widget, including the
// asynchronous clipboard callback. Only used on a private test display.
static void probe_input(GtkWidget *area) {
    GListModel *items=gtk_widget_observe_controllers(area);
    GdkClipboard *cb=gtk_widget_get_clipboard(area);
    gdk_clipboard_set_text(cb,"Say-test");
    for(guint i=0;i<g_list_model_get_n_items(items);i++) {
        GObject *c=g_list_model_get_item(items,i);
        gboolean handled=FALSE;
        if(GTK_IS_EVENT_CONTROLLER_KEY(c)) {
            g_signal_emit_by_name(c,"key-pressed",GDK_KEY_Up,0,0,&handled);
            g_signal_emit_by_name(c,"key-pressed",GDK_KEY_v,0,GDK_CONTROL_MASK,&handled);
            g_signal_emit_by_name(c,"key-pressed",GDK_KEY_q,0,GDK_CONTROL_MASK,&handled);
        }
        if(GTK_IS_DROP_TARGET(c)) {
            GFile *file=g_file_new_for_path("/tmp/Say test.vcf");
            GValue value=G_VALUE_INIT;
            g_value_init(&value,GDK_TYPE_FILE_LIST);
            g_value_take_boxed(&value,gdk_file_list_new_from_array(&file,1));
            g_signal_emit_by_name(c,"drop",&value,0.0,0.0,&handled);
            g_value_unset(&value);
            g_object_unref(file);
        }
        g_object_unref(c);
    }
    g_object_unref(items);
}
*/
import "C"
import "unsafe"

func probeNavigation(classic bool) bool {
	title := C.adw_header_bar_get_title_widget(win.header)
	actions := C.gtk_widget_get_visible(nav.doing) != 0
	if classic {
		buf := C.say_grid_buffer(grid.area, 80, 48)
		if buf == nil || C.cairo_image_surface_get_data(buf) == nil {
			return false
		}
		pix := unsafe.Slice((*byte)(unsafe.Pointer(C.cairo_image_surface_get_data(buf))), 80*48*4)
		return pix[2] == 11 && pix[6] == 77 && !actions && title == win.title && C.gtk_widget_get_visible(nav.plus) == 0
	}
	return actions && title == nav.switcher
}

func probeInput() { C.probe_input(grid.area) }
func probeClose() { C.gtk_window_close(window()) }
