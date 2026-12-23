// The system look's colours and backdrops on Android, the iPhone's
// (Platform.swift, Menu.swift): its greys, light and dark, as a Mac's; the
// system's blue and red; behind a tab's parts (always dark) the guilloché
// of thin horizontal waves (Backdrop), behind a part, a call and the way
// into the network Messages' thread's waves (ThreadBackdrop).
package ru.at.say

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.ui.platform.LocalView
import androidx.core.view.WindowCompat
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import kotlin.math.PI
import kotlin.math.sin

/** The look is dark (the system's, or the parts' always). */
val LocalDark = staticCompositionLocalOf { false }

/** The iPhone's greys: a light look's and a dark one's. */
object Greys {
    private fun pair(light: Float, dark: Float, d: Boolean) = if (d) Color(dark, dark, dark) else Color(light, light, light)
    val grey3 @Composable get() = pair(0.78f, 0.28f, LocalDark.current)
    val grey4 @Composable get() = pair(0.82f, 0.23f, LocalDark.current)
    val grey5 @Composable get() = pair(0.90f, 0.17f, LocalDark.current)
    val page @Composable get() = pair(1f, 0f, LocalDark.current)
    val card @Composable get() = pair(0.95f, 0.11f, LocalDark.current)
    val behindLists @Composable get() = pair(0.95f, 0.11f, LocalDark.current)
    val row @Composable get() = pair(1f, 0.17f, LocalDark.current)
    /** A button that cannot be pressed yet, and its words: darker than what
     *  is behind the pages (lighter in the dark), never see-through
     *  (desk/paint's NotYet). */
    val notYet @Composable get() = if (LocalDark.current) Color(0xFF4C4C50) else Color(0xFFB9BDBC)
    val notYetInk @Composable get() = if (LocalDark.current) Color(0xFFB8B8BD) else Color(0xFF4A4D4C)
    /** A line between a block's rows (the system's separator). */
    val line @Composable get() = if (LocalDark.current) Color(0x99545458) else Color(0x4A3C3C43)
    /** The words of a second rank (the system's secondary label). */
    val secondary @Composable get() = if (LocalDark.current) Color(0x99EBEBF5) else Color(0x993C3C43)
}

/** The status bar's icons: light while anything dark is under them, dark
 *  otherwise. What is dark is counted: of two lists of parts one comes
 *  before the other goes. */
object DarkBars {
    private val under = mutableListOf<android.view.Window>()

    fun over(w: android.view.Window) {
        under += w
        show(w)
    }

    fun gone(w: android.view.Window) {
        under -= w
        show(w)
    }

    private fun show(w: android.view.Window) {
        WindowCompat.getInsetsController(w, w.decorView).isAppearanceLightStatusBars = w !in under
    }
}

/** The system's colours on Android in the iPhone's: its blue, its red, its
 *  greys, light or dark as the system is (dark: always). top: it lies under
 *  the status bar's icons. */
@Composable
fun SayTheme(dark: Boolean = isSystemInDarkTheme(), top: Boolean = true, content: @Composable () -> Unit) {
    val g = { l: Float, d: Float -> if (dark) Color(d, d, d) else Color(l, l, l) }
    val blue = if (dark) Color(0xFF0A84FF) else Color(0xFF007AFF)
    val red = if (dark) Color(0xFFFF453A) else Color(0xFFFF3B30)
    val ink = if (dark) Color.White else Color.Black
    val second = if (dark) Color(0x99EBEBF5) else Color(0x993C3C43)
    val base = if (dark) darkColorScheme() else lightColorScheme()
    val colors = base.copy(
        primary = blue, onPrimary = Color.White, primaryContainer = blue, onPrimaryContainer = Color.White,
        secondary = blue, onSecondary = Color.White,
        secondaryContainer = Color.Transparent, onSecondaryContainer = blue, // a tab chosen: its icon blue, no pill
        tertiary = blue, onTertiary = Color.White,
        error = red, onError = Color.White,
        background = g(1f, 0f), onBackground = ink, surface = g(1f, 0f), onSurface = ink,
        surfaceVariant = g(0.90f, 0.17f), onSurfaceVariant = second,
        surfaceContainerLowest = g(1f, 0f), surfaceContainerLow = g(0.95f, 0.11f), surfaceContainer = g(0.95f, 0.11f),
        surfaceContainerHigh = g(1f, 0.17f), surfaceContainerHighest = g(0.90f, 0.17f),
        surfaceBright = g(1f, 0.17f), surfaceDim = g(0.90f, 0.11f), surfaceTint = Color.Transparent,
        inverseSurface = g(0.17f, 0.95f), inverseOnSurface = if (dark) Color.Black else Color.White, inversePrimary = blue,
        outline = g(0.78f, 0.28f), outlineVariant = if (dark) Color(0x99545458) else Color(0x4A3C3C43),
    )
    val view = LocalView.current
    if (dark && top) DisposableEffect(view) { // the status bar's icons light over it
        val window = (view.context as? android.app.Activity)?.window
        window?.let { DarkBars.over(it) }
        onDispose { window?.let { DarkBars.gone(it) } }
    }
    CompositionLocalProvider(LocalDark provides dark) {
        // The words' colour told: of a clear surface Material takes the chosen
        // tab's (its pill is clear too), blue.
        MaterialTheme(colorScheme = colors) {
            Surface(Modifier.fillMaxSize(), color = Color.Transparent, contentColor = colors.onSurface, content = content)
        }
    }
}

/** The parts' backdrop: two sets of thin horizontal waves in opposite
 *  phase, the second half a step lower, a net of scales, on the system's
 *  background of lists (Menu.swift's Backdrop, BackdropWaves). */
@Composable
fun Backdrop() {
    val ink = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.065f)
    Canvas(Modifier.fillMaxSize().background(Greys.behindLists)) {
        val step = 8.dp.toPx()
        val amp = 5.dp.toPx()
        val wave = 80.dp.toPx()
        val line = Stroke(width = 1f) // one device pixel
        val p = Path()
        for (set in 0..1) {
            var n = -1
            while (n * step < size.height + step) {
                val base = n * step + set * step / 2
                var x = 0f
                p.moveTo(0f, base + amp * sin(set * PI).toFloat())
                while (x < size.width) {
                    x = minOf(x + 2.dp.toPx(), size.width)
                    p.lineTo(x, base + amp * sin(2 * PI * x / wave + set * PI).toFloat())
                }
                n++
            }
        }
        drawPath(p, ink, style = line)
    }
}

/** Messages' thread's backdrop: of each column of 21, wave A at
 *  x = 21·k + a·sin(πy/h), wave B half a column over in opposite phase,
 *  on its grey (Menu.swift's ThreadBackdrop, ThreadWaves). */
@Composable
fun ThreadBackdrop() {
    val dark = LocalDark.current
    Box(Modifier.fillMaxSize().background(if (dark) Color(0.13f, 0.13f, 0.13f) else Color(0xFFDCE1E0))) {
        Canvas(Modifier.fillMaxSize()) {
            val step = 21.dp.toPx()
            val amp = (3.5f * 15 / 22).dp.toPx()
            val cell = (7.5f * 1.618034f).dp.toPx()
            val p = Path()
            var column = -1
            while (column * step <= size.width + step) {
                for (b in 0..1) {
                    val x0 = step * column + b * step / 2
                    val sign = if (b == 0) 1f else -1f
                    p.moveTo(x0, 0f)
                    var y = 0f
                    while (y < size.height) {
                        y = minOf(y + 1.dp.toPx(), size.height)
                        p.lineTo(x0 + sign * amp * sin(PI * y / cell).toFloat(), y)
                    }
                }
                column++
            }
            drawPath(p, if (dark) Color.White.copy(alpha = 0.10f) else Color.Black.copy(alpha = 0.22f), style = Stroke(width = 1f))
        }
    }
}
