//go:build ((linux && !android) || freebsd || netbsd) && cgo

// Say's icon in the panel, where there is one (KDE's, Ubuntu's, GNOME's with
// AppIndicator): the desktop's own protocol for it on the session's bus, a
// StatusNotifierItem and its menu (com.canonical.dbusmenu).

#include "say_gtk.h"
#include "_cgo_export.h"
#include <string.h>

static const char xml[] =
	"<node><interface name='org.kde.StatusNotifierItem'>"
	"<property name='Category' type='s' access='read'/><property name='Id' type='s' access='read'/>"
	"<property name='Title' type='s' access='read'/><property name='Status' type='s' access='read'/>"
	"<property name='IconName' type='s' access='read'/><property name='IconPixmap' type='a(iiay)' access='read'/>"
	"<property name='ItemIsMenu' type='b' access='read'/><property name='Menu' type='o' access='read'/>"
	"<method name='Activate'><arg type='i' direction='in'/><arg type='i' direction='in'/></method>"
	"<method name='SecondaryActivate'><arg type='i' direction='in'/><arg type='i' direction='in'/></method>"
	"<method name='ContextMenu'><arg type='i' direction='in'/><arg type='i' direction='in'/></method>"
	"<method name='Scroll'><arg type='i' direction='in'/><arg type='s' direction='in'/></method>"
	"</interface><interface name='com.canonical.dbusmenu'>"
	"<property name='Version' type='u' access='read'/><property name='Status' type='s' access='read'/>"
	"<property name='TextDirection' type='s' access='read'/><property name='IconThemePath' type='as' access='read'/>"
	"<method name='GetLayout'><arg type='i' direction='in'/><arg type='i' direction='in'/><arg type='as' direction='in'/>"
	"<arg type='u' direction='out'/><arg type='(ia{sv}av)' direction='out'/></method>"
	"<method name='GetGroupProperties'><arg type='ai' direction='in'/><arg type='as' direction='in'/><arg type='a(ia{sv})' direction='out'/></method>"
	"<method name='GetProperty'><arg type='i' direction='in'/><arg type='s' direction='in'/><arg type='v' direction='out'/></method>"
	"<method name='Event'><arg type='i' direction='in'/><arg type='s' direction='in'/><arg type='v' direction='in'/><arg type='u' direction='in'/></method>"
	"<method name='EventGroup'><arg type='a(isvu)' direction='in'/><arg type='ai' direction='out'/></method>"
	"<method name='AboutToShow'><arg type='i' direction='in'/><arg type='b' direction='out'/></method>"
	"<method name='AboutToShowGroup'><arg type='ai' direction='in'/><arg type='ai' direction='out'/><arg type='ai' direction='out'/></method>"
	"</interface></node>";

static struct {
	GDBusConnection *bus;
	guint item, menu, watch;
	GVariant *icon;    // a(iiay)
	GPtrArray *words;  // the menu's items, from id 1
} tray;

static GVariant *properties(int id) {
	GVariantBuilder b;
	g_variant_builder_init(&b, G_VARIANT_TYPE("a{sv}"));
	if (id == 0) {
		g_variant_builder_add(&b, "{sv}", "children-display", g_variant_new_string("submenu"));
	} else if (id <= (int)tray.words->len) {
		g_variant_builder_add(&b, "{sv}", "label", g_variant_new_string(tray.words->pdata[id - 1]));
	}
	return g_variant_builder_end(&b);
}

static GVariant *layout(int id) {
	GVariantBuilder kids;
	g_variant_builder_init(&kids, G_VARIANT_TYPE("av"));
	if (id == 0)
		for (int i = 1; i <= (int)tray.words->len; i++) g_variant_builder_add(&kids, "v", layout(i));
	return g_variant_new("(i@a{sv}av)", id, properties(id), &kids);
}

static void pressed(int id, const char *what) {
	if (strcmp(what, "clicked") == 0) sayTray(id);
}

static void call(GDBusConnection *c, const char *from, const char *path, const char *iface, const char *m, GVariant *v, GDBusMethodInvocation *in, gpointer data) {
	GVariant *out = NULL;
	if (strcmp(m, "Activate") == 0) {
		sayTray(0);
	} else if (strcmp(m, "GetLayout") == 0) {
		int id;
		g_variant_get_child(v, 0, "i", &id);
		out = g_variant_new("(u@(ia{sv}av))", 1, layout(id));
	} else if (strcmp(m, "GetGroupProperties") == 0) {
		GVariantBuilder b;
		g_variant_builder_init(&b, G_VARIANT_TYPE("a(ia{sv})"));
		GVariant *ids = g_variant_get_child_value(v, 0);
		gsize n = g_variant_n_children(ids);
		for (gsize i = 0; i < (n ? n : tray.words->len + 1); i++) {
			int id = i;
			if (n) g_variant_get_child(ids, i, "i", &id);
			g_variant_builder_add(&b, "(i@a{sv})", id, properties(id));
		}
		g_variant_unref(ids);
		out = g_variant_new("(a(ia{sv}))", &b);
	} else if (strcmp(m, "GetProperty") == 0) {
		int id;
		g_variant_get_child(v, 0, "i", &id);
		out = g_variant_new("(v)", g_variant_new_string(id > 0 && id <= (int)tray.words->len ? tray.words->pdata[id - 1] : ""));
	} else if (strcmp(m, "Event") == 0) {
		int id;
		const char *what;
		g_variant_get_child(v, 0, "i", &id);
		g_variant_get_child(v, 1, "&s", &what);
		pressed(id, what);
	} else if (strcmp(m, "EventGroup") == 0) {
		GVariant *all = g_variant_get_child_value(v, 0);
		for (gsize i = 0; i < g_variant_n_children(all); i++) {
			GVariant *one = g_variant_get_child_value(all, i);
			int id;
			const char *what;
			g_variant_get_child(one, 0, "i", &id);
			g_variant_get_child(one, 1, "&s", &what);
			pressed(id, what);
			g_variant_unref(one);
		}
		g_variant_unref(all);
		out = g_variant_new("(ai)", NULL);
	} else if (strcmp(m, "AboutToShow") == 0) {
		out = g_variant_new("(b)", FALSE);
	} else if (strcmp(m, "AboutToShowGroup") == 0) {
		out = g_variant_new("(aiai)", NULL, NULL);
	}
	g_dbus_method_invocation_return_value(in, out);
}

static GVariant *get(GDBusConnection *c, const char *from, const char *path, const char *iface, const char *p, GError **err, gpointer data) {
	if (strcmp(p, "Category") == 0) return g_variant_new_string("Communications");
	if (strcmp(p, "Id") == 0) return g_variant_new_string("say");
	if (strcmp(p, "Title") == 0) return g_variant_new_string("Say");
	if (strcmp(p, "Status") == 0) return g_variant_new_string(strcmp(iface, "com.canonical.dbusmenu") == 0 ? "normal" : "Active");
	if (strcmp(p, "IconName") == 0) return g_variant_new_string("");
	if (strcmp(p, "IconPixmap") == 0) return g_variant_ref(tray.icon);
	if (strcmp(p, "ItemIsMenu") == 0) return g_variant_new_boolean(FALSE);
	if (strcmp(p, "Menu") == 0) return g_variant_new_object_path("/MenuBar");
	if (strcmp(p, "Version") == 0) return g_variant_new_uint32(3);
	if (strcmp(p, "TextDirection") == 0) return g_variant_new_string("ltr");
	if (strcmp(p, "IconThemePath") == 0) return g_variant_new_strv(NULL, 0);
	return NULL;
}

static const GDBusInterfaceVTable table = {call, get, NULL, {0}};

// A panel came (or comes again): told of the icon.
static void panel(GDBusConnection *c, const char *name, const char *owner, gpointer data) {
	g_dbus_connection_call(c, "org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher", "org.kde.StatusNotifierWatcher", "RegisterStatusNotifierItem",
		g_variant_new("(s)", g_dbus_connection_get_unique_name(c)), NULL, G_DBUS_CALL_FLAGS_NONE, -1, NULL, NULL, NULL);
}

// say_tray puts the icon there (argb: side x side, its bytes A, R, G, B),
// words its menu's n items; NULL: taken away.
void say_tray(const void *argb, int side, const char **words, int n) {
	if (tray.watch) {
		g_bus_unwatch_name(tray.watch);
		g_dbus_connection_unregister_object(tray.bus, tray.item);
		g_dbus_connection_unregister_object(tray.bus, tray.menu);
		g_clear_pointer(&tray.icon, g_variant_unref);
		g_clear_pointer(&tray.words, g_ptr_array_unref);
		g_clear_object(&tray.bus);
		tray.watch = 0;
	}
	if (!argb || !(tray.bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, NULL))) return;
	GVariantBuilder b;
	g_variant_builder_init(&b, G_VARIANT_TYPE("a(iiay)"));
	g_variant_builder_add(&b, "(ii@ay)", side, side, g_variant_new_fixed_array(G_VARIANT_TYPE_BYTE, argb, (gsize)side * side * 4, 1));
	tray.icon = g_variant_ref_sink(g_variant_builder_end(&b));
	tray.words = g_ptr_array_new_with_free_func(g_free);
	for (int i = 0; i < n; i++) g_ptr_array_add(tray.words, g_strdup(words[i]));
	GDBusNodeInfo *node = g_dbus_node_info_new_for_xml(xml, NULL);
	tray.item = g_dbus_connection_register_object(tray.bus, "/StatusNotifierItem", node->interfaces[0], &table, NULL, NULL, NULL);
	tray.menu = g_dbus_connection_register_object(tray.bus, "/MenuBar", node->interfaces[1], &table, NULL, NULL, NULL);
	g_dbus_node_info_unref(node);
	tray.watch = g_bus_watch_name_on_connection(tray.bus, "org.kde.StatusNotifierWatcher", G_BUS_NAME_WATCHER_FLAGS_NONE, panel, NULL, NULL, NULL);
}
