// The look chosen on Android, as Look in ClassicWindow.swift: Say's own
// (its window, SayCanvas) or the system's (Material 3: Menu.kt), switched as
// it runs from the settings' Interface, the menu where it was left.
package ru.at.say

import android.content.Context
import android.os.Handler
import android.os.Looper
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import ru.at.say.core.pageview.Pageview
import ru.at.say.core.menuview.Events
import ru.at.say.core.menuview.Menuview

object Look : Events {
    private val main = Handler(Looper.getMainLooper())

    /** Say's own look: read at once (not when the core is up), so the app
     *  does not show one look and then the other. */
    var classic by mutableStateOf(false)
        private set

    fun read(context: Context) { classic = Menuview.chosen(context.filesDir.path) }

    /** Readies the choice (after the core's menu started), kept in dir. */
    fun start(dir: String) {
        Menuview.start(dir, this)
        skin(Menuview.classic())
    }

    /** The look chosen (any thread): Say's window or the native lists shown,
     *  the lists hearing the menu or not. Where the menu goes on, Say decides
     *  (Menuview: model.Switch, as on a computer): at and navigate. */
    override fun skin(classic: Boolean) {
        if (classic) SayMenu.unlisten() else SayMenu.listen()
        main.post { this.classic = classic }
    }

    /** The column the native lists show (its path), for Say's window to go on from. */
    override fun at(): String = Pageview.at()

    /** The native lists at the page path, where Say's window left the menu. */
    override fun navigate(path: String) = Pageview.goTo(path)
}
