# Micron in Say

## About

Open your profile card, then **About → Edit · Micron**. Edit one source line
per field. The last field adds a line. Pasting multiple lines into a field
also works on platforms that preserve line breaks. Clear a line to remove
it. The counter opens a preview. The limit is 500 Unicode code points
including line breaks. Changes use the existing About visibility rule.

```text
>Лена
Фотограф. Говорю по-русски и по-английски.
# This line is hidden in the preview, but sent with the source.
```

The parser handles text, headings, comment lines, escaped text, literal
blocks and link captions. Formatting codes are flattened into native text.
Remote pages cannot choose terminal colours, system prompts or icons.
Links in About are inert. Do not put secrets in comments.

## Public services

Use the Calls address field to enter an unknown Yggdrasil endpoint. Search
with the lookup control or opt into automatic lookup under **Settings →
Privacy → Service lookup**. The setting follows your linked devices. Ghost mode disables lookup.
On Windows and GTK, use the information button beside the call controls to open the address menu.

The entry page comes from the Micron v1 UI in IAM. Only an explicit
selection of a local link such as `` `[Справка`:/page/help.mu] `` can request
another page. The client checks the origin again and requires the same UI
revision, rpc v1 and a ready public Micron API. The service must explicitly
list the document in `gate.Config.PublicPages` and advertise those capabilities
through `Discovery.Snapshot`. Paths are map keys. There is no filesystem
resolver. The current reader recognizes up to 128 rendered elements per
document and 16 navigation steps.

## Public queries

A plain link reads a document. An explicit form action sends SUBMIT only
to the same service. The client checks eligibility, current UI revision and
public access again. Unsupported bindings, external destinations, password
fields and unknown selectors stay inactive. Profile text never submits data.

```text
>Каталог
Запрос `<q`>
`<?|kind|audio|*`Аудио>
`<?|kind|video`Видео>
`<^|order|new|*`Сначала новые>
`<^|order|old`Сначала старые>
`[Найти`:/page/search.mu`q|kind|order|action=find]
```

Register /page/search.mu explicitly in gate.Config.PublicQueries. The Go
handler receives fields as arrays of strings and variables as strings.
Validate the schema in the handler, escape user text before rendering it,
and keep operations anonymous and read-only. GET never calls this handler.
The RPC limit is 4096 bytes including framing. The application rejects
ambiguous names and never retries a submission on its own.

A service may offer one shortcut per location (calls, contacts, settings).
A user toggles each offer separately. Up to 32 approved shortcuts sync between linked devices.
Opening a menu or hovering over a shortcut makes no network request.
Use the control beside the service name to load a saved page. A changed
UI revision requires reopening the service by address and approving again.

Persistent operation receipts, payments, VoIP quotes and CALL, in-call
placements and account operations are outside this public query interface.

## Local reference service

[Say Directory](https://github.com/svanichkin/saycore/tree/v0.5.35/cmd/saydirectory)
publishes two shortcuts and a searchable public catalog.
Use its address in Calls, allow one discovery request, open the directory,
search for “Приглашения” and follow the result. The isolated integration
test covers discovery, pages and submission without contacting public peers.
