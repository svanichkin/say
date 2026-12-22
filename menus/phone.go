package menus

import "sync"

// Phone is what only the app does for the menu, where the system gives
// Say's own code no way to (Android).
type Phone interface {
	// FolderName is the folder of cards chosen in the system, as shown
	// ("": the app's own is used).
	FolderName() string
	// UseFolder makes a folder chosen in the system's chooser (its address
	// there) the folder of cards; "": the app's own again.
	UseFolder(uri string) error
	// OpenSettings opens the system's settings of Say.
	OpenSettings()
}

var phone struct {
	sync.Mutex
	p Phone
}

// SetPhone gives the menu the app's own ways, before StartMenu.
func SetPhone(p Phone) {
	phone.Lock()
	phone.p = p
	phone.Unlock()
}

func thePhone() Phone {
	phone.Lock()
	defer phone.Unlock()
	return phone.p
}
