package console

import "embed"

//go:embed index.html app.js video.js rtc-stats.js style.css
var Files embed.FS
