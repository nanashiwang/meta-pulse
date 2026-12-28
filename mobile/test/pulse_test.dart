import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/core.dart';
import 'package:metar_community/hub.dart';
import 'package:metar_community/local.dart';
import 'package:metar_community/main.dart';
import 'package:metar_community/pulse.dart';
import 'package:metar_community/pulse_state.dart';

import 'app_test.dart' show library, ok, reply;

const _day = '2026-12-29';
const _offline = ApiFailure(0, 'timeout', 'offline');
const _unlinked = ApiFailure(403, 'binding_required', 'unlinked');
bool _visible() => true;
Json _summary({
  bool done = false,
  bool flash = false,
  String day = _day,
  bool pending = false,
}) => {
  'checkin_amount': done ? 0 : 2,
  'level': {'number': 5},
  'experience': 123,
  'streak': 7,
  if (!done)
    'checkin_preview': {
      'day': day,
      'mode': flash ? 'flash_only' : 'normal',
      'tickets': flash ? 0 : 3,
    },
  if (done)
    'checkin_receipt': {
      'day': day,
      'flash_only': flash,
      'experience': flash ? 0 : 2,
      'flash_amount': flash ? '0.01' : '0.23',
      'flash_status': pending ? 'pending' : 'settled',
      if (!flash && !pending) 'tickets_delivered': 3,
      if (!flash && pending) 'tickets_pending': true,
    },
};
Json _rules(int count) => {
  'ticket_count': count,
  'enabled': true,
  'quota_per_unit': 100,
  'experience_only': false,
  'selection_version': 3,
  'ticket_cost': 1,
  'selection': 'first',
  'draws': [
    {'selection': 'first', 'experience_only': false},
  ],
  'total_weight': 3,
  'rewards': [
    {'reward_type': 'newapi_quota', 'amount': 16, 'weight': 1},
    {'reward_type': 'community_exp', 'amount': 7, 'weight': 2},
  ],
};
Json _receipt(String action) => {
  'grant_id': 'sample-$action',
  'action_id': action,
  'reward_type': 'newapi_quota',
  'amount': 16,
  'status': 'settled',
  'created_at': '${_day}T07:53:12+08:00',
  'bonus_experience': 5,
  'bonus_experience_status': 'pending',
};

class _Api extends Api {
  _Api() : super(client: MockClient((r) async => reply(r)));
  bool linked = true, flash = false;
  int claims = 0, reads = 0, balances = 0, tickets = 3, histories = 0;
  Json summary = _summary();
  final draws = <(String, String)>[];
  final records = <Json>[];
  Future<Json> Function()? claim, read, balance;
  Future<Json> Function(String)? draw;
  Future<Json> Function(String?)? history;
  @override
  Future<bool> pulseBound() async => linked;
  @override
  Future<dynamic> dailySummary() async {
    reads++;
    if (read != null) return read!();
    return summary;
  }

  @override
  Future<dynamic> checkIn() async {
    claims++;
    if (claim != null) return claim!();
    if (!flash) tickets += 3;
    return summary = _summary(done: true, flash: flash);
  }

  @override
  Future<dynamic> pulseRules() async {
    balances++;
    if (balance != null) return balance!();
    return _rules(tickets);
  }

  @override
  Future<dynamic> pulseHistory({String? action}) async {
    histories++;
    if (history != null) return history!(action);
    return {
      'rewards': records
          .where((item) => action == null || item['action_id'] == action)
          .toList(),
    };
  }

  @override
  Future<dynamic> pulseOnce(String id, String choice) async {
    draws.add((id, choice));
    if (draw != null) return draw!(id);
    tickets--;
    records.add(_receipt(id));
    return records.last;
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test(
    'only explicit previews and receipts explain eligibility and delivery',
    () {
      expect(DailyStatus.parse(_summary()).detail, contains('3 张'));
      expect(
        DailyStatus.parse(_summary(flash: true)).detail,
        contains('0.01 闪'),
      );
      final unknown = DailyStatus.parse({'checkin_amount': 2, 'experience': 0});
      expect(unknown.tickets, isNull);
      expect(unknown.flashOnly, isFalse);
      expect(DailyStatus.parse(_summary(day: '2026-02-30')).day, isNull);
      final done = DailyStatus.parse(_summary(done: true));
      expect(done.detail, contains('0.23 闪已到账'));
      expect(done.detail, contains('3 张脉冲券已到账'));
      final waiting = DailyStatus.parse(_summary(done: true, pending: true));
      expect(waiting.syncing, isTrue);
      expect(waiting.detail, contains('脉冲券同步中'));
      expect(waiting.detail, isNot(contains('脉冲券已到账')));
      final flash = DailyStatus.parse(_summary(done: true, flash: true));
      expect(flash.detail, contains('0.01 闪'));
      expect(flash.detail, isNot(contains('EXP')));
      expect(flash.detail, isNot(contains('脉冲券')));
      for (final invalid in [
        null,
        {},
        {'checkin_amount': -1},
        {'checkin_amount': false},
        {..._summary(done: true), 'checkin_amount': 3},
      ]) {
        expect(() => DailyStatus.parse(invalid), throwsFormatException);
      }
    },
  );
  test('one consistent next ticket and a valid breakdown are required', () {
    final p = PulseOffer.parse(_rules(2));
    expect(p.odds, [('0.16 闪', '≈33.3333%'), ('7 EXP', '≈66.6666%')]);
    expect(p.choice, isNotNull);
    for (final extra in <Json>[
      {'total_weight': 4},
      {'selection_version': 2},
      {'ticket_cost': 2},
      {'rewards': []},
      {'rewards': {}},
      {
        'draws': [null, ..._rules(1)['draws']],
      },
      {'draws': []},
      {'selection': 'other'},
      {'enabled': false},
      {'ticket_count': 0},
      {'experience_only': true},
      {'quota_per_unit': 0},
    ]) {
      expect(PulseOffer.parse({..._rules(2), ...extra}).choice, isNull);
    }
    final exp = PulseOffer.parse({
      ..._rules(1),
      'experience_only': true,
      'draws': [
        {'selection': 'first', 'experience_only': true},
      ],
      'rewards': [
        {'reward_type': 'community_exp', 'amount': 10, 'weight': 3},
      ],
    });
    expect(exp.choice, isNotNull);
    expect(exp.odds.single, ('10 EXP', '100%'));
    expect(PulseReward.parse(_receipt('demo')).value(null), contains('待核对'));
  });
  test(
    'member reads handle both response formats without a network connection',
    () async {
      int step = 0;
      final api = Api(
        client: MockClient((r) async {
          if (step++ == 0)
            return ok([
              {'link': 'pulse_user_center', 'binding': true},
            ]);
          if (step == 2) return ok(_summary());
          if (step == 3)
            return http.Response.bytes(utf8.encode(jsonEncode(_rules(1))), 200);
          return http.Response.bytes(
            utf8.encode(jsonEncode({'rewards': []})),
            200,
          );
        }),
      );
      addTearDown(api.dispose);
      expect(await api.pulseBound(), isTrue);
      expect(DailyStatus.parse(await api.dailySummary()).done, isFalse);
      expect(PulseOffer.parse(await api.pulseRules()).tickets, 1);
      expect((await api.pulseHistory())['rewards'], isEmpty);
    },
  );
  group('account state', () {
    late Library db;
    late _Api api;
    late PulseState state;
    PulseState newState([String id = '31']) {
      db.switchAccount(id);
      final m = PulseState(api, db, id);
      addTearDown(m.dispose);
      return m;
    }

    setUp(() async {
      db = await library();
      api = _Api();
      addTearDown(api.dispose);
      state = newState();
    });
    test(
      'no reads for a guest, no balances or operations while unlinked',
      () async {
        api.linked = false;
        await state.refresh(details: true);
        await state.checkIn(visible: _visible);
        expect((api.balances, api.histories, api.claims), (0, 0, 0));
        final guest = newState('');
        await guest.refresh(details: true);
        expect(api.reads, 1);
      },
    );
    test('only one claim, even across taps and a competing refresh', () async {
      await state.refresh();
      await Future.wait([
        state.checkIn(visible: _visible),
        state.checkIn(visible: _visible),
        state.refresh(details: true),
      ]);
      await Future<void>.delayed(Duration.zero);
      expect(api.claims, 1);
      expect(state.daily?.done, isTrue);
      expect(state.offer?.tickets, 6);
    });
    test(
      'new day, changed eligibility and completion elsewhere require no write',
      () async {
        await state.refresh();
        for (final next in [
          _summary(day: '2026-12-30'),
          _summary(flash: true),
          _summary(done: true),
        ]) {
          api.summary = next;
          await state.checkIn(visible: _visible);
          expect(api.claims, 0);
        }
        expect(state.daily?.done, isTrue);
      },
    );
    test(
      'missing or failed summaries cannot become a successful claim',
      () async {
        api.read = () async => throw _offline;
        await state.refresh();
        expect(state.daily, isNull);
        expect(state.canCheck, isFalse);
        api.read = null;
        await state.refresh();
        api.claim = () async => throw _offline;
        await state.checkIn(visible: _visible);
        expect(state.daily?.done, isFalse);
        expect(state.dailyError, contains('未确认'));
        expect(api.claims, 1);
      },
    );
    test(
      'lost check-in response is reconciled by reading, not replaying',
      () async {
        await state.refresh();
        api.claim = () async {
          api.summary = _summary(done: true, pending: true);
          throw _offline;
        };
        await state.checkIn(visible: _visible);
        expect(state.daily?.done, isTrue);
        expect(state.shouldRefresh, isTrue);
        expect(api.claims, 1);
      },
    );
    test(
      'leaving or switching account during eligibility read cancels submission',
      () async {
        await state.refresh();
        bool visible = true;
        final task = state.checkIn(visible: () => visible);
        visible = false;
        await task;
        expect(api.claims, 0);
        final second = state.checkIn(visible: _visible);
        db.switchAccount('47');
        await second;
        expect(api.claims, 0);
        expect(state.active, isFalse);
      },
    );
    test(
      'a late balance cannot restore access after a binding failure',
      () async {
        final slow = Completer<Json>();
        api.balance = () => slow.future;
        api.history = (_) async => throw _unlinked;
        final request = state.refresh(details: true);
        await Future<void>.delayed(Duration.zero);
        slow.complete(_rules(3));
        await request;
        expect(state.bound, isFalse);
        expect(state.offer, isNull);
        expect(state.canDraw, isFalse);
      },
    );
    test('a changed offer invalidates confirmation; concurrent requests spend once', () async {
      await state.refresh(details: true);
      final previous = state.offer;
      await state.refresh(details: true);
      await state.draw(previous, visible: _visible);
      expect(api.draws, isEmpty);
      await Future.wait([
        state.draw(state.offer, visible: _visible),
        state.draw(state.offer, visible: _visible),
      ]);
      expect(api.draws.length, 1);
      expect(state.result?.value(state.offer?.unit), '0.16 闪');
      expect(state.offer?.tickets, 2);
      expect(state.history?.length, 1);
      expect(await db.vault.readAll(), isEmpty);
      expect(db.prefs.getKeys(), isEmpty);
    });
    test('unconfirmed action survives restart without crossing accounts or automatic retry', () async {
      api.draw = (_) async => throw _offline;
      await state.refresh(details: true);
      await state.draw(state.offer, visible: _visible);
      expect(state.pending, isTrue);
      expect(state.canDraw, isFalse);
      final other = newState('47');
      await other.refresh(details: true);
      expect(other.pending, isFalse);
      expect(other.result, isNull);
      final restored = newState();
      await restored.refresh(details: true);
      expect(restored.canResume, isTrue);
      expect(api.draws.length, 1);
      api.draw = null;
      await restored.draw(restored.offer, visible: _visible, retry: true);
      expect(api.draws.length, 2);
      expect(api.draws.first == api.draws.last, isTrue);
      expect(restored.pending, isFalse);
      expect(restored.result, isNotNull);
      expect(await db.vault.readAll(), isEmpty);
    });
    test(
      'delayed receipt restores count and units and does not resubmit',
      () async {
        api.draw = (_) async => throw _offline;
        await state.refresh(details: true);
        await state.draw(state.offer, visible: _visible);
        api.records.add(_receipt(api.draws.single.$1));
        api.tickets = 2;
        final restored = newState();
        await restored.refresh(details: true);
        expect(restored.pending, isFalse);
        expect(restored.offer?.tickets, 2);
        expect(restored.result?.value(restored.offer?.unit), '0.16 闪');
        expect(api.draws.length, 1);
      },
    );
    test('a mismatched history cannot authorize a retry and bad storage fails closed', () async {
      api.draw = (_) async => throw _offline;
      await state.refresh(details: true);
      await state.draw(state.offer, visible: _visible);
      api.history = (_) async => {
        'rewards': [_receipt('other')],
      };
      await state.draw(state.offer, visible: _visible, retry: true);
      expect(state.pending, isTrue);
      expect(state.result, isNull);
      expect(api.draws.length, 1);
      final key = (await db.vault.readAll()).keys.single;
      await db.vault.write(key: key, value: 'broken');
      await state.refresh(details: true);
      expect(state.canResume, isFalse);
      expect(state.canDraw, isFalse);
      expect(state.warning, contains('安全存储'));
    });
    test('a definite rejection refreshes the offer without retrying', () async {
      api.draw = (_) async =>
          throw const ApiFailure(409, 'selection_changed', 'changed');
      await state.refresh(details: true);
      await state.draw(state.offer, visible: _visible);
      expect(state.pending, isFalse);
      expect(state.warning, contains('重新确认'));
      expect(state.result, isNull);
      expect(api.draws.length, 1);
    });
  });
  Future<AppHub> open(
    WidgetTester t,
    _Api api, {
    bool guest = false,
    double width = 390,
    bool dark = false,
  }) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = Size(width, 810);
    addTearDown(t.view.resetDevicePixelRatio);
    addTearDown(t.view.resetPhysicalSize);
    final db = await library();
    if (dark) await db.prefs.setString('theme', 'dark');
    if (!guest) await db.vault.write(key: Library.session, value: 'offline');
    final hub = AppHub(db, client: api);
    await t.pumpWidget(MetarApp(hub: hub));
    await t.pumpAndSettle();
    return hub;
  }

  Future<void> close(WidgetTester t) async {
    await t.pumpWidget(const SizedBox.shrink());
    await t.pump();
  }

  Future<void> tap(WidgetTester t, String text) async {
    await t.tap(find.text(text).last);
    await t.pumpAndSettle();
  }

  testWidgets(
    'guest sees the entry on home and profile; opening requests login only',
    (t) async {
      final api = _Api();
      await open(t, api, guest: true);
      await tap(t, '签到 · Pulse');
      expect(find.byType(PulsePage), findsNothing);
      expect(find.byType(TextField), findsWidgets);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      await tap(t, '我的');
      expect(find.text('每日签到'), findsOneWidget);
      expect(find.text('Pulse 权益'), findsOneWidget);
      expect((api.reads, api.balances, api.claims), (0, 0, 0));
      await close(t);
    },
  );
  testWidgets(
    'profile check-in and the shared Pulse page report real receipts and a single confirmed draw',
    (t) async {
      final api = _Api();
      final hub = await open(t, api);
      expect(api.reads, 0);
      await tap(t, '我的');
      expect(api.reads, 1);
      expect(api.balances, 0);
      await tap(t, '每日签到');
      expect(api.claims, 1);
      expect(find.text('今日已签到'), findsOneWidget);
      expect(find.textContaining('3 张脉冲券已到账'), findsOneWidget);
      await tap(t, 'Pulse 权益');
      expect(find.text('可用脉冲券'), findsOneWidget);
      expect(find.text('今日已签到'), findsOneWidget);
      expect(hub.pulse.offer?.tickets, 6);
      await tap(t, '开启一次脉冲');
      await tap(t, '取消');
      expect(api.draws, isEmpty);
      await tap(t, '开启一次脉冲');
      await tap(t, '确认开启');
      expect(api.draws.length, 1);
      expect(hub.pulse.offer?.tickets, 5);
      expect(find.text('最近一次抽奖'), findsOneWidget);
      expect(find.text('0.16 闪'), findsWidgets);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(find.text('5 张可用券'), findsOneWidget);
      api.onExpired!();
      await t.pumpAndSettle();
      expect(hub.signedIn, isFalse);
      expect(find.text('5 张可用券'), findsNothing);
      expect(find.text('今日已签到'), findsNothing);
      await close(t);
    },
  );
  testWidgets(
    'home shortcut opens flash-only details without claiming; narrow dark layout supports large type',
    (t) async {
      final api = _Api()
        ..flash = true
        ..summary = _summary(flash: true);
      t.platformDispatcher.textScaleFactorTestValue = 1.4;
      addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
      await open(t, api, width: 320, dark: true);
      await tap(t, '签到');
      expect(api.claims, 0);
      expect(find.textContaining('不计连签'), findsOneWidget);
      await t.ensureVisible(find.text('领取 0.01 闪'));
      await t.pumpAndSettle();
      await tap(t, '领取 0.01 闪');
      expect(api.claims, 1);
      expect(find.text('今日已申领'), findsOneWidget);
      await t.ensureVisible(find.text('下一张券的奖项与概率'));
      await t.pumpAndSettle();
      await tap(t, '下一张券的奖项与概率');
      expect(find.text('≈33.3333%'), findsOneWidget);
      expect(t.takeException(), isNull);
      await close(t);
    },
  );
  testWidgets(
    'unlinked member must choose to open the browser; cancel makes no request',
    (t) async {
      final api = _Api()..linked = false;
      await open(t, api);
      await tap(t, '签到 · Pulse');
      await tap(t, '去绑定');
      expect(find.text('打开绑定页'), findsOneWidget);
      await tap(t, '取消');
      expect((api.balances, api.claims, api.histories), (0, 0, 0));
      await close(t);
    },
  );
  testWidgets(
    'hidden profile and background stop polling; resume is read-only',
    (t) async {
      final api = _Api()..summary = _summary(done: true, pending: true);
      await open(t, api);
      await tap(t, '我的');
      final first = api.reads;
      await t.pump(const Duration(seconds: 6));
      await t.pumpAndSettle();
      expect(api.reads, greaterThan(first));
      await tap(t, '首页');
      final hidden = api.reads;
      await t.pump(const Duration(seconds: 8));
      expect(api.reads, hidden);
      await tap(t, '签到 · Pulse');
      final active = api.reads;
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await t.pump(const Duration(seconds: 8));
      expect(api.reads, active);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      expect(api.reads, greaterThan(active));
      expect(api.claims, 0);
      expect(api.draws, isEmpty);
      await close(t);
    },
  );
  testWidgets(
    'session expiry while a dialog is open dismisses the old account',
    (t) async {
      final api = _Api();
      final hub = await open(t, api, width: 375);
      await tap(t, '签到 · Pulse');
      await tap(t, '开启一次脉冲');
      expect(find.text('确认开启'), findsOneWidget);
      api.onExpired!();
      await t.pumpAndSettle();
      expect(find.byType(PulsePage), findsNothing);
      expect(find.text('确认开启'), findsNothing);
      expect(api.draws, isEmpty);
      expect(hub.signedIn, isFalse);
      await close(t);
    },
  );
  testWidgets(
    'twice opening the shortcut keeps a single route and no automatic claim',
    (t) async {
      final api = _Api();
      final hub = await open(t, api);
      final context = hub.nav.currentContext!;
      unawaited(hub.openPulse(context));
      unawaited(hub.openPulse(context));
      await t.pumpAndSettle();
      expect(api.balances, 1);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(find.byType(PulsePage), findsNothing);
      expect(api.claims, 0);
      await close(t);
    },
  );
  testWidgets(
    'a lost draw response requires a second explicit decision to resume',
    (t) async {
      final api = _Api()..draw = (_) async => throw _offline;
      await open(t, api);
      await tap(t, '签到 · Pulse');
      await tap(t, '开启一次脉冲');
      await tap(t, '确认开启');
      expect(api.draws.length, 1);
      await tap(t, '核对上次结果');
      await tap(t, '取消');
      expect(api.draws.length, 1);
      api.draw = null;
      await tap(t, '核对上次结果');
      await tap(t, '核对并继续');
      expect(api.draws.length, 2);
      expect(api.draws.first == api.draws.last, isTrue);
      expect(find.text('最近一次抽奖'), findsOneWidget);
      await close(t);
    },
  );
}
