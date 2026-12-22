// Say for Android: the Go core (ru.at.say.core.api.Api, gomobile) in two
// looks, as on the iPhone: Say's window, as on a computer
// (ru.at.say.core.window.Window: the classic look, drawn by the same
// compositor in OpenGL ES on a GLSurfaceView), or the system's in Material 3
// (Menu.kt, Join.kt); around them the native parts a phone needs: the
// keyboard, the system's bars, a file chosen, the clipboard, FCM's wake.
package ru.at.say

import android.Manifest
import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.ActivityInfo
import android.net.Uri
import android.opengl.GLSurfaceView
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import android.text.InputType
import android.view.Choreographer
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.WindowInsets
import android.view.inputmethod.BaseInputConnection
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputMethodManager
import androidx.core.app.NotificationCompat
import androidx.core.content.FileProvider
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import ru.at.say.core.api.Api
import ru.at.say.core.api.Events
import ru.at.say.core.callview.Callview
import ru.at.say.core.lang.Lang
import ru.at.say.core.menus.Menus
import ru.at.say.core.menuview.Menuview
import ru.at.say.core.window.Canvas
import ru.at.say.core.window.Window
import java.io.File
import javax.microedition.khronos.egl.EGL10
import javax.microedition.khronos.egl.EGLConfig
import javax.microedition.khronos.egl.EGLDisplay
import javax.microedition.khronos.egl.EGLSurface
import javax.microedition.khronos.opengles.GL10
import kotlin.concurrent.thread

/** The Go core: started once, its key in the app's own folder; then the
 *  menu, its words in the phone's languages, the look chosen, as the
 *  iPhone's app. */
object Core : Events {
    var inCall by mutableStateOf(false)            // a call's sound runs
    var ring by mutableStateOf<Ring?>(null)        // a call coming in, not answered yet
    var failure by mutableStateOf<String?>(null)   // why the core did not start (nil: it did)
    private var started = false
    private val menu = java.util.concurrent.CountDownLatch(1) // the menu is there (Menus.startMenu)
    private val main = Handler(Looper.getMainLooper())

    @Synchronized fun start(app: Application) {
        if (started) return
        started = true
        SayMenu.app = app
        Look.read(app)
        Joining.watch()
        thread {
            try {
                val contacts = app.filesDir.resolve("Contacts")
                contacts.mkdirs()
                Api.configure(Menuview.settings(app.filesDir.path, contacts.path))
                // The menu first, its words in the phone's language: the node's
                // way into the network is shown meanwhile.
                val locales = app.resources.configuration.locales
                Lang.setLanguages((0 until locales.size()).joinToString(",") { locales[it].toLanguageTag() })
                Menus.setClipboard(SayMenu)
                // The phone's address book and a folder of cards chosen in the
                // system: the app alone reaches them (Book.kt, Cards.kt).
                PhoneBook.app = app
                Api.setAddressBook(PhoneBook)
                Cards.start(app)
                Menus.setPhone(Cards)
                Menus.startMenu()
                menu.countDown()
                SayMenu.listen() // the native lists hear it (Say's own look: Look unlistens them)
                Look.start(app.filesDir.path)
                Callview.startJoin() // Say's first screen, in either look: into the network (the first start's steps over it)
                // The first start's steps before anything of the network: no
                // node, no peers, no relay, no permissions until they are done.
                Menus.waitWall()
                Api.start()
                Api.setDownloads(app.getExternalFilesDir(null)?.resolve("Downloads")?.path ?: app.filesDir.resolve("Downloads").path)
                Api.setVideo(CallFrames)
                Api.listen(this)
                CallModel.start() // the call's screen (Call.kt)
            } catch (e: Exception) {
                main.post { failure = e.message ?: e.toString() }
            }
        }
    }

    /** Until the first start's steps are done. The menu first: without it
     *  Menus.waitWall has no steps to wait for. */
    fun waitWall() {
        menu.await()
        Menus.waitWall()
    }

    fun register(token: String) = thread {
        try {
            waitWall() // nothing to the relay before the first start's steps are done
            Api.waitReady(60)
            Api.registerPush("fcm", token, false)
        } catch (_: Exception) {
        }
    }

    /** The answer to the call ringing, given once (a second would answer
     *  the next call: api.Answer's, given early). */
    fun answer(yes: Boolean, ghost: Boolean) {
        if (ring == null) return
        ring = null
        Ringer.hide(SayMenu.app)
        thread { Api.answer(yes, ghost) }
    }

    // The core's events (any thread): the call's screen shows it.
    override fun ringing(who: String, host: String, video: Boolean, peerGhost: Boolean, ghostFirst: Boolean) {
        val r = Ring(org.json.JSONObject(Callview.ring(who, host, peerGhost)))
        main.post {
            ring = r
            Ringer.show(SayMenu.app, r)
        }
    }

    override fun ringingOver() = main.post {
        ring = null
        Ringer.hide(SayMenu.app)
    }.let {}
    override fun callStarting(host: String) {}
    override fun callStarted(host: String) = main.post { inCall = true }.let {}
    override fun callEnded(host: String) = main.post { inCall = false }.let {}
}

/** The menu's copies on the system's clipboard. */
class Copies(private val app: Context) {
    private val board get() = app.getSystemService(ClipboardManager::class.java)
    fun copy(text: String) = board.setPrimaryClip(ClipData.newPlainText("Say", text))
    fun copyFile(path: String) {
        val uri = FileProvider.getUriForFile(app, "ru.at.say.files", File(path))
        board.setPrimaryClip(ClipData.newUri(app.contentResolver, "Say", uri))
    }
}

class SayApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Core.start(this)
        FirebaseMessaging.getInstance().token.addOnSuccessListener { Core.register(it) }
    }
}

/** Say: its window (the classic look), or the system's look's screens. */
class MainActivity : ComponentActivity(), ru.at.say.core.window.Events {
    private var canvas: SayCanvas? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        PhoneBook.activity = java.lang.ref.WeakReference(this)
        enableEdgeToEdge()
        // Under the camera's cutout too: both looks draw to the screen's edges
        // (the classic one's views begin under it, Window.safe).
        window.attributes = window.attributes.apply {
            layoutInDisplayCutoutMode = android.view.WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
        }
        window.colorMode = ActivityInfo.COLOR_MODE_WIDE_COLOR_GAMUT // Say's colours in Display P3, as the Mac's
        // The permissions a call needs, once the first start's steps are done.
        thread {
            Core.waitWall()
            runOnUiThread {
                requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO, Manifest.permission.CAMERA,
                    Manifest.permission.POST_NOTIFICATIONS), 1)
            }
        }
        intent?.data?.let { SayMenu.open(it) }
        answered(intent)
        // A call coming in shows its answers over the lock, the screen lit.
        setShowWhenLocked(true)
        setTurnScreenOn(true)
        setContent { SayTheme { Root() } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        intent.data?.let { SayMenu.open(it) } // a say: link, a card's file
        answered(intent)
    }

    /** A call taken from its notification (Ringer): plainly or in ghost mode. */
    private fun answered(intent: Intent?) {
        when (intent?.getStringExtra(Ringer.ANSWER)) {
            Ringer.ACCEPT -> Core.answer(true, false)
            Ringer.GHOST -> Core.answer(true, true)
        }
        intent?.removeExtra(Ringer.ANSWER)
    }

    override fun onResume() {
        super.onResume()
        canvas?.onResume()
        Api.syncCardsFolder() // what changed in the folder of cards meanwhile
    }
    override fun onPause() { canvas?.onPause(); super.onPause() }

    /** Say's window, or the call's screen, or the menu. */
    @Composable
    private fun Root() {
        val f = Core.failure
        @Suppress("UNUSED_EXPRESSION") SayMenu.version // drawn again as the menu changes
        val walled = Menus.walled() // the first start's steps, as they are now (drawn or not)
        when {
            f != null -> FailView(f) // the core did not start: why, in either look
            Look.classic -> Box(Modifier.fillMaxSize()) { // a call coming in: its answers over Say's window
                ClassicView()
                Core.ring?.let { if (!Core.inCall) RingView(it) }
            }
            Core.ring != null && !Core.inCall -> RingView(Core.ring!!)
            Core.inCall || SayMenu.dialing -> CallScreen()
            Joining.now != null && !walled -> JoinView(Joining.now!!) // the first start's steps over it
            else -> MenuScreen()
        }
    }

    /** Say's window on the whole screen (SayCanvas); the system's bars over it.
     *  Out of sight it is closed (Window.close): nothing runs, what it kept is freed. */
    @Composable
    private fun ClassicView() {
        BackHandler { Window.key(0x1b) } // Back: Say's Esc (a menu's column back, a field left)
        DisposableEffect(Unit) { // the status bar's icons light on Say's black
            DarkBars.over(window)
            onDispose { DarkBars.gone(window) }
        }
        AndroidView(factory = { context ->
            SayCanvas(context).also {
                canvas = it
                val tablet = resources.configuration.smallestScreenWidthDp >= WIDE
                Window.show(this, !tablet) // a phone's call: the views one under the other
            }
        }, modifier = Modifier.fillMaxSize(), onRelease = {
            it.onPause()
            if (canvas === it) canvas = null
            Window.close()
        })
    }

    // What Say's window asks.
    override fun keyboard(up: Boolean) = runOnUiThread { canvas?.keyboard(up) }

    override fun choose(kind: String) = runOnUiThread {
        if (kind == "folder") return@runOnUiThread startActivityForResult(Intent(Intent.ACTION_OPEN_DOCUMENT_TREE), FOLDER)
        val pick = Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE)
            .setType(if (kind == "image") "image/*" else "*/*")
        startActivityForResult(pick, CHOOSE)
    }

    @Deprecated("The file chosen")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (requestCode == FOLDER) return Window.chosen(if (resultCode == RESULT_OK) data?.data?.toString() ?: "" else "")
        if (requestCode != CHOOSE) return super.onActivityResult(requestCode, resultCode, data)
        val uri = data?.data
        if (resultCode != RESULT_OK || uri == null) return Window.chosen("")
        thread { Window.chosen(Attachment.copy(this, uri) ?: "") }
    }

    /** The access to the address book, answered (PhoneBook.ask). */
    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == PhoneBook.REQUEST) PhoneBook.answered(grantResults)
    }

    companion object {
        const val CHOOSE = 1
        const val FOLDER = 3
    }
}

/** Why Say cannot go on: its heading, the error. */
@Composable
fun FailView(error: String) {
    Column(Modifier.fillMaxSize().padding(24.dp), verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally) {
        Icon(Icons.Filled.Warning, null, Modifier.size(44.dp), tint = MaterialTheme.colorScheme.error)
        Spacer(Modifier.height(16.dp))
        Text(Callview.failure(), style = MaterialTheme.typography.headlineSmall)
        Spacer(Modifier.height(16.dp))
        Text(error, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
    }
}

/** The view Say's window is drawn on: OpenGL ES 3, a frame when Say asks
 *  (Canvas.render); fingers, keys and the keyboard go to Say's window. */
class SayCanvas(context: Context) : GLSurfaceView(context), Canvas {
    private var width = 0
    private var height = 0
    private var held = false // a finger down: Hold as the display's frames go

    init {
        setEGLContextClientVersion(3)
        setEGLWindowSurfaceFactory(WideSurfaces)
        preserveEGLContextOnPause = true
        setRenderer(object : Renderer {
            override fun onSurfaceCreated(gl: GL10?, config: EGLConfig?) = Window.lost()
            override fun onSurfaceChanged(gl: GL10?, w: Int, h: Int) {
                width = w; height = h
                Window.layout(w.toLong(), h.toLong(), resources.displayMetrics.density.toDouble())
            }
            override fun onDrawFrame(gl: GL10?) = Window.frame(width.toLong(), height.toLong())
        })
        renderMode = RENDERMODE_WHEN_DIRTY
        isFocusable = true
        isFocusableInTouchMode = true
        Window.view(this)
        setOnApplyWindowInsetsListener { _, insets ->
            val top = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout()).top
            Window.safe(top.toLong())
            Window.lift(insets.getInsets(WindowInsets.Type.ime()).bottom.toLong())
            insets
        }
    }

    override fun render() = requestRender()

    override fun onTouchEvent(e: MotionEvent): Boolean {
        val kind = when (e.actionMasked) {
            MotionEvent.ACTION_DOWN -> "down"
            MotionEvent.ACTION_MOVE -> "move"
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> "up"
            else -> return true
        }
        Window.touch(kind, e.x.toLong(), e.y.toLong())
        held = kind != "up"
        if (kind == "down") Choreographer.getInstance().postFrameCallback(hold)
        return true
    }

    private val hold = object : Choreographer.FrameCallback {
        override fun doFrame(frameTimeNanos: Long) {
            if (!held) return
            Window.hold()
            Choreographer.getInstance().postFrameCallback(this)
        }
    }

    fun keyboard(up: Boolean) {
        val keys = context.getSystemService(InputMethodManager::class.java)
        if (up) {
            requestFocus()
            keys.showSoftInput(this, 0)
        } else {
            keys.hideSoftInputFromWindow(windowToken, 0)
        }
    }

    // The keyboard as a terminal's keys: each character typed, Backspace,
    // Enter; a hardware keyboard's arrows and Esc too (say/keys).
    override fun onCheckIsTextEditor() = true

    override fun onCreateInputConnection(info: EditorInfo): InputConnection {
        info.inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
        info.imeOptions = EditorInfo.IME_FLAG_NO_EXTRACT_UI or EditorInfo.IME_ACTION_SEND
        return object : BaseInputConnection(this, false) {
            override fun commitText(text: CharSequence, newCursorPosition: Int): Boolean {
                text.codePoints().forEach { Window.key(if (it == '\n'.code) 13 else it) }
                return true
            }
            override fun deleteSurroundingText(before: Int, after: Int): Boolean {
                repeat(maxOf(1, before)) { Window.key(0x7f) }
                return true
            }
            override fun performEditorAction(action: Int): Boolean { Window.key(13); return true }
            override fun sendKeyEvent(e: KeyEvent): Boolean {
                if (e.action == KeyEvent.ACTION_DOWN) onKeyDown(e.keyCode, e)
                return true
            }
        }
    }

    override fun onKeyDown(keyCode: Int, e: KeyEvent): Boolean {
        val key = when (keyCode) {
            KeyEvent.KEYCODE_DPAD_UP -> 0xF700
            KeyEvent.KEYCODE_DPAD_DOWN -> 0xF701
            KeyEvent.KEYCODE_DPAD_LEFT -> 0xF702
            KeyEvent.KEYCODE_DPAD_RIGHT -> 0xF703
            KeyEvent.KEYCODE_ESCAPE -> 0x1b
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER -> 13
            KeyEvent.KEYCODE_DEL -> 0x7f
            KeyEvent.KEYCODE_BACK -> return super.onKeyDown(keyCode, e)
            else -> e.unicodeChar
        }
        if (key == 0) return super.onKeyDown(keyCode, e)
        Window.key(key)
        return true
    }
}

/** The window's surface in Display P3 where the phone has it (Say's colours
 *  as the Mac's and the iPhone's), else the usual one. */
object WideSurfaces : GLSurfaceView.EGLWindowSurfaceFactory {
    private const val COLORSPACE = 0x309D // EGL_GL_COLORSPACE_KHR
    private const val P3 = 0x3490 // EGL_GL_COLORSPACE_DISPLAY_P3_PASSTHROUGH_EXT

    override fun createWindowSurface(egl: EGL10, display: EGLDisplay, config: EGLConfig, window: Any): EGLSurface? {
        val exts = egl.eglQueryString(display, EGL10.EGL_EXTENSIONS) ?: ""
        if ("EGL_EXT_gl_colorspace_display_p3_passthrough" in exts) {
            val s = try {
                egl.eglCreateWindowSurface(display, config, window, intArrayOf(COLORSPACE, P3, EGL10.EGL_NONE))
            } catch (_: Exception) { null }
            if (s != null && s != EGL10.EGL_NO_SURFACE) return s
        }
        return egl.eglCreateWindowSurface(display, config, window, null)
    }

    override fun destroySurface(egl: EGL10, display: EGLDisplay, surface: EGLSurface) {
        egl.eglDestroySurface(display, surface)
    }
}

/** FCM: a new token goes to the relay; a wake starts the core, which takes
 *  the call: it rings as any other (Core.ringing, Ringer). */
class Wake : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        Core.start(application)
        Core.register(token)
    }

    override fun onMessageReceived(message: RemoteMessage) = Core.start(application)
}
