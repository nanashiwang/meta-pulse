import 'dart:async';

import 'package:app_links/app_links.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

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
  final colors =
      ColorScheme.fromSeed(
        seedColor: const Color(0xff176b4c),
        brightness: brightness,
      ).copyWith(
        primary: light ? const Color(0xff176b4c) : const Color(0xff91d9b5),
        primaryContainer: light
            ? const Color(0xffe1f3e9)
            : const Color(0xff1e4636),
        surface: light ? Colors.white : const Color(0xff161e1b),
        onSurface: light ? const Color(0xff172620) : const Color(0xffe9f2ed),
        surfaceContainerLow: light
            ? const Color(0xfff5f8f6)
            : const Color(0xff19231e),
        outlineVariant: light
            ? const Color(0xffe1e9e4)
            : const Color(0xff33443b),
      );
  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: colors,
    scaffoldBackgroundColor: light
        ? const Color(0xfff6f8f7)
        : const Color(0xff101713),
    appBarTheme: AppBarThemeData(
      centerTitle: false,
      backgroundColor: colors.surface,
      surfaceTintColor: Colors.transparent,
      foregroundColor: colors.onSurface,
      scrolledUnderElevation: 0,
      titleTextStyle: Typography.material2021(colorScheme: colors)
          .black
          .titleLarge!
          .copyWith(
            fontSize: 20,
            color: colors.onSurface,
            fontWeight: FontWeight.w700,
          ),
    ),
    cardTheme: CardThemeData(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: colors.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(18),
        side: BorderSide(color: colors.outlineVariant, width: 0.75),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size(64, 46),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      ),
    ),
    inputDecorationTheme: InputDecorationThemeData(
      filled: true,
      fillColor: colors.surface,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(15),
        borderSide: BorderSide(color: colors.outlineVariant),
      ),
    ),
    dividerTheme: DividerThemeData(color: colors.outlineVariant, thickness: .7),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: colors.surface,
      indicatorColor: colors.primaryContainer,
      height: 66,
      elevation: 0,
      labelTextStyle: WidgetStateProperty.resolveWith(
        (states) => TextStyle(
          fontSize: 12,
          fontWeight: states.contains(WidgetState.selected)
              ? FontWeight.w700
              : FontWeight.w500,
          color: states.contains(WidgetState.selected)
              ? colors.primary
              : colors.onSurfaceVariant,
        ),
      ),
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
            'METAR',
            style: Theme.of(context).textTheme.headlineSmall
                ?.copyWith(letterSpacing: 3, fontWeight: FontWeight.w800),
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
    final c = Theme.of(context).colorScheme;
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
        bottomNavigationBar: DecoratedBox(
          decoration: BoxDecoration(
            border: Border(top: BorderSide(color: c.outlineVariant, width: .6)),
          ),
          child: NavigationBar(
            selectedIndex: selected,
            onDestinationSelected: change,
            destinations: [
              const NavigationDestination(
                icon: Icon(Icons.home_outlined),
                selectedIcon: Icon(Icons.home_rounded),
                label: '首页',
              ),
              const NavigationDestination(
                icon: Icon(Icons.explore_outlined),
                selectedIcon: Icon(Icons.explore_rounded),
                label: '发现',
              ),
              NavigationDestination(
                icon: Container(
                  width: 44,
                  height: 32,
                  decoration: BoxDecoration(
                    color: c.primary,
                    borderRadius: BorderRadius.circular(13),
                  ),
                  child: Icon(Icons.add_rounded, color: c.onPrimary, size: 26),
                ),
                label: '发布',
              ),
              NavigationDestination(
                icon: Badge(
                  isLabelVisible: hub.unread > 0,
                  label: Text(hub.unread > 99 ? '99+' : '${hub.unread}'),
                  child: Icon(
                    selected == 3
                        ? Icons.chat_bubble_rounded
                        : Icons.chat_bubble_outline_rounded,
                  ),
                ),
                label: '消息',
              ),
              const NavigationDestination(
                icon: Icon(Icons.person_outline_rounded),
                selectedIcon: Icon(Icons.person_rounded),
                label: '我的',
              ),
            ],
          ),
        ),
      ),
    );
  }
}
