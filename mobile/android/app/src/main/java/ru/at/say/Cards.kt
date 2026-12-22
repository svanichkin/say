// The folder of cards chosen in the system (a tree of documents: a folder
// of the phone's, of a cloud's), kept by the Go core as its own copy of it
// (api.CardsFolder; saycore/contacts/far.go); and what the menu asks of the
// app alone (menus.Phone).
package ru.at.say

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import android.provider.DocumentsContract.Document
import android.provider.Settings
import android.webkit.MimeTypeMap
import org.json.JSONArray
import org.json.JSONObject
import ru.at.say.core.api.Api
import ru.at.say.core.api.CardsFolder
import ru.at.say.core.menus.Phone
import java.io.IOException
import java.util.concurrent.ConcurrentHashMap

object Cards : Phone {
    private lateinit var app: Context
    private const val ACCESS = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
    private val prefs get() = app.getSharedPreferences("cards", Context.MODE_PRIVATE)

    /** Before Say's menu: the folder chosen before, if one was. */
    fun start(app: Context) {
        this.app = app
        prefs.getString("uri", null)?.let { Api.setCardsFolder(it, Tree(app, Uri.parse(it))) }
    }

    override fun folderName(): String = prefs.getString("name", "") ?: ""

    /** The folder just chosen (its access kept for good), or Say's own (""). */
    @Synchronized override fun useFolder(uri: String) {
        val was = prefs.getString("uri", null)
        if (uri == was) return
        if (uri.isEmpty()) {
            Api.ownCardsFolder()
            prefs.edit().clear().apply()
        } else {
            val at = Uri.parse(uri)
            app.contentResolver.takePersistableUriPermission(at, ACCESS)
            try {
                val tree = Tree(app, at)
                Api.useCardsFolder(uri, tree)
                prefs.edit().putString("uri", uri).putString("name", tree.name()).apply()
            } catch (e: Exception) {
                release(uri)
                throw e
            }
        }
        was?.let { release(it) }
    }

    private fun release(uri: String) = try {
        app.contentResolver.releasePersistableUriPermission(Uri.parse(uri), ACCESS)
    } catch (_: SecurityException) { // given up already
    }

    override fun openSettings() {
        app.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", app.packageName, null))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
}

/** A folder of documents: its files by their names. */
class Tree(app: Context, private val tree: Uri) : CardsFolder {
    private val resolver = app.contentResolver
    private val root = DocumentsContract.getTreeDocumentId(tree)
    private val ids = ConcurrentHashMap<String, String>()

    fun name(): String = resolver.query(DocumentsContract.buildDocumentUriUsingTree(tree, root), arrayOf(Document.COLUMN_DISPLAY_NAME), null, null, null)
        ?.use { if (it.moveToFirst()) it.getString(0) else null } ?: root.substringAfterLast('/').substringAfterLast(':')

    override fun list(): String {
        val out = JSONArray()
        val found = HashMap<String, String>()
        val c = resolver.query(DocumentsContract.buildChildDocumentsUriUsingTree(tree, root),
            arrayOf(Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME, Document.COLUMN_SIZE, Document.COLUMN_LAST_MODIFIED, Document.COLUMN_MIME_TYPE),
            null, null, null) ?: throw IOException("the folder is not reached")
        c.use {
            // A cloud's folder not all here yet: not what is in it.
            if (c.extras.getBoolean(DocumentsContract.EXTRA_LOADING) || c.extras.getString(DocumentsContract.EXTRA_ERROR) != null)
                throw IOException("the folder is not ready")
            while (c.moveToNext()) {
                val name = c.getString(1) ?: continue
                if (c.getString(4) == Document.MIME_TYPE_DIR) continue
                found[name] = c.getString(0)
                out.put(JSONObject().put("name", name).put("size", c.getLong(2)).put("modified", c.getLong(3)))
            }
        }
        ids.clear()
        ids.putAll(found)
        return out.toString()
    }

    private fun at(name: String) = ids[name]?.let { DocumentsContract.buildDocumentUriUsingTree(tree, it) }

    override fun read(name: String): ByteArray =
        (at(name) ?: throw IOException("no $name")).let { resolver.openInputStream(it) ?: throw IOException("$name is not read") }.use { it.readBytes() }

    override fun write(name: String, data: ByteArray) {
        val there = at(name) ?: run {
            // The kind the phone knows .vcf by: another would have the name changed.
            val kind = MimeTypeMap.getSingleton().getMimeTypeFromExtension("vcf") ?: "application/octet-stream"
            val made = DocumentsContract.createDocument(resolver, DocumentsContract.buildDocumentUriUsingTree(tree, root), kind, name)
                ?: throw IOException("$name is not made")
            ids[name] = DocumentsContract.getDocumentId(made)
            made
        }
        (resolver.openOutputStream(there, "wt") ?: throw IOException("$name is not written")).use { it.write(data) }
    }

    override fun delete(name: String) {
        val there = at(name) ?: return
        DocumentsContract.deleteDocument(resolver, there)
        ids.remove(name)
    }
}
