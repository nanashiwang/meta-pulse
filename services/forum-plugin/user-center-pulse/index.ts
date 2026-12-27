import { installCreatorNative } from './creator-native.js';
import { EditorView } from '@codemirror/view';
import { installAssistantNative } from './assistant-native.js';
import './assistant-native.css';
import './intent-native.js';
import './intent-native.css';
import { installAdminUserScroll } from './admin-user-scroll.js';
installAdminUserScroll();
import { installAwardTitles } from './award-titles.js';
import './award-titles.css';
installAwardTitles();
import { installContentAwards } from './content-awards.js';
import './content-awards.css';
import './search-suggestions.js';
import './account-switch.js';
import { installTopicPolls } from './topic-polls.js';
import './topic-polls.css';
import { installReadingProgress } from './reading-progress.js';
import { installNativeFavicon } from './native-favicon';
import './analytics-client.js';
import ImageImportEditor from './image-import-editor';
import './drafts-store.js';
import './avatar-cropper.js';
import './avatar-cropper.css';
import { installRanking } from './ranking.js';
import './ranking.css';
import storageExpires from '@/utils/storageWithExpires';
import './growth-presentation.js';
import i18n from '@/i18n/init';
import { loggedUserInfoStore, userCenterStore } from '@/stores';
import zhCN from '@i18n/zh_CN.yaml';
import enUS from '@i18n/en_US.yaml';
import dayjs from 'dayjs';
import 'dayjs/locale/zh-cn';

import { installLanguageSwitcher } from './language-switcher';
import './language-switcher.css';
import { installNavigationBridge } from './navigation-bridge';
import { installNativeShell } from './native-shell';
import { installLocalRegistration } from './local-registration';
import './theme-tokens.css';
import './native-shell.css';
import './back-button.css';
import { installAccountMenu } from './account-menu';

installReadingProgress(window, {
  getUserId: () => loggedUserInfoStore.getState().user?.id,
  subscribeUser: (handler: () => void) => loggedUserInfoStore.subscribe(handler),
});

installCreatorNative({
  getUser: () => loggedUserInfoStore.getState().user,
  getLanguage: () => i18n.language,
  subscribeUser: (handler: () => void) => loggedUserInfoStore.subscribe(handler),
  onLanguageChanged: (handler: () => void) => {
    i18n.on('languageChanged', handler);
    return () => i18n.off('languageChanged', handler);
  },
});

installAssistantNative({
  getLanguage: () => i18n.language,
  findEditor: (node: HTMLElement) => EditorView.findFromDOM(node),
  onLanguageChanged: (handler: () => void) => {
    i18n.on('languageChanged', handler);
    return () => i18n.off('languageChanged', handler);
  },
});

installRanking({
  getUser: () => loggedUserInfoStore.getState().user,
  getLanguage: () => i18n.language,
  subscribeUser: (handler) => loggedUserInfoStore.subscribe(handler),
  onLanguageChanged: (handler) => {
    i18n.on('languageChanged', handler);
    return () => i18n.off('languageChanged', handler);
  },
});

installAccountMenu({
  getUser: () => loggedUserInfoStore.getState().user,
  getLanguage: () => i18n.language,
  onLanguageChanged: (handler) => i18n.on('languageChanged', handler),
  subscribeUser: (handler) => loggedUserInfoStore.subscribe(handler),
});
import { installPasswordVisibility } from './password-visibility';
import './password-visibility.css';

installPasswordVisibility({
  getLanguage: () => i18n.language,
  onLanguageChanged: (handler) => i18n.on('languageChanged', handler),
});

(window as any).MetarAvatarCropper.install({
  getLanguage: () => i18n.language,
});

installNativeFavicon();
installLocalRegistration(userCenterStore);
installNavigationBridge();
installNativeShell({
  getUser: () => loggedUserInfoStore.getState().user,
  getLanguage: () => i18n.language,
  onLanguageChanged: (handler) => i18n.on('languageChanged', handler),
});

// Use the host's own translator, locale data and in-memory preference. No
// user profile/session is written and no new-api/Pulse request is involved.
i18n.addResourceBundle('zh_CN', 'translation', zhCN.ui, true, false);
i18n.addResourceBundle('en_US', 'translation', enUS.ui, true, false);
i18n.addResource(
  'zh_CN',
  'translation',
  'ask.form.fields.tags.label',
  '类别与标签',
);
i18n.addResource(
  'en_US',
  'translation',
  'ask.form.fields.tags.label',
  'Categories and tags',
);
installLanguageSwitcher({
  getLanguage: () => i18n.language,
  changeLanguage: (language: string) => i18n.changeLanguage(language),
  onLanguageChanged: (handler) => {
    i18n.on('languageChanged', handler);
    return () => i18n.off('languageChanged', handler);
  },
  getUserLanguage: () => loggedUserInfoStore.getState().user.language,
  setUserLanguage: (language: string) =>
    loggedUserInfoStore.setState((state) => ({
      user: { ...state.user, language },
    })),
  subscribeUser: (handler) => loggedUserInfoStore.subscribe(handler),
  setDateLocale: (language: string) =>
    dayjs.locale(language === 'en_US' ? 'en' : 'zh-cn'),
});

// The enabled plugin's module is loaded once by Answer's plugin registry.
// Use the official editor slot; avoid importing pluginKit during its own init.
export default {
  info: { slug_name: 'pulse_user_center', type: 'editor' },
  component: ImageImportEditor,
};

// Account-scoped drafts retain Answer's native editor and publish cleanup.
(window as any).MetarDrafts.install(storageExpires, {
  getUser: () => loggedUserInfoStore.getState().user,
  get storage() {
    return window.localStorage;
  },
  url: () => window.location.href,
  error: () => {
    let notice = document.getElementById('metar-draft-error');
    if (!notice) {
      notice = document.createElement('div');
      notice.id = 'metar-draft-error';
      notice.setAttribute('role', 'alert');
      notice.className = 'alert alert-warning';
      document.body.prepend(notice);
    }
    notice.textContent =
      i18n.language === 'en_US'
        ? 'Draft could not be saved. Keep this page open and copy your text before leaving; check storage space or edits in another tab.'
        : '草稿未能保存。请保留本页并复制正文，再检查存储空间或其他标签页的编辑。';
  },
});

(window as any).__metarNativeAccountSwitch = true;
(window as any).MetarAccountSwitch.install(
  () => loggedUserInfoStore.getState().user,
);

installTopicPolls({
  getUser: () => loggedUserInfoStore.getState().user,
  getToken: () => localStorage.getItem('_a_ltk_') || '',
  getLanguage: () => i18n.language,
  subscribeUser: (fn) => loggedUserInfoStore.subscribe(fn),
  onLanguageChanged: (fn) => i18n.on('languageChanged', fn),
});

(window as any).MetarSearchSuggestions.install();

installContentAwards({
  getUser: () => loggedUserInfoStore.getState().user,
  getToken: () => localStorage.getItem('_a_ltk_') || '',
  getLanguage: () => i18n.language,
  subscribeUser: (fn) => loggedUserInfoStore.subscribe(fn),
  onLanguageChanged: (fn) => i18n.on('languageChanged', fn),
});
