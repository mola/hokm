import 'package:flutter/material.dart';

import '../net/api_client.dart';
import '../util/jalali.dart';
import 'app_theme.dart';

/// Tournaments: what is scheduled, in Jalali, and whether you are in.
class TournamentsScreen extends StatefulWidget {
  const TournamentsScreen({super.key, this.api});

  final ApiClient? api;

  @override
  State<TournamentsScreen> createState() => _TournamentsScreenState();
}

class _TournamentsScreenState extends State<TournamentsScreen> {
  late final ApiClient _api = widget.api ?? ApiClient();

  bool _loading = true;
  String? _error;
  List<Map<String, dynamic>> _rows = [];

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await _api.get('/v1/tournaments');
      final raw = (data['tournaments'] as List?) ?? const [];
      _rows = raw.map((e) => (e as Map).cast<String, dynamic>()).toList();
    } on ApiException catch (e) {
      _error = e.persian;
    } catch (e) {
      _error = e.toString();
    }
    if (!mounted) return;
    setState(() => _loading = false);
  }

  Future<void> _register(String id, bool registered) async {
    try {
      if (registered) {
        await _api.delete('/v1/tournaments/$id/register');
      } else {
        await _api.post('/v1/tournaments/$id/register');
      }
      await _load();
    } on ApiException catch (e) {
      if (mounted) _toast(e.persian);
    }
  }

  Future<void> _create() async {
    final name = await showDialog<String>(
      context: context,
      builder: (context) => const _CreateDialog(),
    );
    if (name == null || name.trim().isEmpty) return;
    try {
      final starts = DateTime.now().toUtc().add(const Duration(hours: 24));
      await _api.post('/v1/tournaments', {
        'name': name.trim(),
        'startsAt': starts.toIso8601String(),
        'maxPlayers': 16,
      });
      await _load();
    } on ApiException catch (e) {
      if (mounted) _toast(e.persian);
    }
  }

  void _toast(String text) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(text), duration: const Duration(seconds: 2)),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Container(
        decoration: feltBackground,
        child: SafeArea(
          child: Column(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(8, 8, 8, 0),
                child: Row(
                  children: [
                    IconButton(
                      onPressed: () => Navigator.of(context).maybePop(),
                      icon: const Icon(
                        Icons.arrow_forward_rounded,
                        color: Colors.white70,
                      ),
                    ),
                    const Expanded(
                      child: Text(
                        'تورنمنت‌ها',
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 18,
                          fontWeight: FontWeight.w700,
                          color: gold,
                        ),
                      ),
                    ),
                    IconButton(
                      onPressed: _create,
                      tooltip: 'ساخت تورنمنت',
                      icon: const Icon(Icons.add_circle_outline_rounded, color: gold),
                    ),
                  ],
                ),
              ),
              Expanded(child: _body()),
            ],
          ),
        ),
      ),
    );
  }

  Widget _body() {
    if (_loading) {
      return const Center(child: CircularProgressIndicator(color: gold));
    }
    if (_error != null) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(_error!, style: const TextStyle(color: Colors.white60)),
            const SizedBox(height: 12),
            ElevatedButton(onPressed: _load, child: const Text('تلاش دوباره')),
          ],
        ),
      );
    }
    if (_rows.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(28),
          child: Text(
            'تورنمنتی برنامه‌ریزی نشده است.\nبا دکمهٔ بالا یکی بساز؛ زمان شروع ۲۴ ساعت بعد است.',
            textAlign: TextAlign.center,
            style: TextStyle(color: Colors.white54, height: 1.8, fontSize: 13),
          ),
        ),
      );
    }

    return RefreshIndicator(
      onRefresh: _load,
      child: ListView.separated(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 20),
        itemCount: _rows.length,
        separatorBuilder: (_, _) => const SizedBox(height: 10),
        itemBuilder: (context, i) => _row(_rows[i]),
      ),
    );
  }

  Widget _row(Map<String, dynamic> t) {
    final id = t['id'] as String;
    final registered = t['registered'] as bool? ?? false;
    final status = t['status'] as String? ?? 'upcoming';
    final starts = DateTime.tryParse(t['startsAt'] as String? ?? '') ?? DateTime.now();
    final players = (t['players'] as num?)?.toInt() ?? 0;
    final maxPlayers = (t['maxPlayers'] as num?)?.toInt() ?? 0;
    final open = status == 'upcoming';

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(16),
        gradient: const LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [Color(0xFF5C121C), Color(0xFF34080E)],
        ),
        border: Border.all(
          color: registered ? gold : gold.withValues(alpha: 0.3),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  t['name'] as String? ?? 'تورنمنت',
                  style: const TextStyle(
                    fontSize: 14.5,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              _statusChip(status),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            JalaliDate.fromGregorian(starts).formatWithTime(starts),
            style: const TextStyle(fontSize: 11.5, color: Colors.white60),
          ),
          const SizedBox(height: 8),
          Row(
            children: [
              Text(
                '${toPersianDigits(players)} از ${toPersianDigits(maxPlayers)} نفر',
                style: const TextStyle(fontSize: 11, color: Colors.white38),
              ),
              const Spacer(),
              if (open)
                SizedBox(
                  height: 34,
                  child: ElevatedButton(
                    onPressed: () => _register(id, registered),
                    style: ElevatedButton.styleFrom(
                      backgroundColor:
                          registered ? const Color(0xFF2A0509) : gold,
                      foregroundColor: registered ? Colors.white70 : ink,
                      padding: const EdgeInsets.symmetric(horizontal: 16),
                      minimumSize: const Size(0, 34),
                      textStyle: const TextStyle(fontSize: 12),
                    ),
                    child: Text(registered ? 'لغو ثبت‌نام' : 'ثبت‌نام'),
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _statusChip(String status) {
    final (label, color) = switch (status) {
      'upcoming' => ('ثبت‌نام باز', const Color(0xFF2F8F52)),
      'closed' => ('ثبت‌نام بسته', const Color(0xFF6B4A12)),
      'running' => ('در حال اجرا', const Color(0xFF1F4F8F)),
      _ => ('پایان‌یافته', const Color(0xFF333333)),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Text(
        label,
        style: const TextStyle(fontSize: 9.5, color: Colors.white),
      ),
    );
  }
}

class _CreateDialog extends StatefulWidget {
  const _CreateDialog();

  @override
  State<_CreateDialog> createState() => _CreateDialogState();
}

class _CreateDialogState extends State<_CreateDialog> {
  final _name = TextEditingController();

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: const Color(0xFF2A0509),
      title: const Text('تورنمنت جدید', style: TextStyle(fontSize: 15)),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          TextField(
            controller: _name,
            autofocus: true,
            style: const TextStyle(color: Colors.white),
            decoration: const InputDecoration(labelText: 'نام تورنمنت'),
          ),
          const SizedBox(height: 8),
          const Text(
            'زمان شروع: ۲۴ ساعت آینده، ظرفیت ۱۶ نفر.',
            style: TextStyle(fontSize: 11, color: Colors.white38),
          ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('انصراف'),
        ),
        ElevatedButton(
          onPressed: () => Navigator.of(context).pop(_name.text),
          child: const Text('ساخت'),
        ),
      ],
    );
  }
}
