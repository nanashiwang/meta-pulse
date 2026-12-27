package pulse_user_center

import "embed"

// Keep the native composer bridge available after Answer vendors the plugin.
//
//go:embed intent-native.js intent-native.css
var intentAssets embed.FS
