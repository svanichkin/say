// Say's menu in the system's look on Android (Material 3): what Say's model
// decides (say/desk/pageview: the tabs, the parts of the tab chosen, the
// pages, each line the control it is; desk/model's Way, Page and Rows, as
// Windows' and Linux' looks have them) drawn with the system's own
// elements. Nothing of where things go is decided here: the screen is
// asked again whenever the model says it changed (Pageview.screen), and
// what is done to it goes back to it (Pageview.press, .tab, .back…). A
// switch is the system's switch; the one chosen of its kind has a
// checkmark; the diagnostics' lines have a dot, green or red; an item
// that deletes is red and asks first; a field is a text field.
package ru.at.say

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Handler
import android.os.Looper
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.Image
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.*
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import ru.at.say.core.api.Api
import ru.at.say.core.callview.Callview
import ru.at.say.core.menus.Clipboard
import ru.at.say.core.menus.Menus
import ru.at.say.core.menuview.Menuview
import ru.at.say.core.pageview.Pageview
import java.io.File
import ru.at.say.core.pageview.Events as PageEvents

/** An item as the core gives it (menus.Item). */
class MenuItem(o: JSONObject) {
    class Field(o: JSONObject) {
        val value = o.optString("value")
        val placeholder = o.str("placeholder")
        val suffix = o.str("suffix")
        val submit = o.optBoolean("submit")
        val live = o.optBoolean("live") // set as typed (an emptied one as it is left)
        val typed = o.optBoolean("typed") // set as typed, an emptied one too
        val choose = o.str("choose")    // the value a file's path of a kind ("image", "folder"), chosen, not typed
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
    val tick = o.optBoolean("tick")
    val online = o.optBoolean("online")
    val offline = o.optBoolean("offline")
    val asking = o.optBoolean("asking") // not known yet: grey
    val icon = o.str("icon")            // "phone", "video", "ghost", "copy"
    val state = o.str("state")          // a switch: "on" or "off"
    val act = o.str("act")              // "add", "delete", "share", "copy", "edit", "done"; or "save"
    val opens = o.optBoolean("opens")
    val does = o.optBoolean("does")
    val about = o.optBoolean("about") // what it does is what it is for; what it opens tells about it: its button reads i
    val flash = o.str("flash")
    val share = o.optBoolean("share")
    val danger = o.optBoolean("danger")
    val confirm = o.str("confirm")
    val off = o.optBoolean("off")
    val busy = o.optBoolean("busy") // pressed, what it gives being made: a spinner on its button, no press
    val field = o.optJSONObject("field")?.let { Field(it) }
    val name = o.str("name")

    /** The diagnostics' dot: there, not, being asked. */
    val hasDot get() = online || offline || asking

    companion object {
        fun list(a: JSONArray?): List<MenuItem> =
            if (a == null) emptyList() else (0 until a.length()).map { MenuItem(a.getJSONObject(it)) }
    }
}

fun JSONObject.str(name: String): String? = if (has(name) && !isNull(name)) optString(name) else null

/** The screen as Say's model gives it (Pageview.screen). */
class MenuScreenData(o: JSONObject) {
    class Tab(o: JSONObject) {
        val key = o.optString("key")
        val title = o.optString("title")
        val icon = o.optString("icon")
    }

    class Part(o: JSONObject) {
        val key = o.optString("key")
        val name = o.optString("name")
        val icon = o.optString("icon")
        val avatar = o.optJSONObject("avatar")?.let { MenuItem.Avatar(it) }
        val item = MenuItem(o.optJSONObject("item") ?: JSONObject())
    }

    class Line(val at: Int, o: JSONObject) {
        val kind = o.optString("kind")
        val text = o.optString("text")
        val item = MenuItem(o.optJSONObject("item") ?: JSONObject())
        val choices = MenuItem.list(o.optJSONArray("choices"))
        val ticked = o.optInt("ticked")
        val more = MenuItem.list(o.optJSONArray("more"))
        val head = o.str("head")
        val foot = o.str("foot") // under the section it ends: what it is for
        val apart = o.optBoolean("apart")
        val further = o.optBoolean("further") // its … opens what it opens
        val blink = o.optBoolean("blink")
        val edit = o.optBoolean("edit")       // a choice whose one chosen opens a column of its own
        /** It stands on the page itself, no row behind it. */
        val bare get() = kind == "picture" || kind == "title" || kind == "words" || kind == "next"
        private val keys = o.optJSONArray("keys") ?: JSONArray()

        /** Its item's path (its column's keys and its own), as JSON. */
        val path: String get() = JSONArray(keys.toString()).put(item.key).toString()
    }

    class Page(o: JSONObject) {
        val place = o.optString("place")
        val title = o.optString("title")
        val kind = o.optString("kind") // lines, dial (an address to call: its placeholder, value), hello (the welcome)
        val placeholder = o.optJSONObject("field")?.str("placeholder") ?: ""
        val value = o.optJSONObject("field")?.str("value") ?: ""
        val lines = o.optJSONArray("lines").let { a -> if (a == null) emptyList() else (0 until a.length()).map { Line(it, a.getJSONObject(it)) } }
    }

    val tabs = o.optJSONArray("tabs").let { a -> if (a == null) emptyList() else (0 until a.length()).map { Tab(a.getJSONObject(it)) } }
    val tab = o.optString("tab")
    val alone = o.optBoolean("alone")
    val list = o.optBoolean("list")
    val parts = o.optJSONArray("parts").let { a -> if (a == null) emptyList() else (0 until a.length()).map { Part(a.getJSONObject(it)) } }
    val part = o.optString("part")
    val plus = o.optBoolean("plus")
    val pages = o.optJSONArray("pages").let { a -> if (a == null) emptyList() else (0 until a.length()).map { Page(a.getJSONObject(it)) } }
    /** The first start's steps: their pages in place of the tabs, until done. */
    val wall = o.optJSONArray("wall").let { a -> if (a == null) emptyList() else (0 until a.length()).map { Page(a.getJSONObject(it)) } }
    val camera = o.optBoolean("camera")
    val whole = o.optBoolean("whole")
}

/** The menu: what Say's model tells (any thread), and the clipboard. */
object SayMenu : PageEvents, Clipboard {
    private val main = Handler(Looper.getMainLooper())
    lateinit var app: Context

    var version by mutableIntStateOf(0) // the model changed: the screen asked again
    var dialing by mutableStateOf(false) // a call being dialled from the menu
    var choosing by mutableStateOf<String?>(null) // the system's chooser asked for, of a kind
    var question by mutableStateOf<String?>(null) // a question asked (a form not filled left)

    /** The native lists show Say's menu (again: Say's own look left). */
    fun listen() = Pageview.start(this)

    /** The native lists show it no more (Say's own look shown). */
    fun unlisten() = Pageview.stop()

    /** A say: link or a card's file opened in Say: the core goes where it is. */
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
        try { Menus.openURL(uri.toString()) } catch (_: Exception) { }
    }

    // What the model tells (any thread; drawn later, on the main one).

    override fun changed() = main.post { version++ }.let {}
    override fun show(on: Boolean) = main.post { dialing = !on }.let {}
    override fun share(what: String?) {
        if (!what.isNullOrEmpty()) main.post { shareFile(app, what) }
    }
    fun later(what: () -> Unit) { main.post(what) }
    override fun chooseFile(kind: String?) = main.post { choosing = kind ?: "image" }.let {}
    override fun ask(q: String?) = main.post { question = q ?: "" }.let {}
    override fun sound(name: String?) = Menuview.sound(name ?: "")

    // The clipboard.

    override fun copy(text: String?) = main.post { Copies(app).copy(text ?: "") }.let {}
    override fun copyFile(path: String?) {
        if (path != null) main.post { Copies(app).copyFile(path) }
    }
}

// ----- The tabs -----

/** The tabs (at the bottom; a wide screen's at the left), the tab chosen:
 *  its parts and pages. */
@Composable
fun MenuScreen() {
    @Suppress("UNUSED_EXPRESSION") SayMenu.version
    val width = LocalConfiguration.current.screenWidthDp
    val s = remember(SayMenu.version, width) { MenuScreenData(JSONObject(Pageview.screen(width.toLong()))) }
    if (s.wall.isNotEmpty()) { // the first start's steps: nothing else until they are done
        Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface)) { WallScreen(s) }
        Asked()
        return
    }
    val wide = !s.alone
    if (wide) {
        Row(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface)) {
            NavigationRail(Modifier.statusBarsPadding()) {
                Spacer(Modifier.weight(1f))
                s.tabs.forEach { t ->
                    NavigationRailItem(t.key == s.tab, { Pageview.tab(t.key) }, icon = { Icon(sign(t.icon), null) }, label = { Text(t.title) },
                        colors = NavigationRailItemDefaults.colors(selectedIconColor = MaterialTheme.colorScheme.primary,
                            selectedTextColor = MaterialTheme.colorScheme.primary, indicatorColor = Color.Transparent,
                            unselectedIconColor = Greys.secondary, unselectedTextColor = Greys.secondary))
                }
                Spacer(Modifier.weight(1f))
            }
            Box(Modifier.weight(1f)) { TabScreen(s) }
        }
    } else {
        Scaffold(bottomBar = {
            NavigationBar {
                s.tabs.forEach { t ->
                    NavigationBarItem(t.key == s.tab, { Pageview.tab(t.key) },
                        icon = { Icon(sign(t.icon), null) }, label = { Text(t.title, maxLines = 1) }, colors = tabColors())
                }
            }
        }, contentWindowInsets = WindowInsets(0)) { pad ->
            Box(Modifier.padding(pad)) { TabScreen(s) }
        }
    }
    Asked()
}

/** The width from which two columns stand side by side (a tablet's, a
 *  Chromebook's; desk/model.OneColumn's, in dp): the call's screen's too. */
const val WIDE = 600

/** A tab's colours, the iPhone's: the one chosen blue, the others grey. */
@Composable
private fun tabColors() = NavigationBarItemDefaults.colors(selectedIconColor = MaterialTheme.colorScheme.primary,
    selectedTextColor = MaterialTheme.colorScheme.primary, indicatorColor = Color.Transparent,
    unselectedIconColor = Greys.secondary, unselectedTextColor = Greys.secondary)

/** A sign by what it is (desk/model.Icon), Android's picture of it. */
private fun sign(name: String): ImageVector = when (name) {
    "people" -> Icons.Outlined.People
    "phone" -> Icons.Outlined.Phone
    "settings" -> Icons.Outlined.Settings
    "person" -> Icons.Outlined.AccountCircle
    "person-add" -> Icons.Outlined.PersonAdd
    "laptop" -> Icons.Outlined.Laptop
    "palette" -> Icons.Outlined.Palette
    "face" -> Icons.Outlined.Face
    "mic" -> Icons.Outlined.Mic
    "pulse" -> Icons.Outlined.MonitorHeart
    "mail" -> Icons.Outlined.Email
    "clock" -> Icons.Outlined.History
    else -> Icons.Outlined.Folder
}

/** What the model asked of the system: a file chosen, a question answered. */
@Composable
private fun Asked() {
    val context = LocalContext.current
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        Pageview.chosen(uri?.let { Attachment.jpeg(context, it) } ?: "")
    }
    // A contact in the system's window of them; a folder in its own; its
    // settings of Say, asked first (settings: the question shown).
    val contact = rememberLauncherForActivityResult(ActivityResultContracts.PickContact()) { uri ->
        kotlin.concurrent.thread { Pageview.chosen(uri?.let { PhoneBook.file(it) } ?: "") }
    }
    val folder = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri -> Pageview.chosen(uri?.toString() ?: "") }
    var settings by remember { mutableStateOf(false) }
    if (settings) AlertDialog(onDismissRequest = { settings = false }, text = { Text(Callview.settingsAsk()) },
        confirmButton = { TextButton({ settings = false; Cards.openSettings() }) { Text(Callview.settingsOpen()) } },
        dismissButton = { TextButton({ settings = false }) { Text(Callview.settingsCancel()) } })
    LaunchedEffect(SayMenu.choosing) {
        val kind = SayMenu.choosing ?: return@LaunchedEffect
        SayMenu.choosing = null
        when (kind) {
            "folder" -> folder.launch(null)
            "contact" -> { // the card's picture and the rest are given only with the access to the book
                if (PhoneBook.status() != 0L) contact.launch(null)
                else kotlin.concurrent.thread { PhoneBook.ask(); SayMenu.later { contact.launch(null) } }
            }
            "settings" -> { Pageview.chosen(""); settings = true }
            else -> pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
        }
    }
    SayMenu.question?.let { q ->
        val done = { yes: Boolean -> SayMenu.question = null; Pageview.answer(yes) }
        AlertDialog(onDismissRequest = { done(false) }, text = { Text(q) },
            confirmButton = { TextButton({ done(true) }) { Text(context.getString(android.R.string.ok)) } },
            dismissButton = { TextButton({ done(false) }) { Text(context.getString(android.R.string.cancel)) } })
    }
}

/** The first start's steps (menus.Walled): the page on top, those opened
 *  from the step's sliding in; back: the model's. */
@Composable
private fun WallScreen(s: MenuScreenData) {
    val page = s.wall.last()
    BackHandler(enabled = s.wall.size > 1) { Pageview.back() }
    Slide(Shown(s.wall.size, page.place, "wall"), Modifier.fillMaxSize()) { n ->
        if (page.place != n.place) return@Slide
        if (page.kind == "hello") WelcomeHello(page)
        else PageView(s, page, back = if (s.wall.size > 1) ({ Pageview.back() }) else null)
    }
}

/** A welcome (a page of kind hello) as the system's own: Say's icon, its name
 *  large and what is said under it in the middle, its button at the bottom. */
@Composable
private fun WelcomeHello(page: MenuScreenData.Page) {
    val (next, said) = page.lines.partition { it.kind == "next" }
    Box(Modifier.fillMaxSize()) {
        ThreadBackdrop() // the pages' own backdrop
        Box(Modifier.fillMaxSize().safeDrawingPadding(), contentAlignment = Alignment.Center) {
            Column(
                Modifier.widthIn(max = 420.dp).fillMaxHeight().padding(horizontal = 32.dp, vertical = 40.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Spacer(Modifier.weight(1f))
                Image(
                    painterResource(R.mipmap.ic_launcher_plate), null,
                    Modifier.size(128.dp).clip(RoundedCornerShape(28.dp)),
                )
                Spacer(Modifier.height(16.dp))
                said.forEach { Box(Modifier.padding(top = 8.dp)) { LineRow(page.place, it) } }
                Spacer(Modifier.weight(1f))
                next.forEach { LineRow(page.place, it) }
            }
        }
    }
}

/** A tab: its parts at the left, its page at the right; one column: the
 *  parts, or the page over them (back: the parts). */
@Composable
private fun TabScreen(s: MenuScreenData) {
    val page = s.pages.lastOrNull()
    BackHandler(enabled = s.pages.size > 1 || (s.alone && !s.list)) { Pageview.back() }
    // What is shown: the parts (one column), or the page on top; deeper
    // slides in from the right, back out to it (Slide).
    val now = Shown(if (s.list) 1 else 1 + s.pages.size, if (s.list) "" else page?.place ?: "", s.tab)
    val shown = @Composable { m: Modifier ->
        Slide(now, m) { n ->
            when {
                n.depth == 1 -> Parts(s, Modifier.fillMaxSize())
                page != null && page.place == n.place -> PageView(s, page, back = if (s.pages.size > 1 || s.alone) ({ Pageview.back() }) else null)
            }
        }
    }
    if (!s.alone) {
        Row(Modifier.fillMaxSize()) {
            Parts(s, Modifier.width(340.dp).fillMaxHeight())
            VerticalDivider()
            shown(Modifier.weight(1f).fillMaxHeight())
        }
    } else {
        shown(Modifier.fillMaxSize())
    }
}

/** A tab's page as it is shown: how deep (the parts 1, a part 2, the pages
 *  opened over it on), which, in which tab. */
private data class Shown(val depth: Int, val place: String, val tab: String)

/** Pages one over another: a deeper one slides in from the right over the one
 *  before, back slides it out to the right; another part, none (desk/model.Slide's). */
@Composable
private fun Slide(now: Shown, modifier: Modifier, content: @Composable (Shown) -> Unit) {
    AnimatedContent(now, modifier, transitionSpec = {
        val d = if (targetState.tab != initialState.tab) 0 else targetState.depth.compareTo(initialState.depth)
        when {
            d > 0 -> slideInHorizontally(tween(slideMs)) { it } togetherWith
                slideOutHorizontally(tween(slideMs)) { -it / 3 }
            d < 0 -> (slideInHorizontally(tween(slideMs)) { -it / 3 } togetherWith
                slideOutHorizontally(tween(slideMs)) { it }).apply { targetContentZIndex = -1f }
            else -> EnterTransition.None togetherWith ExitTransition.None
        }
    }, contentKey = { Triple(it.depth, it.place, it.tab) }, label = "page") { s ->
        Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) { content(s) }
    }
}

/** How long a page slides, as the iPhone's. */
private const val slideMs = 300

/** A tab's parts: rows of a list, the one chosen (side by side) lit. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Parts(s: MenuScreenData, modifier: Modifier) {
    val title = s.tabs.firstOrNull { it.key == s.tab }?.title ?: ""
    Box(modifier) { SayTheme(dark = true, top = s.alone) { // the list of parts dark, whatever the system's (side by side: the status bar's icons are over the light at its sides; its Surface fills what it is given: the width set out here)
        Box(Modifier.fillMaxSize()) {
            UnderBar({ Backdrop() }, bar = { scrolled -> // our waves behind the parts
                Bar(title, scrolled, leading = {
                    if (s.plus) IconButton({ Pageview.plus() }) { Icon(Icons.Filled.Add, null) }
                })
            }) {
                Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(top = LocalBar.current).padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    s.parts.forEach { p ->
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(Modifier.weight(1f)) { PartButton(p, p.key == s.part && !s.alone) { Pageview.part(p.key) } }
                            if (p.item.about) RowIcon(Icons.Outlined.Info) { Pageview.partAbout(p.key) } // a call in the history: its contact
                        }
                    }
                }
            }
        }
    } }
}

/** A part's row: the person's picture or the part's sign, its name, at the
 *  right whether they are there. */
@Composable
private fun PartButton(part: MenuScreenData.Part, on: Boolean, click: () -> Unit) {
    Surface(onClick = click, shape = RoundedCornerShape(8.dp),
        color = if (on) MaterialTheme.colorScheme.primary else Color.Transparent, // a plate under the one chosen alone
        contentColor = if (on) Color.White else MaterialTheme.colorScheme.onSurface) {
        Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(start = 5.dp, end = 12.dp),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            val a = part.avatar
            if (a != null) {
                AvatarView(a, side = 40.dp, sidebar = true)
            } else {
                Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) { Icon(sign(part.icon), null) }
            }
            Text(part.name, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** A page: its title, back (nil: none), the actions at the right (nil: none). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Page(title: String, back: (() -> Unit)?, actions: (@Composable RowScope.() -> Unit)? = null, content: @Composable () -> Unit) {
    val empty = title.isEmpty() && back == null && actions == null
    UnderBar({ ThreadBackdrop() }, bar = if (empty) null else ({ scrolled ->
        Bar(title, scrolled, leading = { if (back != null) IconButton(back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, null) } }, actions = actions ?: {})
    }), content = content)
}

/** How much of a page's top its bar takes: what is scrolled begins under it. */
private val LocalBar = compositionLocalOf { 0.dp }

/** What is scrolled over its backdrop, up to the screen's top, under the
 *  system's bar (nil: none, only its room kept): clear, and filled by the
 *  system once something is under it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun UnderBar(backdrop: @Composable () -> Unit, bar: (@Composable (TopAppBarScrollBehavior) -> Unit)?, content: @Composable () -> Unit) {
    val scrolled = TopAppBarDefaults.pinnedScrollBehavior()
    val room = TopAppBarDefaults.windowInsets.asPaddingValues().calculateTopPadding() + TopAppBarDefaults.TopAppBarExpandedHeight
    Box(Modifier.fillMaxSize().nestedScroll(scrolled.nestedScrollConnection)) {
        backdrop()
        CompositionLocalProvider(LocalBar provides room) { content() }
        bar?.invoke(scrolled)
    }
}

/** A page's bar over its backdrop: its small title in the middle, its
 *  buttons at the left and the right (the iPhone's inline title). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Bar(title: String, scrolled: TopAppBarScrollBehavior, leading: @Composable () -> Unit = {}, actions: @Composable RowScope.() -> Unit = {}) {
    val filled = MaterialTheme.colorScheme.surfaceContainer
    CenterAlignedTopAppBar(title = {
        Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
    }, navigationIcon = leading, actions = actions, scrollBehavior = scrolled,
        colors = TopAppBarDefaults.centerAlignedTopAppBarColors(containerColor = filled.copy(alpha = 0f), scrolledContainerColor = filled,
            navigationIconContentColor = MaterialTheme.colorScheme.primary, actionIconContentColor = MaterialTheme.colorScheme.primary))
}

// ----- A page -----

/** The signs of the bar's own buttons (a line of kind "bar" without words). */
private fun barSign(act: String?): ImageVector? = when (act) {
    "add" -> Icons.Filled.Add
    "delete" -> Icons.Outlined.Delete
    "share" -> Icons.Outlined.Share
    "copy" -> Icons.Outlined.ContentCopy
    "qrcode" -> Icons.Outlined.QrCode
    "edit" -> Icons.Outlined.Edit
    "done" -> Icons.Filled.Check
    else -> null
}

/** A page of the model: the address to call, or its lines in blocks; the
 *  bar's buttons (+, ✎, share, copy, 🗑) at the right. */
@Composable
private fun PageView(s: MenuScreenData, page: MenuScreenData.Page, back: (() -> Unit)?) {
    if (page.kind == "dial") {
        Page(page.title, back) { DialTab(page.placeholder, page.value) }
        return
    }
    val bar = page.lines.filter { it.kind == "bar" && it.item.text.isNullOrEmpty() && barSign(it.item.act) != null }
    val rows = page.lines.filter { it !in bar }
    var deleting by remember(page.place) { mutableStateOf<MenuScreenData.Line?>(null) }
    Page(page.title, back, actions = if (bar.isEmpty()) null else ({
        bar.forEach { l ->
            val copied = l.item.act == "copy" && l.item.flash != null && l.text == l.item.flash
            IconButton({ if (l.item.danger) deleting = l else Pageview.press(page.place, l.at.toLong()) },
                enabled = !l.item.off && !l.item.busy) {
                Icon(if (copied) Icons.Filled.Check else barSign(l.item.act)!!, l.item.name,
                    tint = if (l.item.danger) MaterialTheme.colorScheme.error else LocalContentColor.current)
            }
        }
    })) {
        ColumnList {
            if (s.camera) Bare { OwnVideo(whole = s.whole) }
            for (block in blocks(rows)) BlockOf(page.place, block)
        }
    }
    deleting?.let { l -> Confirm(l.item.confirm ?: l.text, { deleting = null }) { Pageview.confirm(page.place, l.at.toLong()) } }
}

/** The lines cut into blocks: where one begins apart or under a heading;
 *  a picture alone, as the page's name and its button (bare); the ways to
 *  call one row of round buttons. */
private fun blocks(lines: List<MenuScreenData.Line>): List<List<MenuScreenData.Line>> {
    val out = mutableListOf<MutableList<MenuScreenData.Line>>()
    for (l in lines) {
        val last = out.lastOrNull()?.lastOrNull()
        val alone = l.bare || last?.bare == true || (l.kind == "round") != (last?.kind == "round")
        if (out.isEmpty() || l.apart || l.head != null || alone) out += mutableListOf(l) else out.last() += l
    }
    return out
}

/** A block of a page. */
@Composable
private fun BlockOf(place: String, block: List<MenuScreenData.Line>) {
    val first = block.first()
    when {
        first.kind == "round" -> Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
            block.forEach { l ->
                val press = { Pageview.press(place, l.at.toLong()) }
                if (l.item.state != null) RoundGhost(l.item.state == "on", l.item.off, l.text, press)
                else RoundCall(l.item.icon ?: "phone", l.item.off, l.text, press)
            }
        }
        first.bare -> Bare { // the person's picture, the page's name, its button: no row behind it
            Box(Modifier.padding(top = if (first.kind == "picture") 0.dp else 12.dp, bottom = if (first.kind == "next") 12.dp else 0.dp)) { LineRow(place, first) }
        }
        first.head != null || block.last().foot != null -> HeadedBlock(first.head ?: "", block.last().foot) { block.forEach { LineRow(place, it) } }
        else -> Block { block.forEach { LineRow(place, it) } }
    }
}

// ----- Blocks -----

/** A page's blocks, scrolled, no wider than a column reads well. */
@Composable
fun ColumnList(rows: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = 720.dp).fillMaxWidth().padding(top = LocalBar.current).padding(20.dp).imePadding(),
            verticalArrangement = Arrangement.spacedBy(16.dp), content = rows)
    }
}

/** Rows of a page together, a card behind them, a line between them. */
@Composable
fun Block(rows: @Composable ColumnScope.() -> Unit) {
    Surface(shape = RoundedCornerShape(10.dp), color = Greys.row) {
        Column(Modifier.fillMaxWidth(), content = rows)
    }
}

/** A block under its name. */
@Composable
private fun HeadedBlock(title: String, foot: String? = null, rows: @Composable ColumnScope.() -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        if (title.isNotEmpty()) Text(title, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(start = 4.dp))
        Block(rows)
        if (!foot.isNullOrEmpty()) Text(foot, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 4.dp))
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

/** A line of a page, the control its kind is (desk/model.Rows). */
@Composable
private fun LineRow(place: String, l: MenuScreenData.Line) {
    val item = l.item
    val at = l.at.toLong()
    var asking by remember { mutableStateOf(false) }
    val press = { if (item.danger) asking = true else Pageview.press(place, at) }
    val alpha = if (item.off) 0.38f else 1f
    Box(Modifier.fillMaxWidth()) {
        CompositionLocalProvider(LocalContentColor provides LocalContentColor.current.copy(alpha = alpha)) {
            when (l.kind) {
                "picture" -> Box(Modifier.fillMaxWidth().clickable(onClick = press), contentAlignment = Alignment.Center) {
                    PictureView(item.avatar, item.busy)
                }
                "check" -> Behind(l.blink) {
                    Text(l.text, Modifier.weight(1f))
                    Switch(item.state == "on", { press() }, enabled = !item.off)
                }
                "field" -> FieldRow(place, l)
                "value" -> Behind(l.blink) {
                    Text(l.text, Modifier.weight(1f),
                        color = if (item.field?.value.isNullOrEmpty()) MaterialTheme.colorScheme.onSurfaceVariant else LocalContentColor.current)
                }
                "slider" -> if (l.choices.isNotEmpty()) ScaleRow(place, l) else SlideRow(place, l)
                "choice" -> Behind(l.blink) {
                    Choices(place, l)
                    if (l.edit) RowIcon(Icons.Outlined.Edit) { Pageview.editChoice(place, at) }
                    l.more.forEachIndexed { k, m -> // what its column does besides (Записать)
                        FilledTonalButton({ Pageview.more(place, at, k.toLong()) }) { Text(m.text ?: "") }
                    }
                }
                "act" -> Behind(l.blink) { // its words, the button doing it: sharing, choosing a file, copying
                    Text(l.text, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val copied = item.flash != null && l.text == item.flash
                    RowIcon(when {
                        item.share -> Icons.Outlined.Share
                        item.field?.choose == "folder" -> Icons.Outlined.Folder
                        item.field?.choose == "contact" -> Icons.Outlined.Contacts
                        item.field?.choose != null -> Icons.Outlined.Image
                        copied -> Icons.Filled.Check
                        else -> Icons.Outlined.ContentCopy
                    }, item.busy) { Pageview.press(place, at) }
                }
                "menu" -> Behind(l.blink) { Label(l); ActsButton(place, l) }
                "link", "bar" -> if (l.further) Behind(l.blink) {
                    // a setting opening its column (a voice): its name (ticked: the one chosen; a tap does it), the button opening it
                    Row(Modifier.weight(1f).clickable(enabled = item.does && !item.off) { press() },
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Label(l)
                    }
                    RowIcon(if (item.about) Icons.Outlined.Info else Icons.Filled.MoreHoriz) { Pageview.further(place, at) }
                } else Box(Modifier.clickable(enabled = !item.off && !item.busy, onClick = press)) {
                    Behind(l.blink) { Label(l) }
                }
                "title" -> // the page's own name: the joining screen's type (Join.kt)
                    Text(l.text, Modifier.fillMaxWidth(), style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center)
                "words" -> // what is said under it
                    Text(l.text, Modifier.fillMaxWidth(), style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
                "next" -> Next(l.text, item.off, press)
                "label" -> Behind(l.blink) { Label(l) }
                else -> {} // no other: desk/pageview's TestEveryLook
            }
        }
    }
    if (asking) Confirm(item.confirm ?: l.text, { asking = false }) { Pageview.confirm(place, at) }
}

/** The page's one button, wide; not yet: solid grey, seen on the page. */
@Composable
private fun Next(text: String, off: Boolean, press: () -> Unit) {
    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        Button(press, Modifier.widthIn(max = 420.dp).fillMaxWidth().height(56.dp), enabled = !off,
            colors = ButtonDefaults.buttonColors(disabledContainerColor = Greys.notYet,
                disabledContentColor = Greys.notYetInk)) {
            Text(text, style = MaterialTheme.typography.titleMedium)
        }
    }
}

/** A row's words: the dot, the text (red: it deletes), the picture, ✓. */
@Composable
private fun RowScope.Label(l: MenuScreenData.Line) {
    val item = l.item
    if (item.hasDot) Dot(item)
    val icon = when (item.icon) {
        "share" -> Icons.Outlined.Share
        "copy-link" -> if (l.text == item.flash) Icons.Filled.Check else Icons.Outlined.ContentCopy
        "qrcode" -> Icons.Outlined.QrCode
        "add-link" -> Icons.Outlined.AddCircleOutline
        "links" -> Icons.Outlined.Link
        else -> null
    }
    Text(l.text, Modifier.weight(1f).then(if (icon != null) Modifier.padding(vertical = 5.dp) else Modifier),
        fontWeight = if (item.icon == "share") androidx.compose.ui.text.font.FontWeight.SemiBold else null,
        color = if (item.danger) MaterialTheme.colorScheme.error else LocalContentColor.current)
    if (item.busy) {
        CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
    } else if (icon != null) {
        Icon(icon, null, Modifier.size(22.dp),
            tint = if (item.share) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)
    }
    item.avatar?.let { AvatarView(it, side = 40.dp) }
    if (item.tick || item.state == "on" || item.act == "save") Icon(Icons.Filled.Check, null, tint = MaterialTheme.colorScheme.primary)
}

/** There green, not red, being asked grey. */
@Composable
private fun Dot(item: MenuItem) {
    val c = when {
        item.online -> Color(0xFF34C759)
        item.offline -> MaterialTheme.colorScheme.error
        else -> MaterialTheme.colorScheme.outline
    }
    Box(Modifier.size(9.dp).clip(CircleShape).background(c))
}

/** A row's button at its right (edit, copy, share, open its column). */
@Composable
private fun RowIcon(icon: ImageVector, busy: Boolean = false, click: () -> Unit) {
    FilledTonalIconButton(click, Modifier.size(40.dp), enabled = !busy) {
        if (busy) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Icon(icon, null, Modifier.size(20.dp))
    }
}

/** Asked once more: what deletes. */
@Composable
private fun Confirm(text: String, dismiss: () -> Unit, yes: () -> Unit) {
    AlertDialog(onDismissRequest = dismiss, confirmButton = {
        TextButton({ dismiss(); yes() }) { Text(text, color = MaterialTheme.colorScheme.error) }
    }, dismissButton = { TextButton(dismiss) { Text(android.R.string.cancel.let { LocalContext.current.getString(it) }) } })
}

/** What a line does (its kind "menu"), in a menu at its row's …. */
@Composable
private fun ActsButton(place: String, l: MenuScreenData.Line) {
    var open by remember { mutableStateOf(false) }
    var asking by remember { mutableStateOf<Int?>(null) }
    Box {
        RowIcon(Icons.Filled.MoreHoriz) { open = true }
        DropdownMenu(open, { open = false }) {
            l.more.forEachIndexed { k, a ->
                DropdownMenuItem(text = { Text(a.text ?: "", color = if (a.danger) MaterialTheme.colorScheme.error else Color.Unspecified) },
                    enabled = !a.off, onClick = {
                        open = false
                        if (a.danger) asking = k else Pageview.more(place, l.at.toLong(), k.toLong())
                    })
            }
        }
    }
    asking?.let { k ->
        val a = l.more[k]
        Confirm(a.confirm ?: a.text ?: "", { asking = null }) { Pageview.confirmMore(place, l.at.toLong(), k.toLong()) }
    }
}

/** A line's choices: their name, the one ticked in a menu at the right. */
@Composable
private fun RowScope.Choices(place: String, l: MenuScreenData.Line) {
    var open by remember { mutableStateOf(false) }
    Text(l.item.name ?: l.text, Modifier.weight(1f))
    Box {
        val chosen = l.choices.getOrNull(l.ticked)
        TextButton({ open = true }) {
            Text(chosen?.text ?: "")
            Icon(Icons.Filled.ArrowDropDown, null)
        }
        DropdownMenu(open, { open = false }) {
            l.choices.forEachIndexed { k, c ->
                DropdownMenuItem(text = { Text(c.text ?: "") }, enabled = !c.off,
                    trailingIcon = { if (c.tick) Icon(Icons.Filled.Check, null) }, onClick = {
                        open = false
                        Pageview.choose(place, l.at.toLong(), k.toLong())
                    })
            }
        }
    }
}

/** Values in order (a knob's): its name, the value, a slider over them. */
@Composable
private fun ScaleRow(place: String, l: MenuScreenData.Line) {
    val values = l.choices
    var at by remember(l.item.key) { mutableFloatStateOf(l.ticked.toFloat()) }
    var sent by remember(l.item.key) { mutableIntStateOf(l.ticked) }
    Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row {
            Text(l.item.name ?: l.text, Modifier.weight(1f))
            Text(values.getOrNull(at.toInt())?.text ?: "", color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Slider(at, { v ->
            at = v
            val i = v.toInt()
            if (i != sent && i in values.indices) {
                sent = i
                Pageview.choose(place, l.at.toLong(), i.toLong()) // heard as it is (a voice's sample)
            }
        }, valueRange = 0f..(values.size - 1).coerceAtLeast(1).toFloat(), steps = (values.size - 2).coerceAtLeast(0))
    }
}

/** A number on a slider (a field's): its name, the number, a slider; each step given. */
@Composable
private fun SlideRow(place: String, l: MenuScreenData.Line) {
    val f = l.item.field ?: return
    var value by remember(l.item.key) { mutableFloatStateOf(f.value.toFloatOrNull() ?: 0f) }
    var sent by remember(l.item.key) { mutableStateOf(f.value) }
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
                Pageview.setField(l.path, t, true)
            }
        }, valueRange = 0f..f.max.toFloat())
    }
}

/** A field: typed in; given on Done, as it is left, or as it is typed
 *  (Live); one that does something with its value (submit) emptied after.
 *  A value set and not to be submitted shows as words with an edit button. */
@Composable
private fun FieldRow(place: String, l: MenuScreenData.Line) {
    val f = l.item.field ?: return
    var editing by remember(l.item.key) { mutableStateOf(false) }
    if (!f.submit && f.value.isNotEmpty() && !editing) {
        Behind(l.blink) {
            Text(f.value, Modifier.weight(1f))
            RowIcon(Icons.Outlined.Edit) { editing = true }
        }
        return
    }
    var text by remember(place, l.item.key) { mutableStateOf(f.value) }
    var focused by remember { mutableStateOf(false) }
    val request = remember { FocusRequester() }
    val set by rememberUpdatedState(f.value)
    fun keep() { if (!f.submit && text != set) Pageview.setField(l.path, text, true) }
    val pairing = l.item.key == "enter-code"
    fun submit() {
        Pageview.setField(l.path, text, true)
        if (f.submit && !pairing) text = ""
        editing = false
    }
    Column {
        Behind(l.blink) {
            PlainInput(text, { t ->
                text = t
                if (!f.submit && (f.typed || f.live && t.isNotEmpty())) Pageview.setField(l.path, t, false)
                else if (!f.submit) Pageview.typing(l.path, t) // given before its page is left: a form not filled asked about
            }, f.placeholder ?: "", Modifier.weight(1f).focusRequester(request).onFocusChanged {
                if (focused && !it.isFocused) { keep(); editing = false }
                focused = it.isFocused
                if (focused) editing = true // typed in, not words, while its value comes with each letter
            }, KeyboardOptions(autoCorrectEnabled = false, imeAction = if (f.submit) ImeAction.Go else ImeAction.Done),
                KeyboardActions(onAny = { submit() }))
        }
        if (pairing) {
            if (l.text.isNotEmpty() && l.text != f.placeholder) {
                Text(l.text, Modifier.padding(horizontal = 12.dp), color = MaterialTheme.colorScheme.error)
            }
            Button(onClick = { submit() }, enabled = text.isNotBlank(),
                modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp)) {
                Text(l.item.name.orEmpty())
            }
        }
    }
    if (editing) LaunchedEffect(Unit) { request.requestFocus() }
    DisposableEffect(place, l.item.key) { onDispose { keep() } }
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

/** The page of an address to call: the field (a say: link's address in
 *  it, the core's), under it a voice call, a video call and ghost mode's
 *  switch; not an address, the field blinks. */
@Composable
fun DialTab(placeholder: String, value: String) {
    var text by remember(value) { mutableStateOf(value) }
    var bad by remember { mutableStateOf(false) }
    var ghost by remember { mutableStateOf(false) }
    var edited by remember(value) { mutableStateOf(false) }
    val pins = remember(value) { androidx.compose.runtime.mutableStateMapOf<String,Boolean>() }
    val edits = remember(value) { androidx.compose.runtime.mutableStateMapOf<String,String>() }
    var pages by remember(value) { mutableStateOf(emptyList<JSONObject>()) }
    var task by remember(value) { mutableStateOf<String?>(null) }
    var failed by remember(value) { mutableStateOf(false) }
    fun clear() {
        task?.let { Menus.cancelPreview(it) }
        task = null
        pins.clear()
        edits.clear()
        pages = emptyList()
        failed = false
    }
    val previewScope = rememberCoroutineScope()
    fun lookup(path: String = "", at: Int? = null) {
        if (ghost || !edited || task != null || !Menus.canLookupService(text) ||
            pages.size > 16 || path.isEmpty() != pages.isEmpty()) return
        failed = false
        task = java.util.UUID.randomUUID().toString()
        val id = task!!
        val address = text
        val rev = pages.lastOrNull()?.optInt("rev") ?: 0
        val payload = at?.let { JSONObject().put("page", pages.last()).put("at", it).put("edits", JSONObject(edits.toMap())).toString() }
        Menus.beginPreview(id)
        previewScope.launch {
            val result = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                if (payload == null) Menus.serviceDocument(id, address, path, rev.toString()) else Menus.serviceQuery(id, address, payload)
            }
            if (task == id) {
                task = null
                val page = runCatching { JSONObject(result) }.getOrNull()
                if (page != null) { edits.clear(); pages = pages + page } else failed = true
            }
        }
    }
    DisposableEffect(value) {
        onDispose { task?.let { Menus.cancelPreview(it) } }
    }
    LaunchedEffect(bad) { if (bad) { kotlinx.coroutines.delay(600); bad = false } }
    fun call(way: Long) {
        clear()
        try { Api.callAddress(text.trim(), way, ghost) } catch (_: Exception) { bad = true }
    }
    ColumnList {
        Block {
            Box(Modifier.background(if (bad) MaterialTheme.colorScheme.error.copy(alpha = 0.3f) else Color.Transparent)) {
                Behind {
                    PlainInput(text, {
                        val pasted = it.length > text.length + 1
                        clear()
                        text = it
                        edited = true
                        if (pasted && Menus.serviceLookupEnabled()) lookup()
                    }, placeholder, Modifier.weight(1f),
                        KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Uri, imeAction = ImeAction.Go),
                        KeyboardActions(onGo = { if (Menus.serviceLookupEnabled()) lookup() }))
                }
            }
        }
        if (task != null) {
            LinearProgressIndicator(Modifier.fillMaxWidth())
        } else if (pages.isNotEmpty()) {
            Block {
                if (pages.size > 1) Behind {
                    RowIcon(Icons.AutoMirrored.Filled.ArrowBack) { edits.clear(); pages = pages.dropLast(1); failed = false }
                }
                val offers = pages.last().optJSONArray("pins")
                if (offers != null) for (j in 0 until offers.length()) {
                    val pin = offers.getJSONObject(j)
                    val payload = pin.getString("payload")
                    Behind {
                        Text(pin.getString("label"), Modifier.weight(1f))
                        androidx.compose.material3.Switch(pins[payload] ?: pin.optBoolean("on"), { on ->
                            if (Menus.setServiceShortcut(payload, on)) pins[payload] = on
                        })
                    }
                }
                val lines = pages.last().getJSONArray("lines")
                for (i in 0 until lines.length()) {
                    val line = lines.getJSONObject(i)
                    val target = line.optString("target")
                    Behind {
                        val k = i.toString()
                        val field = line.optString("field")
                        val kind = line.optString("kind")
                        if (field.isNotEmpty() && kind.isEmpty()) {
                            PlainInput(edits[k] ?: line.optString("value"), { edits[k] = it }, line.getString("text"),
                                Modifier.weight(1f), KeyboardOptions.Default, KeyboardActions.Default)
                        } else Text(line.getString("text"), Modifier.weight(1f),
                            fontWeight = if (line.optBoolean("heading")) FontWeight.SemiBold else FontWeight.Normal)
                        if (kind.isNotEmpty()) {
                            val checked = edits[k]?.let { it == "1" } ?: line.optBoolean("checked")
                            val change: () -> Unit = {
                                if (kind == "radio") for (j in 0 until lines.length()) {
                                    if (lines.getJSONObject(j).optString("field") == field) edits[j.toString()] = "0"
                                }
                                edits[k] = if (checked && kind != "radio") "0" else "1"
                            }
                            if (kind == "radio") androidx.compose.material3.RadioButton(checked, change)
                            else androidx.compose.material3.Checkbox(checked, { change() })
                        }
                        if (target.isNotEmpty() && pages.size <= 16) RowIcon(Icons.Filled.MoreHoriz) {
                            lookup(target, if (line.has("submit")) i else null)
                        }
                    }
                }
            }
        } else if (edited && !ghost && Menus.canLookupService(text)) {
            Block {
                Behind {
                    Text(Menus.serviceLookupName(), Modifier.weight(1f))
                    RowIcon(Icons.Filled.Search) { lookup() }
                }
                if (!Menus.serviceLookupEnabled()) Behind { Text(Menus.serviceLookupNotice()) }
            }
        }
        if (failed) Icon(Icons.Filled.Warning, null)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
            RoundCall("phone", text.isEmpty(), "") { call(Api.WayVoice) }
            RoundCall("video", text.isEmpty(), "") { call(Api.WayVideo) }
            RoundGhost(ghost, false, Menus.ghostMode()) { clear(); ghost = !ghost }
        }
    }
}

/** A round call button: a handset (a voice call) or a camera (a video call). */
@Composable
fun RoundCall(icon: String, off: Boolean, label: String, click: () -> Unit) {
    RoundButton(if (icon == "video") Icons.Filled.Videocam else Icons.Filled.Call, label, Tone.Plain, 56.dp, page = true, off = off, click = click)
}

/** Ghost mode's switch as a round button beside the calls, lit while on. */
@Composable
fun RoundGhost(on: Boolean, off: Boolean, label: String, click: () -> Unit) {
    RoundButton(Icons.Filled.Shield, label, if (on) Tone.Lit else Tone.Plain, 56.dp, page = true, off = off,
        modifier = Modifier.semantics { toggleableState = ToggleableState(on) }, click = click)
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

