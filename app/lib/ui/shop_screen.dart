import 'package:flutter/material.dart';

import '../game/card_theme.dart';
import 'app_theme.dart';
import 'widgets/playing_card.dart';

const Map<String, String> _faDigits = {
  '0': '۰',
  '1': '۱',
  '2': '۲',
  '3': '۳',
  '4': '۴',
  '5': '۵',
  '6': '۶',
  '7': '۷',
  '8': '۸',
  '9': '۹',
};

/// Coins with thousands separators and Persian digits, the way the reference
/// shop prints prices.
String formatCoins(int value) {
  final raw = value.toString();
  final out = StringBuffer();
  for (var i = 0; i < raw.length; i++) {
    if (i > 0 && (raw.length - i) % 3 == 0) out.write(',');
    out.write(_faDigits[raw[i]] ?? raw[i]);
  }
  return out.toString();
}

/// Card-theme shop: buy a back design with coins, then it is used everywhere.
class ShopScreen extends StatelessWidget {
  const ShopScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Container(
        decoration: feltBackground,
        child: SafeArea(
          child: AnimatedBuilder(
            animation: ThemeStore.instance,
            builder: (context, _) {
              final store = ThemeStore.instance;
              return Column(
                children: [
                  _header(context, store),
                  const _Tabs(),
                  Expanded(
                    child: GridView.builder(
                      padding: const EdgeInsets.fromLTRB(14, 10, 14, 18),
                      // A fixed two-column grid made the cards enormous on a
                      // tablet or in a browser. Cap the tile width instead.
                      gridDelegate:
                          const SliverGridDelegateWithMaxCrossAxisExtent(
                        maxCrossAxisExtent: 210,
                        mainAxisSpacing: 10,
                        crossAxisSpacing: 10,
                        childAspectRatio: 0.78,
                      ),
                      itemCount: store.catalog.length,
                      itemBuilder: (context, i) => _ThemeTile(
                        def: store.catalog[i],
                        store: store,
                      ),
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  Widget _header(BuildContext context, ThemeStore store) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(10, 8, 10, 4),
      child: Row(
        children: [
          IconButton(
            onPressed: () => Navigator.of(context).maybePop(),
            icon: const Icon(Icons.arrow_forward_rounded, color: Colors.white70),
          ),
          const Expanded(
            child: Text(
              'فروشگاه',
              textAlign: TextAlign.center,
              style: TextStyle(
                fontSize: 18,
                fontWeight: FontWeight.w700,
                color: gold,
              ),
            ),
          ),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
            decoration: BoxDecoration(
              color: const Color(0xFF2A0509),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: gold.withValues(alpha: 0.6)),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.monetization_on_rounded, size: 15, color: gold),
                const SizedBox(width: 5),
                Text(
                  formatCoins(store.coins),
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: gold,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _Tabs extends StatelessWidget {
  const _Tabs();

  @override
  Widget build(BuildContext context) {
    const tabs = [
      ('کارت', true),
      ('بلیط', false),
      ('سکه', false),
      ('تجهیزات', false),
    ];
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
      child: Row(
        children: [
          for (final (label, active) in tabs)
            Expanded(
              child: Container(
                margin: const EdgeInsets.symmetric(horizontal: 3),
                padding: const EdgeInsets.symmetric(vertical: 8),
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(10),
                  color: active
                      ? const Color(0xFF6E1019)
                      : const Color(0xFF2A0509),
                  border: Border.all(
                    color: active
                        ? gold.withValues(alpha: 0.8)
                        : Colors.white12,
                  ),
                ),
                child: Text(
                  label,
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: active ? gold : Colors.white38,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _ThemeTile extends StatelessWidget {
  const _ThemeTile({required this.def, required this.store});

  final CardThemeDef def;
  final ThemeStore store;

  @override
  Widget build(BuildContext context) {
    final owned = store.owns(def.id);
    final selected = store.theme.id == def.id;

    return GestureDetector(
      onTap: () => _act(context),
      child: Container(
        padding: const EdgeInsets.all(8),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(16),
          gradient: const LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Color(0xFF70121B), Color(0xFF3A0A11)],
          ),
          border: Border.all(
            color: selected ? gold : gold.withValues(alpha: 0.25),
            width: selected ? 2.2 : 1,
          ),
        ),
        child: Column(
          children: [
            Expanded(
              child: Container(
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(12),
                  color: const Color(0xFF1E0509),
                ),
                child: Center(
                  child: _ThemePreview(def: def),
                ),
              ),
            ),
            const SizedBox(height: 6),
            Text(
              def.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w700,
                color: Colors.white,
              ),
            ),
            const SizedBox(height: 6),
            SizedBox(
              width: double.infinity,
              child: _button(context, owned, selected),
            ),
          ],
        ),
      ),
    );
  }

  Widget _button(BuildContext context, bool owned, bool selected) {
    if (selected) {
      return Container(
        padding: const EdgeInsets.symmetric(vertical: 7),
        decoration: BoxDecoration(
          color: const Color(0xFF2A0509),
          borderRadius: BorderRadius.circular(9),
          border: Border.all(color: gold.withValues(alpha: 0.6)),
        ),
        child: const Text(
          'انتخاب شده',
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 11.5, color: gold, fontWeight: FontWeight.w700),
        ),
      );
    }

    if (owned) {
      return Container(
        padding: const EdgeInsets.symmetric(vertical: 7),
        decoration: BoxDecoration(
          color: const Color(0xFF1F6F45),
          borderRadius: BorderRadius.circular(9),
        ),
        child: const Text(
          'انتخاب',
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 11.5, color: Colors.white, fontWeight: FontWeight.w700),
        ),
      );
    }

    return Container(
      padding: const EdgeInsets.symmetric(vertical: 7),
      decoration: BoxDecoration(
        color: const Color(0xFF2F8F52),
        borderRadius: BorderRadius.circular(9),
        border: Border.all(color: Colors.white24),
      ),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const Icon(Icons.monetization_on_rounded, size: 13, color: Color(0xFFF5D76E)),
          const SizedBox(width: 4),
          Text(
            formatCoins(def.price),
            style: const TextStyle(
              fontSize: 11.5,
              color: Colors.white,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }

  Future<void> _act(BuildContext context) async {
    if (store.owns(def.id)) {
      await store.select(def.id);
      return;
    }
    final bought = await store.buy(def);
    if (!context.mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(bought ? '${def.name} خریداری شد' : 'سکه کافی نیست'),
        duration: const Duration(seconds: 2),
      ),
    );
  }
}

/// Three fanned backs, so a theme is recognisable before buying it.
class _ThemePreview extends StatelessWidget {
  const _ThemePreview({required this.def});

  final CardThemeDef def;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final size = (constraints.maxWidth * 0.32).clamp(20.0, 42.0);
        return SizedBox(
          height: size * 1.6,
          child: Stack(
            alignment: Alignment.center,
            children: [
              for (final entry in [
                (-0.32, -0.06),
                (0.0, 0.0),
                (0.32, 0.06),
              ])
                Transform.translate(
                  offset: Offset(entry.$2 * size * 2, 0),
                  child: Transform.rotate(
                    angle: entry.$1,
                    // The real card widget: a preview that draws its own back
                    // would hide whichever design the theme picked.
                    child: PlayingCard(
                      code: 'S2',
                      width: size,
                      theme: def,
                      faceDown: true,
                    ),
                  ),
                ),
            ],
          ),
        );
      },
    );
  }
}
