// People's faces in the system's look on Android, as Menu.swift's: the
// shape they are shown in (Settings → Внешность: round of 100 a side's half;
// another edge, an oval or a star, by the core's mask), its neon outside
// it, the picture's colours moved apart, the shape's motion; a card's
// picture, their initials, our camera, the no-signal snow under them.
package ru.at.say

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Paint
import android.graphics.Typeface
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Person
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.*
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ru.at.say.core.api.Api
import ru.at.say.core.api.Frames
import ru.at.say.core.api.Watching
import ru.at.say.core.callview.Callview
import ru.at.say.core.menus.Menus
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/** The face's shape and its effects as chosen now (read again as the menu
 *  changes). round: its corners, nil a list's own; large: with its colours
 *  apart, its neon and motion too (a picture in a row stays still, with none).
 *  who: the person shown (their avatar's uid), who may have a look of their
 *  own; "": as everyone. */
class FaceLook(val who: String, val round: Int?, val edge: String, val noise: Int, val split: Float, val neon: Int, val hue: Int, val motion: Int)

@Composable
fun faceLook(who: String, round: Int?, large: Boolean = false): FaceLook {
    @Suppress("UNUSED_EXPRESSION") SayMenu.version // asked again when the menu changed (a knob moved)
    return FaceLook(who, round, Callview.faceEdge(who), Callview.faceNoise(who).toInt(), if (large) Callview.faceSplit(who).toFloat() else 0f,
        if (large) Callview.faceNeon(who).toInt() else 0, Callview.faceHue(who).toInt(), if (large) Callview.faceMotion(who).toInt() else 0)
}

/** A picture's colours apart, by points: its three lights, the one to the
 *  left, the one staying, the one to the right, each red, green, blue. */
class SplitLights(val who: String, val by: Float) {
    val lights = (0 until 3).map { i -> Color((0 until 3).map { Callview.faceSplitColour(who, i.toLong(), it.toLong()).toFloat() }.let { Color(it[0], it[1], it[2]) }.value) }
}

val LocalSplit = compositionLocalOf<SplitLights?> { null }

/** In black and white points so large, 0: not (FillingImage). */
val LocalNoise = compositionLocalOf { 0 }

/** The neon's room outside the picture, all around. */
private val glowMargin = 14.dp

/** content in the face's shape (look), its neon around it, its edge in motion. */
@Composable
fun FaceShaped(look: FaceLook, modifier: Modifier = Modifier, content: @Composable BoxScope.() -> Unit) {
    val round = look.round
    if (round == null) {
        Box(modifier.clip(RoundedCornerShape(8.dp)), content = content)
        return
    }
    val moving = look.motion > 0 && (look.neon > 0 || look.edge.isNotEmpty())
    val at by produceState(0.0, moving, look.motion) {
        if (!moving) { value = 0.0; return@produceState }
        val began = System.nanoTime()
        while (true) {
            value = max(0.001, (System.nanoTime() - began) / 1e9 * look.motion / 40)
            kotlinx.coroutines.delay(83) // 12 a second, as the iPhone's
        }
    }
    val margin = with(LocalDensity.current) { glowMargin.toPx() }
    Box(modifier.drawWithContent {
        drawContent()
        if (look.neon > 0) FaceImage.glow(look, round, at, size, margin)?.let { (img, m) ->
            drawImage(img, dstOffset = IntOffset(-m, -m), dstSize = IntSize(size.width.roundToInt() + 2 * m, size.height.roundToInt() + 2 * m))
        }
    }) {
        val shaped = if (look.edge.isEmpty()) Modifier.clip(RoundedCornerShape(percent = round / 2))
        else Modifier.graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }.drawWithContent {
            drawContent()
            FaceImage.mask(look.edge, round, at, size)?.let {
                drawImage(it, dstSize = IntSize(size.width.roundToInt(), size.height.roundToInt()), blendMode = BlendMode.DstIn)
            }
        }
        CompositionLocalProvider(LocalNoise provides look.noise, LocalSplit provides if (look.split > 0) SplitLights(look.who, look.split) else null) {
            Box(Modifier.matchParentSize().then(shaped), content = content)
        }
    }
}

/** A shape's mask, or its neon outline, as the core draws it (look.Edge):
 *  small, kept while still, and stretched. */
private object FaceImage {
    private val kept = LruCache<String, ImageBitmap>(24)

    /** Its pixels for size: at most 720 along the longer side, 256 in motion
     *  (each drawn anew). */
    private fun pixels(size: Size, at: Double): Pair<Int, Int> {
        val most = if (at > 0) 256f else 720f
        val k = min(1f, most / max(size.width, size.height))
        return Pair(max(1, (size.width * k).roundToInt()), max(1, (size.height * k).roundToInt()))
    }

    fun mask(edge: String, round: Int, at: Double, size: Size): ImageBitmap? {
        if (size.width <= 0 || size.height <= 0) return null
        val (w, h) = pixels(size, at)
        val key = "$edge|${w}x$h|$round"
        if (at == 0.0) kept.get(key)?.let { return it }
        val img = bitmap(Callview.faceMask(edge, w.toLong(), h.toLong(), round.toLong(), at), w, h) ?: return null
        if (at == 0.0) kept.put(key, img)
        return img
    }

    /** The neon around the picture and its margin, in the view's pixels. */
    fun glow(look: FaceLook, round: Int, at: Double, size: Size, margin: Float): Pair<ImageBitmap, Int>? {
        if (size.width <= 0 || size.height <= 0) return null
        val outer = Size(size.width + 2 * margin, size.height + 2 * margin)
        val (w, h) = pixels(outer, at)
        val m = (margin * w / outer.width).roundToInt()
        val key = "glow|${look.edge}|${w}x$h|$round|${look.neon}|${look.hue}"
        val img = (if (at == 0.0) kept.get(key) else null)
            ?: bitmap(Callview.faceGlow(look.who, look.edge, w.toLong(), h.toLong(), m.toLong(), round.toLong(), look.hue.toLong(), look.neon.toLong(), at), w, h)
                ?.also { if (at == 0.0) kept.put(key, it) }
            ?: return null
        return Pair(img, margin.roundToInt())
    }
}

/** RGBA pixels (premultiplied) as a picture. */
fun bitmap(rgba: ByteArray?, w: Int, h: Int): ImageBitmap? {
    if (rgba == null || w <= 0 || h <= 0 || rgba.size != w * h * 4) return null
    val b = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
    b.copyPixelsFromBuffer(java.nio.ByteBuffer.wrap(rgba))
    return b.asImageBitmap()
}

/** An image in blue noise (look.Noised), filling w by h pixels: a pixel for
 *  each of its points, and a point's side. */
private class Noised(val w: Int, val h: Int, val image: ImageBitmap, val dot: Int) {
    companion object {
        fun of(image: ImageBitmap, w: Int, h: Int, noise: Int): Noised? {
            if (w <= 0 || h <= 0) return null
            val dot = max(1, Callview.faceNoiseDot(w.toLong(), h.toLong(), noise.toLong()).toInt())
            val cols = (w + dot - 1) / dot
            val rows = (h + dot - 1) / dot
            val b = Bitmap.createBitmap(cols, rows, Bitmap.Config.ARGB_8888)
            val k = max(cols.toFloat() / image.width, rows.toFloat() / image.height)
            val left = (cols - image.width * k) / 2
            val top = (rows - image.height * k) / 2
            android.graphics.Canvas(b).drawBitmap(image.asAndroidBitmap(), null,
                android.graphics.RectF(left, top, cols - left, rows - top), Paint(Paint.FILTER_BITMAP_FLAG))
            val pixels = ByteArray(cols * rows * 4)
            b.copyPixelsToBuffer(java.nio.ByteBuffer.wrap(pixels))
            val out = bitmap(Callview.faceNoised(pixels, cols.toLong(), rows.toLong()), cols, rows) ?: return null
            return Noised(w, h, out, dot)
        }
    }
}

/** An image filling its place, cut to its middle, in blue noise and its
 *  colours apart as the shape it is in says (LocalNoise, LocalSplit). */
@Composable
fun FillingImage(picture: ImageBitmap, modifier: Modifier = Modifier, smooth: Boolean = true) {
    val split = LocalSplit.current
    val noise = LocalNoise.current
    val quality = if (smooth && noise == 0) FilterQuality.Medium else FilterQuality.None
    val made = remember(picture, noise) { arrayOfNulls<Noised>(1) } // drawn again as large: not made again
    Canvas(modifier.fillMaxSize().graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }) {
        val noised = if (noise == 0) null else {
            val w = size.width.roundToInt()
            val h = size.height.roundToInt()
            made[0]?.takeIf { it.w == w && it.h == h } ?: Noised.of(picture, w, h, noise)?.also { made[0] = it }
        }
        val image = noised?.image ?: picture
        val k = noised?.dot?.toFloat() ?: max(size.width / image.width, size.height / image.height)
        val dw = image.width * k
        val dh = image.height * k
        val at = if (noised != null) Offset.Zero else Offset((size.width - dw) / 2, (size.height - dh) / 2)
        if (split == null) {
            fill(image, at, Size(dw, dh), null, BlendMode.SrcOver, quality)
            return@Canvas
        }
        // Each light a little larger, so that it still reaches the sides.
        val d = split.by * density
        val dy = d * dh / dw
        split.lights.forEachIndexed { i, light ->
            fill(image, Offset(at.x - d + (i - 1) * d, at.y - dy), Size(dw + 2 * d, dh + 2 * dy),
                ColorFilter.tint(light, BlendMode.Modulate), if (i == 0) BlendMode.Src else BlendMode.Plus, quality)
        }
    }
}

private fun DrawScope.fill(image: ImageBitmap, at: Offset, size: Size, filter: ColorFilter?, blend: BlendMode, quality: FilterQuality) {
    drawImage(image, IntOffset.Zero, IntSize(image.width, image.height),
        IntOffset(at.x.roundToInt(), at.y.roundToInt()), IntSize(size.width.roundToInt(), size.height.roundToInt()),
        colorFilter = filter, blendMode = blend, filterQuality = quality)
}

/** A person with no picture: their initials (letters high), or with none a
 *  figure, white on grey; drawn as a picture where its colours go apart. */
@Composable
fun Initials(text: String?, letters: Float) {
    val split = LocalSplit.current
    if (split == null && LocalNoise.current == 0) {
        Box(Modifier.fillMaxSize().background(Grey), contentAlignment = Alignment.Center) {
            if (!text.isNullOrEmpty()) Text(text, color = Color.White, fontWeight = FontWeight.SemiBold, fontSize = letters.sp, maxLines = 1)
            else Icon(Icons.Filled.Person, null, Modifier.fillMaxSize(0.45f), tint = Color.White)
        }
        return
    }
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val px = with(LocalDensity.current) { Pair(maxWidth.roundToPx(), maxHeight.roundToPx()) }
        val k = LocalDensity.current.density
        val img = remember(text, px) { initialsPicture(text, px.first, px.second, letters * k) }
        if (img != null) FillingImage(img)
    }
}

private val Grey = Color(0xFF8E8E93)

private fun initialsPicture(text: String?, w: Int, h: Int, letters: Float): ImageBitmap? {
    if (w <= 0 || h <= 0) return null
    val b = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
    val c = android.graphics.Canvas(b)
    c.drawColor(Grey.toArgb())
    val p = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = android.graphics.Color.WHITE
        textSize = letters
        typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
        textAlign = Paint.Align.CENTER
    }
    val t = text?.ifEmpty { null } ?: "•"
    c.drawText(t, w / 2f, h / 2f - (p.descent() + p.ascent()) / 2, p)
    return b.asImageBitmap()
}

/** A card's picture, cut to its middle, width x height pixels; kept. */
object CardPhoto {
    private val kept = LruCache<String, ImageBitmap>(64)

    fun of(a: MenuItem.Avatar, w: Int, h: Int): ImageBitmap? {
        val tag = a.tag
        if (tag.isNullOrEmpty() || w <= 0 || h <= 0) return null
        val key = "${a.uid}/$tag/${w}x$h"
        kept.get(key)?.let { return it }
        val data = Menus.photo(a.uid, tag) ?: return null
        val card = BitmapFactory.decodeByteArray(data, 0, data.size) ?: return null
        val k = max(w.toFloat() / card.width, h.toFloat() / card.height)
        val cw = (w / k).toInt().coerceIn(1, card.width)
        val ch = (h / k).toInt().coerceIn(1, card.height)
        var cut = Bitmap.createBitmap(card, (card.width - cw) / 2, (card.height - ch) / 2, cw, ch)
        while (cut.width >= 2 * w && cut.height >= 2 * h) { // by halves: every point counts
            cut = Bitmap.createScaledBitmap(cut, cut.width / 2, cut.height / 2, true)
        }
        val out = Bitmap.createScaledBitmap(cut, w, h, true).asImageBitmap()
        kept.put(key, out)
        return out
    }
}

/** Keep a fixed sidebar slot, with its original corners until a style is chosen. */
@Composable
fun AvatarView(a: MenuItem.Avatar, side: Dp, sidebar: Boolean = false) {
    val round = Callview.faceRound(a.uid, if (sidebar) -1L else 100L).toInt()
    val look = faceLook(a.uid, round.takeIf { it >= 0 })
    val ratio = Callview.faceRatio(a.uid, 1.0).toFloat()
    val w = side * min(1f, ratio)
    val h = w / ratio
    val px = with(LocalDensity.current) { Pair(w.roundToPx(), h.roundToPx()) }
    val photo = remember(a.uid, a.tag, px) { CardPhoto.of(a, px.first, px.second) }
    Box(if (sidebar) Modifier.size(side) else Modifier, contentAlignment = Alignment.Center) {
        FaceShaped(look, Modifier.size(w, h)) {
            if (photo != null) FillingImage(photo) else Initials(a.initials, 14f)
        }
    }
}

/** The portrait on a contact's card: in the face's shape, at most 240 wide;
 *  busy (another picture being put): a spinner over it. */
@Composable
fun PictureView(a: MenuItem.Avatar?, busy: Boolean = false) {
    if (a?.uid == "pairing:qr") {
        val code = remember(a.tag) {
            Menus.photo(a.uid, a.tag ?: "")?.let { BitmapFactory.decodeByteArray(it, 0, it.size)?.asImageBitmap() }
        }
        if (code != null) androidx.compose.foundation.Image(
            bitmap = code, contentDescription = "QR", modifier = Modifier.size(288.dp),
            filterQuality = FilterQuality.None
        )
        return
    }
    val who = a?.uid ?: ""
    val look = faceLook(who, Callview.faceRound(who, 100).toInt(), large = true)
    val ratio = Callview.faceRatio(who, 1.0).toFloat()
    val w = 240.dp * min(1f, ratio)
    val h = w / ratio
    val px = with(LocalDensity.current) { Pair(w.roundToPx() * 2, h.roundToPx() * 2) }
    val photo = remember(a?.uid, a?.tag, px) { a?.let { CardPhoto.of(it, px.first, px.second) } }
    FaceShaped(look, Modifier.padding(vertical = 8.dp).size(w, h)) {
        if (photo != null) FillingImage(photo) else Initials(a?.initials, h.value * 0.35f)
        if (busy) Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.5f)), contentAlignment = Alignment.Center) {
            CircularProgressIndicator(color = Color.White)
        }
    }
}

/** Our video while shown (the camera covered as ghost mode covers it, Face
 *  shape's as it is), in the shape people are shown in, as large as a card's
 *  picture; whole (a picture is taken from it): its middle square. No frames
 *  yet, or no camera: the snow, as in a call. */
@Composable
fun OwnVideo(whole: Boolean) {
    val ratio = if (whole) 1f else Callview.faceRatio("", 1.0).toFloat()
    val round = Callview.faceRound("", -1).toInt() // -1: none chosen, the list's own corners
    val look = faceLook("", if (whole || round < 0) null else round, large = true)
    var frame by remember { mutableStateOf<ImageBitmap?>(null) }
    DisposableEffect(Unit) {
        val main = Handler(Looper.getMainLooper())
        var on = true
        val w: Watching = Api.watchOwn(object : Frames {
            override fun frame(width: Long, height: Long, rgba: ByteArray?) {
                val b = bitmap(rgba, width.toInt(), height.toInt()) ?: return
                main.post { if (on) frame = b }
            }
        })
        onDispose { on = false; w.stop() }
    }
    val width = 240.dp * min(1f, ratio)
    FaceShaped(look, Modifier.size(width, width / ratio)) {
        Box(Modifier.fillMaxSize().background(Color.Black)) { // as a call's video is shown: black, in the shape too
            val f = frame
            if (f != null) FillingImage(f) else Snow()
        }
    }
}

/** The no-signal snow (the core's, as Say's window draws it): at the peer's
 *  video's pixels, new at each of the screen's frames. */
@Composable
fun Snow() {
    val w = Api.VideoWidth.toInt()
    val h = Api.VideoHeight.toInt()
    val img by produceState<ImageBitmap?>(null) {
        while (true) {
            withFrameNanos { }
            value = bitmap(Api.noise(w.toLong(), h.toLong()), w, h)
        }
    }
    img?.let { FillingImage(it, smooth = false) }
}
