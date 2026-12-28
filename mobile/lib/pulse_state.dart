import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';

import 'core.dart';
import 'local.dart';

int? _count(dynamic n) =>
    n is int && n >= 0 && n <= 9007199254740991 ? n : null;

bool _day(dynamic value) {
  if (value is! String || !RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(value))
    return false;
  return DateTime.tryParse(value)?.toIso8601String().split('T').first == value;
}

const _flashStates = {
  'preparing': '准备中',
  'not_issued': '未发放',
  'settled': '已到账',
  'pending': '发放中',
  'blocked': '待处理',
  'reversed': '已撤销',
  'unavailable': '到账状态暂不可用',
};

/// A missing preview is not evidence of zero usage. Only a receipt may say
/// that tickets were delivered. No device-side calendar or reward estimates.
class DailyStatus {
  DailyStatus._(
    this.level,
    this.experience,
    this.streak,
    this.done,
    this.day,
    this.flashOnly,
    this.tickets,
    this.detail,
    this.syncing,
  );
  final int? level, experience, streak, tickets;
  final bool done, flashOnly, syncing;
  final String? day;
  final String detail;
  (String?, bool, int?) get offer => (day, flashOnly, tickets);

  factory DailyStatus.parse(dynamic value) {
    final data = obj(value);
    final amount = _count(data['checkin_amount']);
    if (amount == null || (amount > 0 && data['checkin_receipt'] != null))
      throw const FormatException();
    final done = amount == 0;
    final item = obj(data[done ? 'checkin_receipt' : 'checkin_preview']);
    final day = _day(item['day']) ? item['day'] as String : null;
    bool only = false, syncing = false;
    int? tickets;
    String detail = done ? '今日已签到，到账明细待核对' : '签到时核实昨日 API 消费';
    if (day != null && !done) {
      final count = _count(item['tickets']);
      if (item['mode'] == 'normal' && (count == 0 || count == 3)) {
        tickets = count;
        detail = count == 3 ? '经验 · 随机闪 · 3 张脉冲券' : '经验 · 随机闪';
      } else if (item['mode'] == 'flash_only' && count == 0) {
        only = true;
        tickets = 0;
        detail = '昨日无 API 消费，仅可领 0.01 闪，不计连签';
      }
    } else if (day != null) {
      final state = item['flash_status'];
      final label = _flashStates[state];
      final flash = item['flash_amount'];
      final exp = _count(item['experience']);
      final valid =
          flash is String &&
          RegExp(r'^(0|[1-9]\d{0,11})\.\d{2}$').hasMatch(flash);
      syncing =
          item['tickets_pending'] == true ||
          const {'pending', 'preparing', 'unavailable'}.contains(state);
      if (label != null && exp != null) {
        if (item['flash_only'] == true) {
          only = true;
          detail = exp == 0 && flash == '0.01' && state != 'not_issued'
              ? '0.01 闪 · $label，不计连签'
              : '今日已申领，明细待核对';
        } else if (item['flash_only'] == null || item['flash_only'] == false) {
          final parts = ['$exp EXP 已到账'];
          if (state == 'preparing' ||
              state == 'unavailable' ||
              state == 'not_issued') {
            parts.add('闪$label');
          } else if (valid) {
            parts.add('$flash 闪$label');
          } else {
            parts.add('闪待核对');
          }
          if (item['tickets_pending'] == true) {
            parts.add('脉冲券同步中');
          } else if (_count(item['tickets_delivered']) == 3) {
            parts.add('3 张脉冲券已到账');
          }
          detail = parts.join(' · ');
        }
      }
    }
    return DailyStatus._(
      _count(obj(data['level'])['number']),
      _count(data['experience']),
      _count(data['streak']),
      done,
      day,
      only,
      tickets,
      detail,
      syncing,
    );
  }
}

// Display only. Keep the same truncation and approximation mark as the web.
String _ratio(BigInt n, BigInt d, int digits) {
  final scale = BigInt.from(10).pow(digits);
  final fraction = (n % d) * scale;
  final tail = (fraction ~/ d)
      .toString()
      .padLeft(digits, '0')
      .replaceFirst(RegExp(r'0+$'), '');
  return '${fraction % d == BigInt.zero ? '' : '≈'}${n ~/ d}${tail.isEmpty ? '' : '.$tail'}';
}

String _value(String type, int amount, int? unit) {
  if (type == 'community_exp') return '$amount EXP';
  if (unit == null || unit <= 0) return '闪数待核对';
  return '${_ratio(BigInt.from(amount), BigInt.from(unit), 6)} 闪';
}

class PulseReward {
  PulseReward._(
    this._id,
    this._action,
    this.type,
    this.amount,
    this.status,
    this.created,
    this.bonus,
  );
  final String _id, _action, type, status;
  final DateTime? created;
  final int amount;
  final String? bonus;
  String value(int? unit) => _value(type, amount, unit);
  bool get syncing => status == '发放中' || (bonus?.contains('发放中') ?? false);
  static const states = {
    'pending': '发放中',
    'settling': '发放中',
    'settled': '已到账',
    'reversed': '已撤销',
    'failed': '待处理',
    'settlement_dead': '待处理',
    'reversal_pending': '待撤销',
    'shadow': '待处理',
  };
  factory PulseReward.parse(dynamic data) {
    final r = obj(data);
    final id = r['grant_id'],
        action = r['action_id'],
        amount = _count(r['amount']),
        type = r['reward_type'];
    if (id is! String ||
        id.isEmpty ||
        action is! String ||
        action.isEmpty ||
        amount == null ||
        (type != 'community_exp' && type != 'newapi_quota'))
      throw const FormatException();
    final bonus = _count(r['bonus_experience']);
    final state = states[r['bonus_experience_status']] ?? '待核对';
    return PulseReward._(
      id,
      action,
      type,
      amount,
      states[r['status']] ?? '待核对',
      DateTime.tryParse(str(r['created_at']))?.toLocal(),
      type == 'newapi_quota' && bonus != null && bonus > 0 && bonus <= 1000000
          ? '另有 $bonus EXP · $state'
          : null,
    );
  }
}

List<PulseReward> _history(dynamic data) {
  final list = obj(data)['rewards'];
  if (list is! List) throw const FormatException();
  return list.map(PulseReward.parse).toList(growable: false);
}

class PulseOffer {
  PulseOffer._(
    this.tickets,
    this.unit,
    this.choice,
    this.explanation,
    this.expiry,
    this.odds,
    this.bonus,
  );
  final int tickets;
  final int? unit, bonus;
  final String? choice;
  final String explanation;
  final DateTime? expiry;
  final List<(String, String)> odds;
  factory PulseOffer.parse(dynamic data) {
    final r = obj(data);
    final tickets = _count(r['ticket_count']),
        unit = _count(r['quota_per_unit']);
    if (tickets == null || r['enabled'] is! bool) throw const FormatException();
    final exp = r['experience_only'] == true;
    final draws = r['draws'];
    final next = draws is List && draws.isNotEmpty
        ? obj(draws.first)
        : <String, dynamic>{};
    final first = next['selection'];
    final prizes = r['rewards'] is List ? rows(r['rewards']) : <Json>[];
    final total = _count(r['total_weight']);
    final odds = <(String, String)>[];
    if (total != null && total > 0 && prizes.isNotEmpty) {
      BigInt sum = BigInt.zero;
      for (final prize in prizes) {
        final amount = _count(prize['amount']),
            weight = _count(prize['weight']),
            type = prize['reward_type'];
        if (amount == null ||
            amount == 0 ||
            weight == null ||
            weight == 0 ||
            (type != 'community_exp' && type != 'newapi_quota') ||
            (type == 'newapi_quota' && (unit == null || unit == 0 || exp))) {
          sum = BigInt.zero;
          break;
        }
        sum += BigInt.from(weight);
        final numerator = BigInt.from(weight) * BigInt.from(100),
            denominator = BigInt.from(total);
        final pct = numerator * BigInt.from(10000) < denominator
            ? '<0.0001'
            : _ratio(numerator, denominator, 4);
        odds.add((_value(type, amount, unit), '$pct%'));
      }
      if (sum != BigInt.from(total) ||
          (r['rewards'] as List).length != odds.length)
        odds.clear();
    }
    final can =
        tickets > 0 &&
        r['enabled'] == true &&
        _count(r['selection_version']) == 3 &&
        _count(r['ticket_cost']) == 1 &&
        r['experience_only'] is bool &&
        next['experience_only'] == exp &&
        odds.isNotEmpty &&
        first is String &&
        first.trim().isNotEmpty &&
        first.length <= 1024 &&
        r['selection'] == first;
    final description = can
        ? (exp
              ? '下一张 · 仅抽经验'
              : r['protected_pool'] == true
              ? '下一张 · 沿用原奖池'
              : '每次使用 1 张脉冲券')
        : tickets == 0
        ? '暂无可用券'
        : switch (r['unavailable_reason']) {
            'activity_paused' ||
            'rule_inactive' ||
            'no_active_period' => '当前活动未开放',
            'budget_exhausted' => '本期奖励已发完',
            _ => '当前暂不可抽，请刷新确认',
          };
    final bonus = _count(r['bonus_experience_percent']);
    return PulseOffer._(
      tickets,
      unit,
      can ? first : null,
      description,
      exp ? null : DateTime.tryParse(str(r['quota_expires_at']))?.toLocal(),
      List.unmodifiable(odds),
      bonus != null && bonus > 0 && bonus <= 100 ? bonus : null,
    );
  }
}

class _Attempt {
  _Attempt(this.id, this.choice);
  final String id, choice;
  String encode() => jsonEncode({'id': id, 'choice': choice});
  factory _Attempt.decode(String source) {
    final r = obj(jsonDecode(source));
    final id = r['id'], choice = r['choice'];
    if (id is! String ||
        !RegExp(r'^[a-zA-Z0-9_-]{1,96}$').hasMatch(id) ||
        choice is! String ||
        choice.isEmpty ||
        choice.length > 1024)
      throw const FormatException();
    return _Attempt(id, choice);
  }
}

/// One per signed-in account, shared by the profile and Pulse route. No live
/// balance, check-in result or history is persisted. Only the original intent
/// for an unresolved ticket is kept in device secure storage.
class PulseState extends ChangeNotifier {
  PulseState(this._api, this._library, this.owner);
  final Api _api;
  final Library _library;
  final String owner;
  bool _disposed = false;
  bool get _current =>
      !_disposed && validId(owner) && _library.scope == 'member.$owner';
  bool busy = false, checking = false, drawing = false;
  bool? bound;
  DailyStatus? daily;
  PulseOffer? offer;
  List<PulseReward>? history;
  PulseReward? result;
  String? warning, dailyError, historyError;
  _Attempt? _pending;
  bool get pending => _pending != null;
  bool _storageReady = false;
  String get _key => 'metar.member.$owner.pulse.pending';
  bool get canCheck =>
      _current && !busy && daily?.done == false && bound == true;
  bool get canResume => _current && bound == true && _storageReady && pending;
  bool get canDraw =>
      _current &&
      !busy &&
      bound == true &&
      _storageReady &&
      !pending &&
      offer?.choice != null;
  bool get shouldRefresh =>
      daily?.syncing == true ||
      result?.syncing == true ||
      (history?.any((item) => item.syncing) ?? false);
  bool _requestedDetails = false;
  bool get active => _current;
  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }

  void _emit() {
    if (_current) notifyListeners();
  }

  void _clearBenefits() {
    offer = null;
    history = null;
    result = null;
    _storageReady = false;
    _pending = null;
    historyError = null;
  }

  Future<void> _locked(Future<void> Function() work) async {
    if (!_current || busy) return;
    busy = true;
    _emit();
    try {
      await work();
    } finally {
      busy = false;
      checking = false;
      drawing = false;
      _emit();
      if (_current && _requestedDetails) {
        _requestedDetails = false;
        unawaited(refresh(details: true));
      }
    }
  }

  Future<void> refresh({bool details = false}) async {
    if (!_current) return;
    if (busy) {
      if (details && !_inDetails) _requestedDetails = true;
      return;
    }
    _inDetails = details;
    await _locked(() async {
      await _readDaily();
      if (!_current || bound != true) return;
      if (details) await _readBenefits();
    });
  }

  bool _inDetails = false;

  Future<void> _readDaily() async {
    dailyError = null;
    Future<bool?> binding() async {
      try {
        return await _api.pulseBound();
      } catch (_) {
        return null;
      }
    }

    final access = binding();
    DailyStatus? next;
    try {
      next = DailyStatus.parse(await _api.dailySummary());
    } catch (_) {
      /* no inferred eligibility */
    }
    final linked = await access;
    if (!_current) return;
    bound = linked;
    if (linked != true) {
      _clearBenefits();
      warning = null;
    }
    if (next == null) {
      daily = null;
      dailyError = '签到状态暂时不可用，请刷新';
    } else {
      daily = next;
    }
    if (linked == null) dailyError = '暂时无法确认绑定状态，请刷新';
    _emit();
  }

  Future<void> checkIn({
    required bool Function() visible,
    bool details = false,
  }) async {
    if (!canCheck || !visible()) return;
    final before = daily!.offer;
    checking = true;
    _inDetails = details;
    await _locked(() async {
      // Stale screens, midnight rollovers and completion on another device
      // must not spend a tap on a different day's offer.
      await _readDaily();
      if (!_current ||
          bound != true ||
          daily == null ||
          daily!.done ||
          dailyError != null)
        return;
      if (!visible()) return;
      if (before != daily!.offer) {
        dailyError = '今日资格有变化，请确认后再签到';
        return;
      }
      try {
        final receipt = DailyStatus.parse(await _api.checkIn());
        if (!receipt.done) throw const FormatException();
        if (!_current) return;
        daily = receipt;
      } catch (error) {
        if (!_current) return;
        if (_bindingLost(error)) return;
        await _readDaily();
        if (!_current) return;
        if (daily?.done != true) {
          dailyError =
              error is ApiFailure && error.code == 'checkin_unavailable'
              ? '昨日消费暂时无法核实，请稍后重试'
              : '签到结果未确认，请刷新核对';
        }
      }
      if (!_current) return;
      _emit();
      if (details && bound == true)
        await _readBenefits();
      else if (daily?.done == true)
        offer = null;
    });
  }

  Future<void> _readBenefits() async {
    warning = null;
    historyError = null;
    Future<void> rules() async {
      try {
        final next = PulseOffer.parse(await _api.pulseRules());
        if (_current && bound == true) offer = next;
      } catch (e) {
        if (!_current || bound != true) return;
        offer = null;
        if (_bindingLost(e)) return;
        warning = '暂时无法读取脉冲券，请刷新';
      }
    }

    Future<void> records() async {
      try {
        final items = _history(await _api.pulseHistory());
        if (!_current || bound != true) return;
        history = items;
        final latest = items.where((e) => e._id == result?._id).firstOrNull;
        if (latest != null) result = latest;
      } catch (e) {
        if (!_current || bound != true || _bindingLost(e)) return;
        history = null;
        historyError = '记录暂不可用，请下拉刷新';
      }
    }

    await Future.wait([rules(), records(), _restore()]);
    if (!canResume) return;
    await _resolve(_pending!, retry: false);
    // Recovery can race a still-settling operation. Re-read the count after
    // its result has been confirmed, rather than decrementing it locally.
    if (_current && bound == true && !pending) await rules();
  }

  bool _bindingLost(Object error) {
    if (error is ApiFailure &&
        const {
          'binding_required',
          'account_unavailable',
        }.contains(error.code)) {
      bound = error.code == 'binding_required' ? false : null;
      _clearBenefits();
      warning = null;
      if (bound == null) dailyError = '暂时无法确认绑定状态，请刷新';
      return true;
    }
    return false;
  }

  Future<void> _restore() async {
    _storageReady = false;
    try {
      final raw = await _library.vault.read(key: _key);
      if (!_current || bound != true) return;
      _pending = raw == null ? null : _Attempt.decode(raw);
      _storageReady = true;
    } catch (_) {
      if (_current && bound == true) warning = '无法核对上次操作，请检查安全存储';
    }
  }

  Future<void> _finish(_Attempt attempt, PulseReward? reward) async {
    if (!_current) return;
    if (reward != null) {
      if (reward._action != attempt.id) throw const FormatException();
      result = reward;
      history = [reward, ...?history?.where((r) => r._id != reward._id)];
    }
    offer = null;
    try {
      await _library.vault.delete(key: _key);
    } catch (_) {
      // A storage failure after confirmation is not a network failure.
      // Keep the outcome visible and block another draw until a fresh read.
      if (_current) {
        _storageReady = false;
        warning = '无法清理上次操作，请检查安全存储后刷新';
      }
      return;
    }
    if (!_current) return;
    _pending = null;
    if (reward != null) warning = null;
  }

  Future<void> _resolve(
    _Attempt attempt, {
    required bool retry,
    bool Function()? visible,
  }) async {
    try {
      final found = _history(await _api.pulseHistory(action: attempt.id));
      if (!_current) return;
      final known = history?.where((item) => item._action == attempt.id);
      if (found.isNotEmpty || (known?.isNotEmpty ?? false)) {
        await _finish(attempt, found.isNotEmpty ? found.single : known!.single);
        return;
      }
      if (retry && visible?.call() == true) {
        await _send(attempt);
        return;
      }
      warning = '上次结果尚未确认，可继续核对原操作';
    } catch (e) {
      if (_current && !_bindingLost(e)) warning = '暂时无法核对上次结果，请稍后刷新';
    }
  }

  Future<void> draw(
    PulseOffer? confirmed, {
    required bool Function() visible,
    bool retry = false,
  }) async {
    if (busy || !visible()) return;
    if (retry ? !canResume : (!canDraw || !identical(confirmed, offer))) return;
    drawing = true;
    _inDetails = true;
    await _locked(() async {
      if (retry) {
        await _resolve(_pending!, retry: true, visible: visible);
      } else {
        final attempt = _Attempt(requestId(), confirmed!.choice!);
        try {
          await _library.vault.write(key: _key, value: attempt.encode());
        } catch (_) {
          if (_current) {
            _storageReady = false;
            warning = '无法安全记录本次操作，未抽取';
          }
          return;
        }
        if (!_current) return;
        _pending = attempt;
        if (!visible()) return;
        await _send(attempt);
      }
      if (!_current || bound != true || pending) return;
      final note = warning;
      await _readDaily();
      if (_current && bound == true) await _readBenefits();
      if (note != null && _current && bound == true) warning = note;
    });
  }

  Future<void> _send(_Attempt attempt) async {
    warning = null;
    result = null;
    try {
      final reward = PulseReward.parse(
        await _api.pulseOnce(attempt.id, attempt.choice),
      );
      await _finish(attempt, reward);
    } catch (error) {
      if (!_current || _bindingLost(error)) return;
      if (error is ApiFailure &&
          const {
            'action_rejected',
            'selection_changed',
            'selection_required',
          }.contains(error.code)) {
        warning = '券或奖池状态已更新，未扣券，请重新确认';
        await _finish(attempt, null);
        return;
      }
      await _resolve(attempt, retry: false);
    }
  }
}
