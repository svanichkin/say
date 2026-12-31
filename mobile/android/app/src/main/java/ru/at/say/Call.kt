// A call's screen in the system's look on Android, as the iPhone's
// (CallScreen.swift) in Material 3: our view and the peer's as round
// cornered cards in the face's shape, each with its switches over its
// picture as round buttons (ours: the camera, the microphone, ghost mode
// and the end of the call; the peer's: its video and its sound; a tap turns
// them, no menu), the chat as a card of bubbles with its line under them.
// All three fit: the screen is theirs; they do not: it scrolls a card at a
// time (the core's callview.Snap). A call being dialled: who, where it is,
// the red button that ends it; a call coming in: who, and its three answers,
// on the screen and in the system's notification, ringing. The model is
// the core's (callview: desk/model.Call), the same Say's own look draws.
package ru.at.say

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.net.Uri
import android.os.Handler
import android.os.Looper
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.filled.VolumeOff
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.material.icons.filled.VideocamOff
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationCompat
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import ru.at.say.core.api.Api
import ru.at.say.core.api.Video
import ru.at.say.core.callview.Callview
import ru.at.say.core.callview.Events
import kotlin.concurrent.thread
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sqrt

/** Who a call is with (api.Peer): their name, their device's label, their
 *  address, their card's picture. */
class Who(o: JSONObject) {
    val name = o.str("name")
    val label = o.str("label")
    val host = o.optString("host")
    val avatar = o.optJSONObject("avatar")?.let { MenuItem.Avatar(it) }

    val shown: String
        get() {
            val title = name?.trim().orEmpty().ifEmpty { host }
            val device = label?.trim().orEmpty()
            return if (device.isEmpty() || device == title) title else "$title · $device"
        }
}

/** A call coming in as its screen shows it (model.Ring). */
class Ring(o: JSONObject) {
    val who = Who(o.optJSONObject("who") ?: JSONObject())
    val head = o.optString("head")
    val accept = o.optString("accept")
    val ghost = o.optString("ghost")
    val decline = o.optString("decline")
}

/** The call's screen as the core's model has it (callview), asked again
 *  as it changes. */
object CallModel : Events {
    var version by mutableIntStateOf(0)
    private val main = Handler(Looper.getMainLooper())

    fun start() = Callview.start(this)
    override fun changed() = main.post { version++ }.let {}

    val who: Who? get() = json(Callview.who())?.let { Who(it) }
    val dial: JSONObject? get() = json(Callview.dialing())
    fun caption(peer: Boolean) = json(Callview.caption(peer))
    val ping: JSONObject? get() = json(Callview.ping())
    /** A line of the chat: its words, ours or not, a file's acts now (take, decline, stop: key and words). */
    data class Line(val text: String, val ours: Boolean, val acts: List<Pair<String, String>>)

    val messages: List<Line>
        get() = try {
            val a = JSONArray(Callview.messages())
            (0 until a.length()).map {
                a.getJSONObject(it).let { m ->
                    val acts = m.optJSONArray("acts")
                    Line(m.optString("text"), m.optBoolean("local"),
                        (0 until (acts?.length() ?: 0)).map { k -> acts!!.getJSONObject(k).let { x -> Pair(x.optString("key"), x.optString("text")) } })
                }
            }
        } catch (_: Exception) {
            emptyList()
        }

    private fun json(s: String?): JSONObject? = if (s.isNullOrEmpty()) null else try {
        JSONObject(s)
    } catch (_: Exception) {
        null
    }
}

/** The call's pictures as they come (the core's RGBA frames): the peer's,
 *  ours; none for a while (the camera off, the video lost), gone, not the
 *  last frame frozen. */
object CallFrames : Video {
    var peer by mutableStateOf<ImageBitmap?>(null)
    var me by mutableStateOf<ImageBitmap?>(null)
    private val main = Handler(Looper.getMainLooper())

    override fun frame(width: Long, height: Long, rgba: ByteArray?) {
        val b = bitmap(rgba, width.toInt(), height.toInt()) ?: return
        main.post { peer = b }
    }

    override fun self(width: Long, height: Long, rgba: ByteArray?) {
        val b = bitmap(rgba, width.toInt(), height.toInt()) ?: return
        main.post { me = b }
    }

    override fun gone(peer: Boolean) = main.post { if (peer) this.peer = null else me = null }.let {}
}

/** A call coming in: the system's notification, ringing until it is
 *  answered or over, its answers on it (declining from there; taking it
 *  opens Say), the screen over the lock (MainActivity's ring). */
object Ringer {
    private const val ID = 2
    private const val CHANNEL = "ring"

    fun show(context: Context, r: Ring) {
        val n = context.getSystemService(NotificationManager::class.java)
        n.createNotificationChannel(NotificationChannel(CHANNEL, r.head, NotificationManager.IMPORTANCE_HIGH).apply {
            setSound(RingtoneManager.getDefaultUri(RingtoneManager.TYPE_RINGTONE),
                AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_NOTIFICATION_RINGTONE)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION).build())
            lockscreenVisibility = Notification.VISIBILITY_PUBLIC
        })
        fun answer(code: Int, how: String) = PendingIntent.getActivity(context, code,
            Intent(context, MainActivity::class.java).putExtra(ANSWER, how).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val decline = PendingIntent.getBroadcast(context, 3, Intent(context, Declined::class.java), PendingIntent.FLAG_IMMUTABLE)
        val note = NotificationCompat.Builder(context, CHANNEL)
            .setSmallIcon(android.R.drawable.sym_call_incoming)
            .setContentTitle(r.head)
            .setContentText(r.who.shown)
            .setCategory(NotificationCompat.CATEGORY_CALL)
            .setPriority(NotificationCompat.PRIORITY_MAX)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setOngoing(true)
            .setFullScreenIntent(answer(4, ""), true)
            .addAction(0, r.decline, decline)
            .addAction(0, r.ghost, answer(5, GHOST))
            .addAction(0, r.accept, answer(6, ACCEPT))
            .build()
        note.flags = note.flags or Notification.FLAG_INSISTENT // it rings until answered
        n.notify(ID, note)
    }

    fun hide(context: Context) = context.getSystemService(NotificationManager::class.java).cancel(ID)

    const val ANSWER = "answer"
    const val ACCEPT = "accept"
    const val GHOST = "ghost"
}

/** The notification's Decline. */
class Declined : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Core.answer(false, false)
}

/** The call: being dialled (who, where it is, the end button) or talking. */
@Composable
fun CallScreen() {
    Box(Modifier.fillMaxSize()) {
        ThreadBackdrop()
        if (!Core.inCall) DialView() else CallView()
    }
}

/** A call being dialled: the picture, the name, where it is, and the red
 *  round button that ends it. */
@Composable
fun DialView() {
    @Suppress("UNUSED_EXPRESSION") SayMenu.version // its steps: the dialling's step changed
    @Suppress("UNUSED_EXPRESSION") CallModel.version
    val who = CallModel.who
    val dial = CallModel.dial
    CallingView(who?.avatar, who?.name ?: dial?.str("target") ?: "", who?.label,
        listOfNotNull(dial?.str("head"), dial?.str("detail")).filter { it.isNotEmpty() }.joinToString("\n")) {
        RoundButton(Icons.Filled.CallEnd, null, Tone.End, 72.dp) { thread { Api.hangUp() } }
    }
}

/** A call coming in on the screen of a call dialled: red declines, the
 *  shield takes it in ghost mode, green takes it; each with its words. */
@Composable
fun RingView(r: Ring) {
    Box(Modifier.fillMaxSize()) {
        ThreadBackdrop()
        CallingView(r.who.avatar, r.who.name ?: r.who.host, r.who.label, r.head) {
            Answer(Icons.Filled.CallEnd, r.decline, Tone.End) { Core.answer(false, false) }
            Answer(Icons.Filled.Shield, r.ghost, Tone.Plain) { Core.answer(true, true) }
            Answer(Icons.Filled.Videocam, r.accept, Tone.Accept) { Core.answer(true, false) }
        }
    }
}

@Composable
private fun Answer(icon: ImageVector, text: String, tone: Tone, click: () -> Unit) {
    Column(Modifier.width(96.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        RoundButton(icon, text, tone, 72.dp, page = true, click = click)
        Text(text, Modifier.padding(top = 8.dp), style = MaterialTheme.typography.labelMedium,
            textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
}

/** A call not yet talked, made or coming in: the person's picture, their
 *  name, what goes on, and the round buttons for it. */
@Composable
fun CallingView(avatar: MenuItem.Avatar?, name: String, label: String?, says: String?, buttons: @Composable RowScope.() -> Unit) {
    Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing).padding(horizontal = 24.dp),
        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Spacer(Modifier.weight(1f))
        PictureView(avatar)
        Text(name, style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.SemiBold, textAlign = TextAlign.Center,
            maxLines = 2, overflow = TextOverflow.Ellipsis)
        if (!label.isNullOrEmpty()) Text(label, style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (!says.isNullOrEmpty()) Text(says, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
        Spacer(Modifier.weight(1f))
        Row(Modifier.padding(bottom = 48.dp), horizontalArrangement = Arrangement.spacedBy(24.dp), content = buttons)
    }
}

/** How a round button looks (its tone): over the picture (plain), its switch off (its
 *  crossed icon red), lit (on, inverted), ending the call (red), taking it
 *  (green). */
enum class Tone { Plain, Off, Lit, End, Accept }

/** A round button, its backing kept under its icon so even a bright video
 *  frame behind it leaves it readable. On a page (not over a video): a solid
 *  disc with an edge, the page's pattern never through it; off: its icon
 *  alone paler. */
@Composable
fun RoundButton(icon: ImageVector, text: String?, tone: Tone, size: Dp = 52.dp, page: Boolean = false, off: Boolean = false,
                modifier: Modifier = Modifier, click: () -> Unit) {
    val ground = Greys.row
    val words = MaterialTheme.colorScheme.onSurface
    val (back, ink) = when (tone) {
        Tone.End -> Color(0xFFD41A24) to Color.White
        Tone.Accept -> Color(0xFF057D3D) to Color.White
        Tone.Lit -> if (page) words to ground else Color.White.copy(alpha = 0.9f) to Color.Black
        Tone.Off -> Color.White.copy(alpha = 0.85f) to Color(0xFFA60814)
        Tone.Plain -> if (page) ground to words else Color.Black.copy(alpha = 0.45f) to Color.White
    }
    Surface(onClick = click, modifier = modifier.size(size), enabled = !off, shape = CircleShape, color = back,
        contentColor = if (off) ink.copy(alpha = 0.62f) else ink,
        border = if (page && tone == Tone.Plain) BorderStroke(1.dp, words.copy(alpha = 0.22f)) else null) {
        Box(contentAlignment = Alignment.Center) { Icon(icon, text, Modifier.size(size * 0.46f)) }
    }
}

/** The call talking: the cards laid out by the core, scrolled a card at a
 *  time when they do not all fit; each view's switches on its card. */
@Composable
fun CallView() {
    val view = LocalView.current
    DisposableEffect(Unit) { view.keepScreenOn = true; onDispose { view.keepScreenOn = false } }
    @Suppress("UNUSED_EXPRESSION") CallModel.version
    var editing by remember { mutableStateOf(false) }
    val pad = 12
    val wide = LocalConfiguration.current.smallestScreenWidthDp >= WIDE
    val density = LocalDensity.current
    BoxWithConstraints(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing).padding(pad.dp)) {
        val w = maxWidth.value.toInt()
        val h = maxHeight.value.toInt()
        val other = CallModel.who?.avatar?.uid ?: "" // the peer may have a look of their own
        val l = remember(w, h, wide, Callview.faceRatio("", 1.0), Callview.faceRatio(other, 1.0)) {
            CallLayout(JSONObject(Callview.layout(w.toLong(), h.toLong(), ((if (wide) min(w, h) else max(w, h)) / 3).toLong(), pad.toLong(), wide)))
        }
        val most = with(density) { (l.length - (if (l.across) w else h)).coerceAtLeast(0).dp.toPx() }
        val offset = remember { Animatable(0f) }
        val scope = rememberCoroutineScope()
        var from by remember { mutableFloatStateOf(0f) }
        fun dp(px: Float) = with(density) { px.toDp().value.roundToInt() }
        fun px(dp: Int) = with(density) { dp.dp.toPx() }
        // Laid out anew (the keyboard, the phone turned): the nearest stop;
        // typing in the chat: its card.
        LaunchedEffect(l.stops, editing) {
            val at = dp(offset.value)
            val to = if (editing) l.stops.last() else l.stops.minByOrNull { abs(it - at) } ?: 0
            offset.animateTo(px(to).coerceIn(0f, most))
        }
        val drag = rememberDraggableState { d -> scope.launch { offset.snapTo((offset.value - d).coerceIn(0f, most)) } }
        Box(Modifier.fillMaxSize()
            .draggable(drag, if (l.across) Orientation.Horizontal else Orientation.Vertical, enabled = l.stops.size > 1,
                onDragStarted = { from = offset.value },
                onDragStopped = { offset.animateTo(px(Callview.snap(dp(from).toLong(), dp(offset.value).toLong()).toInt()).coerceIn(0f, most)) })) {
            val o = offset.value.roundToInt()
            fun glows(who: String) = Callview.faceNeon(who) > 0 // the neon shines past the card: not cut to it then
            Pane(l.panes[0], glows(""), if (l.across) -o else 0, if (l.across) 0 else -o) { VideoCard(peer = false) }
            Pane(l.panes[1], glows(other), if (l.across) -o else 0, if (l.across) 0 else -o) { VideoCard(peer = true) }
            Pane(l.panes[2], false, if (l.across) -o else 0, if (l.across) 0 else -o) { ChatCard { editing = it } }
        }
    }
}

/** The panes as the core lays them out (callview.Layout), in dp. */
private class CallLayout(o: JSONObject) {
    val panes = o.optJSONArray("panes").let { a ->
        (0 until 3).map { i -> a?.optJSONObject(i)?.let { intArrayOf(it.optInt("x"), it.optInt("y"), it.optInt("w"), it.optInt("h")) } ?: intArrayOf(0, 0, 0, 0) }
    }
    val across = o.optBoolean("across")
    val length = o.optInt("length")
    val stops = o.optJSONArray("stops").let { a -> if (a == null || a.length() == 0) listOf(0) else (0 until a.length()).map { a.getInt(it) } }
}

@Composable
private fun Pane(r: IntArray, glows: Boolean, dx: Int, dy: Int, content: @Composable BoxScope.() -> Unit) {
    val density = LocalDensity.current
    Box(Modifier
        .offset { with(density) { IntOffset((r[0].dp.toPx()).roundToInt() + dx, (r[1].dp.toPx()).roundToInt() + dy) } }
        .size(r[2].dp, r[3].dp)
        .then(if (glows) Modifier else Modifier.clip(RoundedCornerShape(22.dp))), content = content)
}

/** A view's card: its picture filling it in the face's shape; over it, at
 *  the right, its switches as round buttons; i over them shows the figures
 *  (this view's, kept from call to call) at the left of what they go
 *  with: the route and the ping by i, the frames a second and the video's
 *  rate by the camera's switch (the peer's: its video's), the sound's by
 *  the microphone's (its sound's). */
@Composable
fun VideoCard(peer: Boolean) {
    val prefs = LocalContext.current.getSharedPreferences("call", Context.MODE_PRIVATE)
    val key = if (peer) "infoPeer" else "infoSelf"
    var info by remember { mutableStateOf(prefs.getBoolean(key, false)) }
    var tick by remember { mutableIntStateOf(0) }
    LaunchedEffect(info) { while (info) { delay(1000); tick++ } }
    @Suppress("UNUSED_EXPRESSION") CallModel.version
    @Suppress("UNUSED_EXPRESSION") tick
    val shown = if (peer) CallModel.who?.avatar?.uid ?: "" else "" // whose look
    val on = Callview.on(if (peer) Api.CallVideo else Api.CallCamera)
    FaceShaped(faceLook(shown, Callview.faceRound(shown, 0).toInt(), large = true), Modifier.fillMaxSize()) {
        Picture(peer, on)
    }
    BoxWithConstraints(Modifier.fillMaxSize().padding(10.dp), contentAlignment = Alignment.CenterEnd) {
        val n = if (peer) 3 else 5
        val s = ((maxHeight.value - (n - 1) * 10) / n).coerceIn(24f, 52f).dp
        val c = if (info) CallModel.caption(peer) else null
        val p = if (info) CallModel.ping else null
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Figures(listOfNotNull(p?.str("path"), p?.str("latency")).joinToString(" ")) {
                RoundButton(Icons.Filled.Info, null, if (info) Tone.Lit else Tone.Plain, s) {
                    info = !info
                    prefs.edit().putBoolean(key, info).apply()
                }
            }
            if (peer) {
                Figures(c?.str("fps"), c?.str("video")) { CallSwitch(Api.CallVideo, Icons.Filled.Visibility, Icons.Filled.VisibilityOff, s) }
                Figures(c?.str("audio")) { CallSwitch(Api.CallSound, Icons.AutoMirrored.Filled.VolumeUp, Icons.AutoMirrored.Filled.VolumeOff, s) }
            } else {
                Figures(c?.str("fps"), c?.str("video")) { CallSwitch(Api.CallCamera, Icons.Filled.Videocam, Icons.Filled.VideocamOff, s) }
                Figures(c?.str("audio")) { CallSwitch(Api.CallMic, Icons.Filled.Mic, Icons.Filled.MicOff, s) }
                RoundButton(Icons.Filled.Shield, null, if (Callview.on(Api.CallGhost)) Tone.Lit else Tone.Plain, s) {
                    Callview.turn(Api.CallGhost)
                }
                RoundButton(Icons.Filled.CallEnd, null, Tone.End, s) { Callview.turn(Api.CallHangUp) }
            }
        }
    }
}

/** A switch with its figures at its left (none: nothing). */
@Composable
private fun Figures(vararg figures: String?, button: @Composable () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        figures.filterNotNull().filter { it.isNotEmpty() }.forEach { Chip(it) }
        button()
    }
}

/** A figure apart in a capsule: "23 fps", "12 kBps", "P2P 42 ms". */
@Composable
private fun Chip(text: String) {
    Text(text, Modifier.background(Color.Black.copy(alpha = 0.45f), CircleShape).padding(horizontal = 10.dp, vertical = 6.dp),
        color = Color.White, style = MaterialTheme.typography.labelMedium, fontFamily = FontFamily.Monospace,
        fontWeight = FontWeight.SemiBold, maxLines = 1)
}

/** A view's switch as a round button: on, its icon on the dark backing;
 *  off, the crossed one red. */
@Composable
private fun CallSwitch(key: String, on: ImageVector, off: ImageVector, size: Dp) {
    @Suppress("UNUSED_EXPRESSION") CallModel.version
    val isOn = Callview.on(key)
    RoundButton(if (isOn) on else off, null, if (isOn) Tone.Plain else Tone.Off, size) { Callview.turn(key) }
}

/** A view's picture as it comes; none yet, or switched off: the person's
 *  portrait on the snow (ours: a figure), or filling a shape of its own. */
@Composable
private fun Picture(peer: Boolean, on: Boolean) {
    val frame = if (peer) CallFrames.peer else CallFrames.me
    val who = if (peer) CallModel.who else null
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        when {
            on && frame != null -> FillingImage(frame)
            Callview.faceEdge(who?.avatar?.uid ?: "").isNotEmpty() -> PortraitImage(who)
            else -> {
                Snow()
                BoxWithConstraints(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    Portrait(who, min(maxWidth.value, maxHeight.value).dp / 2)
                }
            }
        }
    }
}

/** A person's picture in the shape people are shown in, as large whatever
 *  its shape: their card's, else their initials, else a figure. */
@Composable
private fun Portrait(who: Who?, size: Dp) {
    val shown = who?.avatar?.uid ?: ""
    val ratio = sqrt(Callview.faceRatio(shown, 1.0).toFloat())
    FaceShaped(faceLook(shown, Callview.faceRound(shown, 100).toInt()), Modifier.size(size * ratio, size / ratio)) { PortraitImage(who) }
}

/** Its picture filling its place, cut to its middle. */
@Composable
private fun PortraitImage(who: Who?) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val px = with(LocalDensity.current) { Pair(maxWidth.roundToPx(), maxHeight.roundToPx()) }
        val a = who?.avatar
        val photo = remember(a?.uid, a?.tag, px) { a?.let { CardPhoto.of(it, px.first, px.second) } }
        if (photo != null) FillingImage(photo) else Initials(a?.initials, min(maxWidth.value, maxHeight.value) * 0.4f)
    }
}

/** The chat as a card: the conversation as bubbles (ours at the right),
 *  the line to type under it, a file to attach, the send button. */
@Composable
fun ChatCard(editing: (Boolean) -> Unit) {
    @Suppress("UNUSED_EXPRESSION") CallModel.version
    val context = LocalContext.current
    val lines = CallModel.messages
    val list = rememberLazyListState()
    var text by remember { mutableStateOf(Callview.input()) }
    var menu by remember { mutableStateOf(false) }
    val canSend = Callview.canSend()
    fun sendFile(uri: Uri?) {
        if (uri != null) thread { Attachment.copy(context, uri)?.let { Callview.sendFile(it) } }
    }
    val photo = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { sendFile(it) }
    val file = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { sendFile(it) }
    fun send() {
        Callview.send()
        text = Callview.input()
    }
    LaunchedEffect(lines.size) { if (lines.isNotEmpty()) list.animateScrollToItem(lines.size - 1) }
    Column(Modifier.fillMaxSize().background(Greys.card)) {
        LazyColumn(Modifier.weight(1f).fillMaxWidth(), list, contentPadding = PaddingValues(12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)) {
            itemsIndexed(lines) { _, m -> Bubble(m.text, m.ours, m.acts) }
        }
        Row(Modifier.fillMaxWidth().padding(8.dp), verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Box {
                IconButton({ menu = true }, enabled = canSend,
                    colors = IconButtonDefaults.iconButtonColors(contentColor = MaterialTheme.colorScheme.primary)) { Icon(Icons.Filled.AttachFile, null) }
                DropdownMenu(menu, { menu = false }) {
                    DropdownMenuItem({ Text(Callview.attachPhoto()) }, {
                        menu = false
                        photo.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
                    }, leadingIcon = { Icon(Icons.Filled.PhotoLibrary, null) })
                    DropdownMenuItem({ Text(Callview.attachFile()) }, {
                        menu = false
                        file.launch("*/*")
                    }, leadingIcon = { Icon(Icons.Filled.Folder, null) })
                }
            }
            OutlinedTextField(text, {
                text = it
                Callview.setInput(it)
            }, Modifier.weight(1f).onFocusChanged { editing(it.isFocused) }, placeholder = { Text(Callview.placeholder()) },
                maxLines = 4, shape = RoundedCornerShape(24.dp),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send), keyboardActions = KeyboardActions(onSend = { send() }))
            FilledIconButton(::send, enabled = canSend && text.isNotBlank()) { Icon(Icons.AutoMirrored.Filled.Send, null) }
        }
    }
}

/** A message as a bubble: ours at the right in the theme's colour, the
 *  peer's at the left. */
@Composable
private fun Bubble(text: String, ours: Boolean, acts: List<Pair<String, String>> = emptyList()) {
    val colors = MaterialTheme.colorScheme
    Column(Modifier.fillMaxWidth(), horizontalAlignment = if (ours) Alignment.End else Alignment.Start) {
        Text(text, Modifier
            .padding(start = if (ours) 48.dp else 0.dp, end = if (ours) 0.dp else 48.dp)
            .background(if (ours) colors.primary else Greys.grey5, RoundedCornerShape(18.dp))
            .padding(horizontal = 12.dp, vertical = 8.dp),
            color = if (ours) Color.White else colors.onSurface)
        if (acts.isNotEmpty()) Row(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            // a file's: the system's buttons, take it the one stressed
            acts.forEach { (key, words) ->
                if (key == "accept") Button({ thread { Callview.fileAct(ours, key) } }) { Text(words) }
                else OutlinedButton({ thread { Callview.fileAct(ours, key) } }) { Text(words, color = colors.error) }
            }
        }
    }
}
