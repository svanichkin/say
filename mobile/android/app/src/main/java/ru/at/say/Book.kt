// The phone's address book (ContactsContract) as the Go core reaches it
// (api.AddressBook; the cards as JSON, saycore/contacts/osbook.go): people
// with their names, "about", birthday, picture and Say addresses (links
// say:[host]:port under their labels, as the Mac's Contacts have them: the
// accounts carry them between devices). Say writes only what it changed.
package ru.at.say

import android.Manifest
import android.accounts.Account
import android.app.Activity
import android.content.ContentProviderOperation
import android.content.ContentResolver
import android.content.ContentUris
import android.content.Context
import android.content.pm.PackageManager
import android.database.ContentObserver
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.ContactsContract
import android.provider.ContactsContract.CommonDataKinds.Event
import android.provider.ContactsContract.CommonDataKinds.Nickname
import android.provider.ContactsContract.CommonDataKinds.Note
import android.provider.ContactsContract.CommonDataKinds.Photo
import android.provider.ContactsContract.CommonDataKinds.StructuredName
import android.provider.ContactsContract.CommonDataKinds.Website
import android.provider.ContactsContract.Contacts
import android.provider.ContactsContract.Data
import android.provider.ContactsContract.RawContacts
import android.util.Base64
import org.json.JSONArray
import org.json.JSONObject
import ru.at.say.core.api.AddressBook
import ru.at.say.core.api.Api
import java.io.File
import java.lang.ref.WeakReference
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

object PhoneBook : AddressBook {
    private const val NOT_ASKED = 0L
    private const val GRANTED = 1L
    private const val DENIED = 2L
    const val REQUEST = 2 // the activity's request of the access
    private val ACCESS = arrayOf(Manifest.permission.READ_CONTACTS, Manifest.permission.WRITE_CONTACTS)

    lateinit var app: Context
    var activity = WeakReference<Activity>(null) // the one shown: it asks
    private val main = Handler(Looper.getMainLooper())
    private val prefs get() = app.getSharedPreferences("book", Context.MODE_PRIVATE)
    private val resolver: ContentResolver get() = app.contentResolver

    // ----- The access -----

    private fun allowed() = ACCESS.all { app.checkSelfPermission(it) == PackageManager.PERMISSION_GRANTED }

    override fun status(): Long = when {
        allowed() -> GRANTED
        prefs.getBoolean("asked", false) -> DENIED
        else -> NOT_ASKED
    }

    @Volatile private var answer: CountDownLatch? = null

    /** Asks the user (never on the main thread: it waits for the answer). */
    @Synchronized override fun ask(): Boolean {
        if (allowed()) return true
        val a = activity.get() ?: return false
        val latch = CountDownLatch(1)
        answer = latch
        main.post { a.requestPermissions(ACCESS, REQUEST) }
        latch.await(2, TimeUnit.MINUTES)
        answer = null
        return allowed()
    }

    /** The answer (the activity's); none given (another question was up): not asked. */
    fun answered(results: IntArray) {
        if (results.isNotEmpty()) prefs.edit().putBoolean("asked", true).apply()
        answer?.countDown()
    }

    // ----- Read -----

    /** A row of a card's data; data: DATA1, DATA2… as the kinds name them. */
    private class Row(val id: Long, val raw: Long, val kind: String, val data: Array<String?>) {
        operator fun get(column: String) = data[COLUMNS.indexOf(column)]
    }

    private class Card(val id: Long, val shown: String, val photo: Boolean, val nameRaw: Long) {
        val rows = mutableListOf<Row>()
        fun of(kind: String) = rows.filter { it.kind == kind }
        val name get() = of(StructuredName.CONTENT_ITEM_TYPE).let { n -> n.firstOrNull { it.raw == nameRaw } ?: n.firstOrNull() }
        val given get() = name?.get(StructuredName.GIVEN_NAME) ?: ""
        val family get() = name?.get(StructuredName.FAMILY_NAME) ?: ""
        val middle get() = name?.get(StructuredName.MIDDLE_NAME) ?: ""
        val nick get() = first(Nickname.CONTENT_ITEM_TYPE, Nickname.NAME)
        val note get() = first(Note.CONTENT_ITEM_TYPE, Note.NOTE)
        val birthday get() = birthdays.firstNotNullOfOrNull { day(it) } ?: ""
        val birthdays get() = of(Event.CONTENT_ITEM_TYPE).filter { it[Event.TYPE] == Event.TYPE_BIRTHDAY.toString() }
        val says get() = of(Website.CONTENT_ITEM_TYPE).filter { isSay(it[Website.URL]) }
        private fun first(kind: String, column: String) = of(kind).firstNotNullOfOrNull { r -> r[column]?.takeIf { it.isNotBlank() } } ?: ""
    }

    private val COLUMNS = listOf("data1", "data2", "data3", "data4", "data5")
    private val DAY = Regex("""(\d{4}|-)-\d{2}-\d{2}""") // with a year, or --MM-DD

    /** The birthday as Say reads it (null: written some other way, left alone). */
    private fun day(r: Row) = r[Event.START_DATE]?.trim()?.take(10)?.takeIf { DAY.matches(it) }
    private fun isSay(url: String?) = url?.trim()?.startsWith("say:", ignoreCase = true) == true

    private fun label(r: Row) = when (r[Website.TYPE]?.toIntOrNull()) {
        Website.TYPE_CUSTOM -> r[Website.LABEL] ?: ""
        Website.TYPE_HOME -> "home"
        Website.TYPE_WORK -> "work"
        else -> ""
    }

    /** The cards by their ids: every one, or one alone. */
    private fun cards(only: Long? = null): Map<Long, Card> {
        val all = LinkedHashMap<Long, Card>()
        val columns = arrayOf(Contacts._ID, Contacts.DISPLAY_NAME_PRIMARY, Contacts.PHOTO_ID, Contacts.NAME_RAW_CONTACT_ID)
        resolver.query(Contacts.CONTENT_URI, columns, only?.let { "${Contacts._ID}=$it" }, null, null)?.use { c ->
            while (c.moveToNext()) all[c.getLong(0)] = Card(c.getLong(0), c.getString(1) ?: "", !c.isNull(2), c.getLong(3))
        } ?: throw IllegalStateException("the address book gives nothing")
        val kinds = "(${Data.MIMETYPE} IN (?,?,?,?) OR (${Data.MIMETYPE}=? AND ${Website.URL} LIKE 'say:%'))"
        val args = arrayOf(StructuredName.CONTENT_ITEM_TYPE, Nickname.CONTENT_ITEM_TYPE, Note.CONTENT_ITEM_TYPE,
            Event.CONTENT_ITEM_TYPE, Website.CONTENT_ITEM_TYPE)
        resolver.query(Data.CONTENT_URI, arrayOf(Data._ID, Data.CONTACT_ID, Data.RAW_CONTACT_ID, Data.MIMETYPE) + COLUMNS,
            kinds + (only?.let { " AND ${Data.CONTACT_ID}=$it" } ?: ""), args, "${Data.IS_SUPER_PRIMARY} DESC, ${Data._ID}")?.use { c ->
            while (c.moveToNext()) {
                all[c.getLong(1)]?.rows?.add(Row(c.getLong(0), c.getLong(2), c.getString(3), Array(COLUMNS.size) { c.getString(4 + it) }))
            }
        }
        return all
    }

    override fun read(): String {
        val out = JSONObject()
        val people = JSONArray()
        try {
            for (c in cards().values) people.put(JSONObject().apply {
                put("id", c.id.toString())
                put("given", c.given)
                put("family", c.family)
                put("middle", c.middle)
                put("nick", c.nick)
                put("name", c.shown)
                put("photo", c.photo)
                put("bday", c.birthday)
                put("note", c.note)
                put("url", JSONArray().apply { c.says.forEach { put(JSONObject().put("label", label(it)).put("url", it[Website.URL]!!.trim())) } })
            })
        } catch (e: Exception) {
            out.put("error", e.message ?: e.toString())
        }
        return out.put("people", people).toString()
    }

    override fun photo(id: String): ByteArray? = try {
        Contacts.openContactPhotoInputStream(resolver, ContentUris.withAppendedId(Contacts.CONTENT_URI, id.toLong()), true)?.use { it.readBytes() }
    } catch (_: Exception) {
        null
    }

    // ----- Write -----

    /** The accounts' kinds whose cards may be written: those that take changes
     *  up, and the phone's own; not a messenger's copies, not a SIM's. */
    private fun writable(): (String?) -> Boolean {
        val adapters = ContentResolver.getSyncAdapterTypes().filter { it.authority == ContactsContract.AUTHORITY }
        val takes = adapters.filter { it.supportsUploading() }.map { it.accountType }.toSet()
        val known = adapters.map { it.accountType }.toSet()
        return { type -> type == null || type in takes || type !in known && !type.contains("sim", ignoreCase = true) }
    }

    /** Where a new card goes: the phone's account by default, else the one
     *  with the most cards (none: the phone itself). */
    private fun accountForNew(): Account? {
        if (Build.VERSION.SDK_INT >= 33) ContactsContract.Settings.getDefaultAccount(resolver)?.let { return it }
        val may = writable()
        val count = HashMap<Account?, Int>()
        resolver.query(RawContacts.CONTENT_URI, arrayOf(RawContacts.ACCOUNT_NAME, RawContacts.ACCOUNT_TYPE),
            "${RawContacts.DELETED}=0", null, null)?.use { c ->
            while (c.moveToNext()) {
                val name = c.getString(0)
                val type = c.getString(1)
                if (may(type)) count.merge(if (name == null || type == null) null else Account(name, type), 1, Int::plus)
            }
        }
        return count.maxByOrNull { it.value }?.key
    }

    /** The parts of a card on the phone (raw contacts) that may be written. */
    private fun parts(contact: Long): Pair<List<Long>, List<Long>> {
        val may = writable()
        val all = mutableListOf<Long>()
        val ours = mutableListOf<Long>()
        resolver.query(RawContacts.CONTENT_URI, arrayOf(RawContacts._ID, RawContacts.ACCOUNT_TYPE),
            "${RawContacts.CONTACT_ID}=$contact AND ${RawContacts.DELETED}=0", null, RawContacts._ID)?.use { c ->
            while (c.moveToNext()) {
                all += c.getLong(0)
                if (may(c.getString(1))) ours += c.getLong(0)
            }
        }
        return all to ours
    }

    override fun write(card: String): String = try {
        JSONObject().put("id", save(JSONObject(card)).toString())
    } catch (e: Exception) {
        JSONObject().put("error", e.message ?: e.toString())
    }.toString()

    private fun save(o: JSONObject): Long {
        val contact = o.optString("id").toLongOrNull()
        val now = contact?.let { cards(it)[it] ?: throw IllegalArgumentException("no such card") }
        val (all, ours) = contact?.let { parts(it) } ?: (emptyList<Long>() to emptyList())
        val ops = ArrayList<ContentProviderOperation>()
        // The part written to: with Say's addresses already, else with the name.
        val part = now?.says?.firstOrNull { it.raw in ours }?.raw ?: now?.nameRaw?.takeIf { it in ours } ?: ours.firstOrNull()
        if (part == null) { // a new card, or a part of ours beside those not to be written
            val a = accountForNew()
            ops += ContentProviderOperation.newInsert(RawContacts.CONTENT_URI)
                .withValue(RawContacts.ACCOUNT_NAME, a?.name).withValue(RawContacts.ACCOUNT_TYPE, a?.type).build()
        }
        fun insert(kind: String) = ContentProviderOperation.newInsert(Data.CONTENT_URI).withValue(Data.MIMETYPE, kind).let {
            if (part == null) it.withValueBackReference(Data.RAW_CONTACT_ID, 0) else it.withValue(Data.RAW_CONTACT_ID, part)
        }
        fun update(r: Row) = ContentProviderOperation.newUpdate(ContentUris.withAppendedId(Data.CONTENT_URI, r.id))
        fun delete(r: Row) = ContentProviderOperation.newDelete(ContentUris.withAppendedId(Data.CONTENT_URI, r.id)).build()
        fun mine(rows: List<Row>?) = rows.orEmpty().filter { it.raw in ours }

        // One value of a kind: changed only when it is another than was read.
        fun one(kind: String, column: String, was: String, want: String, rows: List<Row>, more: ContentProviderOperation.Builder.() -> Unit = {}) {
            if (was == want) return
            when {
                want.isEmpty() -> rows.forEach { ops += delete(it) }
                rows.isNotEmpty() -> ops += update(rows.first()).withValue(column, want).build()
                else -> ops += insert(kind).withValue(column, want).apply(more).build()
            }
        }

        val names = Triple(o.optString("given"), o.optString("family"), o.optString("middle"))
        if (names != Triple(now?.given ?: "", now?.family ?: "", now?.middle ?: "") && names != Triple("", "", "")) {
            val rows = mine(now?.of(StructuredName.CONTENT_ITEM_TYPE))
            val row = rows.firstOrNull { it.raw == now?.nameRaw } ?: rows.firstOrNull()
            ops += (if (row != null) update(row) else insert(StructuredName.CONTENT_ITEM_TYPE))
                .withValue(StructuredName.GIVEN_NAME, names.first).withValue(StructuredName.FAMILY_NAME, names.second)
                .withValue(StructuredName.MIDDLE_NAME, names.third).build()
        }
        one(Nickname.CONTENT_ITEM_TYPE, Nickname.NAME, now?.nick ?: "", o.optString("nick"), mine(now?.of(Nickname.CONTENT_ITEM_TYPE)))
        one(Note.CONTENT_ITEM_TYPE, Note.NOTE, now?.note ?: "", o.optString("note"), mine(now?.of(Note.CONTENT_ITEM_TYPE)))
        one(Event.CONTENT_ITEM_TYPE, Event.START_DATE, now?.birthday ?: "", o.optString("bday"), mine(now?.birthdays).filter { day(it) != null }) {
            withValue(Event.TYPE, Event.TYPE_BIRTHDAY)
        }

        // The Say addresses: those gone taken off, the labels changed, the new ones put on.
        val want = LinkedHashMap<String, String>()
        o.optJSONArray("url")?.let { a -> for (i in 0 until a.length()) a.getJSONObject(i).let { want[it.optString("url")] = it.optString("label") } }
        val there = HashSet<String>()
        fun ContentProviderOperation.Builder.named(label: String) = withValue(Website.TYPE, if (label.isEmpty()) Website.TYPE_OTHER else Website.TYPE_CUSTOM)
            .withValue(Website.LABEL, label.ifEmpty { null })
        for (r in now?.says.orEmpty()) {
            val url = r[Website.URL]!!.trim()
            when {
                url in want && there.add(url) -> if (label(r) != want[url] && r.raw in ours) ops += update(r).named(want[url]!!).build()
                r.raw in ours -> ops += delete(r)
            }
        }
        for ((url, label) in want) if (url !in there) ops += insert(Website.CONTENT_ITEM_TYPE).withValue(Website.URL, url).named(label).build()

        if (o.has("image")) { // the picture changes ("": none)
            val image = Base64.decode(o.optString("image"), Base64.DEFAULT)
            val rows = photoRows(ours)
            if (image.isEmpty()) rows.forEach { ops += ContentProviderOperation.newDelete(ContentUris.withAppendedId(Data.CONTENT_URI, it)).build() }
            else {
                val row = rows.firstOrNull()
                ops += (if (row != null) ContentProviderOperation.newUpdate(ContentUris.withAppendedId(Data.CONTENT_URI, row)) else insert(Photo.CONTENT_ITEM_TYPE))
                    .withValue(Photo.PHOTO, image).withValue(Data.IS_PRIMARY, 1).withValue(Data.IS_SUPER_PRIMARY, 1).build()
            }
        }
        if (part == null && contact != null) {
            if (ops.size == 1) return contact // nothing to write
            all.firstOrNull()?.let { // the new part with the card it is of
                ops += ContentProviderOperation.newUpdate(ContactsContract.AggregationExceptions.CONTENT_URI)
                    .withValue(ContactsContract.AggregationExceptions.TYPE, ContactsContract.AggregationExceptions.TYPE_KEEP_TOGETHER)
                    .withValue(ContactsContract.AggregationExceptions.RAW_CONTACT_ID1, it)
                    .withValueBackReference(ContactsContract.AggregationExceptions.RAW_CONTACT_ID2, 0).build()
            }
        }
        if (ops.isEmpty()) return contact!!
        val done = resolver.applyBatch(ContactsContract.AUTHORITY, ops)
        val raw = part ?: ContentUris.parseId(done[0].uri!!)
        // The card it is in now: the system joins those alike, their id another then.
        resolver.query(ContentUris.withAppendedId(RawContacts.CONTENT_URI, raw), arrayOf(RawContacts.CONTACT_ID), null, null, null)?.use { c ->
            if (c.moveToFirst() && !c.isNull(0)) return c.getLong(0)
        }
        return contact ?: throw IllegalStateException("not saved")
    }

    private fun photoRows(parts: List<Long>): List<Long> {
        if (parts.isEmpty()) return emptyList()
        val rows = mutableListOf<Long>()
        resolver.query(Data.CONTENT_URI, arrayOf(Data._ID), "${Data.MIMETYPE}=? AND ${Data.RAW_CONTACT_ID} IN (${parts.joinToString(",")})",
            arrayOf(Photo.CONTENT_ITEM_TYPE), "${Data.IS_SUPER_PRIMARY} DESC")?.use { c -> while (c.moveToNext()) rows += c.getLong(0) }
        return rows
    }

    // ----- Its changes -----

    private val observer = object : ContentObserver(main) {
        override fun onChange(self: Boolean) = Api.addressBookChanged()
    }

    override fun follow(on: Boolean) {
        resolver.unregisterContentObserver(observer)
        if (on) try { resolver.registerContentObserver(ContactsContract.AUTHORITY_URI, true, observer) } catch (_: SecurityException) { }
    }

    // ----- A card chosen in the system's window of contacts -----

    /** The card chosen as a .vcf (null: not read): all of it with the access
     *  to the book, else the name alone (the system gives no more). */
    fun file(uri: Uri): String? = try {
        val out = StringBuilder("BEGIN:VCARD\r\nVERSION:3.0\r\n")
        fun line(name: String, value: String) { if (value.isNotEmpty()) out.append(name).append(':').append(value).append("\r\n") }
        fun text(s: String) = s.replace("\\", "\\\\").replace("\n", "\\n").replace(",", "\\,").replace(";", "\\;")
        val c = if (allowed()) Contacts.lookupContact(resolver, uri)?.let { ContentUris.parseId(it) }?.let { cards(it)[it] } else null
        if (c != null) {
            line("N", listOf(c.family, c.given, c.middle, "", "").joinToString(";") { text(it) })
            line("FN", text(c.shown))
            line("NICKNAME", text(c.nick))
            line("NOTE", text(c.note))
            line("BDAY", c.birthday)
            photo(c.id.toString())?.let { line("PHOTO;ENCODING=b;TYPE=JPEG", Base64.encodeToString(it, Base64.NO_WRAP)) }
        } else {
            resolver.query(uri, arrayOf(Contacts.DISPLAY_NAME_PRIMARY), null, null, null)?.use { if (it.moveToFirst()) line("FN", text(it.getString(0) ?: "")) }
        }
        out.append("END:VCARD\r\n")
        File(app.cacheDir, "contact-${UUID.randomUUID()}.vcf").apply { writeText(out.toString()) }.path
    } catch (_: Exception) {
        null
    }
}
