// Say's first screen in the system's look on Android, as Join.swift: its
// node coming into the network (the core's model.Join through callview):
// the heading, a line for each step, a check when done, a spinner while
// waited for. It goes when the network is found, after a while without
// it, or at a tap.
package ru.at.say

import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import org.json.JSONObject
import ru.at.say.core.callview.Callview

/** The screen as the core has it, asked again now and then while shown. */
object Joining {
    class Now(val head: String, val lines: List<Pair<String, Boolean>>) {
        override fun equals(other: Any?) = other is Now && other.head == head && other.lines == lines
        override fun hashCode() = head.hashCode()
    }

    var now by mutableStateOf<Now?>(null)
        private set
    private val main = Handler(Looper.getMainLooper())
    private var seen = false // shown once: asked no more after it is over
    private val begun = SystemClock.elapsedRealtime()

    /** Asked from the app's start until it has come and gone, or never came. */
    fun watch() {
        ask()
        if (now == null && (seen || SystemClock.elapsedRealtime() - begun > 30_000)) return
        main.postDelayed(::watch, 300)
    }

    private fun ask() {
        val n = try {
            val o = JSONObject(Callview.joining())
            val a = o.getJSONArray("lines")
            Now(o.optString("head"), (0 until a.length()).map { a.getJSONObject(it).let { l -> l.optString("text") to l.optBoolean("done") } })
        } catch (_: Exception) {
            null
        }
        if (n != now) now = n
        if (n != null) seen = true
    }

    /** The menu at once. */
    fun skip() {
        Callview.joinSkip()
        ask()
    }
}

@Composable
fun JoinView(now: Joining.Now) {
    Box(Modifier.fillMaxSize().clickable { Joining.skip() }) {
        ThreadBackdrop()
        Column(Modifier.fillMaxSize().padding(horizontal = 24.dp), verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally) {
            Text(now.head, style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center)
            Spacer(Modifier.height(20.dp))
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                now.lines.forEach { (text, done) ->
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        if (done) Icon(Icons.Filled.CheckCircle, null, tint = Color(0xFF34C759))
                        else CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                        Text(text, color = if (done) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
    }
}
