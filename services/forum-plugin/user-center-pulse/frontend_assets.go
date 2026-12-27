package pulse_user_center

import "embed"

// Answer's builder discovers this UI package after go mod vendor. Embedding
// keeps its source in vendor without forking or patching Answer's frontend.
//
//go:embed creator-native.js assistant-native.js assistant-native.css admin-user-scroll.js award-titles.js award-titles.css content-awards.js content-awards.css search-suggestions.js header-presentation.js topic-polls.js topic-polls.css reading-progress.js account-switch.js native-favicon.js analytics-client.js image-import.js image-import-editor.tsx drafts-store.js package.json index.ts account-menu.js password-visibility.js password-visibility.css language-switcher.js language-switcher.css route-policy.js navigation-bridge.js shared-theme.js theme-tokens.css native-shell.js return-navigation.js composer-layout.js growth-presentation.js home-navigation.js notification-navigation.js native-shell.css back-button.css local-registration.js avatar-cropper.js avatar-cropper.css ranking.js ranking.css
var frontendAssets embed.FS
