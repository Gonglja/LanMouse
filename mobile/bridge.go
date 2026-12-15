package mobile

// Bridge is implemented by the Android Kotlin layer.
type Bridge interface {
	ScreenWidth() int
	ScreenHeight() int
	MoveCursor(x, y int)
	MouseDown(button int)
	MouseUp(button int)
	Wheel(dx, dy int)
	SynthesizeKey(keyID uint32, mask uint16, keyUp, isRepeat bool)
	ReleaseAllKeys()
	ActiveModifiers() uint16
	Clipboard(format uint32) []byte
	SetClipboard(format uint32, data []byte)
	SetPointerVisible(visible bool)
	Log(message string)
}

// StatusListener receives session state transitions.
type StatusListener interface {
	OnStatus(state, detail string)
}

// Config holds the manual connection settings from the Android UI.
type Config struct {
	Host    string
	Port    int
	Name    string
	DataDir string
}
