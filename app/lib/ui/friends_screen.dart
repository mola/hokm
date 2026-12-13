import 'package:flutter/material.dart';

import '../net/api_client.dart';
import '../util/copy_text.dart';
import 'app_theme.dart';

/// Friends: your code, adding by code, and the requests waiting on you.
class FriendsScreen extends StatefulWidget {
  const FriendsScreen({super.key, this.api});

  final ApiClient? api;

  @override
  State<FriendsScreen> createState() => _FriendsScreenState();
}

class _FriendsScreenState extends State<FriendsScreen> {
  late final ApiClient _api = widget.api ?? ApiClient();

  bool _loading = true;
  String? _error;
  List<Map<String, dynamic>> _entries = [];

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
      final data = await _api.get('/v1/friends');
      final raw = (data['friends'] as List?) ?? const [];
      _entries = raw.map((e) => (e as Map).cast<String, dynamic>()).toList();
    } on ApiException catch (e) {
      _error = e.persian;
    } catch (e) {
      _error = e.toString();
    }
    if (!mounted) return;
    setState(() => _loading = false);
  }

  Future<void> _addByCode() async {
    final code = await _ask('کد دوستت را وارد کن', 'کد ۸ حرفی');
    if (code == null || code.trim().isEmpty) return;
    try {
      await _api.post('/v1/friends/requests', {'code': code.trim().toUpperCase()});
      if (!mounted) return;
      _toast('درخواست فرستاده شد');
      await _load();
    } on ApiException catch (e) {
      if (mounted) _toast(e.persian);
    }
  }

  Future<void> _accept(String requestID) async {
    try {
      await _api.post('/v1/friends/requests/$requestID/accept');
      await _load();
    } on ApiException catch (e) {
      if (mounted) _toast(e.persian);
    }
  }

  Future<void> _decline(String requestID) async {
    try {
      await _api.post('/v1/friends/requests/$requestID/decline');
      await _load();
    } on ApiException catch (e) {
      if (mounted) _toast(e.persian);
    }
  }

  Future<void> _remove(String userID) async {
    try {
      await _api.delete('/v1/friends/$userID');
      await _load();
    } on ApiException catch (e) {
      if (mounted) _toast(e.persian);
    }
  }

  Future<String?> _ask(String title, String hint) {
    final controller = TextEditingController();
    return showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: Text(title, style: const TextStyle(fontSize: 15)),
        content: TextField(
          controller: controller,
          autofocus: true,
          textCapitalization: TextCapitalization.characters,
          style: const TextStyle(color: Colors.white, letterSpacing: 3),
          decoration: InputDecoration(hintText: hint),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('انصراف'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(controller.text),
            child: const Text('افزودن'),
          ),
        ],
      ),
    );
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
                        'دوستان',
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 18,
                          fontWeight: FontWeight.w700,
                          color: gold,
                        ),
                      ),
                    ),
                    IconButton(
                      onPressed: _addByCode,
                      tooltip: 'افزودن با کد',
                      icon: const Icon(Icons.person_add_alt_1_rounded, color: gold),
                    ),
                  ],
                ),
              ),
              if (_api.friendCode != null) _myCode(_api.friendCode!),
              Expanded(child: _list()),
            ],
          ),
        ),
      ),
    );
  }

  Widget _myCode(String code) {
    return GestureDetector(
      onTap: () async {
        final copied = await copyText(code);
        if (mounted) {
          _toast(copied ? 'کد دوستی کپی شد' : 'کپی خودکار ممکن نشد؛ کد را دستی انتخاب کن');
        }
      },
      child: Container(
        margin: const EdgeInsets.fromLTRB(16, 8, 16, 8),
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        decoration: BoxDecoration(
          color: const Color(0xFF2A0509),
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: gold.withValues(alpha: 0.5)),
        ),
        child: Row(
          children: [
            const Text(
              'کد دوستی شما',
              style: TextStyle(fontSize: 12, color: Colors.white54),
            ),
            const Spacer(),
            Text(
              code,
              style: const TextStyle(
                fontSize: 18,
                letterSpacing: 3,
                fontWeight: FontWeight.w700,
                color: gold,
              ),
            ),
            const SizedBox(width: 8),
            const Icon(Icons.copy_rounded, size: 14, color: Colors.white38),
          ],
        ),
      ),
    );
  }

  Widget _list() {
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
    if (_entries.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(28),
          child: Text(
            'هنوز دوستی نداری.\nکد خودت را برای دوستانت بفرست یا کد آن‌ها را اضافه کن.',
            textAlign: TextAlign.center,
            style: TextStyle(color: Colors.white54, height: 1.8, fontSize: 13),
          ),
        ),
      );
    }

    return RefreshIndicator(
      onRefresh: _load,
      child: ListView.separated(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 20),
        itemCount: _entries.length,
        separatorBuilder: (_, _) => const SizedBox(height: 8),
        itemBuilder: (context, i) {
          final entry = _entries[i];
          final user = (entry['user'] as Map).cast<String, dynamic>();
          final state = entry['state'] as String? ?? '';
          final incoming = entry['incoming'] as bool? ?? false;
          final requestID = entry['requestId'] as String?;

          return Container(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
            decoration: BoxDecoration(
              color: const Color(0xFF2A0509),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: Colors.white12),
            ),
            child: Row(
              children: [
                const Icon(Icons.person_rounded, size: 18, color: Colors.white54),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        user['displayName'] as String? ?? 'بازیکن',
                        style: const TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      Text(
                        state == 'accepted'
                            ? 'دوست'
                            : incoming
                                ? 'درخواست دوستی'
                                : 'در انتظار پاسخ',
                        style: const TextStyle(
                          fontSize: 10.5,
                          color: Colors.white38,
                        ),
                      ),
                    ],
                  ),
                ),
                if (state == 'accepted')
                  IconButton(
                    onPressed: () => _remove(user['id'] as String),
                    icon: const Icon(Icons.person_remove_rounded,
                        size: 18, color: Colors.white38),
                  )
                else if (incoming && requestID != null) ...[
                  IconButton(
                    onPressed: () => _accept(requestID),
                    icon: const Icon(Icons.check_rounded,
                        size: 20, color: Color(0xFF7FD1A0)),
                  ),
                  IconButton(
                    onPressed: () => _decline(requestID),
                    icon: const Icon(Icons.close_rounded,
                        size: 20, color: Colors.white38),
                  ),
                ],
              ],
            ),
          );
        },
      ),
    );
  }
}
