package theme

import (
	_ "embed"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed fonts/Inter-latin.woff2
var interFontBytes []byte

//go:embed fonts/JetBrainsMono-latin.woff2
var jetbrainsMonoFontBytes []byte

var registerFontsOnce sync.Once

var (
	FontSans = s.Font("Inter")
	FontMono = s.Font("JetBrains Mono")
)

// RegisterFonts registers the embedded Inter and JetBrains Mono fonts with MyGo.
func RegisterFonts() {
	registerFontsOnce.Do(func() {
		_ = ui.RegisterFont(interFontBytes, "Inter")
		_ = ui.RegisterFont(jetbrainsMonoFontBytes, "JetBrains Mono")
	})
}
