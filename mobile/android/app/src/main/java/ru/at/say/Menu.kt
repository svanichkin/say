// Say's menu in the system's look on Android (Material 3), as Menu.swift
// is an iPhone's, an iPad's and a Mac's: the core's (Menus.menu: the same
// tree as Say's on a computer, its items found by their paths of keys) as
// native lists. Each tab: its parts at the left, the one chosen at the right
// (a phone's one column: the part over the parts); a column opened from it
// over it. A switch is the system's switch; the one chosen of its kind has a
// checkmark; a person online a green dot, one not there a red one; an item
// that deletes is red and asks first; a field is a text field. The core's
// own moves (a form's new part, back where a way down began) come as
// Navigate.
package ru.at.say

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.snapshots.SnapshotStateMap
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.*
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import org.json.JSONArray
import org.json.JSONObject
import ru.at.say.core.api.Api
import ru.at.say.core.api.Frames
import ru.at.say.core.api.Watching
import ru.at.say.core.callview.Callview
import ru.at.say.core.menus.Clipboard
import ru.at.say.core.menus.MenuEvents
import ru.at.say.core.menus.MenuListener
import ru.at.say.core.menus.Menus
import ru.at.say.core.menuview.Menuview
import java.io.File
import kotlin.math.PI
import kotlin.math.min
import kotlin.math.sin

/** An item as the core gives it (api.Item). */
class MenuItem(o: JSONObject) {
    class Field(o: JSONObject) {
        val value = o.optString("value")
        val placeholder = o.str("placeholder")
        val suffix = o.str("suffix")
        val submit = o.optBoolean("submit")
        val live = o.optBoolean("live") // set as typed (an emptied one as it is left)
        val choose = o.str("choose")    // the value a file's path of a kind ("image", "folder"), chosen, not typed
        val card = o.optBoolean("card") // a line of a person's card: words until its edit button is pressed
        val max = o.optInt("max")       // a slider: a number from 0 to it,
        val step = o.optInt("step")     // a step at a time; the placeholder its name
    }

    class Avatar(o: JSONObject) {
        val uid = o.optString("uid")
        val tag = o.str("tag")
        val initials = o.str("initials")
    }

    val key = o.optString("key")
    val text = o.str("text")
    val avatar = o.optJSONObject("avatar")?.let { Avatar(it) } // a person's picture, at the row's right
    val picture = o.optBoolean("picture") // the row is that picture alone
    val bottom = o.optBoolean("bottom")
    val tick = o.optBoolean("tick")
    val online = o.optBoolean("online")
    val offline = o.optBoolean("offline")
    val asking = o.optBoolean("asking") // not known yet: grey
    val here = o.optBoolean("here")     // this device itself: a grey dot
    val icon = o.str("icon")            // "phone", "video", "copy"
    val short = o.str("short")          // its name where there is little room (a tab's)
    val hovers = o.optBoolean("hovers") // heard as it is chosen (a voice, a sample): a tap plays it
    val state = o.str("state")          // a switch: "on" or "off"
    val act = o.str("act")              // "add", "delete", "share", "copy"; or "save"
    val opens = o.optBoolean("opens")
    val leaf = o.optBoolean("leaf")
    val does = o.optBoolean("does")
    val flash = o.str("flash")
    val sound = o.str("sound")
    val share = o.optBoolean("share")
    val danger = o.optBoolean("danger")
    val confirm = o.str("confirm")
    val off = o.optBoolean("off")
    val back = o.optBoolean("back")
    val close = o.optBoolean("close")
    val start = o.optBoolean("start")
    val apart = o.optBoolean("apart")
    val view = o.str("view")            // a person's card: "read" or "edit", shown only then
    val camera = o.optBoolean("camera") // its column shows our video
    val whole = o.optBoolean("whole")   // a picture is taken from it: its middle square
    val field = o.optJSONObject("field")?.let { Field(it) }
    val name = o.str("name")
    val enters = o.optBoolean("enters")
    val inline = o.str("inline")        // "choice", "section", "menu", "scale"
    val items = list(o.optJSONArray("items"))
    val more = list(o.optJSONArray("more"))

    /** A person's or a device's dot: online, not there, being asked, this one. */
    val hasDot get() = online || offline || asking || here

    companion object {
        fun list(a: JSONArray?): List<MenuItem> =
            if (a == null) emptyList() else (0 until a.length()).map { MenuItem(a.getJSONObject(it)) }
    }
}

fun JSONObject.str(name: String): String? = if (has(name) && !isNull(name)) optString(name) else null

/** A column's place: its keys from the first column, and its title. */
class MenuPath(val keys: List<String>, val title: String) {
    override fun equals(other: Any?) = other is MenuPath && other.keys == keys
    override fun hashCode() = keys.hashCode()
}

/** The menu: the core's events, the columns opened, what is flashed. */
object SayMenu : MenuEvents, Clipboard {
    private val main = Handler(Looper.getMainLooper())
    lateinit var app: Context

    /** The first column's items are tabs: the one shown, and each one's
     *  columns opened from it. */
    var tab by mutableStateOf("")
    var dialed by mutableStateOf("") // an address a say: link gave, put in the Call tab's field
    val paths: SnapshotStateMap<String, List<MenuPath>> = mutableStateMapOf()
    var version by mutableIntStateOf(0) // the core's menu changed: columns asked again
    val flashes: SnapshotStateMap<String, String> = mutableStateMapOf()
    var blinking by mutableStateOf<String?>(null)
    var dialing by mutableStateOf(false) // a call being dialled from the menu
    var steps by mutableIntStateOf(0)    // the call being dialled is at another step
    private var listener: MenuListener? = null

    /** The native lists hear Say's menu (again: Say's own look left). */
    fun listen() {
        listener?.stop()
        listener = Menus.listenMenu(this)
    }

    /** The native lists hear Say's menu no more (Say's own look shown). */
    fun unlisten() {
        listener?.stop()
        listener = null
    }

    private val seen = mutableMapOf<List<String>, List<MenuItem>>()

    /** The column at keys as shown: asked again only while it is on top of
     *  its tab (one under another stays as it was left). */
    fun shown(keys: List<String>): List<MenuItem> {
        val over = paths[keys[0]] ?: emptyList()
        val top = if (over.isEmpty()) keys.size <= 2 else over.last().keys == keys
        if (top || seen[keys] == null) {
            val c = column(keys)
            seen[keys] = c
            return c
        }
        return seen[keys]!!
    }

    /** The column at keys ([]: the first). */
    fun column(keys: List<String>): List<MenuItem> = try {
        MenuItem.list(JSONArray(Menus.menu(json(keys))))
    } catch (_: Exception) {
        emptyList()
    }

    fun enter(keys: List<String>) = quiet { Menus.menuEnter(json(keys)) }

    fun perform(keys: List<String>, item: MenuItem) {
        Menuview.sound(item.sound ?: "set")
        val done = quiet { Menus.menuDo(json(keys)) }
        if (done && !item.flash.isNullOrEmpty()) flashFor(item.key, item.flash)
    }

    fun hover(keys: List<String>) = quiet { Menus.menuHover(json(keys)) }

    /** A field set: the columns asked again (a value set can change others). */
    fun set(keys: List<String>, value: String) {
        Menuview.sound("set")
        give(keys, value)
    }

    private fun give(keys: List<String>, value: String) {
        typed.remove(keys)
        quiet { Menus.menuSet(json(keys), value) }
        version++
    }

    /** What is typed in fields and not yet given to the core (by their
     *  paths): given before their column is left. */
    private val typed = mutableMapOf<List<String>, String>()

    fun typing(keys: List<String>, text: String) { typed[keys] = text }

    private fun flush(keys: List<String>) {
        for ((k, v) in typed.toMap()) if (k.size >= keys.size && k.subList(0, keys.size) == keys) give(k, v)
    }

    private var moving = false // the core moves the columns (Navigate): no Enter

    fun path(tab: String): List<MenuPath> = paths[tab] ?: emptyList()

    /** The columns over tab's part: those opened entered, those closed left. */
    fun setPath(tab: String, new: List<MenuPath>) {
        val old = path(tab)
        paths[tab] = new
        for (p in old.reversed()) if (p !in new) {
            flush(p.keys)
            quiet { Menus.menuLeave(json(p.keys)) }
        }
        if (!moving) {
            if (new.size > old.size) Menuview.sound("open") else if (new.size < old.size) Menuview.sound("back")
            for (p in new) if (p !in old) enter(p.keys)
        }
        quiet { listener?.shown(json(new.lastOrNull()?.keys ?: partKeys(tab))) }
    }

    fun push(tab: String, p: MenuPath) = setPath(tab, path(tab) + p)
    fun pop(tab: String) = setPath(tab, path(tab).dropLast(1))

    /** The part of each tab shown at the right, by the tab's key. */
    val parts: SnapshotStateMap<String, String> = mutableStateMapOf()

    /** A tab whose part is shown over its parts: a phone's one column. */
    val opened: SnapshotStateMap<String, Boolean> = mutableStateMapOf()
    var oneColumn by mutableStateOf(true)

    private fun partKeys(tab: String): List<String> = parts[tab]?.let { listOf(tab, it) } ?: listOf(tab)

    /** A part chosen at the left: the one before left, this one entered. */
    fun part(tab: String, key: String) {
        if (parts[tab] == key) return
        parts[tab]?.let { old -> quiet { Menus.menuLeave(json(listOf(tab, old))) } }
        parts[tab] = key
        enter(listOf(tab, key))
        quiet { listener?.shown(json(paths[tab]?.lastOrNull()?.keys ?: listOf(tab, key))) }
    }

    /** A tab chosen: its item entered, its top column shown. */
    fun chose(key: String) {
        if (key.isEmpty()) return
        enter(listOf(key))
        quiet { listener?.shown(json(paths[key]?.lastOrNull()?.keys ?: partKeys(key))) }
    }

    /** The column the native lists show (its path): a phone's one column
     *  with nothing opened over the tab, the tab's own (its parts). */
    fun at(): String {
        if (tab.isEmpty()) return "[]"
        val seen = opened[tab] == true || !oneColumn
        return json(paths[tab]?.lastOrNull()?.keys ?: if (seen) partKeys(tab) else listOf(tab))
    }

    fun json(keys: List<String>): String = JSONArray(keys).toString()

    private fun flashFor(key: String, text: String) {
        flashes[key] = text
        main.postDelayed({ flashes.remove(key) }, 3000)
    }

    private fun quiet(f: () -> Unit): Boolean = try { f(); true } catch (_: Exception) { false }

    /** A say: link or a card's file opened in Say. */
    fun open(uri: Uri) {
        if (uri.scheme == "content" || uri.scheme == "file") {
            val file = File(app.cacheDir, "card.vcf")
            try {
                app.contentResolver.openInputStream(uri)?.use { i -> file.outputStream().use { i.copyTo(it) } }
                Menus.openCard(file.path)
            } catch (_: Exception) {
            }
            return
        }
        val addr = try { Menus.openURL(uri.toString()) } catch (_: Exception) { "" }
        if (addr.isEmpty() || Look.classic) return
        dialed = addr
        tab = "call" // the Call tab, its address to call shown
        part("call", "dial")
        opened["call"] = true
    }

    // The core's events (any thread).

    override fun changed() = main.post { version++ }.let {}

    override fun navigate(path: String) {
        val keys = try { JSONArray(path).let { a -> (0 until a.length()).map { a.getString(it) } } } catch (_: Exception) { return }
        main.post {
            val tab = keys.firstOrNull() ?: return@post
            val ps = mutableListOf<MenuPath>()
            for (i in 1 until keys.size) {
                val parent = keys.subList(0, i)
                val it = column(parent).firstOrNull { it.key == keys[i] }
                if (it?.inline != null && i > 1) break // shown in its column's place
                ps += MenuPath(keys.subList(0, i + 1), it?.text ?: keys[i])
            }
            // The tab's part: its right side, opened by its key.
            var part: String? = null
            if (keys.size >= 2 && column(listOf(tab)).any { it.key == keys[1] }) {
                part = keys[1]
                ps.removeAt(0)
            }
            moving = true
            this.tab = tab
            setPath(tab, ps)
            moving = false
            if (part != null) {
                part(tab, part)
                opened[tab] = true
            }
        }
    }

    override fun flash(key: String?, text: String?) {
        if (key != null && text != null) main.post { flashFor(key, text) }
    }

    override fun blink(key: String?) {
        main.post {
            blinking = key
            main.postDelayed({ blinking = null }, 600)
        }
    }

    override fun show(on: Boolean) = main.post { dialing = !on }.let {}
    override fun dialled() = main.post { steps++ }.let {}

    // The clipboard.

    override fun copy(text: String?) = main.post { Copies(app).copy(text ?: "") }.let {}
    override fun copyFile(path: String?) {
        if (path != null) main.post { Copies(app).copyFile(path) }
    }
}

// ----- The tabs -----

/** The first column as tabs (at the bottom; a wide screen's at the left):
 *  each its own parts and columns; a field (an address to call) a tab of
 *  its own. */
@Composable
fun MenuScreen() {
    val menu = SayMenu
    @Suppress("UNUSED_EXPRESSION") menu.version
    val tabs = menu.column(emptyList()).filter { it.opens || it.field != null }
    val first = (tabs.firstOrNull { it.start } ?: tabs.firstOrNull())?.key ?: ""
    val chosen = menu.tab.ifEmpty { first }
    LaunchedEffect(chosen) { menu.chose(chosen) }
    val wide = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp >= WIDE
    if (menu.oneColumn == wide) { // one column or two since: narrowed, the tab shown keeps its page, the others show their parts
        if (!wide) { menu.opened.clear(); menu.opened[chosen] = true }
        menu.oneColumn = !wide
    }
    val tab = tabs.firstOrNull { it.key == chosen }
    if (wide) {
        Row(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface)) {
            NavigationRail(Modifier.statusBarsPadding()) {
                Spacer(Modifier.weight(1f))
                tabs.forEach { t ->
                    NavigationRailItem(selected = t.key == chosen, onClick = { menu.tab = t.key },
                        icon = { Icon(tabIcon(t.key), null) }, label = { Text(tabTitle(t)) },
                        colors = NavigationRailItemDefaults.colors(selectedIconColor = MaterialTheme.colorScheme.primary,
                            selectedTextColor = MaterialTheme.colorScheme.primary, indicatorColor = Color.Transparent,
                            unselectedIconColor = Greys.secondary, unselectedTextColor = Greys.secondary))
                }
                Spacer(Modifier.weight(1f))
            }
            Box(Modifier.weight(1f)) { if (tab != null) TabScreen(tab, wide = true) }
        }
    } else {
        Scaffold(bottomBar = {
            NavigationBar {
                tabs.forEach { t ->
                    NavigationBarItem(selected = t.key == chosen, onClick = { menu.tab = t.key },
                        icon = { Icon(tabIcon(t.key), null) }, label = { Text(tabTitle(t), maxLines = 1) },
                        colors = tabColors())
                }
            }
        }, contentWindowInsets = WindowInsets(0)) { pad ->
            Box(Modifier.padding(pad)) { if (tab != null) TabScreen(tab, wide = false) }
        }
    }
}

/** The width from which the parts and the part stand side by side (a
 *  tablet's, a Chromebook's; desk/model.OneColumn's, in dp). */
const val WIDE = 600

/** A tab's colours, the iPhone's: the one chosen blue, the others grey. */
@Composable
private fun tabColors() = NavigationBarItemDefaults.colors(selectedIconColor = MaterialTheme.colorScheme.primary,
    selectedTextColor = MaterialTheme.colorScheme.primary, indicatorColor = Color.Transparent,
    unselectedIconColor = Greys.secondary, unselectedTextColor = Greys.secondary)

private fun tabTitle(it: MenuItem) = it.short ?: it.text ?: it.field?.placeholder ?: it.key

/** A tab's icon by its item's key (the core's): one for any other. */
private fun tabIcon(key: String): ImageVector = when (key) {
    "contacts" -> Icons.Outlined.People
    "call", "dial" -> Icons.Outlined.Phone
    "settings" -> Icons.Outlined.Settings
    else -> Icons.Outlined.MoreHoriz
}

/** A tab: its parts at the left, the one chosen at the right; a phone's one
 *  column: the parts, or the part over them (back: the parts). */
@Composable
private fun TabScreen(item: MenuItem, wide: Boolean) {
    val menu = SayMenu
    @Suppress("UNUSED_EXPRESSION") menu.version
    val tab = item.key
    val column = if (item.field != null) listOf(item) else menu.column(listOf(tab)).filter { !it.back && !it.close }
        .let { c -> c.filter { !it.bottom } + c.filter { it.bottom } }
    val plus = column.firstOrNull { it.act == "add" }
    val parts = column.filter { it.act != "add" }
    val at = menu.parts[tab] ?: (parts.firstOrNull { it.start } ?: parts.firstOrNull())?.key
    LaunchedEffect(tab, at) { if (at != null && item.field == null) menu.part(tab, at) }
    val stack = menu.path(tab)
    val opened = menu.opened[tab] == true
    BackHandler(enabled = stack.isNotEmpty() || (!wide && opened)) {
        if (stack.isNotEmpty()) menu.pop(tab) else menu.opened[tab] = false
    }
    val partsList = @Composable { m: Modifier ->
        Parts(item, parts, plus, if (wide) at else null, m) { p ->
            menu.setPath(tab, emptyList()) // another part: what was opened in the one before closes
            if (item.field == null) menu.part(tab, p.key) // a tab that is a field alone: no part
            menu.opened[tab] = true
        }
    }
    // What is shown: the parts (one column), a part, or a page opened over
    // it; deeper slides in from the right, back out to it (Slide).
    val now = if (!wide && !opened) Shown(1, null, null) else Shown(2 + stack.size, stack.lastOrNull(), at)
    val page = @Composable { m: Modifier ->
        Slide(now, m) { s ->
            val part = parts.firstOrNull { it.key == s.part }
            when {
                s.depth == 1 -> partsList(Modifier.fillMaxSize())
                s.top != null -> ColumnPage(s.top.keys, s.top.title, back = { menu.pop(tab) })
                part != null -> PartPage(tab, part, back = if (wide) null else ({ menu.opened[tab] = false }))
            }
        }
    }
    if (wide) {
        Row(Modifier.fillMaxSize()) {
            partsList(Modifier.width(340.dp).fillMaxHeight())
            VerticalDivider()
            page(Modifier.weight(1f).fillMaxHeight())
        }
    } else {
        page(Modifier.fillMaxSize())
    }
}

/** A tab's page as it is shown: how deep (the parts 1, a part 2, the pages
 *  opened over it on), the top one of those, the part. */
private data class Shown(val depth: Int, val top: MenuPath?, val part: String?)

/** Pages one over another: a deeper one slides in from the right over the one
 *  before, back slides it out to the right; another part, none (desk/model.Slide's). */
@Composable
private fun Slide(now: Shown, modifier: Modifier, content: @Composable (Shown) -> Unit) {
    AnimatedContent(now, modifier, transitionSpec = {
        val d = targetState.depth.compareTo(initialState.depth)
        when {
            d > 0 -> slideInHorizontally(tween(slideMs)) { it } togetherWith
                slideOutHorizontally(tween(slideMs)) { -it / 3 }
            d < 0 -> (slideInHorizontally(tween(slideMs)) { -it / 3 } togetherWith
                slideOutHorizontally(tween(slideMs)) { it }).apply { targetContentZIndex = -1f }
            else -> EnterTransition.None togetherWith ExitTransition.None
        }
    }, contentKey = { Triple(it.depth, it.top?.keys, it.part) }, label = "page") { s ->
        Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) { content(s) }
    }
}

/** How long a page slides, as the iPhone's. */
private const val slideMs = 300

/** A tab's parts: rows of a list, the one chosen (side by side) lit. */
@Composable
private fun Parts(item: MenuItem, parts: List<MenuItem>, plus: MenuItem?, at: String?, modifier: Modifier, choose: (MenuItem) -> Unit) {
    Box(modifier) { SayTheme(dark = true) { // the list of parts dark, whatever the system's (its Surface fills what it is given: the width set out here)
        Box(Modifier.fillMaxSize()) {
            Backdrop() // our waves behind the parts
            Column(Modifier.fillMaxSize()) {
                Bar(item.short ?: item.text ?: "", leading = {
                    if (plus != null && SayMenu.path(item.key).isEmpty()) {
                        IconButton({
                            SayMenu.setPath(item.key, listOf(MenuPath(listOf(item.key, plus.key), plus.text ?: "")))
                            SayMenu.opened[item.key] = true
                        }) { Icon(Icons.Filled.Add, plus.text) }
                    }
                })
                Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    parts.forEach { p -> PartButton(p, p.key == at) { choose(p) } }
                }
            }
        }
    } }
}

/** A part's row: the person's picture or the part's icon, its name, at the
 *  right whether they are there. */
@Composable
private fun PartButton(part: MenuItem, on: Boolean, click: () -> Unit) {
    Surface(onClick = click, shape = RoundedCornerShape(8.dp),
        color = if (on) MaterialTheme.colorScheme.primary else Color.Transparent, // a plate under the one chosen alone
        contentColor = if (on) Color.White else MaterialTheme.colorScheme.onSurface) {
        Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(start = 5.dp, end = 12.dp),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            val a = part.avatar
            if (a != null) {
                AvatarView(a, side = 40.dp, shape = RoundedCornerShape(8.dp))
            } else {
                Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) { Icon(partIcon(part.key), null) }
            }
            Text(part.name ?: part.text ?: part.field?.placeholder ?: part.key, Modifier.weight(1f), maxLines = 1,
                overflow = TextOverflow.Ellipsis)
            if (part.hasDot) Dot(part)
        }
    }
}

/** The icon of a part that is not a person, by its key. */
private fun partIcon(key: String): ImageVector = when (key) {
    "dial" -> Icons.Outlined.Phone
    "invite" -> Icons.Outlined.Email
    "me" -> Icons.Outlined.AccountCircle
    "pending" -> Icons.Outlined.PersonAdd
    "contacts" -> Icons.Outlined.People
    "device" -> Icons.Outlined.Laptop
    "interface" -> Icons.Outlined.Palette
    "look" -> Icons.Outlined.Face
    "voices" -> Icons.Outlined.Mic
    "diag" -> Icons.Outlined.MonitorHeart
    else -> Icons.Outlined.Folder
}

/** A part at the right: a field its Call tab, a section in place its blocks,
 *  one opening a column that column, else its row alone. */
@Composable
private fun PartPage(tab: String, it: MenuItem, back: (() -> Unit)?) {
    val title = it.name ?: it.text ?: it.field?.placeholder ?: ""
    when {
        it.field != null -> Page(title, back) { DialTab(it.field) }
        it.opens && it.inline != "section" -> ColumnPage(listOf(tab, it.key), title, back)
        it.inline == "section" -> Page(title, back) { ColumnList { SectionBlocks(listOf(tab), it, titled = false) } }
        else -> Page(title, back) { ColumnList { Block { MenuRow(listOf(tab, it.key), it) } } }
    }
}

/** A page: its title, back (nil: none), the actions at the right. */
@Composable
fun Page(title: String, back: (() -> Unit)?, actions: @Composable RowScope.() -> Unit = {}, content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize()) {
        ThreadBackdrop()
        Column(Modifier.fillMaxSize()) {
            Bar(title, leading = { if (back != null) IconButton(back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, null) } }, actions = actions)
            Box(Modifier.weight(1f).fillMaxWidth()) { content() }
        }
    }
}

/** A page's bar over its backdrop: its small title in the middle, its
 *  buttons at the left and the right (the iPhone's inline title). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Bar(title: String, leading: @Composable () -> Unit = {}, actions: @Composable RowScope.() -> Unit = {}) {
    CenterAlignedTopAppBar(title = {
        Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
    }, navigationIcon = leading, actions = actions,
        colors = TopAppBarDefaults.centerAlignedTopAppBarColors(containerColor = Color.Transparent, scrolledContainerColor = Color.Transparent,
            navigationIconContentColor = MaterialTheme.colorScheme.primary, actionIconContentColor = MaterialTheme.colorScheme.primary))
}

// ----- A column -----

/** A column of the menu as a page: its items in blocks; +, ✎, share, copy,
 *  🗑 and x the bar's (back is its arrow). */
@Composable
fun ColumnPage(keys: List<String>, title: String, back: (() -> Unit)?) {
    val menu = SayMenu
    @Suppress("UNUSED_EXPRESSION") menu.version
    val context = LocalContext.current
    val all = menu.shown(keys)
    val plus = all.firstOrNull { it.act == "add" }
    val closes = (menu.path(keys[0]).size > 1) && all.any { it.close }
    val trash = all.firstOrNull { it.act == "delete" }
    val share = all.firstOrNull { it.act == "share" } // our card given away (rows that share stay rows)
    val copy = all.firstOrNull { it.act == "copy" }
    val card = all.any { it.field?.card == true }
    var editing by remember(keys) { mutableStateOf(false) } // a person's card: its fields typed in
    var deleting by remember { mutableStateOf(false) }
    val items = all.filter {
        !it.back && !it.close && it.key != plus?.key && it.key != trash?.key && it.key != copy?.key && it.key != share?.key &&
            (!card || it.view != (if (editing) "read" else "edit"))
    }
    Page(title, back, actions = {
        if (plus != null) IconButton({ add(keys, plus) }) { Icon(Icons.Filled.Add, plus.text) }
        if (card) IconButton({ editing = !editing }) { Icon(if (editing) Icons.Filled.Check else Icons.Outlined.Edit, null) }
        if (share != null) IconButton({
            val path = try { Menus.menuShare(SayMenu.json(keys + share.key)) } catch (_: Exception) { "" }
            if (path.isNotEmpty()) shareFile(context, path)
        }) { Icon(Icons.Outlined.Share, share.text) }
        if (copy != null) IconButton({ menu.perform(keys + copy.key, copy) }) {
            Icon(if (menu.flashes[copy.key] == null) Icons.Outlined.ContentCopy else Icons.Filled.Check, copy.text)
        }
        if (trash != null) IconButton({ deleting = true }) { Icon(Icons.Outlined.Delete, trash.text, tint = MaterialTheme.colorScheme.error) }
        if (closes) IconButton({ menu.setPath(keys[0], emptyList()) }) { Icon(Icons.Filled.Close, null) }
    }) {
        CompositionLocalProvider(LocalCardEdited provides editing) {
            ColumnList {
                if (wants(keys) { it.camera }) Bare { OwnVideo(whole = wants(keys) { it.whole }) }
                for (block in ordered(blocks(items.filter { !it.bottom }))) BlockOf(keys, block)
                val bottom = items.filter { it.bottom }
                if (bottom.isNotEmpty()) Block { bottom.forEach { MenuRow(keys + it.key, it) } }
            }
        }
    }
    if (deleting && trash != null) Confirm(trash.confirm ?: trash.text ?: "", { deleting = false }) { menu.perform(keys + trash.key, trash) }
}

/** A block of a column, as the phone shows it. */
@Composable
private fun BlockOf(keys: List<String>, block: List<MenuItem>) {
    val calls = block.filter { it.icon == "phone" || it.icon == "video" }
    when {
        calls.isNotEmpty() -> { // a call's ways: round buttons in a row; ghost mode's switch beside them
            val switches = block.filter { it.icon == null && it.state != null }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                calls.forEach { c -> RoundCall(c.icon ?: "phone", c.off, c.text ?: "") { SayMenu.perform(keys + c.key, c) } }
                switches.forEach { s -> RoundGhost(s.state == "on", s.off, s.text ?: "") { SayMenu.perform(keys + s.key, s) } }
            }
            val rest = block.filter { it !in calls && it !in switches }
            if (rest.isNotEmpty()) Block { rest.forEach { MenuRow(keys + it.key, it) } }
        }
        ChooseOpen.fits(block) -> Block { Behind { ChooseOpen(keys, parentName(keys) ?: "", block) } }
        block.size == 1 && block[0].inline == "section" -> SectionBlocks(keys, block[0])
        block.size == 1 && block[0].picture -> Bare { MenuRow(keys + block[0].key, block[0]) }
        else -> Block { block.forEach { MenuRow(keys + it.key, it) } }
    }
}

/** The items cut into blocks where one begins apart. */
private fun blocks(items: List<MenuItem>): List<List<MenuItem>> {
    val out = mutableListOf<MutableList<MenuItem>>()
    for (it in items) {
        val last = out.lastOrNull()?.lastOrNull()
        if (out.isEmpty() || it.apart || it.picture || last?.picture == true || it.inline == "section" || last?.inline == "section") {
            out += mutableListOf(it)
        } else {
            out.last() += it
        }
    }
    return out
}

/** A card's call buttons right under the person's picture, before the names. */
private fun ordered(bs: List<List<MenuItem>>): List<List<MenuItem>> {
    if (bs.firstOrNull()?.firstOrNull()?.picture != true) return bs
    val i = bs.indexOfFirst { b -> b.any { it.icon == "phone" || it.icon == "video" } }
    if (i <= 1) return bs
    return bs.toMutableList().apply { add(1, removeAt(i)) }
}

/** + : its column opened (a new one's form), or done. */
private fun add(keys: List<String>, item: MenuItem) {
    if (item.opens && !item.leaf) SayMenu.push(keys[0], MenuPath(keys + item.key, ""))
    else SayMenu.perform(keys + item.key, item)
}

/** The name of the item a column opened from (Голос). */
private fun parentName(keys: List<String>): String? {
    val last = keys.lastOrNull() ?: return null
    val it = SayMenu.column(keys.dropLast(1)).firstOrNull { it.key == last }
    return it?.name ?: it?.text
}

/** A column on the way was opened from such an item (camera, whole). */
private fun wants(keys: List<String>, such: (MenuItem) -> Boolean): Boolean =
    keys.indices.any { i -> SayMenu.column(keys.subList(0, i)).firstOrNull { it.key == keys[i] }?.let(such) == true }

private val LocalCardEdited = compositionLocalOf { false }

// ----- Blocks -----

/** A column's blocks, scrolled, no wider than a column reads well. */
@Composable
fun ColumnList(rows: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = 720.dp).fillMaxWidth().padding(20.dp).imePadding(),
            verticalArrangement = Arrangement.spacedBy(16.dp), content = rows)
    }
}

/** Rows of a column together, a card behind them, a line between them. */
@Composable
fun Block(rows: @Composable ColumnScope.() -> Unit) {
    Surface(shape = RoundedCornerShape(10.dp), color = Greys.row) {
        Column(Modifier.fillMaxWidth(), content = rows)
    }
}

/** A block under its name. */
@Composable
private fun HeadedBlock(title: String, rows: @Composable ColumnScope.() -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        if (title.isNotEmpty()) Text(title, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(start = 4.dp))
        Block(rows)
    }
}

/** A block with nothing behind it (a picture, round buttons). */
@Composable
private fun Bare(rows: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally, content = rows)
}

/** A row in its block: red as it blinks, a line over it (the first one's
 *  just outside the block, cut off). */
@Composable
private fun Behind(blinks: Boolean = false, content: @Composable RowScope.() -> Unit) {
    val line = Greys.line
    Row(Modifier.fillMaxWidth().heightIn(min = 40.dp)
        .background(if (blinks) Color.Red.copy(alpha = 0.3f) else Color.Transparent)
        .drawBehind {
            val inset = 12.dp.toPx()
            drawLine(line, androidx.compose.ui.geometry.Offset(inset, -1f), androidx.compose.ui.geometry.Offset(size.width - inset, -1f), 1f)
        }
        .padding(horizontal = 12.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp), content = content)
}

// ----- Rows -----

/** An item of a column. */
@Composable
fun MenuRow(keys: List<String>, item: MenuItem) {
    val menu = SayMenu
    val context = LocalContext.current
    var asking by remember { mutableStateOf(false) }
    val enabled = !item.off
    val f = item.field
    val open = { menu.push(keys[0], MenuPath(keys, item.text ?: "")) }
    val alpha = if (enabled) 1f else 0.38f
    Box(Modifier.fillMaxWidth()) {
        CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides LocalContentColor.current.copy(alpha = alpha)) {
            when {
                item.picture && item.avatar != null -> Box(Modifier.fillMaxWidth().clickable(onClick = open), contentAlignment = Alignment.Center) {
                    PictureView(item.avatar)
                }
                f?.choose != null -> ChooseRow(keys, f)
                f != null && f.max > 0 -> SlideRow(keys, f)
                f != null -> MenuField(keys, f, button = !f.submit && f.value.isNotEmpty())
                item.inline == "choice" -> Behind { ChoiceRow(keys, item) }
                item.inline == "scale" -> ScaleRow(keys, item)
                item.inline == "menu" -> Behind(menu.blinking == item.key) { Label(item); ActsButton(keys, item) }
                item.state != null && item.icon == null -> Behind(menu.blinking == item.key) {
                    Text(menu.flashes[item.key] ?: item.text ?: "", Modifier.weight(1f))
                    Switch(item.state == "on", { menu.perform(keys, item) }, enabled = enabled)
                }
                item.icon == "copy" && item.does -> Behind { // its text, and the button sharing it (the core gives it), else copying it
                    Text(item.text ?: "", Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (item.share) RowIcon(Icons.Outlined.Share) {
                        val link = try { Menus.menuShare(SayMenu.json(keys)) } catch (_: Exception) { "" }
                        if (link.isNotEmpty()) shareFile(context, link)
                    } else RowIcon(if (menu.flashes[item.key] == null) Icons.Outlined.ContentCopy else Icons.Filled.Check) { menu.perform(keys, item) }
                }
                item.opens && !item.leaf && item.avatar == null -> Behind(menu.blinking == item.key) {
                    // a setting opening its column (a voice): its name (ticked: the one chosen; a tap does it), the button opening it
                    Row(Modifier.weight(1f).clickable(enabled = item.does && enabled) { menu.perform(keys, item) },
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        if (item.hasDot) Dot(item)
                        Text(menu.flashes[item.key] ?: item.text ?: "", Modifier.weight(1f))
                        if (item.tick) Icon(Icons.Filled.Check, null, tint = MaterialTheme.colorScheme.primary)
                    }
                    RowIcon(Icons.Filled.MoreHoriz, open)
                }
                item.opens && !item.leaf -> Box(Modifier.clickable(enabled = enabled, onClick = open)) { Behind(menu.blinking == item.key) { Label(item) } }
                item.opens -> Box(Modifier.clickable(enabled = enabled) { menu.enter(keys) }) { Behind(menu.blinking == item.key) { Label(item) } }
                item.does -> Box(Modifier.clickable(enabled = enabled) {
                    if (item.danger) asking = true else menu.perform(keys, item)
                    if (item.hovers) menu.hover(keys) // no pointer here: the tap is the hover (a sample heard)
                }) { Behind(menu.blinking == item.key) { Label(item) } }
                else -> Behind(menu.blinking == item.key) { Label(item) }
            }
        }
    }
    if (asking) Confirm(item.confirm ?: item.text ?: "", { asking = false }) { menu.perform(keys, item) }
}

/** A row's words: the dot, the text (red: it deletes), the picture, ✓. */
@Composable
private fun RowScope.Label(item: MenuItem) {
    if (item.hasDot) Dot(item)
    Text(SayMenu.flashes[item.key] ?: item.text ?: "", Modifier.weight(1f),
        color = if (item.danger) MaterialTheme.colorScheme.error else LocalContentColor.current)
    item.avatar?.let { AvatarView(it, side = 40.dp, shape = null) }
    if (item.icon == "copy") Icon(Icons.Outlined.ContentCopy, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
    if (item.tick || item.state == "on" || item.act == "save") Icon(Icons.Filled.Check, null, tint = MaterialTheme.colorScheme.primary)
}

/** Online green, not there red, being asked or this device grey. */
@Composable
private fun Dot(item: MenuItem) {
    val c = when {
        item.online -> Color(0xFF34C759)
        item.offline -> MaterialTheme.colorScheme.error
        else -> MaterialTheme.colorScheme.outline
    }
    Box(Modifier.size(9.dp).clip(CircleShape).background(c))
}

/** A row's button at its right (edit, copy, open its column). */
@Composable
private fun RowIcon(icon: ImageVector, click: () -> Unit) {
    FilledTonalIconButton(click, Modifier.size(40.dp)) { Icon(icon, null, Modifier.size(20.dp)) }
}

/** Asked once more: what deletes. */
@Composable
private fun Confirm(text: String, dismiss: () -> Unit, yes: () -> Unit) {
    AlertDialog(onDismissRequest = dismiss, confirmButton = {
        TextButton({ dismiss(); yes() }) { Text(text, color = MaterialTheme.colorScheme.error) }
    }, dismissButton = { TextButton(dismiss) { Text(android.R.string.cancel.let { LocalContext.current.getString(it) }) } })
}

/** What an item does (Item.inline "menu"), in a menu at its row's …. */
@Composable
private fun ActsButton(keys: List<String>, item: MenuItem) {
    var open by remember { mutableStateOf(false) }
    var asking by remember { mutableStateOf<MenuItem?>(null) }
    Box {
        RowIcon(Icons.Filled.MoreHoriz) { open = true }
        DropdownMenu(open, { open = false }) {
            (item.items).forEach { a ->
                DropdownMenuItem(text = { Text(a.text ?: "", color = if (a.danger) MaterialTheme.colorScheme.error else Color.Unspecified) },
                    enabled = !a.off, onClick = {
                        open = false
                        if (a.danger) asking = a else SayMenu.perform(keys + a.key, a)
                    })
            }
        }
    }
    asking?.let { a -> Confirm(a.confirm ?: a.text ?: "", { asking = null }) { SayMenu.perform(keys + a.key, a) } }
}

/** One of a column's choices, chosen in its item's place: a menu under its name. */
@Composable
private fun RowScope.ChoiceRow(keys: List<String>, item: MenuItem) {
    Choices(keys, item.name ?: item.text ?: "", item.items)
    item.more.forEach { m -> // what its column does besides (Записать)
        FilledTonalButton({ SayMenu.perform(keys + m.key, m) }) { Text(SayMenu.flashes[m.key] ?: m.text ?: "") }
    }
}

/** Choices at keys: their name, the one ticked in a menu at the right. */
@Composable
private fun RowScope.Choices(keys: List<String>, title: String, choices: List<MenuItem>) {
    var open by remember { mutableStateOf(false) }
    Text(title, Modifier.weight(1f))
    Box {
        val chosen = choices.firstOrNull { it.tick }
        TextButton({ open = true }) {
            Text(chosen?.let { SayMenu.flashes[it.key] ?: it.text } ?: "")
            Icon(Icons.Filled.ArrowDropDown, null)
        }
        DropdownMenu(open, { open = false }) {
            choices.forEach { c ->
                DropdownMenuItem(text = { Text(SayMenu.flashes[c.key] ?: c.text ?: "") }, enabled = !c.off,
                    trailingIcon = { if (c.tick) Icon(Icons.Filled.Check, null) }, onClick = {
                        open = false
                        if (!c.tick) {
                            if (c.hovers) SayMenu.hover(keys + c.key)
                            SayMenu.perform(keys + c.key, c)
                        }
                    })
            }
        }
    }
}

/** Items each chosen and opened (the voices): the menu of them under the
 *  title, the button opening the one chosen. */
@Composable
private fun RowScope.ChooseOpen(keys: List<String>, title: String, items: List<MenuItem>) {
    Choices(keys, title, items)
    items.firstOrNull { it.tick }?.let { c ->
        RowIcon(Icons.Outlined.Edit) { SayMenu.push(keys[0], MenuPath(keys + c.key, c.text ?: "")) }
    }
}

private object ChooseOpen {
    /** Such a block: every item chosen and opened, nothing else, one chosen. */
    fun fits(block: List<MenuItem>) = block.size > 1 && block.count { it.tick } == 1 && block.all {
        it.opens && it.does && !it.leaf && it.field == null && it.avatar == null && !it.hasDot
    }
}

/** A knob's values in order (Item.inline "scale"): its name, the value, a slider. */
@Composable
private fun ScaleRow(keys: List<String>, item: MenuItem) {
    val values = item.items
    var at by remember(item.key) { mutableFloatStateOf(values.indexOfFirst { it.tick }.coerceAtLeast(0).toFloat()) }
    var sent by remember(item.key) { mutableIntStateOf(at.toInt()) }
    Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row {
            Text(item.name ?: item.text ?: "", Modifier.weight(1f))
            Text(values.getOrNull(at.toInt())?.text ?: "", color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Slider(at, { v ->
            at = v
            val i = v.toInt()
            if (i != sent && i in values.indices) {
                sent = i
                SayMenu.hover(keys + values[i].key) // heard as it is
                SayMenu.perform(keys + values[i].key, values[i])
            }
        }, valueRange = 0f..(values.size - 1).coerceAtLeast(1).toFloat(), steps = (values.size - 2).coerceAtLeast(0))
    }
}

/** A slider: its name, the number, a slider; each step given to the core. */
@Composable
private fun SlideRow(keys: List<String>, f: MenuItem.Field) {
    var value by remember(keys) { mutableFloatStateOf(f.value.toFloatOrNull() ?: 0f) }
    var sent by remember(keys) { mutableStateOf(f.value) }
    val step = f.step.coerceAtLeast(1)
    Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row {
            Text(f.placeholder ?: "", Modifier.weight(1f))
            Text("${value.toInt()}${f.suffix ?: ""}", color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Slider(value, { v ->
            value = (Math.round(v / step) * step).toFloat()
            val t = value.toInt().toString()
            if (t != sent) {
                sent = t
                SayMenu.set(keys, t)
            }
        }, valueRange = 0f..f.max.toFloat())
    }
}

/** A switch's own block of a section in place, and its choices. */
private class InSection(val id: String, val title: String, val name: String, val parts: List<Part>) {
    class Part(val id: String, val keys: List<String>, val item: MenuItem?, val choices: List<MenuItem>)
}

/** The sections an item in place makes (Item.inline "section"), as Menu.swift's sections. */
private fun sections(item: MenuItem, under: List<String>): List<InSection> {
    val here = under + item.key
    val name = item.name ?: item.text ?: ""
    val own = mutableListOf<InSection>()
    var parts = mutableListOf<InSection.Part>()
    val after = mutableListOf<InSection>()
    var run = mutableListOf<MenuItem>()
    fun flush() {
        if (run.size > 1 && run.count { it.tick } == 1) parts += InSection.Part("c:" + run[0].key, here, null, run)
        else parts += run.map { InSection.Part(it.key, here, it, emptyList()) }
        run = mutableListOf()
    }
    fun block() {
        flush()
        if (parts.isEmpty()) return
        val switches = parts.all { it.item?.state != null }
        own += InSection(if (own.isEmpty()) item.key else item.key + ":" + (parts[0].item?.key ?: parts[0].id),
            if (own.isEmpty() && !switches) name else "", name, parts)
        parts = mutableListOf()
    }
    for (it in item.items) {
        if (it.apart) block()
        when (it.inline) {
            "choice" -> { flush(); parts += InSection.Part(it.key, here, it, emptyList()) }
            "section" -> { flush(); after += sections(it, here) }
            else -> if (it.does && !it.opens && it.field == null && it.state == null && it.act == null && !it.danger) run += it
            else { flush(); parts += InSection.Part(it.key, here, it, emptyList()) }
        }
    }
    block()
    return own + after
}

/** The blocks an item in place makes, each under its heading; titled
 *  false: the first without it (the page names it). */
@Composable
private fun SectionBlocks(keys: List<String>, item: MenuItem, titled: Boolean = true) {
    for (s in sections(item, keys)) {
        HeadedBlock(if (titled || s.id != item.key) s.title else "") {
            s.parts.forEach { p ->
                if (p.item != null) MenuRow(p.keys + p.item.key, p.item)
                else Behind { Choices(p.keys, s.name, p.choices) }
            }
        }
        if (s.id == item.key && item.enters) LaunchedEffect(Unit) { SayMenu.enter(keys + item.key) } // checked as it is shown
    }
}

/** A field: its value edited; Done gives it to the core. */
@Composable
private fun MenuField(keys: List<String>, f: MenuItem.Field, button: Boolean) {
    val cardEdited = LocalCardEdited.current
    var editing by remember(keys) { mutableStateOf(false) }
    when {
        f.card -> if (cardEdited) Input(keys, f) { editing = false } else Line(f)
        button && !editing -> Behind { LineText(f, Modifier.weight(1f)); RowIcon(Icons.Outlined.Edit) { editing = true } }
        else -> Input(keys, f, focus = button) { editing = false }
    }
}

/** A field's words (its placeholder while empty), a row of its own. */
@Composable
private fun Line(f: MenuItem.Field) {
    Behind { LineText(f, Modifier.weight(1f)) }
}

@Composable
private fun LineText(f: MenuItem.Field, modifier: Modifier) {
    Text(f.value.ifEmpty { f.placeholder ?: "" }, modifier,
        color = if (f.value.isEmpty()) MaterialTheme.colorScheme.onSurfaceVariant else LocalContentColor.current)
}

@Composable
private fun Input(keys: List<String>, f: MenuItem.Field, focus: Boolean = false, done: () -> Unit) {
    var text by remember(keys) { mutableStateOf(f.value) }
    var focused by remember { mutableStateOf(false) }
    val request = remember { FocusRequester() }
    fun keep() { if (!f.submit && text != f.value) SayMenu.set(keys, text) }
    Behind {
        PlainInput(text, { t ->
            text = t
            if (!f.submit && t != f.value) {
                if (f.live && t.isNotEmpty()) SayMenu.set(keys, t) else SayMenu.typing(keys, t)
            }
        }, f.placeholder ?: "", Modifier.weight(1f).focusRequester(request).onFocusChanged {
            if (focused && !it.isFocused) { keep(); done() }
            focused = it.isFocused
        }, KeyboardOptions(autoCorrectEnabled = false, imeAction = if (f.submit) ImeAction.Go else ImeAction.Done),
            KeyboardActions(onAny = {
                SayMenu.set(keys, text)
                if (f.submit) text = ""
                done()
            }))
    }
    if (focus) LaunchedEffect(Unit) { request.requestFocus() }
    DisposableEffect(keys) { onDispose { if (!f.submit && text != f.value) SayMenu.set(keys, text) } }
}

/** The system's plain text field in a row, as a line of words: the row's
 *  own height and padding, its placeholder grey while empty, the cursor
 *  blue (the iPhone's plainInput). */
@Composable
private fun PlainInput(text: String, change: (String) -> Unit, placeholder: String, modifier: Modifier,
                       keyboard: KeyboardOptions, actions: KeyboardActions) {
    val ink = LocalContentColor.current
    BasicTextField(text, change, modifier, singleLine = true, keyboardOptions = keyboard, keyboardActions = actions,
        textStyle = LocalTextStyle.current.copy(color = ink), cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
        decorationBox = { inner ->
            Box {
                if (text.isEmpty()) Text(placeholder, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                inner()
            }
        })
}

/** A file chosen for an item (a person's picture): a tap asks for a
 *  picture, which goes to the core as a JPEG of its own. */
@Composable
private fun ChooseRow(keys: List<String>, f: MenuItem.Field) {
    val context = LocalContext.current
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) Attachment.jpeg(context, uri)?.let { SayMenu.set(keys, it) }
    }
    if (f.choose == "folder") { // a folder's path: the system's folders are not paths here
        Behind {
            Icon(Icons.Outlined.Folder, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(f.placeholder ?: "", Modifier.weight(1f), maxLines = 1, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        return
    }
    Box(Modifier.clickable { pick.launch(androidx.activity.result.PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }) {
        Behind { Text(f.placeholder ?: "", Modifier.weight(1f)) }
    }
}

/** The tab of an address to call: the field, under it a voice call, a video
 *  call and ghost mode's switch; not an address, the field blinks. */
@Composable
fun DialTab(f: MenuItem.Field) {
    var text by remember { mutableStateOf(SayMenu.dialed.ifEmpty { f.value }) }
    var bad by remember { mutableStateOf(false) }
    var ghost by remember { mutableStateOf(false) }
    LaunchedEffect(SayMenu.dialed) { if (SayMenu.dialed.isNotEmpty()) { text = SayMenu.dialed; SayMenu.dialed = "" } }
    LaunchedEffect(bad) { if (bad) { kotlinx.coroutines.delay(600); bad = false } }
    fun call(way: Long) {
        try { Api.callAddress(text.trim(), way, ghost) } catch (_: Exception) { bad = true }
    }
    ColumnList {
        Block {
            Box(Modifier.background(if (bad) MaterialTheme.colorScheme.error.copy(alpha = 0.3f) else Color.Transparent)) {
                Behind {
                    PlainInput(text, { text = it }, f.placeholder ?: "", Modifier.weight(1f),
                        KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Uri, imeAction = ImeAction.Go),
                        KeyboardActions(onGo = { call(Api.WayVideo) }))
                }
            }
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
            RoundCall("phone", text.isEmpty(), "") { call(Api.WayVoice) }
            RoundCall("video", text.isEmpty(), "") { call(Api.WayVideo) }
            RoundGhost(ghost, false, Menus.ghostMode()) { ghost = !ghost }
        }
    }
}

/** A round call button: a handset (a voice call) or a camera (a video call). */
@Composable
fun RoundCall(icon: String, off: Boolean, label: String, click: () -> Unit) {
    FilledTonalIconButton(click, Modifier.size(56.dp), enabled = !off) {
        Icon(if (icon == "video") Icons.Filled.Videocam else Icons.Filled.Call, label)
    }
}

/** Ghost mode's switch as a round button beside the calls, lit while on. */
@Composable
fun RoundGhost(on: Boolean, off: Boolean, label: String, click: () -> Unit) {
    FilledIconToggleButton(on, { click() }, Modifier.size(56.dp), enabled = !off) { Icon(Icons.Filled.Shield, label) }
}

// ----- The system's parts -----

/** A file given away by the system's share sheet (our card), or a link
 *  as text (an invitation, a say: link). */
fun shareFile(context: Context, path: String) {
    if (!path.startsWith("/")) { // a link (an invitation, a say: link): as text
        val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, path)
        context.startActivity(Intent.createChooser(send, null).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        return
    }
    val uri = FileProvider.getUriForFile(context, "ru.at.say.files", File(path))
    val send = Intent(Intent.ACTION_SEND).setType(context.contentResolver.getType(uri) ?: "text/vcard")
        .putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    context.startActivity(Intent.createChooser(send, null).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
}

/** Files chosen, made the core's: a picture as a JPEG of its own; any
 *  file copied where the core reads it while it goes (the app's cache, a
 *  folder of its own each, its name kept). */
object Attachment {
    fun copy(context: Context, uri: Uri): String? = try {
        var name = "file"
        context.contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) name = it.getString(0) ?: name
        }
        val dir = context.cacheDir.resolve("send").resolve(java.util.UUID.randomUUID().toString()).apply { mkdirs() }
        val file = dir.resolve(File(name).name)
        context.contentResolver.openInputStream(uri)!!.use { i -> file.outputStream().use { o -> i.copyTo(o) } }
        file.path
    } catch (_: Exception) {
        null
    }

    fun jpeg(context: Context, uri: Uri): String? = try {
        val b = context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it) } ?: null
        b?.let {
            val f = File(context.cacheDir, "picture-${System.currentTimeMillis()}.jpg")
            f.outputStream().use { o -> it.compress(Bitmap.CompressFormat.JPEG, 90, o) }
            f.path
        }
    } catch (_: Exception) {
        null
    }
}

