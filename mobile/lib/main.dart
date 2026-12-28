import 'dart:async';

import 'package:app_links/app_links.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'community_bar.dart';
import 'core.dart';
import 'discover.dart';
import 'feed.dart';
import 'hub.dart';
import 'inbox.dart';
import 'local.dart';
import 'me.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final links = AppLinks();
  final prefs = await SharedPreferences.getInstance();
  runApp(MetarApp(hub: AppHub(Library(prefs)), links: links.uriLinkStream));
}

({String post, String? answer, String? comment})? parsePostLink(Uri uri) {
  if (uri.scheme != 'https' ||
      uri.host != siteUri.host ||
      uri.port != 443 ||
      uri.userInfo.isNotEmpty ||
      siteLink(uri.toString()) == null)
    return null;
  final parts = uri.pathSegments;
  if (parts.length < 2 ||
      parts.length > 4 ||
      parts.first != 'questions' ||
      !validId(parts[1]) ||
      ['ask', 'add'].contains(parts[1]))
    return null;
  final aid = parts.length > 2 ? parts.last : null;
  final cid = uri.queryParameters['commentId'];
  return (
    post: parts[1],
    answer: validId(aid) ? aid : null,
    comment: validId(cid) ? cid : null,
  );
}

ThemeData metarTheme(Brightness brightness) {
  final light = brightness == Brightness.light;
  Color tone(int day, int night) => Color(light ? day : night);
  final accent = tone(0xff2052e7, 0xff8caaff);
  final tint = tone(0xffecf2ff, 0xff243453);
  final ink = tone(0xff183fbe, 0xffc7d7ff);
  final paper = tone(0xffffffff, 0xff151820);
  final soft = tone(0xfff5f7fb, 0xff202630);
  final muted = tone(0xff606b7e, 0xffa0aabc);
  final line = tone(0xffe7eaf1, 0xff2e3541);
  final scheme =
      ColorScheme.fromSeed(
        seedColor: const Color(0xff2052e7),
        brightness: brightness,
      ).copyWith(
        primary: accent,
        onPrimary: tone(0xffffffff, 0xff101f44),
        primaryContainer: tint,
        onPrimaryContainer: ink,
        secondary: ink,
        onSecondary: tone(0xffffffff, 0xff101f44),
        secondaryContainer: tint,
        onSecondaryContainer: ink,
        surface: paper,
        surfaceTint: Colors.transparent,
        surfaceContainerLowest: paper,
        surfaceContainerLow: soft,
        surfaceContainer: tone(0xffeff2f8, 0xff252c39),
        surfaceContainerHigh: tone(0xffe9eef8, 0xff2c3545),
        surfaceContainerHighest: tone(0xffe2e8f4, 0xff343e50),
        onSurface: tone(0xff171d2a, 0xfff3f6ff),
        onSurfaceVariant: muted,
        outline: tone(0xff788398, 0xff8896b1),
        outlineVariant: line,
      );
  final base = ThemeData(
    useMaterial3: true,
    colorScheme: scheme,
    brightness: brightness,
  );
  final field = OutlineInputBorder(
    borderRadius: BorderRadius.circular(16),
    borderSide: BorderSide.none,
  );
  return base.copyWith(
    scaffoldBackgroundColor: paper,
    appBarTheme: AppBarThemeData(
      centerTitle: false,
      backgroundColor: paper,
      surfaceTintColor: Colors.transparent,
      foregroundColor: scheme.onSurface,
      scrolledUnderElevation: 0,
      titleTextStyle: base.textTheme.titleLarge?.copyWith(
        fontSize: 21,
        letterSpacing: -.45,
        fontWeight: FontWeight.w800,
      ),
    ),
    cardTheme: CardThemeData(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: paper,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(20),
        side: BorderSide(color: line, width: .8),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size(64, 46),
        shape: const StadiumBorder(),
        textStyle: base.textTheme.labelLarge?.copyWith(
          fontWeight: FontWeight.w700,
        ),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size(64, 46),
        side: BorderSide(color: line),
        foregroundColor: scheme.onSurface,
      ),
    ),
    chipTheme: base.chipTheme.copyWith(
      shape: const StadiumBorder(),
      side: BorderSide.none,
      backgroundColor: soft,
      selectedColor: tint,
      secondarySelectedColor: tint,
      checkmarkColor: accent,
    ),
    inputDecorationTheme: InputDecorationThemeData(
      filled: true,
      fillColor: soft,
      border: field,
      focusedBorder: field.copyWith(
        borderSide: BorderSide(color: accent, width: 1.4),
      ),
      errorBorder: field.copyWith(borderSide: BorderSide(color: scheme.error)),
      hintStyle: base.textTheme.bodyLarge?.copyWith(color: muted),
    ),
    listTileTheme: ListTileThemeData(
      iconColor: muted,
      selectedColor: accent,
      selectedTileColor: tint,
    ),
    dividerTheme: DividerThemeData(color: line, thickness: .75),
    badgeTheme: BadgeThemeData(
      backgroundColor: const Color(0xffd92843),
      textColor: Colors.white,
      textStyle: base.textTheme.labelSmall?.copyWith(
        fontWeight: FontWeight.w700,
        fontSize: 10,
        height: 1,
        letterSpacing: 0,
      ),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: paper,
      modalBackgroundColor: paper,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(26)),
      ),
    ),
    dialogTheme: DialogThemeData(backgroundColor: paper),
    snackBarTheme: SnackBarThemeData(
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      behavior: SnackBarBehavior.floating,
    ),
  );
}

class MetarApp extends StatefulWidget {
  const MetarApp({required this.hub, this.links, super.key});
  final AppHub hub;
  final Stream<Uri>? links;
  @override
  State<MetarApp> createState() => _AppState();
}

class _AppState extends State<MetarApp> {
  StreamSubscription<Uri>? _links;
  Uri? pending;
  AppHub get hub => widget.hub;
  @override
  void initState() {
    super.initState();
    _links = widget.links?.listen((uri) {
      pending = uri;
      _open();
    }, onError: (_) {});
    unawaited(
      hub.initialize().then((_) {
        if (mounted) _open();
      }),
    );
  }

  void _open() {
    if (hub.restoring || pending == null) return;
    final dest = parsePostLink(pending!);
    pending = null;
    if (dest != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        final context = hub.nav.currentContext;
        if (mounted && context != null)
          unawaited(
            hub.openPost(
              context,
              dest.post,
              answerId: dest.answer,
              commentId: dest.comment,
            ),
          );
      });
      WidgetsBinding.instance.ensureVisualUpdate();
    }
  }

  @override
  void dispose() {
    _links?.cancel();
    hub.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (_, _) => MaterialApp(
      title: 'METAR 社区',
      debugShowCheckedModeBanner: false,
      navigatorKey: hub.nav,
      scaffoldMessengerKey: hub.snackbar,
      theme: metarTheme(Brightness.light),
      darkTheme: metarTheme(Brightness.dark),
      themeMode: hub.theme,
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      locale: const Locale('zh', 'CN'),
      supportedLocales: const [Locale('zh', 'CN')],
      home: hub.restoring
          ? const _Launch()
          : _Tabs(hub: hub, key: ValueKey(hub.userId)),
    ),
  );
}

class _Launch extends StatelessWidget {
  const _Launch();
  @override
  Widget build(BuildContext context) => Scaffold(
    body: Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ClipRRect(
            borderRadius: BorderRadius.circular(20),
            child: Image.asset('assets/brand.png', width: 88, height: 88),
          ),
          const SizedBox(height: 16),
          Text(
            'metar',
            style: Theme.of(context).textTheme.headlineSmall?.copyWith(
              fontSize: 34,
              letterSpacing: -1.5,
              fontWeight: FontWeight.w900,
            ),
          ),
          const SizedBox(height: 22),
          const SizedBox(
            width: 88,
            child: LinearProgressIndicator(minHeight: 2),
          ),
        ],
      ),
    ),
  );
}

class _Tabs extends StatefulWidget {
  const _Tabs({required this.hub, super.key});
  final AppHub hub;
  @override
  State<_Tabs> createState() => _TabState();
}

class _TabState extends State<_Tabs> {
  int selected = 0;
  final visited = <int>{0};
  final _scroll = ValueNotifier<int>(0);
  AppHub get hub => widget.hub;
  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  void change(int index) {
    if (index == 2) {
      hub.compose(context);
      return;
    }
    if (index == selected && index == 0) {
      _scroll.value++;
      return;
    }
    setState(() {
      selected = index;
      visited.add(index);
    });
    if (index == 3) unawaited(hub.refreshUnread());
  }

  Widget tab(int i) => switch (i) {
    0 => FeedScroll(
      pulse: _scroll,
      child: HomePage(hub: hub),
    ),
    1 => DiscoverPage(hub: hub),
    3 => MessagesPage(hub: hub),
    4 => MePage(hub: hub),
    _ => const SizedBox.shrink(),
  };
  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: selected == 0,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) change(0);
      },
      child: Scaffold(
        body: IndexedStack(
          index: selected,
          children: [
            for (int i = 0; i < 5; i++)
              TickerMode(
                enabled: selected == i,
                child: visited.contains(i) ? tab(i) : const SizedBox.shrink(),
              ),
          ],
        ),
        bottomNavigationBar: CommunityBar(
          selected: selected,
          unread: hub.unread,
          onSelect: change,
        ),
      ),
    );
  }
}
