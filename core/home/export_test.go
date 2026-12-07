package home

import (
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/menu"
)

// What the tests driving the menu through the old window's (package
// home_test: ui reaches the core through api, which reaches this package)
// see of the inside.

func (a *App) Browse(dir string) []menu.Item              { return a.browse(dir) }
func (a *App) Snapshot() *contacts.Snapshot               { return a.store.Snapshot() }
func (a *App) ContactsMenu() []menu.Item                  { return a.contactsMenu() }
func (a *App) NewPersonMenu() []menu.Item                 { return a.newPersonMenu() }
func (a *App) GhostVoicesMenu() []menu.Item               { return a.ghostVoicesMenu() }
func (a *App) CallModeMenu(d contacts.Device) []menu.Item { return a.callModeMenu(d) }

var (
	KeysOf     = keysOf
	Eventually = eventually
	DeleteItem = deleteItem
	Back       = back
	CloseItem  = closeItem
)
